package cli

import (
	"context"
	"fmt"
	"io"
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
	if err != nil {
		d.fail("config %v", err)
	} else {
		d.ok("config %s%s", paths.Config, missingSuffix(paths.Config))
		for _, warning := range warnings {
			d.warn("config %s", warning)
		}
	}

	if paths.Data == "" {
		d.fail("data directory not resolved")
	} else if err := writableDir(paths.Data); err != nil {
		d.fail("data %s: %v", paths.Data, err)
	} else {
		d.ok("data %s", paths.Data)
	}

	if err == nil {
		if len(cfg.Roots) == 0 && len(cfg.Repos) == 0 {
			d.fail("config no clone roots or [repos] mappings; add one to %s", paths.Config)
		} else {
			if len(cfg.Roots) == 0 {
				d.ok("roots none configured")
			}
			if len(cfg.Repos) == 0 {
				d.ok("repos none mapped")
			}
		}
		for _, root := range cfg.Roots {
			if _, readErr := os.ReadDir(root); readErr != nil {
				d.warn("root %s: %v", root, readErr)
			} else {
				d.ok("root %s", root)
			}
		}
		resolver := repo.Resolver{Runner: opts.Runner, Config: cfg, Paths: paths}
		for _, mapping := range cfg.Repos {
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

// missingSuffix marks a config file that does not exist, which is not an error.
func missingSuffix(path string) string {
	if _, err := os.Stat(path); err == nil {
		return ""
	}
	return " (not found; defaults apply)"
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
