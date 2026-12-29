package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"

	"github.com/ernilambar/hutch/internal/app"
	"github.com/ernilambar/hutch/internal/bundle"
	"github.com/ernilambar/hutch/internal/config"
	"github.com/ernilambar/hutch/internal/exit"
	"github.com/ernilambar/hutch/internal/github"
	"github.com/ernilambar/hutch/internal/gitx"
	"github.com/ernilambar/hutch/internal/ref"
	"github.com/ernilambar/hutch/internal/repo"
	"github.com/ernilambar/hutch/internal/run"
)

// prepared is the outcome of a prepare run.
type prepared struct {
	// Bundle is the directory written for the head commit.
	Bundle string
	// DataRoot is the data directory holding bundles and the extracted skill.
	DataRoot string
	// RepositoryDisplay is GitHub's owner/repo casing for printed output.
	RepositoryDisplay string
}

// prepare collects the pull request and writes its review bundle.
func prepare(ctx context.Context, opts Options, arg string, stderr io.Writer) (prepared, error) {
	pr, err := ref.ParsePR(arg)
	if err != nil {
		return prepared{}, exit.Wrap(exit.Usage, err)
	}

	paths, cfg, warnings, err := config.Load(opts.Getenv)
	if err != nil {
		return prepared{}, err
	}
	printWarnings(stderr, warnings)

	if err := repo.Preflight(ctx, opts.Runner, opts.LookPath); err != nil {
		return prepared{}, err
	}

	resolver := repo.Resolver{Runner: opts.Runner, Config: cfg, Paths: paths}
	clone, warnings, err := resolver.Resolve(ctx, pr.Repository)
	printWarnings(stderr, warnings)
	if err != nil {
		return prepared{}, err
	}

	client := &github.Client{Runner: opts.Runner, Repo: pr.Repository, Dir: clone.Path}
	meta, err := client.PullRequest(ctx, pr.Number)
	if err != nil {
		return prepared{}, err
	}

	refs, err := gitx.FetchOrRefresh(ctx, opts.Runner, clone.Path, clone.Remote, pr.Number,
		meta.BaseRefName, meta.HeadRefOid, func() (string, string, error) {
			refreshed, err := client.PullRequest(ctx, pr.Number)
			if err != nil {
				return "", "", err
			}
			meta = refreshed
			return refreshed.BaseRefName, refreshed.HeadRefOid, nil
		})
	if err != nil {
		if errors.Is(err, gitx.ErrHeadMissing) {
			return prepared{}, exit.Errorf(exit.Failure, "cannot fetch the head commit of %s#%d: %v", pr.Repository, pr.Number, err)
		}
		return prepared{}, err
	}

	baseOID, err := gitx.ResolveCommit(ctx, opts.Runner, clone.Path, refs.Base)
	if err != nil {
		return prepared{}, err
	}
	mergeBase, err := gitx.MergeBase(ctx, opts.Runner, clone.Path, refs.Base, refs.Head)
	if err != nil {
		return prepared{}, err
	}

	checks, err := client.Checks(ctx, pr.Number)
	if err != nil {
		return prepared{}, err
	}
	liveHead, err := client.HeadOID(ctx, pr.Number)
	if err != nil {
		return prepared{}, err
	}
	issues, err := client.Issues(ctx, meta)
	if err != nil {
		return prepared{}, err
	}
	discussion, err := client.Discussion(ctx, pr.Number)
	if err != nil {
		return prepared{}, err
	}
	conventions, err := gitx.ReadConventions(ctx, opts.Runner, clone.Path, refs.Base)
	if err != nil {
		return prepared{}, err
	}
	files, err := gitx.Numstat(ctx, opts.Runner, clone.Path, refs.Base, refs.Head)
	if err != nil {
		return prepared{}, err
	}
	if err := gitx.Annotate(ctx, opts.Runner, clone.Path, refs.Base, files); err != nil {
		return prepared{}, err
	}

	size := bundle.Measure(files)
	var diff []byte
	if size.FullDiff {
		if diffPaths := bundle.DiffPaths(files); len(diffPaths) > 0 {
			diff, err = gitx.Patch(ctx, opts.Runner, clone.Path, refs.Base, refs.Head, diffPaths...)
			if err != nil {
				return prepared{}, err
			}
		}
	}
	var manifests []byte
	if manifestPaths := bundle.Manifests(files); len(manifestPaths) > 0 {
		manifests, err = gitx.Patch(ctx, opts.Runner, clone.Path, refs.Base, refs.Head, manifestPaths...)
		if err != nil {
			return prepared{}, err
		}
	}

	previousHead, previousReview, hasPrevious, err := bundle.FindPreviousReview(
		paths.Data, pr.Owner, pr.Repo, pr.Number, refs.Head)
	if err != nil {
		return prepared{}, exit.Errorf(exit.Failure, "find previous review: %v", err)
	}
	var notes []string
	var interDiff []byte
	var interDiffOmitted []string
	noInterDiff := false
	if hasPrevious {
		interDiff, interDiffOmitted, err = reReviewDiff(ctx, opts.Runner, clone.Path, refs, previousHead, files)
		if err != nil {
			if ctx.Err() != nil {
				return prepared{}, err
			}
			// The previous head may be gone (deleted refs, gc, another clone);
			// the prior review is still useful without the inter-diff.
			noInterDiff = true
			interDiff = nil
			notes = append(notes, fmt.Sprintf(
				"inter-diff.patch not written: cannot diff previous head %s: %v", previousHead, err))
		}
	}

	if liveHead != refs.Head {
		notes = append(notes, fmt.Sprintf(
			"pull request head moved from %s to %s after checks were read; CI data may belong to a different commit",
			refs.Head, liveHead))
	}
	for _, issue := range issues {
		if issue.FetchError != "" {
			notes = append(notes, fmt.Sprintf("issue %s#%d could not be fetched: %s",
				issue.Repository, issue.Number, issue.FetchError))
		}
	}
	displayRepository := meta.RepositoryDisplay(pr.Repository)
	model := github.Model{
		Repository:        pr.Repository,
		RepositoryDisplay: displayRepository,
		Number:            pr.Number,
		PR:                meta,
		Checks:            checks,
		Issues:            issues,
		Discussion:        discussion,
		Conventions:       conventions,
		Files:             files,
		Clone:             clone,
		Notes:             notes,
	}
	dir, err := bundle.Write(bundle.Input{
		Model:            model,
		Diff:             diff,
		FullDiff:         size.FullDiff,
		Manifests:        manifests,
		BaseRef:          refs.Base,
		BaseOID:          baseOID,
		MergeBase:        mergeBase,
		PreviousHead:     previousHead,
		PreviousReview:   previousReview,
		InterDiff:        interDiff,
		NoInterDiff:      noInterDiff,
		InterDiffOmitted: interDiffOmitted,
		DataRoot:         paths.Data,
		Now:              opts.Now(),
	})
	if err != nil {
		return prepared{}, err
	}
	removed, err := bundle.Prune(paths.Data, pr.Owner, pr.Repo, pr.Number, refs.Head, opts.Now())
	if err != nil {
		printWarnings(stderr, []string{fmt.Sprintf("prune old bundles: %v", err)})
	} else if len(removed) > 0 {
		refsToDelete := make([]string, len(removed))
		for i, key := range removed {
			refsToDelete[i] = app.RefNamespace + "pr/" + strconv.Itoa(pr.Number) + "/" + key
		}
		if err := gitx.DeleteRefs(ctx, opts.Runner, clone.Path, refsToDelete); err != nil {
			printWarnings(stderr, []string{fmt.Sprintf("delete old refs: %v", err)})
		}
	}
	return prepared{Bundle: dir, DataRoot: paths.Data, RepositoryDisplay: displayRepository}, nil
}

