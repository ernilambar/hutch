package gitx

import (
	"context"
	"strings"

	"github.com/ernilambar/hutch/internal/run"
)

// ConventionFile is a repository guidance file read from the base branch.
type ConventionFile struct {
	Path    string
	Content []byte
}

// Conventions are the guidance files present at the base branch.
type Conventions struct {
	Files []ConventionFile
}

// conventionNames are root-level files that hold repository conventions.
var conventionNames = map[string]bool{
	"AGENTS.md":                true,
	"CLAUDE.md":                true,
	"CONTRIBUTING.md":          true,
	"PULL_REQUEST_TEMPLATE.md": true,
	".editorconfig":            true,
	".gitattributes":           true,
	"ruff.toml":                true,
	"pyproject.toml":           true,
	"phpcs.xml":                true,
	"phpcs.xml.dist":           true,
}

// conventionPrefixes match tool configs whose file name carries a suffix.
var conventionPrefixes = []string{
	".eslintrc",
	"eslint.config.",
	".prettierrc",
	"prettier.config.",
	".php-cs-fixer.",
	"phpstan.",
	".golangci.",
}

// isConventionFile reports whether a root-level file holds conventions.
func isConventionFile(path string) bool {
	if conventionNames[path] {
		return true
	}
	for _, prefix := range conventionPrefixes {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

// ReadConventions reads the root-level guidance files from base, not from the
// working tree.
func ReadConventions(ctx context.Context, runner run.Runner, dir, base string) (Conventions, error) {
	args := []string{"ls-tree", base}
	result, err := runner.Run(ctx, dir, "git", args...)
	if err != nil {
		return Conventions{}, err
	}
	if result.ExitCode != 0 {
		return Conventions{}, run.Fail("git", args, result)
	}

	var conventions Conventions
	for _, line := range strings.Split(string(result.Stdout), "\n") {
		path, isFile := treeBlob(line)
		if !isFile || !isConventionFile(path) {
			continue
		}
		show := []string{"show", base + ":" + path}
		content, err := runner.Run(ctx, dir, "git", show...)
		if err != nil {
			return Conventions{}, err
		}
		if content.ExitCode != 0 {
			return Conventions{}, run.Fail("git", show, content)
		}
		conventions.Files = append(conventions.Files, ConventionFile{Path: path, Content: content.Stdout})
	}
	return conventions, nil
}

// treeBlob parses a "git ls-tree" line and reports whether it is a blob.
func treeBlob(line string) (string, bool) {
	meta, path, ok := strings.Cut(line, "\t")
	if !ok {
		return "", false
	}
	fields := strings.Fields(meta)
	if len(fields) < 3 || fields[1] != "blob" {
		return "", false
	}
	return path, true
}
