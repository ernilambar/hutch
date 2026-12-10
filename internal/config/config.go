// Package config resolves the config and data paths and parses the config file.
package config

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/ernilambar/tern/internal/app"
	"github.com/ernilambar/tern/internal/ref"
)

const (
	configFileName = "config"
	homeConfigDir  = "config"
	homeDataDir    = "data"
)

// Paths are the resolved config file and data root paths.
type Paths struct {
	// Config is the path of the config file.
	Config string
	// Data is the root directory for bundles, clones and the extracted skill.
	Data string
}

// Resolve returns the paths selected by the environment:
//
//	TERN_HOME/config and TERN_HOME/data when TERN_HOME is set,
//	otherwise $XDG_CONFIG_HOME and $XDG_DATA_HOME,
//	otherwise $HOME/.config and $HOME/.local/share.
//
// The platform-specific user directories are never used.
func Resolve(getenv func(string) string) (Paths, error) {
	if home := getenv(app.EnvHome); home != "" {
		return Paths{
			Config: filepath.Join(home, homeConfigDir),
			Data:   filepath.Join(home, homeDataDir),
		}, nil
	}
	home := getenv("HOME")
	if home == "" {
		return Paths{}, errors.New("cannot locate config and data directories: $" + app.EnvHome + " and $HOME are unset")
	}
	configBase := getenv("XDG_CONFIG_HOME")
	if configBase == "" {
		configBase = filepath.Join(home, ".config")
	}
	dataBase := getenv("XDG_DATA_HOME")
	if dataBase == "" {
		dataBase = filepath.Join(home, ".local", "share")
	}
	return Paths{
		Config: filepath.Join(configBase, app.DirName, configFileName),
		Data:   filepath.Join(dataBase, app.DirName),
	}, nil
}

// Repo maps a repository to a local clone.
type Repo struct {
	ref.Repository
	// Path is the clone directory, with ~ expanded.
	Path string
}

// Config is the parsed config file.
type Config struct {
	// Roots are the folders scanned for local clones, in scan order.
	Roots []string
	// Repos are explicit repository to clone mappings.
	Repos []Repo
}

// Load resolves paths from getenv and reads the config file. A missing config
// file is not an error. Unknown directives are returned as warnings.
func Load(getenv func(string) string) (Paths, Config, []string, error) {
	paths, err := Resolve(getenv)
	if err != nil {
		return Paths{}, Config{}, nil, err
	}
	f, err := os.Open(paths.Config)
	if errors.Is(err, fs.ErrNotExist) {
		return paths, Config{}, nil, nil
	}
	if err != nil {
		return paths, Config{}, nil, err
	}
	defer f.Close() //nolint:errcheck // read-only file
	cfg, warnings, err := Parse(f, getenv("HOME"))
	if err != nil {
		return paths, Config{}, nil, fmt.Errorf("%s: %w", paths.Config, err)
	}
	return paths, cfg, warnings, nil
}

// Parse reads config directives from r, expanding ~ against home. Unknown
// directives are returned as warnings; malformed lines are errors.
//
// Supported directives:
//
//	root <path>
//	repo <owner>/<repo> <path>
//
// A # starts a comment at the start of a line or after whitespace.
func Parse(r io.Reader, home string) (Config, []string, error) {
	var (
		cfg      Config
		warnings []string
		repoLine = map[string]int{}
	)
	scanner := bufio.NewScanner(r)
	for line := 1; scanner.Scan(); line++ {
		fields := strings.Fields(stripComment(scanner.Text()))
		if len(fields) == 0 {
			continue
		}
		switch fields[0] {
		case "root":
			if len(fields) != 2 {
				return Config{}, nil, fmt.Errorf("line %d: root needs exactly one path", line)
			}
			path, err := expand(fields[1], home)
			if err != nil {
				return Config{}, nil, fmt.Errorf("line %d: %w", line, err)
			}
			cfg.Roots = append(cfg.Roots, path)
		case "repo":
			if len(fields) != 3 {
				return Config{}, nil, fmt.Errorf("line %d: repo needs a repository and a path", line)
			}
			repository, err := ref.ParseRepository(fields[1])
			if err != nil {
				return Config{}, nil, fmt.Errorf("line %d: %w", line, err)
			}
			if first, dup := repoLine[repository.String()]; dup {
				return Config{}, nil, fmt.Errorf("line %d: duplicate repo %s (first at line %d)", line, repository, first)
			}
			repoLine[repository.String()] = line
			path, err := expand(fields[2], home)
			if err != nil {
				return Config{}, nil, fmt.Errorf("line %d: %w", line, err)
			}
			cfg.Repos = append(cfg.Repos, Repo{Repository: repository, Path: path})
		default:
			warnings = append(warnings, fmt.Sprintf("line %d: unknown directive %q", line, fields[0]))
		}
	}
	if err := scanner.Err(); err != nil {
		return Config{}, nil, err
	}
	return cfg, warnings, nil
}

// stripComment removes a trailing # comment. A # starts a comment only at the
// start of a line or after whitespace, so paths may contain one.
func stripComment(line string) string {
	for i := range len(line) {
		if line[i] == '#' && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t') {
			return line[:i]
		}
	}
	return line
}

// expand replaces a leading ~ with home.
func expand(path, home string) (string, error) {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path, nil
	}
	if home == "" {
		return "", errors.New("cannot expand ~: $HOME is unset")
	}
	if path == "~" {
		return home, nil
	}
	return filepath.Join(home, path[2:]), nil
}
