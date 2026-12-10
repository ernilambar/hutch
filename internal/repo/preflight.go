package repo

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/ernilambar/tern/internal/exit"
	"github.com/ernilambar/tern/internal/run"
)

// Minimum tool versions. gh 2.50.0 is the first with pr checks --json; git
// 2.40 is the first with check-attr --source.
const (
	MinGHVersion  = "2.50.0"
	MinGitVersion = "2.40"
)

var versionRE = regexp.MustCompile(`(\d+)\.(\d+)(?:\.(\d+))?`)

// Preflight checks that gh and git are installed, recent enough and that gh is
// authenticated. Failures are exit 2 errors that name the fix.
func Preflight(ctx context.Context, runner run.Runner, lookPath func(string) (string, error)) error {
	for _, tool := range []string{"gh", "git"} {
		if _, err := lookPath(tool); err != nil {
			return exit.Errorf(exit.Env, "%s not found in PATH; install %s and try again", tool, tool)
		}
	}

	gh, err := toolVersion(ctx, runner, "gh")
	if err != nil {
		return err
	}
	if olderThan(gh, MinGHVersion) {
		return exit.Errorf(exit.Env, "gh %s is too old; %s or newer is required; upgrade gh", formatVersion(gh), MinGHVersion)
	}

	git, err := toolVersion(ctx, runner, "git")
	if err != nil {
		return err
	}
	if olderThan(git, MinGitVersion) {
		return exit.Errorf(exit.Env, "git %s is too old; %s or newer is required; upgrade git", formatVersion(git), MinGitVersion)
	}

	status, err := runner.Run(ctx, "", "gh", "auth", "status")
	if err != nil {
		return err
	}
	if status.ExitCode != 0 {
		return exit.Errorf(exit.Env, "gh is not authenticated; run \"gh auth login\"")
	}
	return nil
}

// toolVersion returns the version reported by name --version.
func toolVersion(ctx context.Context, runner run.Runner, name string) ([3]int, error) {
	result, err := runner.Run(ctx, "", name, "--version")
	if err != nil {
		return [3]int{}, err
	}
	if result.ExitCode != 0 {
		return [3]int{}, exit.Errorf(exit.Env, "%s --version failed; reinstall %s", name, name)
	}
	version, ok := parseVersion(string(result.Stdout))
	if !ok {
		return [3]int{}, exit.Errorf(exit.Env, "cannot read the %s version from %q; upgrade %s",
			name, strings.TrimSpace(string(result.Stdout)), name)
	}
	return version, nil
}

// parseVersion extracts the first dotted version number in s. A missing patch
// component counts as zero.
func parseVersion(s string) ([3]int, bool) {
	match := versionRE.FindStringSubmatch(s)
	if match == nil {
		return [3]int{}, false
	}
	var version [3]int
	for i := range 3 {
		if match[i+1] == "" {
			continue
		}
		n, err := strconv.Atoi(match[i+1])
		if err != nil {
			return [3]int{}, false
		}
		version[i] = n
	}
	return version, true
}

// olderThan reports whether found is older than the minimum version.
func olderThan(found [3]int, minimum string) bool {
	want, ok := parseVersion(minimum)
	if !ok {
		return false
	}
	return slices.Compare(found[:], want[:]) < 0
}

func formatVersion(v [3]int) string {
	return fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2])
}
