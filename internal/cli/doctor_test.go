package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ernilambar/hutch/internal/app"
	"github.com/ernilambar/hutch/internal/exit"
	runpkg "github.com/ernilambar/hutch/internal/run"
)

func doctorResponses() map[string]runpkg.Result {
	return map[string]runpkg.Result{
		runpkg.Key("gh", "--version"):      {Stdout: []byte("gh version 2.50.0\n")},
		runpkg.Key("git", "--version"):     {Stdout: []byte("git version 2.40.0\n")},
		runpkg.Key("gh", "auth", "status"): {},
	}
}

func doctorOptions(home string, responses map[string]runpkg.Result) Options {
	return Options{
		Runner:   &runpkg.Fake{Responses: responses},
		LookPath: func(name string) (string, error) { return "/usr/bin/" + name, nil },
		Getenv: func(key string) string {
			if key == "HOME" {
				return home
			}
			return ""
		},
		Now: func() time.Time { return time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC) },
	}
}

func runDoctorCLI(t *testing.T, opts Options) (stdout, stderr string, code int) {
	t.Helper()
	var out, errb bytes.Buffer
	err := Run(context.Background(), testVersion, []string{"doctor"}, &out, &errb, opts)
	return out.String(), errb.String(), exit.Code(err)
}

func configPath(home string) string {
	return filepath.Join(home, ".config", app.DirName, "config.toml")
}

func writeConfig(t *testing.T, home, body string) {
	t.Helper()
	path := configPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDoctorOK(t *testing.T) {
	home := t.TempDir()
	root := t.TempDir()
	writeConfig(t, home, "roots = [\""+root+"\"]\n")
	out, errOut, code := runDoctorCLI(t, doctorOptions(home, doctorResponses()))
	if code != exit.OK {
		t.Fatalf("code = %d, want 0; stderr: %s", code, errOut)
	}
	if errOut != "" {
		t.Errorf("stderr not empty: %q", errOut)
	}
	for _, want := range []string{
		"ok    gh 2.50.0\n",
		"ok    gh authenticated\n",
		"ok    git 2.40.0\n",
		"ok    config " + configPath(home) + "\n",
		"ok    data " + filepath.Join(home, ".local", "share", app.DirName) + "\n",
		"ok    root " + root + "\n",
		"ok    repos none mapped\n",
		"ok    skill " + filepath.Join(home, ".local", "share", app.DirName, "skill", app.SkillName) + "\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout missing %q\n%s", want, out)
		}
	}
	skillFile := filepath.Join(home, ".local", "share", app.DirName, "skill", app.SkillName, "SKILL.md")
	if _, err := os.Stat(skillFile); err != nil {
		t.Errorf("skill not extracted: %v", err)
	}
}

func TestDoctorRoots(t *testing.T) {
	home := t.TempDir()
	root := t.TempDir()
	missing := filepath.Join(t.TempDir(), "missing")
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeConfig(t, home, "roots = [\""+root+"\", \""+missing+"\", \""+file+"\"]\n")
	out, errOut, code := runDoctorCLI(t, doctorOptions(home, doctorResponses()))
	if code != exit.Env {
		t.Fatalf("code = %d, want %d; stderr: %s", code, exit.Env, errOut)
	}
	for _, want := range []string{
		"ok    root " + root,
		"fail  root " + missing + ": does not exist",
		"fail  root " + file + ": not a directory",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout missing %q\n%s", want, out)
		}
	}
	if !strings.Contains(errOut, "2 checks failed") {
		t.Errorf("stderr = %q, want it to contain %q", errOut, "2 checks failed")
	}
}

func TestDoctorWarnings(t *testing.T) {
	home := t.TempDir()
	root := t.TempDir()
	writeConfig(t, home, "extra = true\nroots = [\""+root+"\"]\n")
	out, errOut, code := runDoctorCLI(t, doctorOptions(home, doctorResponses()))
	if code != exit.OK {
		t.Fatalf("code = %d, want 0; stderr: %s", code, errOut)
	}
	if !strings.Contains(out, "warn  config unknown key \"extra\"") {
		t.Errorf("stdout missing warning:\n%s", out)
	}
	if !strings.Contains(out, "ok    config "+configPath(home)+"\n") {
		t.Errorf("stdout missing config line:\n%s", out)
	}
}