// reReviewDiff returns the diff from previousHead to the current head, limited
// to files the pull request changes at either head. Including the previous
// head keeps files that were since dropped from the pull request. It also
// returns the changed paths left out of that diff by class.
func reReviewDiff(ctx context.Context, runner run.Runner, dir string, refs gitx.Refs, previousHead string, files []gitx.File) (diff []byte, omitted []string, err error) {
	previousFiles, err := gitx.Numstat(ctx, runner, dir, refs.Base, previousHead)
	if err != nil {
		return nil, nil, err
	}
	if err := gitx.Annotate(ctx, runner, dir, refs.Base, previousFiles); err != nil {
		return nil, nil, err
	}
	both := slices.Concat(files, previousFiles)
	diff, err = gitx.InterDiff(ctx, runner, dir, previousHead, refs.Head, bundle.DiffPaths(both))
	if err != nil {
		return nil, nil, err
	}
	omitted, err = gitx.ChangedPaths(ctx, runner, dir, previousHead, refs.Head, bundle.OmittedPaths(both))
	if err != nil {
		return nil, nil, err
	}
	return diff, omitted, nil
}

// printWarnings writes non-fatal warnings to stderr.
func printWarnings(w io.Writer, warnings []string) {
	for _, warning := range warnings {
		_, _ = fmt.Fprintln(w, warning)
	}
}
