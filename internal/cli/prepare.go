package cli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/ernilambar/tern/internal/bundle"
	"github.com/ernilambar/tern/internal/config"
	"github.com/ernilambar/tern/internal/exit"
	"github.com/ernilambar/tern/internal/github"
	"github.com/ernilambar/tern/internal/gitx"
	"github.com/ernilambar/tern/internal/ref"
	"github.com/ernilambar/tern/internal/repo"
)

func newPrepareCmd(opts Options) *cobra.Command {
	return &cobra.Command{
		Use:   "prepare <ref>",
		Short: "Build the review bundle and print its path",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path, err := prepare(cmd.Context(), opts, args[0], cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), path)
			return err
		},
	}
}

// prepare collects the pull request and writes its review bundle.
func prepare(ctx context.Context, opts Options, arg string, stderr io.Writer) (string, error) {
	pr, err := ref.ParsePR(arg)
	if err != nil {
		return "", exit.Wrap(exit.Usage, err)
	}

	paths, cfg, warnings, err := config.Load(opts.Getenv)
	if err != nil {
		return "", err
	}
	printWarnings(stderr, warnings)

	if err := repo.Preflight(ctx, opts.Runner, opts.LookPath); err != nil {
		return "", err
	}

	resolver := repo.Resolver{Runner: opts.Runner, Config: cfg, Paths: paths}
	clone, warnings, err := resolver.Resolve(ctx, pr.Repository)
	printWarnings(stderr, warnings)
	if err != nil {
		return "", err
	}

	client := &github.Client{Runner: opts.Runner, Repo: pr.Repository, Dir: clone.Path}
	meta, err := client.PullRequest(ctx, pr.Number)
	if err != nil {
		return "", err
	}

	refs, err := gitx.FetchOrRefresh(ctx, opts.Runner, clone.Path, clone.Remote, pr.Number,
		meta.BaseRefName, meta.HeadRefOid, func() (string, error) {
			refreshed, err := client.PullRequest(ctx, pr.Number)
			if err != nil {
				return "", err
			}
			meta = refreshed
			return refreshed.HeadRefOid, nil
		})
	if err != nil {
		if errors.Is(err, gitx.ErrHeadMissing) {
			return "", exit.Errorf(exit.Failure, "cannot fetch the head commit of %s#%d: %v", pr.Repository, pr.Number, err)
		}
		return "", err
	}

	checks, err := client.Checks(ctx, pr.Number)
	if err != nil {
		return "", err
	}
	issues, err := client.Issues(ctx, meta)
	if err != nil {
		return "", err
	}
	discussion, err := client.Discussion(ctx, pr.Number)
	if err != nil {
		return "", err
	}
	conventions, err := gitx.ReadConventions(ctx, opts.Runner, clone.Path, refs.Base)
	if err != nil {
		return "", err
	}
	files, err := gitx.Numstat(ctx, opts.Runner, clone.Path, refs.Base, refs.Head)
	if err != nil {
		return "", err
	}
	if err := gitx.Annotate(ctx, opts.Runner, clone.Path, refs.Head, files); err != nil {
		return "", err
	}

	size := bundle.Measure(files)
	var diff []byte
	if size.FullDiff {
		diff, err = gitx.Patch(ctx, opts.Runner, clone.Path, refs.Base, refs.Head)
		if err != nil {
			return "", err
		}
	}
	var manifests []byte
	if manifestPaths := bundle.Manifests(files); len(manifestPaths) > 0 {
		manifests, err = gitx.Patch(ctx, opts.Runner, clone.Path, refs.Base, refs.Head, manifestPaths...)
		if err != nil {
			return "", err
		}
	}

	var notes []string
	for _, issue := range issues {
		if issue.FetchError != "" {
			notes = append(notes, fmt.Sprintf("issue %s#%d could not be fetched: %s",
				issue.Repository, issue.Number, issue.FetchError))
		}
	}
	model := github.Model{
		Repository:  pr.Repository,
		Number:      pr.Number,
		PR:          meta,
		Checks:      checks,
		Issues:      issues,
		Discussion:  discussion,
		Conventions: conventions,
		Files:       files,
		Clone:       clone,
		Notes:       notes,
	}
	return bundle.Write(bundle.Input{
		Model:     model,
		Diff:      diff,
		FullDiff:  size.FullDiff,
		Manifests: manifests,
		DataRoot:  paths.Data,
		Now:       opts.Now(),
	})
}

// printWarnings writes non-fatal warnings to stderr.
func printWarnings(w io.Writer, warnings []string) {
	for _, warning := range warnings {
		_, _ = fmt.Fprintln(w, warning)
	}
}
