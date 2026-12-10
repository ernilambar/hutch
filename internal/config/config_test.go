package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ernilambar/tern/internal/app"
	"github.com/ernilambar/tern/internal/ref"
)

func fakeEnv(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestResolve(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		want    Paths
		wantErr bool
	}{
		{
			name: "home only",
			env:  map[string]string{"HOME": "/home/u"},
			want: Paths{
				Config: filepath.Join("/home/u", ".config", app.DirName, "config"),
				Data:   filepath.Join("/home/u", ".local", "share", app.DirName),
			},
		},
		{
			name: "xdg overrides home",
			env: map[string]string{
				"HOME":            "/home/u",
				"XDG_CONFIG_HOME": "/cfg",
				"XDG_DATA_HOME":   "/data",
			},
			want: Paths{
				Config: filepath.Join("/cfg", app.DirName, "config"),
				Data:   filepath.Join("/data", app.DirName),
			},
		},
		{
			name: "partial xdg",
			env: map[string]string{
				"HOME":            "/home/u",
				"XDG_CONFIG_HOME": "/cfg",
			},
			want: Paths{
				Config: filepath.Join("/cfg", app.DirName, "config"),
				Data:   filepath.Join("/home/u", ".local", "share", app.DirName),
			},
		},
		{
			name: "home override wins",
			env: map[string]string{
				"HOME":            "/home/u",
				"XDG_CONFIG_HOME": "/cfg",
				"XDG_DATA_HOME":   "/data",
				app.EnvHome:       "/tmp/home",
			},
			want: Paths{
				Config: filepath.Join("/tmp/home", "config"),
				Data:   filepath.Join("/tmp/home", "data"),
			},
		},
		{
			name: "home override without home",
			env:  map[string]string{app.EnvHome: "/tmp/home"},
			want: Paths{
				Config: filepath.Join("/tmp/home", "config"),
				Data:   filepath.Join("/tmp/home", "data"),
			},
		},
		{
			name:    "nothing set",
			env:     map[string]string{},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Resolve(fakeEnv(tt.env))
			if tt.wantErr {
				if err == nil {
					t.Fatalf("Resolve() = %+v, want error", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("Resolve() error: %v", err)
			}
			if got != tt.want {
				t.Errorf("Resolve() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParse(t *testing.T) {
	const home = "/home/u"
	tests := []struct {
		name     string
		config   string
		home     string
		want     Config
		warnings []string
		wantErr  string
	}{
		{
			name: "roots and repos",
			config: `# Folders to scan
root ~/code
root ~/work   # inline comment

repo MyOrg/API  ~/code/api
repo myorg/web  /srv/web
`,
			home: home,
			want: Config{
				Roots: []string{"/home/u/code", "/home/u/work"},
				Repos: []Repo{
					{Repository: ref.Repository{Owner: "myorg", Repo: "api"}, Path: "/home/u/code/api"},
					{Repository: ref.Repository{Owner: "myorg", Repo: "web"}, Path: "/srv/web"},
				},
			},
		},
		{
			name:     "home alone",
			config:   "root ~\n",
			home:     home,
			want:     Config{Roots: []string{"/home/u"}},
			warnings: nil,
		},
		{
			name:   "hash inside path",
			config: "root /tmp/co#de\n",
			home:   home,
			want:   Config{Roots: []string{"/tmp/co#de"}},
		},
		{
			name:   "unquoted hash directive",
			config: "root ~/code\n#repo owner/repo ~/code/repo\n",
			home:   home,
			want:   Config{Roots: []string{"/home/u/code"}},
		},
		{
			name:   "no tilde user expansion",
			config: "root ~other/code\n",
			home:   home,
			want:   Config{Roots: []string{"~other/code"}},
		},
		{
			name:     "crlf and blank lines",
			config:   "\r\nroot ~/code\r\n\r\n",
			home:     home,
			want:     Config{Roots: []string{"/home/u/code"}},
			warnings: nil,
		},
		{
			name:     "empty",
			config:   "",
			home:     home,
			want:     Config{},
			warnings: nil,
		},
		{
			name:     "unknown directive warns",
			config:   "root ~/code\n\nlauncher claude\nretention_days 30\n",
			home:     home,
			want:     Config{Roots: []string{"/home/u/code"}},
			warnings: []string{`line 3: unknown directive "launcher"`, `line 4: unknown directive "retention_days"`},
		},
		{
			name:    "root without path",
			config:  "root\n",
			home:    home,
			wantErr: "line 1: root needs exactly one path",
		},
		{
			name:    "root with two paths",
			config:  "root ~/a ~/b\n",
			home:    home,
			wantErr: "line 1: root needs exactly one path",
		},
		{
			name:    "repo without path",
			config:  "repo owner/repo\n",
			home:    home,
			wantErr: "line 1: repo needs a repository and a path",
		},
		{
			name:    "repo with extra field",
			config:  "repo owner/repo /a /b\n",
			home:    home,
			wantErr: "line 1: repo needs a repository and a path",
		},
		{
			name:    "invalid repo",
			config:  "repo owner/repo#1 /a\n",
			home:    home,
			wantErr: "line 1: invalid repository",
		},
		{
			name:    "duplicate repo",
			config:  "repo Owner/Repo /a\nrepo owner/repo /b\n",
			home:    home,
			wantErr: "line 2: duplicate repo owner/repo (first at line 1)",
		},
		{
			name:    "tilde without home",
			config:  "root ~/code\n",
			home:    "",
			wantErr: "line 1: cannot expand ~: $HOME is unset",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, warnings, err := Parse(strings.NewReader(tt.config), tt.home)
			if tt.wantErr != "" {
				if err == nil {
					t.Fatalf("Parse() = %+v, want error containing %q", got, tt.wantErr)
				}
				if !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Parse() error = %q, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse() error: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Parse() = %+v, want %+v", got, tt.want)
			}
			if !reflect.DeepEqual(warnings, tt.warnings) {
				t.Errorf("warnings = %q, want %q", warnings, tt.warnings)
			}
		})
	}
}

func TestLoad(t *testing.T) {
	home := t.TempDir()
	env := fakeEnv(map[string]string{
		app.EnvHome: home,
		"HOME":      "/home/u",
	})

	paths, cfg, warnings, err := Load(env)
	if err != nil {
		t.Fatalf("Load() missing file error: %v", err)
	}
	if want := filepath.Join(home, "config"); paths.Config != want {
		t.Errorf("Config path = %q, want %q", paths.Config, want)
	}
	if len(cfg.Roots) != 0 || len(cfg.Repos) != 0 {
		t.Errorf("Config = %+v, want empty", cfg)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings = %q, want none", warnings)
	}

	if err := os.WriteFile(paths.Config, []byte("root ~/code\nlauncher claude\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, cfg, warnings, err = Load(env)
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if want := []string{"/home/u/code"}; !reflect.DeepEqual(cfg.Roots, want) {
		t.Errorf("Roots = %q, want %q", cfg.Roots, want)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "launcher") {
		t.Errorf("warnings = %q, want one about launcher", warnings)
	}

	if err := os.WriteFile(paths.Config, []byte("repo nope\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err = Load(env); err == nil || !strings.Contains(err.Error(), paths.Config) {
		t.Errorf("Load() error = %v, want it to name %q", err, paths.Config)
	}
}
