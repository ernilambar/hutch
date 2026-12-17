// Package repo finds the local clone of a repository and checks the external
// tools it depends on.
package repo

import (
	"context"
	"errors"
	"fmt"
	"net"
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
	// WorkingDir is the directory hutch was run from; empty skips the lookup.
	WorkingDir string
}

// Resolve returns the clone for repository and any warnings about competing
// clones. An explicit repo mapping takes precedence, then the clone containing
// the working directory, then the configured roots scanned one directory deep
// first, then two.
func (r *Resolver) Resolve(ctx context.Context, repository ref.Repository) (Clone, []string, error) {
	if path, ok := r.mapped(repository); ok {
		clone, err := r.cloneAt(ctx, path, repository)
		if err != nil {
			var exitErr *exit.Error
			if errors.As(err, &exitErr) {
				return Clone{}, nil, err
			}
			if noRemote := (*noRemoteError)(nil); errors.As(err, &noRemote) {
				return Clone{}, nil, exit.Errorf(exit.NoClone, "%v", noRemote)
			}
			return Clone{}, nil, exit.Errorf(exit.NoClone,
				"configured path %s is not a clone of %s: %v; fix the \"repos\" entry in %s", path, repository, err, r.Paths.Config)
		}
		if err := r.checkShallow(ctx, clone); err != nil {
			return Clone{}, nil, err
		}
		return clone, nil, nil
	}

	if len(r.Config.Roots) == 0 && len(r.Config.Repos) == 0 {
		return Clone{}, nil, exit.Errorf(exit.NoClone, "%s", noCloneMessage(repository, r.Paths.Config))
	}

	var cwdNoRemote *noRemoteError
	if r.WorkingDir != "" {
		clone, noRemote, err := r.currentDir(ctx, repository)
		if err != nil {
			return Clone{}, nil, err
		}
		if clone.Path != "" {
			if err := r.checkShallow(ctx, clone); err != nil {
				return Clone{}, nil, err
			}
			return clone, nil, nil
		}
		cwdNoRemote = noRemote
	}

	matches, scanWarnings, err := r.scan(ctx, repository)
	if err != nil {
		return Clone{}, scanWarnings, err
	}
	if len(matches) == 0 {
		if cwdNoRemote != nil {
			return Clone{}, scanWarnings, exit.Errorf(exit.NoClone, "%s\n  If %s is a clone of a fork, run: %s",
				noCloneMessage(repository, r.Paths.Config), cwdNoRemote.Path, cwdNoRemote.command())
		}
		return Clone{}, scanWarnings, exit.Errorf(exit.NoClone, "%s", noCloneMessage(repository, r.Paths.Config))
	}

	clone := matches[0]
	warnings := scanWarnings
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

// noCloneMessage explains how to configure a clone when none matched.
func noCloneMessage(repository ref.Repository, configPath string) string {
	return fmt.Sprintf(
		"no local clone found for %s; add a \"%s\" entry under [repos] in %s; a fork clone works once it has a remote for the target",
		repository, repository, configPath)
}

// noRemoteError reports a clone that has no remote for the target repository.
type noRemoteError struct {
	Path        string
	Repository  ref.Repository
	FirstRemote string
}

func (e *noRemoteError) Error() string {
	return fmt.Sprintf("%s is a git clone but has no remote for %s.\n  Run: %s", e.Path, e.Repository, e.command())
}

// command returns the git command that adds the missing remote.
func (e *noRemoteError) command() string {
	url := "https://github.com/" + e.Repository.String() + ".git"
	if isSSHRemote(e.FirstRemote) {
		url = "git@github.com:" + e.Repository.String() + ".git"
	}
	return "git -C " + shellQuote(e.Path) + " remote add upstream " + url
}

// shellQuote single-quotes path when it holds characters a shell would
// interpret.
func shellQuote(path string) string {
	const safe = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/._-+~:@"
	if strings.Trim(path, safe) == "" {
		return path
	}
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

// isSSHRemote reports whether a remote URL uses SSH.
func isSSHRemote(rawURL string) bool {
	lower := strings.ToLower(strings.TrimSpace(rawURL))
	if strings.HasPrefix(lower, "ssh://") {
		return true
	}
	return !strings.Contains(lower, "://") && strings.Contains(lower, ":")
}

// newNoRemoteError builds the no-remote error for path, using the first
// remote's URL scheme for the suggested upstream.
func newNoRemoteError(path string, repository ref.Repository, entries []remoteEntry) *noRemoteError {
	first := ""
	if len(entries) > 0 {
		first = entries[0].url
	}
	return &noRemoteError{Path: path, Repository: repository, FirstRemote: first}
}

// cloneAt verifies that path is a clone of repository.
func (r *Resolver) cloneAt(ctx context.Context, path string, repository ref.Repository) (Clone, error) {
	if !isClone(path) {
		return Clone{}, fmt.Errorf("%s is not a git clone", path)
	}
	entries, err := r.remoteEntries(ctx, path)
	if err != nil {
		return Clone{}, err
	}
	if remote, ok := matchEntries(entries, repository, true); ok {
		return Clone{Path: path, Remote: remote}, nil
	}
	return Clone{}, newNoRemoteError(path, repository, entries)
}

// currentDir returns the clone containing the working directory, or a
// noRemoteError when the repository top level is a clone without a matching
// remote.
func (r *Resolver) currentDir(ctx context.Context, repository ref.Repository) (Clone, *noRemoteError, error) {
	result, err := r.Runner.Run(ctx, r.WorkingDir, "git", "rev-parse", "--show-toplevel")
	if err != nil {
		return Clone{}, nil, err
	}
	if result.ExitCode != 0 {
		return Clone{}, nil, nil
	}
	top := strings.TrimSpace(string(result.Stdout))
	if top == "" {
		return Clone{}, nil, nil
	}
	entries, err := r.remoteEntries(ctx, top)
	if err != nil {
		return Clone{}, nil, err
	}
	if remote, ok := matchEntries(entries, repository, false); ok {
		return Clone{Path: top, Remote: remote}, nil, nil
	}
	return Clone{}, newNoRemoteError(top, repository, entries), nil
}

// scan finds clones under the configured roots, shallowest depth first, and
// returns warnings for roots that cannot be read.
func (r *Resolver) scan(ctx context.Context, repository ref.Repository) ([]Clone, []string, error) {
	roots, warnings := readableRoots(r.Config.Roots)
	for depth := 1; depth <= 2; depth++ {
		var matches []Clone
		for _, root := range roots {
			for _, dir := range candidateDirs(root, depth) {
				remote, ok, err := r.matchRemote(ctx, dir, repository, false)
				if err != nil {
					return nil, warnings, err
				}
				if ok {
					matches = append(matches, Clone{Path: dir, Remote: remote})
				}
			}
		}
		if len(matches) > 0 {
			return matches, warnings, nil
		}
	}
	return nil, warnings, nil
}

// readableRoots keeps roots that can be listed and warns about the others.
func readableRoots(roots []string) ([]string, []string) {
	var readable, warnings []string
	for _, root := range roots {
		if _, err := os.ReadDir(root); err != nil {
			warnings = append(warnings, fmt.Sprintf("cannot scan root %s: %v", root, err))
			continue
		}
		readable = append(readable, root)
	}
	return readable, warnings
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
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if entry.IsDir() {
			dirs = append(dirs, path)
			continue
		}
		if entry.Type()&os.ModeSymlink != 0 {
			if info, err := os.Stat(path); err == nil && info.IsDir() {
				dirs = append(dirs, path)
			}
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

// remoteEntry is a remote and its fetch URL.
type remoteEntry struct {
	name string
	url  string
}

// remoteEntries returns the fetch remotes listed by git remote -v, in order.
func (r *Resolver) remoteEntries(ctx context.Context, dir string) ([]remoteEntry, error) {
	result, err := r.Runner.Run(ctx, dir, "git", "remote", "-v")
	if err != nil {
		return nil, err
	}
	if result.ExitCode != 0 {
		// A broken or partial clone has no usable remotes.
		return nil, nil
	}
	var entries []remoteEntry
	for _, line := range strings.Split(string(result.Stdout), "\n") {
		name, url, ok := parseRemoteLine(line)
		if !ok {
			continue
		}
		entries = append(entries, remoteEntry{name: name, url: url})
	}
	return entries, nil
}

// matchEntries returns the first remote whose fetch URL points at repository.
// Root scans require a github.com host; explicit mappings accept any host.
func matchEntries(entries []remoteEntry, repository ref.Repository, allowAnyHost bool) (string, bool) {
	matches := remoteMatches
	if allowAnyHost {
		matches = remotePathMatches
	}
	for _, entry := range entries {
		if matches(entry.url, repository) {
			return entry.name, true
		}
	}
	return "", false
}

// matchRemote returns the first remote whose fetch URL points at repository.
// Root scans require a github.com host; explicit mappings accept any host.
func (r *Resolver) matchRemote(ctx context.Context, dir string, repository ref.Repository, allowAnyHost bool) (string, bool, error) {
	entries, err := r.remoteEntries(ctx, dir)
	if err != nil {
		return "", false, err
	}
	name, ok := matchEntries(entries, repository, allowAnyHost)
	return name, ok, nil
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

// remoteMatches reports whether a fetch URL points at a github.com repository
// with the same owner and repo, case-insensitively.
func remoteMatches(rawURL string, repository ref.Repository) bool {
	host, path, ok := remoteHostPath(rawURL)
	if !ok || host != "github.com" {
		return false
	}
	return repoPathMatches(path, repository)
}

// remotePathMatches is like remoteMatches but accepts any host, for explicit
// repository mappings that may use an SSH host alias.
func remotePathMatches(rawURL string, repository ref.Repository) bool {
	_, path, ok := remoteHostPath(rawURL)
	if !ok {
		return false
	}
	return repoPathMatches(path, repository)
}

func repoPathMatches(path string, repository ref.Repository) bool {
	path = strings.TrimSuffix(path, "/")
	path = strings.TrimSuffix(path, ".git")
	path = strings.ToLower(path)
	target := strings.ToLower(repository.Owner + "/" + repository.Repo)
	return path == target || strings.HasSuffix(path, "/"+target)
}

// remoteHostPath splits a remote URL into a lowercase host and repository path.
func remoteHostPath(rawURL string) (host, path string, ok bool) {
	lower := strings.ToLower(rawURL)
	for _, scheme := range []string{"https://", "http://", "ssh://", "git://"} {
		if strings.HasPrefix(lower, scheme) {
			rest := rawURL[len(scheme):]
			slash := strings.Index(rest, "/")
			if slash < 0 {
				return "", "", false
			}
			return authorityHost(rest[:slash]), rest[slash+1:], true
		}
	}
	// scp-like syntax: [user@]host:path
	if colon := strings.Index(rawURL, ":"); colon > 0 {
		if slash := strings.Index(rawURL, "/"); slash < 0 || colon < slash {
			path = rawURL[colon+1:]
			if path == "" {
				return "", "", false
			}
			return authorityHost(rawURL[:colon]), path, true
		}
	}
	return "", "", false
}

func authorityHost(authority string) string {
	if at := strings.LastIndex(authority, "@"); at >= 0 {
		authority = authority[at+1:]
	}
	if host, _, err := net.SplitHostPort(authority); err == nil {
		authority = host
	}
	return strings.ToLower(authority)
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