func TestDoctorFailures(t *testing.T) {
	tests := []struct {
		name      string
		home      string
		responses map[string]runpkg.Result
		look      func(string) (string, error)
		config    string
		want      []string
		failed    string
	}{
		{
			name: "gh missing",
			responses: map[string]runpkg.Result{
				runpkg.Key("git", "--version"): {Stdout: []byte("git version 2.40.0\n")},
			},
			look: func(name string) (string, error) {
				if name == "gh" {
					return "", os.ErrNotExist
				}
				return "/usr/bin/" + name, nil
			},
			want:   []string{"fail  gh not found in PATH"},
			failed: "1 check failed",
		},
		{
			name: "old gh",
			responses: map[string]runpkg.Result{
				runpkg.Key("gh", "--version"):  {Stdout: []byte("gh version 2.49.0\n")},
				runpkg.Key("git", "--version"): {Stdout: []byte("git version 2.40.0\n")},
			},
			want:   []string{"fail  gh 2.49.0 is too old"},
			failed: "1 check failed",
		},
		{
			name: "unauthenticated",
			responses: map[string]runpkg.Result{
				runpkg.Key("gh", "--version"):      {Stdout: []byte("gh version 2.50.0\n")},
				runpkg.Key("git", "--version"):     {Stdout: []byte("git version 2.40.0\n")},
				runpkg.Key("gh", "auth", "status"): {ExitCode: 1},
			},
			want:   []string{"fail  gh is not authenticated"},
			failed: "1 check failed",
		},
		{
			name:   "no clone config",
			want:   []string{"fail  config " + configPath("HOME") + " not found; add a clone root or [repos] mapping"},
			failed: "1 check failed",
		},
		{
			name:   "empty config",
			config: "# empty\n",
			want:   []string{"fail  config " + configPath("HOME") + ": no clone roots or [repos] mappings"},
			failed: "1 check failed",
		},
		{
			name:   "malformed config",
			config: "roots = [\n",
			want:   []string{"fail  config "},
			failed: "1 check failed",
		},
		{
			name:   "broken mapping",
			config: "[repos]\n\"acme/api\" = \"/does/not/exist\"\n",
			want:   []string{"fail  repo acme/api: configured path /does/not/exist: does not exist"},
			failed: "1 check failed",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := tt.home
			if home == "" {
				home = t.TempDir()
			}
			if tt.config != "" {
				writeConfig(t, home, tt.config)
			} else if tt.name != "no clone config" {
				writeConfig(t, home, "roots = [\""+t.TempDir()+"\"]\n")
			}
			responses := doctorResponses()
			for key, result := range tt.responses {
				responses[key] = result
			}
			opts := doctorOptions(home, responses)
			if tt.look != nil {
				opts.LookPath = tt.look
			}
			out, errOut, code := runDoctorCLI(t, opts)
			if code != exit.Env {
				t.Errorf("code = %d, want %d", code, exit.Env)
			}
			for _, want := range tt.want {
				want = strings.ReplaceAll(want, configPath("HOME"), configPath(home))
				if !strings.Contains(out, want) {
					t.Errorf("stdout missing %q\n%s", want, out)
				}
			}
			if !strings.Contains(errOut, tt.failed) {
				t.Errorf("stderr = %q, want it to contain %q", errOut, tt.failed)
			}
			if strings.Contains(errOut, "see '"+app.Name+" --help'") {
				t.Errorf("stderr should not suggest help: %q", errOut)
			}
		})
	}
}

func TestDoctorNoHome(t *testing.T) {
	opts := doctorOptions("", doctorResponses())
	out, errOut, code := runDoctorCLI(t, opts)
	if code != exit.Env {
		t.Fatalf("code = %d, want %d", code, exit.Env)
	}
	for _, want := range []string{
		"fail  config cannot locate config directory",
		"fail  data directory not resolved",
		"fail  skill not checked: data directory not resolved",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout missing %q\n%s", want, out)
		}
	}
	if !strings.Contains(errOut, "3 checks failed") {
		t.Errorf("stderr = %q, want it to contain %q", errOut, "3 checks failed")
	}
}

func TestDoctorMappedRepoPathInvalid(t *testing.T) {
	home := t.TempDir()
	missing := filepath.Join(t.TempDir(), "missing")
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	empty := t.TempDir()
	writeConfig(t, home, "[repos]\n\"acme/missing\" = \""+missing+"\"\n\"acme/file\" = \""+file+"\"\n\"acme/empty\" = \""+empty+"\"\n")

	out, errOut, code := runDoctorCLI(t, doctorOptions(home, doctorResponses()))
	if code != exit.Env {
		t.Fatalf("code = %d, want %d; stderr: %s", code, exit.Env, errOut)
	}
	for _, want := range []string{
		"fail  repo acme/missing: configured path " + missing + ": does not exist",
		"fail  repo acme/file: configured path " + file + ": not a directory",
		"fail  repo acme/empty: configured path " + empty + " is not a clone of acme/empty",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout missing %q\n%s", want, out)
		}
	}
	if !strings.Contains(errOut, "3 checks failed") {
		t.Errorf("stderr = %q, want it to contain %q", errOut, "3 checks failed")
	}
}

func TestDoctorMappedRepo(t *testing.T) {
	home := t.TempDir()
	clone := filepath.Join(home, "code", "api")
	if err := os.MkdirAll(filepath.Join(clone, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeConfig(t, home, "[repos]\n\"acme/api\" = \""+clone+"\"\n")

	responses := doctorResponses()
	responses[runpkg.Key("git", "remote", "-v")] = runpkg.Result{
		Stdout: []byte("origin\thttps://github.com/acme/api.git (fetch)\n"),
	}
	responses[runpkg.Key("git", "rev-parse", "--is-shallow-repository")] = runpkg.Result{
		Stdout: []byte("false\n"),
	}

	out, errOut, code := runDoctorCLI(t, doctorOptions(home, responses))
	if code != exit.OK {
		t.Fatalf("code = %d, want 0; stderr: %s", code, errOut)
	}
	want := "ok    repo acme/api -> " + clone + " (origin)\n"
	if !strings.Contains(out, want) {
		t.Errorf("stdout missing %q\n%s", want, out)
	}
}
