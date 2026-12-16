package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/ernilambar/hutch/internal/bundle"
	"github.com/ernilambar/hutch/internal/config"
	"github.com/ernilambar/hutch/internal/exit"
	"github.com/ernilambar/hutch/internal/gitx"
)

func newPruneCmd(opts Options) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "prune",
		Short: "Remove old pull request bundles and their refs",
		Long: `Remove pull request bundles unchanged for longer than --older-than, including
their review.md and notes.md, and delete their refs in the local clones.

A base ref is deleted only when no remaining bundle in that clone uses it.
Run with --dry-run first to list what would be removed.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			olderThan, err := cmd.Flags().GetString("older-than")
			if err != nil {
				return err
			}
			dryRun, err := cmd.Flags().GetBool("dry-run")
			if err != nil {
				return err
			}
			return runPrune(cmd.Context(), opts, olderThan, dryRun, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	cmd.Flags().String("older-than", "30d", "remove pull requests unchanged for this long, such as 30d or 12h")
	cmd.Flags().Bool("dry-run", false, "list what would be removed without removing it")
	return cmd
}

// runPrune removes stale pull request directories and their refs.
func runPrune(ctx context.Context, opts Options, olderThan string, dryRun bool, stdout, stderr io.Writer) error {
	age, err := parseAge(olderThan)
	if err != nil {
		return exit.Wrap(exit.Usage, err)
	}
	paths, err := config.Resolve(opts.Getenv)
	if err != nil {
		return err
	}
	now := opts.Now()
	stale, refs, pruneErr := bundle.PruneOlder(paths.Data, now.Add(-age), now, dryRun)

	verb := "removed"
	if dryRun {
		verb = "would remove"
	}
	var total int64
	for _, item := range stale {
		total += item.Bytes
		line := fmt.Sprintf("%s %s (%s", verb, item.Dir, formatBytes(item.Bytes))
		if len(item.Authored) > 0 {
			line += "; " + strings.Join(item.Authored, ", ")
		}
		_, _ = fmt.Fprintln(stdout, line+")")
	}
	if pruneErr != nil {
		return exit.Errorf(exit.Failure, "prune: %v", pruneErr)
	}

	clones := make([]string, 0, len(refs))
	for clone := range refs {
		clones = append(clones, clone)
	}
	sort.Strings(clones)
	for _, clone := range clones {
		list := refs[clone]
		if dryRun {
			_, _ = fmt.Fprintf(stdout, "would delete %d refs in %s\n", len(list), clone)
			continue
		}
		if info, err := os.Stat(clone); err != nil || !info.IsDir() {
			printWarnings(stderr, []string{fmt.Sprintf("skip refs in %s: clone not found", clone)})
			continue
		}
		if err := gitx.DeleteRefs(ctx, opts.Runner, clone, list); err != nil {
			printWarnings(stderr, []string{fmt.Sprintf("delete refs in %s: %v", clone, err)})
			continue
		}
		_, _ = fmt.Fprintf(stdout, "deleted %d refs in %s\n", len(list), clone)
	}

	if len(stale) == 0 {
		_, err = fmt.Fprintln(stdout, "nothing to prune")
		return err
	}
	noun := "pull requests"
	if len(stale) == 1 {
		noun = "pull request"
	}
	_, err = fmt.Fprintf(stdout, "%s %d %s, %s\n", verb, len(stale), noun, formatBytes(total))
	return err
}

// parseAge reads a positive duration such as 30d or 12h.
func parseAge(s string) (time.Duration, error) {
	var age time.Duration
	if days, ok := strings.CutSuffix(s, "d"); ok {
		n, err := strconv.Atoi(days)
		if err != nil {
			return 0, fmt.Errorf("invalid --older-than %q", s)
		}
		age = time.Duration(n) * 24 * time.Hour
	} else {
		d, err := time.ParseDuration(s)
		if err != nil {
			return 0, fmt.Errorf("invalid --older-than %q", s)
		}
		age = d
	}
	if age <= 0 {
		return 0, fmt.Errorf("--older-than must be positive, got %q", s)
	}
	return age, nil
}

// formatBytes renders a size in B, KiB or MiB.
func formatBytes(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KiB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1024*1024))
	}
}
