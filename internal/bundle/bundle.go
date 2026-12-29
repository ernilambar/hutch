// Package bundle writes the review bundle for a pull request.
package bundle

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ernilambar/hutch/internal/exit"
	"github.com/ernilambar/hutch/internal/github"
)

// Input is everything needed to write one bundle.
type Input struct {
	Model github.Model
	// Diff is the full patch. It is written only when FullDiff is true.
	Diff []byte
	// FullDiff reports whether the pull request is small enough for diff.patch.
	FullDiff bool
	// Manifests is the patch limited to dependency manifests. It is written
	// only when a manifest changed.
	Manifests []byte
	// BaseRef is the fetched base ref, for example refs/.../base/main.
	BaseRef string
	// BaseOID is the commit the fetched base ref points to.
	BaseOID string
	// MergeBase is the merge base of the fetched base ref and head.
	MergeBase string
	// PreviousHead is the head commit of the prior reviewed bundle.
	PreviousHead string
	// PreviousReview is the review.md path relative to this bundle.
	PreviousReview string
	// InterDiff is the diff from PreviousHead to the current head.
	InterDiff []byte
	// NoInterDiff reports that the inter-diff could not be built, so
	// inter-diff.patch is not written.
	NoInterDiff bool
	// InterDiffOmitted are the lockfiles, generated and vendored files that
	// changed since PreviousHead but are left out of InterDiff.
	InterDiffOmitted []string
	DataRoot         string
	Now              time.Time
}

// Meta is meta.json.
type Meta struct {
	Repository     string `json:"repository"`
	Number         int    `json:"number"`
	Title          string `json:"title"`
	State          string `json:"state"`
	Draft          bool   `json:"draft"`
	Head           string `json:"head"`
	Base           string `json:"base"`
	BaseRef        string `json:"base_ref"`
	BaseOID        string `json:"base_oid"`
	MergeBase      string `json:"merge_base"`
	Remote         string `json:"remote"`
	ClonePath      string `json:"clone_path"`
	ReReview       bool   `json:"re_review"`
	PreviousHead   string `json:"previous_head,omitempty"`
	PreviousReview string `json:"previous_review,omitempty"`
	CreatedAt      string `json:"created_at"`
}

// Write builds the bundle in a temporary directory, swaps it into place and
// returns its directory. A previous bundle for the same head commit is kept
// until the new one is complete, and its agent-written files are carried over.
func Write(in Input) (string, error) {
	m := in.Model
	target := bundlePath(in.DataRoot, m.Repository.Owner, m.Repository.Repo, m.Number, m.PR.HeadRefOid)
	if err := recoverBundle(target); err != nil {
		return "", exit.Errorf(exit.Failure, "recover previous bundle: %v", err)
	}
	tmpRoot := filepath.Join(in.DataRoot, "tmp")
	if err := os.MkdirAll(tmpRoot, 0o755); err != nil {
		return "", exit.Errorf(exit.Failure, "create %s: %v", tmpRoot, err)
	}
	tmp, err := os.MkdirTemp(tmpRoot, "bundle-")
	if err != nil {
		return "", exit.Errorf(exit.Failure, "create temporary bundle: %v", err)
	}
	defer os.RemoveAll(tmp) //nolint:errcheck // best effort after a successful rename

	if err := writeAll(tmp, in); err != nil {
		return "", exit.Errorf(exit.Failure, "write bundle: %v", err)
	}
	if err := copyKept(target, tmp); err != nil {
		return "", exit.Errorf(exit.Failure, "keep agent files: %v", err)
	}
	if err := place(tmp, filepath.Dir(target), filepath.Base(target)); err != nil {
		return "", exit.Errorf(exit.Failure, "install bundle: %v", err)
	}
	return target, nil
}

// PRDir returns the pull request directory that holds head bundles and the
// latest symlink.
func PRDir(dataRoot, owner, repo string, number int) string {
	return filepath.Join(dataRoot, "reviews", owner, repo, "pr-"+strconv.Itoa(number))
}

// bundlePath returns the bundle directory for a head commit.
func bundlePath(dataRoot, owner, repo string, number int, headOID string) string {
	return filepath.Join(PRDir(dataRoot, owner, repo, number), oidKey(headOID))
}

// shortOID returns the first seven characters of a commit id for display.
func shortOID(oid string) string {
	if len(oid) <= 7 {
		return oid
	}
	return oid[:7]
}

// oidKey returns the first twelve characters of a commit id for bundle
// directories.
func oidKey(oid string) string {
	if len(oid) <= 12 {
		return oid
	}
	return oid[:12]
}

const (
	// keepBundles is the number of recent head bundles kept per pull request.
	keepBundles = 5
	// staleTempAge is how long an orphaned bundle temp directory is kept.
	staleTempAge = 24 * time.Hour
	// staleBackupAge is how long a swap backup of an installed bundle is kept.
	// A swap takes milliseconds, so a younger backup may belong to a
	// concurrent run that has not yet carried its review.md over.
	staleBackupAge = time.Hour
)

type headDir struct {
	name string
	path string
	mod  time.Time
}

