// Package config resolves the config and data paths and parses the config file.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/ernilambar/hutch/internal/app"
	"github.com/ernilambar/hutch/internal/exit"
	"github.com/ernilambar/hutch/internal/ref"
)

const (
	configFileName = "config.toml"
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
//	HUTCH_HOME/config.toml and HUTCH_HOME/data when HUTCH_HOME is set,
//	otherwise $XDG_CONFIG_HOME and $XDG_DATA_HOME,
//	otherwise $HOME/.config and $HOME/.local/share.
//
// The platform-specific user directories are never used.
func Resolve(getenv func(string) string) (Paths, error) {
	if home := getenv(app.EnvHome); home != "" {
		return Paths{
			Config: filepath.Join(home, configFileName),
			Data:   filepath.Join(home, homeDataDir),
		}, nil
	}
	home := getenv("HOME")
	configBase := getenv("XDG_CONFIG_HOME")
	if configBase == "" {
		if home == "" {
			return Paths{}, errors.New("cannot locate config directory: $XDG_CONFIG_HOME and $HOME are unset")
		}
		configBase = filepath.Join(home, ".config")
	}
	dataBase := getenv("XDG_DATA_HOME")
	if dataBase == "" {
		if home == "" {
			return Paths{}, errors.New("cannot locate data directory: $XDG_DATA_HOME and $HOME are unset")
		}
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

// configFile is the TOML file layout.
type configFile struct {
	Roots []string          `toml:"roots"`
	Repos map[string]string `toml:"repos"`
}

// Load resolves paths from getenv and reads the config file. A missing config
// file is not an error. Unknown keys are returned as warnings.
func Load(getenv func(string) string) (Paths, Config, []string, error) {
	paths, err := Resolve(getenv)
	if err != nil {
		return Paths{}, Config{}, nil, err
	}
	content, err := os.ReadFile(paths.Config)
	if errors.Is(err, fs.ErrNotExist) {
		return paths, Config{}, nil, nil
	}
	if err != nil {
		return Paths{}, Config{}, nil, exit.Errorf(exit.Failure, "read config %s: %v", paths.Config, err)
	}
	cfg, warnings, err := Parse(bytes.NewReader(content), getenv("HOME"))
	if err != nil {
		return paths, Config{}, nil, exit.WrapNoHint(exit.Usage, fmt.Errorf("%s: %w", paths.Config, err))
	}
	return paths, cfg, warnings, nil
}

// Parse reads the config file as TOML, expanding ~ against home. Unknown keys
// are returned as warnings; malformed TOML is an error.
//
// Supported keys:
//
//	roots = ["<path>", ...]
//
//	[repos]
//	"<owner>/<repo>" = "<path>"
func Parse(r io.Reader, home string) (Config, []string, error) {
	var file configFile
	meta, err := toml.NewDecoder(r).Decode(&file)
	if err != nil {
		return Config{}, nil, err
	}

	var cfg Config
	for _, path := range file.Roots {
		expanded, err := expand(path, home)
		if err != nil {
			return Config{}, nil, fmt.Errorf("roots: %w", err)
		}
		cfg.Roots = append(cfg.Roots, expanded)
	}

	names := make([]string, 0, len(file.Repos))
	for name := range file.Repos {
		names = append(names, name)
	}
	sort.Strings(names)
	key := make(map[string]string, len(names))
	for _, name := range names {
		repository, err := ref.ParseRepository(name)
		if err != nil {
			return Config{}, nil, fmt.Errorf("repos: %w", err)
		}
		if first, dup := key[repository.String()]; dup {
			return Config{}, nil, fmt.Errorf("repos: duplicate repository %s (%q and %q)", repository, first, name)
		}
		key[repository.String()] = name
		path, err := expand(file.Repos[name], home)
		if err != nil {
			return Config{}, nil, fmt.Errorf("repos.%s: %w", name, err)
		}
		cfg.Repos = append(cfg.Repos, Repo{Repository: repository, Path: path})
	}

	var warnings []string
	for _, undecoded := range meta.Undecoded() {
		warnings = append(warnings, fmt.Sprintf("unknown key %q", undecoded.String()))
	}
	return cfg, warnings, nil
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
