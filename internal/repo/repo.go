// Package repo finds the local clone of a repository and checks the external
// tools it depends on.
package repo

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ernilambar/hutch/internal/config"
	"github.com/ernilambar/hutch/internal/exit"
	"github.com/ernilambar/hutch/internal/ref"
	"github.com/ernilambar/hutch/internal/run"
)

// Clone is a local clone of a repository with the remote that points at it.
type Clone struct {
	Path   string
	Remote string
}

// Resolver resolves a repository to a local clone.
type Resolver struct {
	Runner run.Runner
	Config config.Config
	Paths  config.Paths
}

// Resolve returns the clone for repository and any warnings about competing
// clones. An explicit repo mapping takes precedence over scanning the
// configured roots, one directory deep first, then two.
func (r *Resolver) Resolve(ctx context.Context, repository ref.Repository) (Clone, []string, error) {
	if path, ok := r.mapped(repository); ok {
		clone, err := r.cloneAt(ctx, path, repository)
		if err != nil {
			var exitErr *exit.Error
			if errors.As(err, &exitErr) {
				return Clone{}, nil, err
			}
			return Clone{}, nil, exit.Errorf(exit.NoClone,
				"configured path %s is not a clone of %s: %v; fix the \"repos\" entry in %s", path, repository, err, r.Paths.Config)
		}
		if err := r.checkShallow(ctx, clone); err != nil {
			return Clone{}, nil, err
		}
		return clone, nil, nil
	}

	matches, err := r.scan(ctx, repository)
	if err != nil {
		return Clone{}, nil, err
	}
	if len(matches) == 0 {
		return Clone{}, nil, exit.Errorf(exit.NoClone,
			"no local clone found for %s; add a \"%s\" entry under [repos] in %s", repository, repository, r.Paths.Config)
	}

	clone := matches[0]
	var warnings []string
	for _, other := range matches[1:] {
		warnings = append(warnings, fmt.Sprintf("ignoring other clone of %s: %s", repository, other.Path))
	}
	if err := r.checkShallow(ctx, clone); err != nil {
		return Clone{}, nil, err
	}
	return clone, warnings, nil
}

// mapped returns the explicitly configured path for repository.
func (r *Resolver) mapped(repository ref.Repository) (string, bool) {
	for _, mapping := range r.Config.Repos {
		if mapping.Repository == repository {
			return mapping.Path, true
		}
	}
	return "", false
}

// cloneAt verifies that path is a clone of repository.
func (r *Resolver) cloneAt(ctx context.Context, path string, repository ref.Repository) (Clone, error) {
	if !isClone(path) {
		return Clone{}, fmt.Errorf("%s is not a git clone", path)
	}
	remote, ok, err := r.matchRemote(ctx, path, repository)
	if err != nil {
		return Clone{}, err
	}
	if !ok {
		return Clone{}, fmt.Errorf("%s has no remote for %s", path, repository)
	}
	return Clone{Path: path, Remote: remote}, nil
}

// scan finds clones under the configured roots, shallowest depth first.
func (r *Resolver) scan(ctx context.Context, repository ref.Repository) ([]Clone, error) {
	for depth := 1; depth <= 2; depth++ {
		var matches []Clone
		for _, root := range r.Config.Roots {
			for _, dir := range candidateDirs(root, depth) {
				remote, ok, err := r.matchRemote(ctx, dir, repository)
				if err != nil {
					return nil, err
				}
				if ok {
					matches = append(matches, Clone{Path: dir, Remote: remote})
				}
			}
		}
		if len(matches) > 0 {
			return matches, nil
		}
	}
	return nil, nil
}

// candidateDirs lists directories exactly depth levels below root.
func candidateDirs(root string, depth int) []string {
	children, err := subdirs(root)
	if err != nil {
		return nil
	}
	if depth == 1 {
		return cloneDirs(children)
	}
	var candidates []string
	for _, child := range children {
		sub, err := subdirs(child)
		if err != nil {
			continue
		}
		candidates = append(candidates, cloneDirs(sub)...)
	}
	return candidates
}

