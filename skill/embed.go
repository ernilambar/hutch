// Package skill embeds the review skill files and installs them under the data
// directory.
package skill

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ernilambar/hutch/internal/app"
)

// The suffix glob keeps the source directory name in the skill itself; the
// embedded root is app.SkillName.
//
//go:embed *review
var content embed.FS

// hashFile records the content hash of the extracted skill.
const hashFile = ".hash"

// Extract installs the embedded skill under dataRoot/skill/<skill name> and
// returns that directory. Nothing is rewritten when the installed content
// already matches; otherwise the new copy replaces the old one atomically.
func Extract(dataRoot string) (string, error) {
	dir, err := filepath.Abs(filepath.Join(dataRoot, "skill", app.SkillName))
	if err != nil {
		return "", err
	}
	files, sum, err := render(dir)
	if err != nil {
		return "", err
	}

	if installedHash(dir) == sum {
		return dir, nil
	}

	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(parent, "skill-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp) //nolint:errcheck // best effort after a successful rename

	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		path := filepath.Join(tmp, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(path, files[name], 0o644); err != nil {
			return "", err
		}
	}
	if err := os.WriteFile(filepath.Join(tmp, hashFile), []byte(sum+"\n"), 0o644); err != nil {
		return "", err
	}

	if err := place(tmp, dir); err != nil {
		return "", err
	}
	return dir, nil
}

// render reads the embedded skill, replaces placeholders and returns the files
// by relative path with their content hash. dir is the absolute install
// directory, so references resolve regardless of the agent's working directory.
func render(dir string) (map[string][]byte, string, error) {
	replacer := strings.NewReplacer(
		"{{APP}}", app.Name,
		"{{SKILL}}", app.SkillName,
		"{{AUTHOR}}", app.Author,
		"{{AUTHOR_URL}}", app.AuthorURL,
		"{{SKILL_DIR}}", dir,
	)
	files := map[string][]byte{}
	var names []string
	err := fs.WalkDir(content, app.SkillName, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		data, err := content.ReadFile(path)
		if err != nil {
			return err
		}
		name := strings.TrimPrefix(path, app.SkillName+"/")
		files[name] = []byte(replacer.Replace(string(data)))
		names = append(names, name)
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	if len(files) == 0 {
		return nil, "", fmt.Errorf("embedded skill %s is empty", app.SkillName)
	}

	sort.Strings(names)
	hash := sha256.New()
	for _, name := range names {
		hash.Write([]byte(name))
		hash.Write([]byte{0})
		hash.Write(files[name])
		hash.Write([]byte{0})
	}
	return files, hex.EncodeToString(hash.Sum(nil)), nil
}

// installedHash returns the hash recorded in dir, or an empty string.
func installedHash(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, hashFile))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// place replaces dir with tmp, keeping dir if the rename fails.
func place(tmp, dir string) error {
	old := dir + ".old"
	if err := os.RemoveAll(old); err != nil {
		return err
	}
	backedUp := false
	switch _, err := os.Stat(dir); {
	case err == nil:
		if err := os.Rename(dir, old); err != nil {
			return err
		}
		backedUp = true
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}
	if err := os.Rename(tmp, dir); err != nil {
		if backedUp {
			_ = os.Rename(old, dir) //nolint:errcheck // restore best effort
		}
		return err
	}
	if backedUp {
		_ = os.RemoveAll(old) //nolint:errcheck // the new copy is in place
	}
	return nil
}
