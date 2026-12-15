// Package bundle writes the review bundle for a pull request.
package bundle

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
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
	// Manifests is the patch limited to dependency manifests. It is always
	// written, even when empty.
	Manifests []byte
	// BaseRef is the fetched base ref, for example refs/.../base/main.
	BaseRef string
	// BaseOID is the commit the fetched base ref points to.
	BaseOID string
	// MergeBase is the merge base of the fetched base ref and head.
	MergeBase string
	DataRoot  string
	Now       time.Time
}

// Meta is meta.json.
type Meta struct {
	Repository string `json:"repository"`
	Number     int    `json:"number"`
	Title      string `json:"title"`
	State      string `json:"state"`
	Draft      bool   `json:"draft"`
	Head       string `json:"head"`
	Base       string `json:"base"`
	BaseRef    string `json:"base_ref"`
	BaseOID    string `json:"base_oid"`
	MergeBase  string `json:"merge_base"`
	Remote     string `json:"remote"`
	ClonePath  string `json:"clone_path"`
	ReReview   bool   `json:"re_review"`
	CreatedAt  string `json:"created_at"`
}

// Write builds the bundle in a temporary directory, swaps it into place and
// returns its directory. A previous bundle for the same head commit is kept
// until the new one is complete, and its review.md is carried over.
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
	if err := copyReview(target, tmp); err != nil {
		return "", exit.Errorf(exit.Failure, "keep review.md: %v", err)
	}
	if err := place(tmp, filepath.Dir(target), filepath.Base(target)); err != nil {
		return "", exit.Errorf(exit.Failure, "install bundle: %v", err)
	}
	return target, nil
}

// bundlePath returns the bundle directory for a head commit.
func bundlePath(dataRoot, owner, repo string, number int, headOID string) string {
	return filepath.Join(dataRoot, "reviews", owner, repo,
		"pr-"+strconv.Itoa(number), shortOID(headOID))
}

// shortOID returns the first seven characters of a commit id.
func shortOID(oid string) string {
	if len(oid) <= 7 {
		return oid
	}
	return oid[:7]
}

// copyReview carries an existing review.md into the new bundle.
func copyReview(target, tmp string) error {
	content, err := os.ReadFile(filepath.Join(target, "review.md"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(tmp, "review.md"), content, 0o644)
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

// uniqueSibling returns a currently unused path next to path, carrying kind so
// a leftover from an interrupted run is identifiable.
func uniqueSibling(path, kind string) (string, error) {
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	return path + "." + kind + "-" + hex.EncodeToString(random[:]), nil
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
		if err := preserveNewerReview(backup, target); err != nil {
			return fmt.Errorf("preserve review.md: %w", err)
		}
		_ = os.RemoveAll(backup) //nolint:errcheck // the new bundle is in place
	}
	return repointLatest(prDir, name)
}

// preserveNewerReview copies review.md from the backup when it is newer than,
// or missing from, the installed bundle.
func preserveNewerReview(backup, target string) error {
	backupReview := filepath.Join(backup, "review.md")
	backupInfo, err := os.Stat(backupReview)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	targetReview := filepath.Join(target, "review.md")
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
