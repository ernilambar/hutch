package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/spf13/cobra"

	"github.com/ernilambar/hutch/internal/config"
	"github.com/ernilambar/hutch/internal/exit"
	"github.com/ernilambar/hutch/internal/repo"
	"github.com/ernilambar/hutch/skill"
)

func newDoctorCmd(opts Options) *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Check the local environment and configuration",
		Long: `Check the tools, config, data directory, mapped clones and extracted skill.

Each check prints one line. The command exits 2 when any check fails.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runDoctor(cmd.Context(), opts, cmd.OutOrStdout())
		},
	}
}

// doctor writes one line per check and counts the failures.
type doctor struct {
	out    io.Writer
	failed int
}

func (d *doctor) ok(format string, a ...any) {
	d.print("ok", format, a...)
}

func (d *doctor) warn(format string, a ...any) {
	d.print("warn", format, a...)
}

func (d *doctor) fail(format string, a ...any) {
	d.failed++
	d.print("fail", format, a...)
}

func (d *doctor) print(status, format string, a ...any) {
	_, _ = fmt.Fprintf(d.out, "%-4s  %s\n", status, fmt.Sprintf(format, a...))
}

// runDoctor checks every local prerequisite and reports the result.
func runDoctor(ctx context.Context, opts Options, stdout io.Writer) error {
	d := &doctor{out: stdout}

	ghReady := false
	if version, err := repo.CheckTool(ctx, opts.Runner, opts.LookPath, "gh", repo.MinGHVersion); err != nil {
		d.fail("%v", err)
	} else {
		d.ok("gh %s", version)
		ghReady = true
	}
	if ghReady {
		if err := repo.CheckAuth(ctx, opts.Runner); err != nil {
			d.fail("%v", err)
		} else {
			d.ok("gh authenticated")
		}
	}
	if version, err := repo.CheckTool(ctx, opts.Runner, opts.LookPath, "git", repo.MinGitVersion); err != nil {
		d.fail("%v", err)
	} else {
		d.ok("git %s", version)
	}

	paths, cfg, warnings, err := config.Load(opts.Getenv)

	if paths.Data == "" {
		d.fail("data directory not resolved")
	} else if err := writableDir(paths.Data); err != nil {
		d.fail("data %s: %v", paths.Data, err)
	} else {
		d.ok("data %s", paths.Data)
	}

	if err != nil {
		d.fail("config %v", err)
	} else {
		switch {
		case !fileExists(paths.Config):
			d.fail("config %s not found; add a clone root or [repos] mapping", paths.Config)
		case len(cfg.Roots) == 0 && len(cfg.Repos) == 0:
			d.fail("config %s: no clone roots or [repos] mappings", paths.Config)
		default:
			d.ok("config %s", paths.Config)
		}
		for _, warning := range warnings {
			d.warn("config %s", warning)
		}
		if len(cfg.Roots) > 0 || len(cfg.Repos) > 0 {
			if len(cfg.Roots) == 0 {
				d.ok("roots none configured")
			}
			if len(cfg.Repos) == 0 {
				d.ok("repos none mapped")
			}
		}
		for _, root := range cfg.Roots {
			if err := checkDir(root); err != nil {
				d.fail("root %s: %v", root, err)
			} else {
				d.ok("root %s", root)
			}
		}
		resolver := repo.Resolver{Runner: opts.Runner, Config: cfg, Paths: paths}
		for _, mapping := range cfg.Repos {
			if err := checkDir(mapping.Path); err != nil {
				d.fail("repo %s: configured path %s: %v", mapping.Repository, mapping.Path, err)
				continue
			}
			clone, _, err := resolver.Resolve(ctx, mapping.Repository)
			if err != nil {
				d.fail("repo %s: %v", mapping.Repository, err)
				continue
			}
			d.ok("repo %s -> %s (%s)", mapping.Repository, clone.Path, clone.Remote)
		}
	}

	if paths.Data == "" {
		d.fail("skill not checked: data directory not resolved")
	} else if dir, err := skill.Extract(paths.Data); err != nil {
		d.fail("skill %v", err)
	} else {
		d.ok("skill %s", dir)
	}

	if d.failed > 0 {
		word := "checks"
		if d.failed == 1 {
			word = "check"
		}
		return exit.Errorf(exit.Env, "%d %s failed", d.failed, word)
	}
	return nil
}

// fileExists reports whether path names an existing file.
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// checkDir verifies that path exists and is a readable directory.
func checkDir(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return errors.New("does not exist")
		}
		return err
	}
	if !info.IsDir() {
		return errors.New("not a directory")
	}
	if _, err := os.ReadDir(path); err != nil {
		return err
	}
	return nil
}

// writableDir creates dir if needed and verifies a file can be written in it.
func writableDir(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".doctor-")
	if err != nil {
		return err
	}
	name := f.Name()
	if err := f.Close(); err != nil {
		_ = os.Remove(name) //nolint:errcheck // best effort cleanup
		return err
	}
	return os.Remove(name)
}
