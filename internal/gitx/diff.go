package gitx

import (
	"context"
	"strconv"
	"strings"

	"github.com/ernilambar/hutch/internal/exit"
	"github.com/ernilambar/hutch/internal/run"
)

// File is one changed file with its line stats and git attributes.
type File struct {
	Path string
	// OldPath is the source path of a rename or copy, empty otherwise.
	OldPath   string
	Additions int
	Deletions int
	Binary    bool
	Generated bool
	Vendored  bool
}

// Numstat returns the files changed between base and head.
func Numstat(ctx context.Context, runner run.Runner, dir, base, head string) ([]File, error) {
	args := []string{
		"diff", "--numstat", "-z", "--no-ext-diff", "--no-textconv",
		"-M", "--no-color", "--no-relative", "--src-prefix=a/", "--dst-prefix=b/",
		base + "..." + head,
	}
	result, err := runner.Run(ctx, dir, "git", args...)
	if err != nil {
		return nil, err
	}
	if result.ExitCode != 0 {
		return nil, run.Fail("git", args, result)
	}

	records := strings.Split(string(result.Stdout), "\x00")
	var files []File
	for i := 0; i < len(records); i++ {
		record := records[i]
		if record == "" {
			continue
		}
		fields := strings.SplitN(record, "\t", 3)
		if len(fields) != 3 {
			return nil, exit.Errorf(exit.Failure, "git diff --numstat: unexpected record %q", record)
		}
		file := File{Path: fields[2]}
		if fields[2] == "" {
			if i+2 >= len(records) {
				return nil, exit.Errorf(exit.Failure, "git diff --numstat: missing rename paths after %q", record)
			}
			file.OldPath = records[i+1]
			file.Path = records[i+2]
			i += 2
			if file.OldPath == "" || file.Path == "" {
				return nil, exit.Errorf(exit.Failure, "git diff --numstat: empty rename path after %q", record)
			}
		}
		if fields[0] == "-" && fields[1] == "-" {
			file.Binary = true
		} else {
			additions, err := strconv.Atoi(fields[0])
			if err != nil {
				return nil, exit.Errorf(exit.Failure, "git diff --numstat: %v", err)
			}
			deletions, err := strconv.Atoi(fields[1])
			if err != nil {
				return nil, exit.Errorf(exit.Failure, "git diff --numstat: %v", err)
			}
			file.Additions, file.Deletions = additions, deletions
		}
		files = append(files, file)
	}
	return files, nil
}

// Annotate sets Generated and Vendored on files from the git attributes at
// source, usually the fetched base ref, regardless of the working tree.
func Annotate(ctx context.Context, runner run.Runner, dir, source string, files []File) error {
	if len(files) == 0 {
		return nil
	}
	paths := make([]string, len(files))
	index := make(map[string]int, len(files))
	for i, file := range files {
		paths[i] = file.Path
		index[file.Path] = i
	}
	args := []string{"check-attr", "-z", "--source=" + source, "linguist-generated", "linguist-vendored", "--"}
	args = append(args, paths...)
	result, err := runner.Run(ctx, dir, "git", args...)
	if err != nil {
		return err
	}
	if result.ExitCode != 0 {
		return run.Fail("git", args, result)
	}

	fields := strings.Split(string(result.Stdout), "\x00")
	for i := 0; i+2 < len(fields); i += 3 {
		path, attr, value := fields[i], fields[i+1], fields[i+2]
		position, ok := index[path]
		if !ok {
			continue
		}
		switch attr {
		case "linguist-generated":
			files[position].Generated = attributeSet(value)
		case "linguist-vendored":
			files[position].Vendored = attributeSet(value)
		}
	}
	return nil
}

// attributeSet reports whether a check-attr value marks the attribute as set.
func attributeSet(value string) bool {
	return value != "" && value != "unspecified" && value != "unset"
}

// InterDiff returns the diff between two commits for a re-review, limited to
// paths so changes merged in from the base branch are left out. No paths means
// an empty diff.
func InterDiff(ctx context.Context, runner run.Runner, dir, old, next string, paths []string) ([]byte, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	args := []string{
		"diff", "--no-ext-diff", "--no-textconv",
		"-M", "--no-color", "--no-relative", "--src-prefix=a/", "--dst-prefix=b/",
		old + ".." + next, "--",
	}
	args = append(args, paths...)
	result, err := runner.Run(ctx, dir, "git", args...)
	if err != nil {
		return nil, err
	}
	if result.ExitCode != 0 {
		return nil, run.Fail("git", args, result)
	}
	return result.Stdout, nil
}

// ChangedPaths returns which of paths differ between two commits. A rename is
// reported as both its old and new path.
func ChangedPaths(ctx context.Context, runner run.Runner, dir, old, next string, paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	args := []string{
		"diff", "--name-only", "-z", "--no-ext-diff", "--no-textconv",
		"--no-renames", "--no-color", "--no-relative",
		old + ".." + next, "--",
	}
	args = append(args, paths...)
	result, err := runner.Run(ctx, dir, "git", args...)
	if err != nil {
		return nil, err
	}
	if result.ExitCode != 0 {
		return nil, run.Fail("git", args, result)
	}
	var changed []string
	for _, path := range strings.Split(string(result.Stdout), "\x00") {
		if path != "" {
			changed = append(changed, path)
		}
	}
	return changed, nil
}

// Patch returns the diff between base and head for every path, or only for the
// given paths. External diff drivers and text conversions are disabled.
func Patch(ctx context.Context, runner run.Runner, dir, base, head string, paths ...string) ([]byte, error) {
	args := []string{
		"diff", "--no-ext-diff", "--no-textconv",
		"-M", "--no-color", "--no-relative", "--src-prefix=a/", "--dst-prefix=b/",
		base + "..." + head,
	}
	if len(paths) > 0 {
		args = append(args, "--")
		args = append(args, paths...)
	}
	result, err := runner.Run(ctx, dir, "git", args...)
	if err != nil {
		return nil, err
	}
	if result.ExitCode != 0 {
		return nil, run.Fail("git", args, result)
	}
	return result.Stdout, nil
}
