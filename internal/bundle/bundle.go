// Package bundle writes the review bundle for a pull request.
package bundle

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/ernilambar/tern/internal/exit"
	"github.com/ernilambar/tern/internal/github"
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

// place moves the finished bundle into prDir under name, replacing any
// previous bundle and repointing the latest symlink.
func place(tmp, prDir, name string) error {
	if err := os.MkdirAll(prDir, 0o755); err != nil {
		return err
	}
	target := filepath.Join(prDir, name)
	old := target + ".old"

	if err := os.RemoveAll(old); err != nil {
		return err
	}
	backedUp := false
	switch _, err := os.Stat(target); {
	case err == nil:
		if err := os.Rename(target, old); err != nil {
			return err
		}
		backedUp = true
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}

	if err := os.Rename(tmp, target); err != nil {
		if backedUp {
			_ = os.Rename(old, target) //nolint:errcheck // restore best effort
		}
		return err
	}
	if backedUp {
		_ = os.RemoveAll(old) //nolint:errcheck // the new bundle is in place
	}
	return repointLatest(prDir, name)
}

// repointLatest atomically points prDir/latest at the bundle directory.
func repointLatest(prDir, name string) error {
	latest := filepath.Join(prDir, "latest")
	tmpLink := filepath.Join(prDir, ".latest.tmp")
	if err := os.Remove(tmpLink); err != nil && !errors.Is(err, fs.ErrNotExist) {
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
