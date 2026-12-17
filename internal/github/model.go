package github

import (
	"github.com/ernilambar/hutch/internal/gitx"
	"github.com/ernilambar/hutch/internal/ref"
	"github.com/ernilambar/hutch/internal/repo"
)

// Model is everything collected about a pull request for the review bundle.
type Model struct {
	Repository ref.Repository
	// RepositoryDisplay is GitHub's owner/repo casing for bundle text.
	RepositoryDisplay string
	Number            int
	PR                PullRequest
	Checks            Checks
	Issues            []Issue
	Discussion        Discussion
	Conventions       gitx.Conventions
	Files             []gitx.File
	Clone             repo.Clone
	// Notes holds non-fatal problems, such as an unreadable linked issue.
	Notes []string
}
