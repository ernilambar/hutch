package bundle

import (
	"path/filepath"
	"strings"

	"github.com/ernilambar/hutch/internal/gitx"
)

// Class is a changed file category.
type Class string

// File classes.
const (
	Source    Class = "source"
	Test      Class = "test"
	Docs      Class = "docs"
	Lockfile  Class = "lockfile"
	Generated Class = "generated"
	Vendored  Class = "vendored"
	Manifest  Class = "manifest"
	Workflow  Class = "workflow"
	Binary    Class = "binary"
)

// classOrder is the order classes are listed in files.txt.
var classOrder = []Class{Source, Test, Docs, Manifest, Lockfile, Generated, Vendored, Workflow, Binary}

// Lockfile names, excluded from the size threshold.
var lockfiles = map[string]bool{
	"bun.lockb":         true,
	"cargo.lock":        true,
	"composer.lock":     true,
	"flake.lock":        true,
	"gemfile.lock":      true,
	"go.sum":            true,
	"gradle.lockfile":   true,
	"mix.lock":          true,
	"package-lock.json": true,
	"package.resolved":  true,
	"pipfile.lock":      true,
	"pnpm-lock.yaml":    true,
	"poetry.lock":       true,
	"pubspec.lock":      true,
	"uv.lock":           true,
	"yarn.lock":         true,
}

// Dependency manifest names, whose changes are written to manifests.patch.
var manifests = map[string]bool{
	"build.gradle":     true,
	"build.gradle.kts": true,
	"cargo.toml":       true,
	"composer.json":    true,
	"gemfile":          true,
	"go.mod":           true,
	"go.work":          true,
	"package.json":     true,
	"pipfile":          true,
	"pom.xml":          true,
	"pyproject.toml":   true,
	"requirements.txt": true,
	"setup.cfg":        true,
	"setup.py":         true,
}

// Size thresholds for writing the full diff.
const (
	maxFiles = 40
	maxLines = 1500
)

// Classify returns the category of a changed file.
func Classify(file gitx.File) Class {
	path := strings.ToLower(file.Path)
	base := strings.ToLower(filepath.Base(file.Path))
	if isWorkflow(path) {
		return Workflow
	}

	switch {
	case file.Generated:
		return Generated
	case file.Vendored:
		return Vendored
	case file.Binary:
		return Binary
	}

	switch {
	case lockfiles[base]:
		return Lockfile
	case manifests[base] || strings.HasSuffix(base, ".csproj"):
		return Manifest
	case isTest(path):
		return Test
	case isDocs(path, base):
		return Docs
	}
	return Source
}

// isTest reports whether the path is a test file or lives in a test folder.
func isTest(path string) bool {
	base := filepath.Base(path)
	if strings.HasSuffix(base, "_test.go") || strings.Contains(base, ".test.") ||
		strings.Contains(base, ".spec.") || strings.HasPrefix(base, "test_") {
		return true
	}
	for _, dir := range []string{"test/", "tests/", "__tests__/", "spec/"} {
		if strings.HasPrefix(path, dir) || strings.Contains(path, "/"+dir) {
			return true
		}
	}
	return false
}

// isWorkflow reports whether path is a GitHub workflow or composite action.
func isWorkflow(path string) bool {
	if strings.HasPrefix(path, ".github/workflows/") {
		return true
	}
	if strings.HasPrefix(path, ".github/actions/") {
		rest := strings.TrimPrefix(path, ".github/actions/")
		parts := strings.Split(rest, "/")
		return len(parts) == 2 && (parts[1] == "action.yml" || parts[1] == "action.yaml")
	}
	return false
}

// isDocs reports whether the path is documentation.
func isDocs(path, base string) bool {
	if strings.HasPrefix(path, "docs/") || strings.HasPrefix(path, "doc/") {
		return true
	}
	for _, stem := range []string{"readme", "changelog", "contributing"} {
		if base == stem || strings.HasPrefix(base, stem+".") {
			return true
		}
	}
	if isLicenseName(base) {
		return true
	}
	switch filepath.Ext(base) {
	case ".md", ".markdown", ".rst", ".adoc":
		return true
	}
	return false
}

func isLicenseName(base string) bool {
	if base == "license" || base == "licence" ||
		strings.HasPrefix(base, "license.") || strings.HasPrefix(base, "licence.") {
		return true
	}
	switch base {
	case "copying", "notice", "authors", "unlicense":
		return true
	}
	return false
}

// Size counts the files and changed lines that decide whether the full diff is
// written. Lockfiles, generated and vendored files are excluded.
type Size struct {
	Files     int
	Additions int
	Deletions int
	// FullDiff reports whether the pull request is small enough for diff.patch.
	FullDiff bool
}

// Measure returns the size of the change with threshold exclusions applied.
func Measure(files []gitx.File) Size {
	var size Size
	for _, file := range files {
		if omitted(Classify(file)) {
			continue
		}
		size.Files++
		size.Additions += file.Additions
		size.Deletions += file.Deletions
	}
	size.FullDiff = size.Files < maxFiles && size.Additions+size.Deletions < maxLines
	return size
}

// DiffPaths returns the paths included in the size measure and full diff.
// Lockfiles, generated and vendored files are excluded. A renamed file
// contributes both its old and new paths.
func DiffPaths(files []gitx.File) []string {
	return selectPaths(files, func(class Class) bool { return !omitted(class) })
}

// OmittedPaths returns the paths DiffPaths leaves out.
func OmittedPaths(files []gitx.File) []string {
	return selectPaths(files, omitted)
}

// omitted reports whether files of a class are left out of the size measure
// and the full diff.
func omitted(class Class) bool {
	return class == Lockfile || class == Generated || class == Vendored
}

// selectPaths returns the deduplicated old and new paths of the files whose
// class is wanted.
func selectPaths(files []gitx.File, want func(Class) bool) []string {
	var paths []string
	seen := map[string]bool{}
	add := func(path string) {
		if path == "" || seen[path] {
			return
		}
		seen[path] = true
		paths = append(paths, path)
	}
	for _, file := range files {
		if want(Classify(file)) {
			add(file.OldPath)
			add(file.Path)
		}
	}
	return paths
}

// Manifests returns the paths of the dependency manifests in files. A renamed
// manifest contributes both its old and new paths so its diff is included.
func Manifests(files []gitx.File) []string {
	return selectPaths(files, func(class Class) bool { return class == Manifest })
}
