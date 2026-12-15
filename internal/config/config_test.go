package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ernilambar/hutch/internal/app"
	"github.com/ernilambar/hutch/internal/exit"
	"github.com/ernilambar/hutch/internal/ref"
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
				Config: filepath.Join("/home/u", ".config", app.DirName, "config.toml"),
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
				Config: filepath.Join("/cfg", app.DirName, "config.toml"),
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
				Config: filepath.Join("/cfg", app.DirName, "config.toml"),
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
				Config: filepath.Join("/tmp/home", "config.toml"),
				Data:   filepath.Join("/tmp/home", "data"),
			},
		},
		{
			name: "home override without home",
			env:  map[string]string{app.EnvHome: "/tmp/home"},
			want: Paths{
				Config: filepath.Join("/tmp/home", "config.toml"),
				Data:   filepath.Join("/tmp/home", "data"),
			},
		},
		{
			name: "both xdg without home",
			env: map[string]string{
				"XDG_CONFIG_HOME": "/cfg",
				"XDG_DATA_HOME":   "/data",
			},
			want: Paths{
				Config: filepath.Join("/cfg", app.DirName, "config.toml"),
				Data:   filepath.Join("/data", app.DirName),
			},
		},
		{
			name:    "missing config xdg without home",
			env:     map[string]string{"XDG_DATA_HOME": "/data"},
			wantErr: true,
		},
		{
			name:    "missing data xdg without home",
			env:     map[string]string{"XDG_CONFIG_HOME": "/cfg"},
			wantErr: true,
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

func TestResolveMissingXDGNamesVariable(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"missing config", map[string]string{"XDG_DATA_HOME": "/data"}, "XDG_CONFIG_HOME"},
		{"missing data", map[string]string{"XDG_CONFIG_HOME": "/cfg"}, "XDG_DATA_HOME"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Resolve(fakeEnv(tt.env))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Resolve() error = %v, want it to name %s", err, tt.want)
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
roots = [
  "~/code",
  "~/work", # inline comment
]

[repos]
"MyOrg/API" = "~/code/api"
"myorg/web" = "/srv/web"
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
			config:   `roots = ["~"]`,
			home:     home,
			want:     Config{Roots: []string{"/home/u"}},
			warnings: nil,
		},
		{
			name:   "hash inside path",
			config: `roots = ["/tmp/co#de"]`,
			home:   home,
			want:   Config{Roots: []string{"/tmp/co#de"}},
		},
		{
			name:   "space inside path",
			config: `roots = ["/tmp/my code"]`,
			home:   home,
			want:   Config{Roots: []string{"/tmp/my code"}},
		},
		{
			name:   "no tilde user expansion",
			config: `roots = ["~other/code"]`,
			home:   home,
			want:   Config{Roots: []string{"~other/code"}},
		},
		{
			name:     "crlf and blank lines",
			config:   "\r\nroots = [\"~/code\"]\r\n\r\n",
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
			name:     "unknown keys warn",
			config:   "roots = [\"~/code\"]\nlauncher = \"claude\"\nretention_days = 30\n",
			home:     home,
			want:     Config{Roots: []string{"/home/u/code"}},
			warnings: []string{`unknown key "launcher"`, `unknown key "retention_days"`},
		},
		{
			name:    "malformed toml",
			config:  "roots = [\n",
			home:    home,
			wantErr: "toml:",
		},
		{
			name:    "roots not a list",
			config:  "roots = \"~/code\"\n",
			home:    home,
			wantErr: "roots",
		},
		{
			name:    "invalid repo",
			config:  "[repos]\n\"owner/repo#1\" = \"/a\"\n",
			home:    home,
			wantErr: "invalid repository",
		},
		{
			name:    "duplicate repo",
			config:  "[repos]\n\"Owner/Repo\" = \"/a\"\n\"owner/repo\" = \"/b\"\n",
			home:    home,
			wantErr: `repos: duplicate repository owner/repo ("Owner/Repo" and "owner/repo")`,
		},
		{
			name:    "tilde without home",
			config:  `roots = ["~/code"]`,
			home:    "",
			wantErr: "roots: cannot expand ~: $HOME is unset",
		},
		{
			name:    "repo tilde without home",
			config:  "[repos]\n\"owner/repo\" = \"~/code\"\n",
			home:    "",
			wantErr: "repos.owner/repo: cannot expand ~: $HOME is unset",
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
	if want := filepath.Join(home, "config.toml"); paths.Config != want {
		t.Errorf("Config path = %q, want %q", paths.Config, want)
	}
	if len(cfg.Roots) != 0 || len(cfg.Repos) != 0 {
		t.Errorf("Config = %+v, want empty", cfg)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings = %q, want none", warnings)
	}

	if err := os.WriteFile(paths.Config, []byte("roots = [\"~/code\"]\nlauncher = \"claude\"\n"), 0o600); err != nil {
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

	if err := os.WriteFile(paths.Config, []byte("[repos]\n\"nope\" = \"/tmp/x\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err = Load(env); err == nil || !strings.Contains(err.Error(), paths.Config) {
		t.Errorf("Load() error = %v, want it to name %q", err, paths.Config)
	} else if exit.Code(err) != exit.Usage || !exit.SuppressHint(err) {
		t.Errorf("Load() parse error = %v, want usage without hint", err)
	}

	if err := os.WriteFile(paths.Config, []byte("roots = [\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err = Load(env); exit.Code(err) != exit.Usage || !exit.SuppressHint(err) {
		t.Errorf("Load() malformed error = %v, want usage without hint", err)
	}

	if err := os.Remove(paths.Config); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(paths.Config, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err = Load(env); exit.Code(err) != exit.Failure {
		t.Errorf("Load() read error = %v (code %d), want failure", err, exit.Code(err))
	}
}
