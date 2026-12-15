package repo

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/ernilambar/hutch/internal/exit"
	"github.com/ernilambar/hutch/internal/run"
)

func lookOK(name string) (string, error) { return "/usr/bin/" + name, nil }

func TestPreflight(t *testing.T) {
	goodVersions := map[string]run.Result{
		run.Key("gh", "--version"):  {Stdout: []byte("gh version 2.50.0 (2024-05-29)\n")},
		run.Key("git", "--version"): {Stdout: []byte("git version 2.40.0\n")},
	}

	tests := []struct {
		name      string
		responses map[string]run.Result
		look      func(string) (string, error)
		wantCode  int
		want      string
	}{
		{
			name: "ok",
			responses: map[string]run.Result{
				run.Key("gh", "--version"):      goodVersions[run.Key("gh", "--version")],
				run.Key("git", "--version"):     goodVersions[run.Key("git", "--version")],
				run.Key("gh", "auth", "status"): {},
			},
			wantCode: exit.OK,
		},
		{
			name: "newer versions",
			responses: map[string]run.Result{
				run.Key("gh", "--version"):      {Stdout: []byte("gh version 2.106.1 (2026-12-03)\n")},
				run.Key("git", "--version"):     {Stdout: []byte("git version 2.54.0 (Apple Git-157)\n")},
				run.Key("gh", "auth", "status"): {},
			},
			wantCode: exit.OK,
		},
		{
			name: "gh missing",
			look: func(name string) (string, error) {
				if name == "gh" {
					return "", errors.New("not found")
				}
				return "/usr/bin/git", nil
			},
			wantCode: exit.Env,
			want:     "gh not found in PATH",
		},
		{
			name: "git missing",
			look: func(name string) (string, error) {
				if name == "git" {
					return "", errors.New("not found")
				}
				return "/usr/bin/gh", nil
			},
			wantCode: exit.Env,
			want:     "git not found in PATH",
		},
		{
			name: "old gh",
			responses: map[string]run.Result{
				run.Key("gh", "--version"): {Stdout: []byte("gh version 2.49.9 (2024-01-01)\n")},
			},
			wantCode: exit.Env,
			want:     "2.50.0",
		},
		{
			name: "old git",
			responses: map[string]run.Result{
				run.Key("gh", "--version"):  goodVersions[run.Key("gh", "--version")],
				run.Key("git", "--version"): {Stdout: []byte("git version 2.39.9\n")},
			},
			wantCode: exit.Env,
			want:     "2.40",
		},
		{
			name: "unauthenticated",
			responses: map[string]run.Result{
				run.Key("gh", "--version"):      goodVersions[run.Key("gh", "--version")],
				run.Key("git", "--version"):     goodVersions[run.Key("git", "--version")],
				run.Key("gh", "auth", "status"): {ExitCode: 1, Stderr: []byte("not logged in\n")},
			},
			wantCode: exit.Env,
			want:     `gh auth login`,
		},
		{
			name: "gh version fails",
			responses: map[string]run.Result{
				run.Key("gh", "--version"): {ExitCode: 1},
			},
			wantCode: exit.Env,
			want:     "gh --version failed",
		},
		{
			name: "unreadable gh version",
			responses: map[string]run.Result{
				run.Key("gh", "--version"): {Stdout: []byte("garbage\n")},
			},
			wantCode: exit.Env,
			want:     "cannot read the gh version",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			look := tt.look
			if look == nil {
				look = lookOK
			}
			err := Preflight(context.Background(), &run.Fake{Responses: tt.responses}, look)
			if got := exit.Code(err); got != tt.wantCode {
				t.Fatalf("exit code = %d, want %d (error %v)", got, tt.wantCode, err)
			}
			if tt.want == "" {
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestParseVersion(t *testing.T) {
	tests := []struct {
		in   string
		want [3]int
		ok   bool
	}{
		{"gh version 2.106.1 (2026-12-03)", [3]int{2, 106, 1}, true},
		{"git version 2.40", [3]int{2, 40, 0}, true},
		{"v1.2.3", [3]int{1, 2, 3}, true},
		{"no version", [3]int{}, false},
	}
	for _, tt := range tests {
		got, ok := parseVersion(tt.in)
		if ok != tt.ok || got != tt.want {
			t.Errorf("parseVersion(%q) = (%v, %v), want (%v, %v)", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

func TestOlderThan(t *testing.T) {
	tests := []struct {
		found [3]int
		min   string
		want  bool
	}{
		{[3]int{2, 49, 9}, "2.50.0", true},
		{[3]int{2, 50, 0}, "2.50.0", false},
		{[3]int{2, 50, 1}, "2.50.0", false},
		{[3]int{3, 0, 0}, "2.50.0", false},
	}
	for _, tt := range tests {
		if got := olderThan(tt.found, tt.min); got != tt.want {
			t.Errorf("olderThan(%v, %q) = %v, want %v", tt.found, tt.min, got, tt.want)
		}
	}
}