// FindPreviousReview returns the newest sibling bundle with a review.md for a
// different head. The returned review path is relative to the current bundle.
func FindPreviousReview(dataRoot, owner, repo string, number int, currentHeadOID string) (head, reviewPath string, ok bool, err error) {
	prDir := PRDir(dataRoot, owner, repo, number)
	entries, err := os.ReadDir(prDir)
	if errors.Is(err, fs.ErrNotExist) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	currentKey := oidKey(currentHeadOID)
	newestName := ""
	newestHead := ""
	var newestTime time.Time
	for _, entry := range entries {
		if !entry.IsDir() || !isOIDKey(entry.Name()) || entry.Name() == currentKey {
			continue
		}
		dir := filepath.Join(prDir, entry.Name())
		info, statErr := os.Stat(filepath.Join(dir, "review.md"))
		if statErr != nil || info.IsDir() {
			continue
		}
		candidateHead := entry.Name()
		if data, readErr := os.ReadFile(filepath.Join(dir, "meta.json")); readErr == nil {
			var meta Meta
			if json.Unmarshal(data, &meta) == nil && validHeadOID(meta.Head) {
				candidateHead = meta.Head
			}
		}
		if candidateHead == currentHeadOID || strings.HasPrefix(currentHeadOID, entry.Name()) {
			continue
		}
		if newestName == "" || info.ModTime().After(newestTime) ||
			(info.ModTime().Equal(newestTime) && entry.Name() > newestName) {
			newestName = entry.Name()
			newestHead = candidateHead
			newestTime = info.ModTime()
		}
	}
	if newestName == "" {
		return "", "", false, nil
	}
	return newestHead, filepath.Join("..", newestName, "review.md"), true, nil
}

// Prune removes old head bundles and stale temp directories for one pull
// request, returning the keys of removed bundles so their refs can be deleted.
func Prune(dataRoot, owner, repo string, number int, currentHeadOID string, now time.Time) ([]string, error) {
	if now.IsZero() {
		now = time.Now()
	}
	prDir := PRDir(dataRoot, owner, repo, number)
	entries, err := os.ReadDir(prDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var heads []headDir
	for _, entry := range entries {
		if !entry.IsDir() || !isOIDKey(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		heads = append(heads, headDir{
			name: entry.Name(),
			path: filepath.Join(prDir, entry.Name()),
			mod:  info.ModTime(),
		})
	}
	sort.Slice(heads, func(i, j int) bool {
		if heads[i].mod.Equal(heads[j].mod) {
			return heads[i].name > heads[j].name
		}
		return heads[i].mod.After(heads[j].mod)
	})
	currentKey := oidKey(currentHeadOID)
	kept := map[string]bool{}
	for i, head := range heads {
		if i < keepBundles || head.name == currentKey {
			kept[head.name] = true
		}
	}
	if target, err := os.Readlink(filepath.Join(prDir, "latest")); err == nil && isOIDKey(target) {
		kept[target] = true
	}
	// Beyond the kept bundles, keep the newest bundle holding each authored
	// file, so neither the last review nor the last notes is lost.
	newestAuthored := map[string]string{}
	for _, name := range keptFiles {
		var newest headDir
		var newestTime time.Time
		for _, head := range heads {
			if kept[head.name] || head.name == currentKey {
				continue
			}
			info, err := os.Stat(filepath.Join(head.path, name))
			if err != nil || info.IsDir() {
				continue
			}
			if newest.name == "" || info.ModTime().After(newestTime) ||
				(info.ModTime().Equal(newestTime) && head.name > newest.name) {
				newest = head
				newestTime = info.ModTime()
			}
		}
		if newest.name != "" {
			newestAuthored[name] = newest.name
		}
	}
	for _, name := range newestAuthored {
		kept[name] = true
	}
	var removed []string
	removedKeys := map[string]bool{}
	for _, head := range heads {
		if kept[head.name] {
			continue
		}
		if err := os.RemoveAll(head.path); err != nil {
			return removed, err
		}
		removed = append(removed, head.name)
		removedKeys[head.name] = true
	}
	if err := sweepBackups(prDir, removedKeys, now); err != nil {
		return removed, err
	}
	if err := sweepTemp(dataRoot, now); err != nil {
		return removed, err
	}
	return removed, nil
}

// sweepBackups removes stale swap backups in one pull request directory. A
// backup is stale once its bundle was pruned (listed in removed), or once its
// bundle is installed again and the backup is old enough that no concurrent
// swap can still need it. A backup without an installed bundle is left for
// recoverBundle.
func sweepBackups(prDir string, removed map[string]bool, now time.Time) error {
	entries, err := os.ReadDir(prDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		key, suffix, ok := strings.Cut(entry.Name(), ".old-")
		if !ok || !isOIDKey(key) {
			continue
		}
		stale := removed[key]
		if info, err := os.Stat(filepath.Join(prDir, key)); err == nil && info.IsDir() {
			created, known := backupCreated(suffix)
			stale = stale || !known || now.Sub(created) > staleBackupAge
		}
		if stale {
			_ = os.RemoveAll(filepath.Join(prDir, entry.Name()))
		}
	}
	return nil
}

// sweepTemp removes orphaned bundle temp directories older than staleTempAge.
func sweepTemp(dataRoot string, now time.Time) error {
	tmpRoot := filepath.Join(dataRoot, "tmp")
	entries, err := os.ReadDir(tmpRoot)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), "bundle-") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if now.Sub(info.ModTime()) > staleTempAge {
			_ = os.RemoveAll(filepath.Join(tmpRoot, entry.Name()))
		}
	}
	return nil
}