// subdirs returns the directory entries of dir.
func subdirs(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	dirs := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			dirs = append(dirs, filepath.Join(dir, entry.Name()))
		}
	}
	return dirs, nil
}

// cloneDirs keeps the paths that contain a .git entry.
func cloneDirs(paths []string) []string {
	clones := paths[:0]
	for _, path := range paths {
		if isClone(path) {
			clones = append(clones, path)
		}
	}
	return clones
}

// isClone reports whether path contains a .git entry.
func isClone(path string) bool {
	_, err := os.Stat(filepath.Join(path, ".git"))
	return err == nil
}

// matchRemote returns the first remote whose fetch URL points at repository.
func (r *Resolver) matchRemote(ctx context.Context, dir string, repository ref.Repository) (string, bool, error) {
	result, err := r.Runner.Run(ctx, dir, "git", "remote", "-v")
	if err != nil {
		return "", false, err
	}
	if result.ExitCode != 0 {
		// A broken or partial clone is not a match.
		return "", false, nil
	}
	for _, line := range strings.Split(string(result.Stdout), "\n") {
		name, url, ok := parseRemoteLine(line)
		if ok && remoteMatches(url, repository) {
			return name, true, nil
		}
	}
	return "", false, nil
}

// parseRemoteLine parses one "git remote -v" line into a remote and its fetch
// URL.
func parseRemoteLine(line string) (name, url string, ok bool) {
	fields := strings.Split(line, "\t")
	if len(fields) != 2 {
		return "", "", false
	}
	name = strings.TrimSpace(fields[0])
	rest := strings.TrimSpace(fields[1])
	const fetch = " (fetch)"
	index := strings.Index(rest, fetch)
	if name == "" || index < 0 {
		return "", "", false
	}
	after := rest[index+len(fetch):]
	if after != "" && !strings.HasPrefix(after, " ") {
		return "", "", false
	}
	url = strings.TrimSpace(rest[:index])
	if url == "" {
		return "", "", false
	}
	return name, url, true
}

// remoteMatches reports whether a fetch URL ends in owner/repo or
// owner/repo.git, case-insensitively. SSH, scp-like and HTTPS URLs are
// recognized; local paths are not.
func remoteMatches(rawURL string, repository ref.Repository) bool {
	path, ok := remotePath(rawURL)
	if !ok {
		return false
	}
	path = strings.TrimSuffix(path, "/")
	path = strings.TrimSuffix(path, ".git")
	path = strings.ToLower(path)
	target := strings.ToLower(repository.Owner + "/" + repository.Repo)
	return path == target || strings.HasSuffix(path, "/"+target)
}

// remotePath returns the repository path part of a remote URL.
func remotePath(rawURL string) (string, bool) {
	lower := strings.ToLower(rawURL)
	for _, scheme := range []string{"https://", "http://", "ssh://", "git://"} {
		if strings.HasPrefix(lower, scheme) {
			rest := rawURL[len(scheme):]
			slash := strings.Index(rest, "/")
			if slash < 0 {
				return "", false
			}
			return rest[slash+1:], true
		}
	}
	// scp-like syntax: [user@]host:path
	if colon := strings.Index(rawURL, ":"); colon > 0 {
		if slash := strings.Index(rawURL, "/"); slash < 0 || colon < slash {
			return rawURL[colon+1:], true
		}
	}
	return "", false
}

// checkShallow rejects shallow clones, which cannot provide the history the
// review needs.
func (r *Resolver) checkShallow(ctx context.Context, clone Clone) error {
	result, err := r.Runner.Run(ctx, clone.Path, "git", "rev-parse", "--is-shallow-repository")
	if err != nil {
		return err
	}
	if result.ExitCode != 0 {
		return run.Fail("git", []string{"rev-parse", "--is-shallow-repository"}, result)
	}
	if strings.TrimSpace(string(result.Stdout)) == "true" {
		return exit.Errorf(exit.Usage, "clone %s is shallow; run \"git fetch --unshallow %s\"", clone.Path, clone.Remote)
	}
	return nil
}
