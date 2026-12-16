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

// Conventions are the guidance files present at the base branch: prose
// guides with their content, and tool configs by path only.
type Conventions struct {
	Files   []ConventionFile
	Configs []string
}

// guideNames are root-level prose guides whose content is included.
var guideNames = map[string]bool{
	"AGENTS.md":                true,
	"CLAUDE.md":                true,
	"CONTRIBUTING.md":          true,
	"PULL_REQUEST_TEMPLATE.md": true,
}

// configNames are root-level tool configs listed by path.
var configNames = map[string]bool{
	".editorconfig":  true,
	".gitattributes": true,
	"ruff.toml":      true,
	"pyproject.toml": true,
	"phpcs.xml":      true,
	"phpcs.xml.dist": true,
}

// configPrefixes match tool configs whose file name carries a suffix.
var configPrefixes = []string{
	".eslintrc",
	"eslint.config.",
	".prettierrc",
	"prettier.config.",
	".php-cs-fixer.",
	"phpstan.",
	".golangci.",
}

// isConfigFile reports whether a root-level file is a tool config.
func isConfigFile(path string) bool {
	if configNames[path] {
		return true
	}
	for _, prefix := range configPrefixes {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

// ReadConventions reads the root-level guides and lists the tool configs at
// base, not in the working tree.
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
		if !isFile {
			continue
		}
		if isConfigFile(path) {
			conventions.Configs = append(conventions.Configs, path)
			continue
		}
		if !guideNames[path] {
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