func validHeadOID(oid string) bool {
	if len(oid) != 40 && len(oid) != 64 {
		return false
	}
	for i := 0; i < len(oid); i++ {
		if !isLowerHex(oid[i]) {
			return false
		}
	}
	return true
}

func isOIDKey(name string) bool {
	if len(name) != 7 && len(name) != 12 {
		return false
	}
	for i := 0; i < len(name); i++ {
		if !isLowerHex(name[i]) {
			return false
		}
	}
	return true
}

func isLowerHex(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f')
}

// keptFiles are written by the agent and survive bundle rebuilds.
var keptFiles = []string{"review.md", "notes.md"}

// copyKept carries existing agent-written files into the new bundle.
func copyKept(target, tmp string) error {
	for _, name := range keptFiles {
		content, err := os.ReadFile(filepath.Join(target, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if err := os.WriteFile(filepath.Join(tmp, name), content, 0o644); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

// recoverBundle restores the newest backup left by an interrupted swap, so a
// crash between moving the old bundle aside and installing the new one does
// not discard the previous review.
func recoverBundle(target string) error {
	if _, err := os.Stat(target); err == nil {
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	prDir := filepath.Dir(target)
	entries, err := os.ReadDir(prDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}

	prefix := filepath.Base(target) + ".old-"
	newest := ""
	var newestTime time.Time
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), prefix) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if newest == "" || info.ModTime().After(newestTime) {
			newest = filepath.Join(prDir, entry.Name())
			newestTime = info.ModTime()
		}
	}
	if newest == "" {
		return nil
	}
	return os.Rename(newest, target)
}

// uniqueSibling returns a currently unused path next to path, carrying kind
// and the creation time so a leftover from an interrupted run is identifiable
// and its age is known without trusting file timestamps.
func uniqueSibling(path, kind string) (string, error) {
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	return path + "." + kind + "-" + strconv.FormatInt(time.Now().Unix(), 10) +
		"-" + hex.EncodeToString(random[:]), nil
}

// backupCreated returns the creation time encoded in a backup name suffix,
// the part after ".old-". Names from before the time was encoded report false.
func backupCreated(suffix string) (time.Time, bool) {
	stamp, _, ok := strings.Cut(suffix, "-")
	if !ok {
		return time.Time{}, false
	}
	seconds, err := strconv.ParseInt(stamp, 10, 64)
	if err != nil {
		return time.Time{}, false
	}
	return time.Unix(seconds, 0), true
}

// place moves the finished bundle into prDir under name, replacing any
// previous bundle and repointing the latest symlink.
func place(tmp, prDir, name string) error {
	if err := os.MkdirAll(prDir, 0o755); err != nil {
		return err
	}
	target := filepath.Join(prDir, name)
	backup := ""
	switch _, err := os.Stat(target); {
	case err == nil:
		backup, err = uniqueSibling(target, "old")
		if err != nil {
			return err
		}
		if err := os.Rename(target, backup); err != nil {
			return err
		}
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}

	if err := os.Rename(tmp, target); err != nil {
		if backup != "" {
			_ = os.Rename(backup, target) //nolint:errcheck // restore best effort
		}
		return err
	}
	if backup != "" {
		for _, name := range keptFiles {
			if err := preserveNewer(backup, target, name); err != nil {
				return fmt.Errorf("preserve %s: %w", name, err)
			}
		}
		_ = os.RemoveAll(backup) //nolint:errcheck // the new bundle is in place
	}
	return repointLatest(prDir, name)
}

// preserveNewer copies the named file from the backup when it is newer than,
// or missing from, the installed bundle.
func preserveNewer(backup, target, name string) error {
	backupReview := filepath.Join(backup, name)
	backupInfo, err := os.Stat(backupReview)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	targetReview := filepath.Join(target, name)
	targetInfo, err := os.Stat(targetReview)
	if err == nil && !backupInfo.ModTime().After(targetInfo.ModTime()) {
		return nil
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	content, err := os.ReadFile(backupReview)
	if err != nil {
		return err
	}
	return os.WriteFile(targetReview, content, 0o644)
}

// repointLatest atomically points prDir/latest at the bundle directory.
func repointLatest(prDir, name string) error {
	latest := filepath.Join(prDir, "latest")
	tmpLink, err := uniqueSibling(filepath.Join(prDir, ".latest"), "tmp")
	if err != nil {
		return err
	}
	if err := os.Symlink(name, tmpLink); err != nil {
		return err
	}
	if err := os.Rename(tmpLink, latest); err != nil {
		_ = os.Remove(tmpLink) //nolint:errcheck // the rename failed
		return fmt.Errorf("point latest at %s: %w", name, err)
	}
	return nil
}
