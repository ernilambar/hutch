// Package gitx runs the git commands that read a pull request's commits.
package gitx

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/ernilambar/hutch/internal/app"
	"github.com/ernilambar/hutch/internal/exit"
	"github.com/ernilambar/hutch/internal/run"
)

// ErrHeadMissing means the fetched objects do not contain the pull request
// head commit, usually because the pull request was updated after the metadata
// was read.
var ErrHeadMissing = errors.New("pull request head commit is missing")

// Refs are the fetched refs for a pull request.
type Refs struct {
	// Base is the fetched ref holding the base branch.
	Base string
	// Head is the commit to review.
	Head string
	// Remote is the remote the refs were fetched from.
	Remote string
}

// Fetch fetches the base branch and the pull request head into dedicated refs
// and verifies that headOID is present. It writes only objects and the
// explicitly named private refs: it does not move HEAD, write FETCH_HEAD,
// follow tags, recurse into submodules, update remote-tracking refs, or touch
// the working tree.
func Fetch(ctx context.Context, runner run.Runner, dir, remote string, number int, base, headOID string) (Refs, error) {
	baseRef := app.RefNamespace + "base/" + base
	headRef := HeadRef(number, headOID)
	prRef := "refs/pull/" + strconv.Itoa(number) + "/head"

	args := []string{
		"fetch", "--no-write-fetch-head", "--no-tags", "--no-recurse-submodules",
		"--refmap=",
		remote,
		"+refs/heads/" + base + ":" + baseRef,
		"+" + prRef + ":" + headRef,
	}
	result, err := runner.Run(ctx, dir, "git", args...)
	if err != nil {
		return Refs{}, err
	}
	if result.ExitCode != 0 {
		return Refs{}, run.Fail("git", args, result)
	}

	check := []string{"cat-file", "-e", headOID + "^{commit}"}
	exists, err := runner.Run(ctx, dir, "git", check...)
	if err != nil {
		return Refs{}, err
	}
	if exists.ExitCode != 0 {
		return Refs{}, ErrHeadMissing
	}
	return Refs{Base: baseRef, Head: headOID, Remote: remote}, nil
}

// ResolveCommit returns the commit id that ref points to.
func ResolveCommit(ctx context.Context, runner run.Runner, dir, ref string) (string, error) {
	args := []string{"rev-parse", ref + "^{commit}"}
	result, err := runner.Run(ctx, dir, "git", args...)
	if err != nil {
		return "", err
	}
	if result.ExitCode != 0 {
		return "", run.Fail("git", args, result)
	}
	oid := strings.TrimSpace(string(result.Stdout))
	if oid == "" {
		return "", exit.Errorf(exit.Failure, "git %s: empty commit id", strings.Join(args, " "))
	}
	return oid, nil
}

// MergeBase returns the merge base commit of two commits.
func MergeBase(ctx context.Context, runner run.Runner, dir, left, right string) (string, error) {
	args := []string{"merge-base", left, right}
	result, err := runner.Run(ctx, dir, "git", args...)
	if err != nil {
		return "", err
	}
	if result.ExitCode != 0 {
		return "", run.Fail("git", args, result)
	}
	oid := strings.TrimSpace(string(result.Stdout))
	if oid == "" {
		return "", exit.Errorf(exit.Failure, "git %s: empty merge base", strings.Join(args, " "))
	}
	return oid, nil
}

// FetchOrRefresh fetches the refs. When headOID is not present it calls
// refresh once to re-read the pull request metadata and fetches again with the
// refreshed base branch and head, so a pull request pushed to during
// collection still resolves.
func FetchOrRefresh(ctx context.Context, runner run.Runner, dir, remote string, number int, base, headOID string, refresh func() (base, headOID string, err error)) (Refs, error) {
	refs, err := Fetch(ctx, runner, dir, remote, number, base, headOID)
	if !errors.Is(err, ErrHeadMissing) {
		return refs, err
	}
	refreshedBase, head, err := refresh()
	if err != nil {
		return Refs{}, err
	}
	if refreshedBase == "" {
		refreshedBase = base
	}
	if head == "" || head == headOID {
		return Refs{}, ErrHeadMissing
	}
	return Fetch(ctx, runner, dir, remote, number, refreshedBase, head)
}

// HeadRef returns the private ref a pull request head is fetched into.
func HeadRef(number int, headOID string) string {
	return app.RefNamespace + "pr/" + strconv.Itoa(number) + "/" + oidKey(headOID)
}

// DeleteRefs removes fetched refs that belong to pruned bundles.
func DeleteRefs(ctx context.Context, runner run.Runner, dir string, refs []string) error {
	for _, ref := range refs {
		args := []string{"update-ref", "-d", ref}
		result, err := runner.Run(ctx, dir, "git", args...)
		if err != nil {
			return err
		}
		if result.ExitCode != 0 {
			return run.Fail("git", args, result)
		}
	}
	return nil
}

// oidKey returns the first twelve characters of a commit id for refs and
// bundle directories.
func oidKey(oid string) string {
	if len(oid) <= 12 {
		return oid
	}
	return oid[:12]
}
