package bundle

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ernilambar/hutch/internal/app"
	"github.com/ernilambar/hutch/internal/gitx"
)

// StalePR is a pull request directory past the age limit.
type StalePR struct {
	Dir   string
	Bytes int64
	// Authored lists the agent-written file names found in its bundles.
	Authored []string
}

// prDir is one pull request directory and what its bundles reference.
type prDir struct {
	path     string
	newest   time.Time
	authored map[string]bool
	refs     []cloneRefs
}

// cloneRefs are the refs one bundle holds in its clone.
type cloneRefs struct {
	clone string
	head  string
	base  string
}

// PruneOlder removes the pull request directories under dataRoot whose newest
// entry is older than cutoff, then stale swap backups and temp directories.
// With dryRun it removes nothing. It returns the stale directories and, per
// clone path, the refs to delete: their head refs, and base refs that no
// remaining bundle in that clone uses.
func PruneOlder(dataRoot string, cutoff, now time.Time, dryRun bool) ([]StalePR, map[string][]string, error) {
	dirs, err := listPRDirs(filepath.Join(dataRoot, "reviews"))
	if err != nil {
		return nil, nil, err
	}
	usedBases := map[string]map[string]bool{}
	var stale []prDir
	for _, dir := range dirs {
		if dir.newest.Before(cutoff) {
			stale = append(stale, dir)
			continue
		}
		for _, r := range dir.refs {
			if usedBases[r.clone] == nil {
				usedBases[r.clone] = map[string]bool{}
			}
			usedBases[r.clone][r.base] = true
		}
	}

	refSets := map[string]map[string]bool{}
	addRef := func(clone, ref string) {
		if refSets[clone] == nil {
			refSets[clone] = map[string]bool{}
		}
		refSets[clone][ref] = true
	}
	var result []StalePR
	for _, dir := range stale {
		for _, r := range dir.refs {
			addRef(r.clone, r.head)
			if r.base != "" && !usedBases[r.clone][r.base] {
				addRef(r.clone, r.base)
			}
		}
		item := StalePR{Dir: dir.path, Bytes: dirSize(dir.path)}
		for _, name := range keptFiles {
			if dir.authored[name] {
				item.Authored = append(item.Authored, name)
			}
		}
		result = append(result, item)
	}
	refs := map[string][]string{}
	for clone, set := range refSets {
		for ref := range set {
			refs[clone] = append(refs[clone], ref)
		}
		sort.Strings(refs[clone])
	}
	if dryRun {
		return result, refs, nil
	}

	staleDirs := map[string]bool{}
	for i, item := range result {
		if err := os.RemoveAll(item.Dir); err != nil {
			return result[:i], nil, err
		}
		staleDirs[item.Dir] = true
		// Remove the repository and owner directories once they are empty.
		repoDir := filepath.Dir(item.Dir)
		if os.Remove(repoDir) == nil {
			_ = os.Remove(filepath.Dir(repoDir))
		}
	}
	for _, dir := range dirs {
		if staleDirs[dir.path] {
			continue
		}
		if err := sweepBackups(dir.path, nil, now); err != nil {
			return result, refs, err
		}
	}
	if err := sweepTemp(dataRoot, now); err != nil {
		return result, refs, err
	}
	return result, refs, nil
}

// listPRDirs reads every reviews/<owner>/<repo>/pr-<N> directory, sorted by
// path.
func listPRDirs(reviews string) ([]prDir, error) {
	var dirs []prDir
	owners, err := readDirs(reviews)
	if err != nil {
		return nil, err
	}
	for _, owner := range owners {
		repos, err := readDirs(filepath.Join(reviews, owner))
		if err != nil {
			return nil, err
		}
		for _, repo := range repos {
			prs, err := readDirs(filepath.Join(reviews, owner, repo))
			if err != nil {
				return nil, err
			}
			for _, name := range prs {
				number, err := strconv.Atoi(strings.TrimPrefix(name, "pr-"))
				if !strings.HasPrefix(name, "pr-") || err != nil || number <= 0 {
					continue
				}
				dir, err := readPRDir(filepath.Join(reviews, owner, repo, name), number)
				if err != nil {
					return nil, err
				}
				dirs = append(dirs, dir)
			}
		}
	}
	return dirs, nil
}

// readDirs returns the names of the subdirectories of dir, not following
// symlinks. A missing dir has none.
func readDirs(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}

// readPRDir finds the newest change in a pull request directory, counting its
// entries and the agent-written files inside its bundles, and the refs each
// bundle's meta.json records.
func readPRDir(path string, number int) (prDir, error) {
	dir := prDir{path: path, authored: map[string]bool{}}
	entries, err := os.ReadDir(path)
	if err != nil {
		return dir, err
	}
	newer := func(mod time.Time) {
		if mod.After(dir.newest) {
			dir.newest = mod
		}
	}
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			continue
		}
		newer(info.ModTime())
		if !entry.IsDir() || !isOIDKey(entry.Name()) {
			continue
		}
		head := filepath.Join(path, entry.Name())
		for _, name := range keptFiles {
			if info, err := os.Lstat(filepath.Join(head, name)); err == nil && info.Mode().IsRegular() {
				newer(info.ModTime())
				dir.authored[name] = true
			}
		}
		data, err := os.ReadFile(filepath.Join(head, "meta.json"))
		if err != nil {
			continue
		}
		var meta Meta
		if json.Unmarshal(data, &meta) != nil || meta.ClonePath == "" {
			continue
		}
		r := cloneRefs{clone: meta.ClonePath, head: gitx.HeadRef(number, entry.Name())}
		if strings.HasPrefix(meta.BaseRef, app.RefNamespace+"base/") {
			r.base = meta.BaseRef
		}
		dir.refs = append(dir.refs, r)
	}
	return dir, nil
}

// dirSize returns the total size of the regular files under dir.
func dirSize(dir string) int64 {
	var total int64
	_ = filepath.WalkDir(dir, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.Type().IsRegular() {
			if info, err := entry.Info(); err == nil {
				total += info.Size()
			}
		}
		return nil
	})
	return total
}
