// Package github collects pull request data through gh.
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/ernilambar/hutch/internal/exit"
	"github.com/ernilambar/hutch/internal/ref"
	"github.com/ernilambar/hutch/internal/run"
)

// Client fetches GitHub data for one repository.
type Client struct {
	Runner run.Runner
	Repo   ref.Repository
	// Dir is the local clone used for git-side validation.
	Dir string
}

// User is a GitHub login.
type User struct {
	Login string `json:"login"`
}

// Label is an issue or pull request label.
type Label struct {
	Name string `json:"name"`
}

// Comment is a conversation comment.
type Comment struct {
	Author    User   `json:"author"`
	Body      string `json:"body"`
	CreatedAt string `json:"createdAt"`
}

// Review is a pull request review.
type Review struct {
	Author      User   `json:"author"`
	State       string `json:"state"`
	Body        string `json:"body"`
	SubmittedAt string `json:"submittedAt"`
}

// ClosingIssue is a pull request reference to an issue it closes.
type ClosingIssue struct {
	Number     int    `json:"number"`
	Title      string `json:"title"`
	Repository struct {
		NameWithOwner string `json:"nameWithOwner"`
	} `json:"repository"`
}

// PullRequest is the pull request metadata.
type PullRequest struct {
	Title             string         `json:"title"`
	Body              string         `json:"body"`
	Author            User           `json:"author"`
	State             string         `json:"state"`
	IsDraft           bool           `json:"isDraft"`
	URL               string         `json:"url"`
	Mergeable         string         `json:"mergeable"`
	MergeStateStatus  string         `json:"mergeStateStatus"`
	ReviewDecision    string         `json:"reviewDecision"`
	BaseRefName       string         `json:"baseRefName"`
	HeadRefName       string         `json:"headRefName"`
	HeadRefOid        string         `json:"headRefOid"`
	Additions         int            `json:"additions"`
	Deletions         int            `json:"deletions"`
	ChangedFiles      int            `json:"changedFiles"`
	ClosingIssues     []ClosingIssue `json:"closingIssuesReferences"`
	LatestReviews     []Review       `json:"latestReviews"`
	Labels            []Label        `json:"labels"`
	IsCrossRepository bool           `json:"isCrossRepository"`
}

// Check is one CI check.
type Check struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Bucket string `json:"bucket"`
	Link   string `json:"link"`
	// Workflow is the GitHub Actions workflow name, empty for other checks.
	Workflow string `json:"workflow"`
}

// Checks holds the required and all CI checks.
type Checks struct {
	Required []Check
	All      []Check
}

const (
	prFields    = "title,body,author,state,isDraft,url,mergeable,mergeStateStatus,reviewDecision,baseRefName,headRefName,headRefOid,additions,deletions,changedFiles,closingIssuesReferences,latestReviews,labels,isCrossRepository"
	checkFields = "name,state,bucket,link,workflow"
)

// RepositoryDisplay returns the repository name with GitHub's casing parsed
// from the pull request URL, falling back to repository.String().
func (pr PullRequest) RepositoryDisplay(repository ref.Repository) string {
	parsed, err := url.Parse(pr.URL)
	if err != nil || !strings.EqualFold(parsed.Hostname(), "github.com") {
		return repository.String()
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) < 2 || !strings.EqualFold(parts[0], repository.Owner) || !strings.EqualFold(parts[1], repository.Repo) {
		return repository.String()
	}
	return parts[0] + "/" + parts[1]
}

var headOIDPattern = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

// PullRequest fetches the metadata for number, gates on its state and
// validates its head commit and base branch.
func (c *Client) PullRequest(ctx context.Context, number int) (PullRequest, error) {
	args := []string{"pr", "view", strconv.Itoa(number), "--repo", c.Repo.String(), "--json", prFields}
	result, err := c.Runner.Run(ctx, c.Dir, "gh", args...)
	if err != nil {
		return PullRequest{}, err
	}
	if result.ExitCode != 0 {
		return PullRequest{}, run.Fail("gh", args, result)
	}

	var pr PullRequest
	if err := json.Unmarshal(result.Stdout, &pr); err != nil {
		return PullRequest{}, exit.Errorf(exit.Failure, "gh pr view %s#%d: %v", c.Repo, number, err)
	}

	switch pr.State {
	case "MERGED":
		return PullRequest{}, exit.Errorf(exit.Closed, "pull request %s#%d is merged; nothing to review", c.Repo, number)
	case "CLOSED":
		return PullRequest{}, exit.Errorf(exit.Closed, "pull request %s#%d is closed; nothing to review", c.Repo, number)
	case "OPEN":
	default:
		return PullRequest{}, exit.Errorf(exit.Failure, "gh pr view %s#%d: unexpected state %q", c.Repo, number, pr.State)
	}

	if err := c.validate(ctx, pr); err != nil {
		return PullRequest{}, err
	}
	return pr, nil
}

// validate checks the fetched head commit and base branch before either is
// used as a git argument.
func (c *Client) validate(ctx context.Context, pr PullRequest) error {
	if !headOIDPattern.MatchString(pr.HeadRefOid) {
		return exit.Errorf(exit.Failure, "gh pr view %s: invalid head commit %q", c.Repo, pr.HeadRefOid)
	}
	if pr.BaseRefName == "" {
		return exit.Errorf(exit.Failure, "gh pr view %s: missing base branch", c.Repo)
	}
	args := []string{"check-ref-format", "--branch", pr.BaseRefName}
	result, err := c.Runner.Run(ctx, c.Dir, "git", args...)
	if err != nil {
		return err
	}
	if result.ExitCode != 0 {
		return exit.Errorf(exit.Failure, "gh pr view %s: invalid base branch %q", c.Repo, pr.BaseRefName)
	}
	return nil
}

// Checks fetches the required checks and all checks. A nonzero gh exit is
// reported as a failure unless it only means no checks exist or still carries
// a JSON check array.
func (c *Client) Checks(ctx context.Context, number int) (Checks, error) {
	required, err := c.checkList(ctx, number, true)
	if err != nil {
		return Checks{}, err
	}
	all, err := c.checkList(ctx, number, false)
	if err != nil {
		return Checks{}, err
	}
	return Checks{Required: required, All: all}, nil
}

func (c *Client) checkList(ctx context.Context, number int, required bool) ([]Check, error) {
	args := []string{"pr", "checks", strconv.Itoa(number), "--repo", c.Repo.String()}
	if required {
		args = append(args, "--required")
	}
	args = append(args, "--json", checkFields)

	result, err := c.Runner.Run(ctx, c.Dir, "gh", args...)
	if err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(result.Stdout)
	if result.ExitCode != 0 {
		if len(trimmed) > 0 {
			var checks []Check
			if err := json.Unmarshal(trimmed, &checks); err == nil {
				return checks, nil
			}
		}
		if noChecksReported(string(result.Stderr)) {
			return nil, nil
		}
		return nil, run.Fail("gh", args, result)
	}
	if len(trimmed) == 0 {
		return nil, nil
	}
	var checks []Check
	if err := json.Unmarshal(trimmed, &checks); err != nil {
		return nil, exit.Errorf(exit.Failure, "gh pr checks %s#%d: %v", c.Repo, number, err)
	}
	return checks, nil
}

// noChecksReported reports whether gh's stderr says the pull request has no
// checks instead of reporting an API or authentication failure.
func noChecksReported(stderr string) bool {
	lower := strings.ToLower(stderr)
	return strings.Contains(lower, "no checks reported") ||
		strings.Contains(lower, "no required checks reported")
}

// HeadOID fetches the current head commit of the pull request.
func (c *Client) HeadOID(ctx context.Context, number int) (string, error) {
	args := []string{"pr", "view", strconv.Itoa(number), "--repo", c.Repo.String(), "--json", "headRefOid"}
	result, err := c.Runner.Run(ctx, c.Dir, "gh", args...)
	if err != nil {
		return "", err
	}
	if result.ExitCode != 0 {
		return "", run.Fail("gh", args, result)
	}
	var payload struct {
		HeadRefOid string `json:"headRefOid"`
	}
	if err := json.Unmarshal(result.Stdout, &payload); err != nil {
		return "", exit.Errorf(exit.Failure, "gh pr view %s#%d: %v", c.Repo, number, err)
	}
	if !headOIDPattern.MatchString(payload.HeadRefOid) {
		return "", exit.Errorf(exit.Failure, "gh pr view %s#%d: invalid head commit %q", c.Repo, number, payload.HeadRefOid)
	}
	return payload.HeadRefOid, nil
}

// issueFields are the fields fetched for an issue.
const issueFields = "title,body,state,labels,comments"

// Issue is a linked issue with its discussion. FetchError is set when the issue
// could not be read, for example because it is private or deleted.
type Issue struct {
	Repository ref.Repository `json:"-"`
	Number     int            `json:"-"`
	Title      string         `json:"title"`
	Body       string         `json:"body"`
	State      string         `json:"state"`
	Labels     []Label        `json:"labels"`
	Comments   []Comment      `json:"comments"`
	FetchError string         `json:"-"`
}

// linkedIssuePattern matches GitHub closing keywords, and common non-closing
// ones such as "addresses" or "part of", followed by an issue reference.
var linkedIssuePattern = regexp.MustCompile(`(?i)\b(?:fix(?:e[sd])?|close[sd]?|resolve[sd]?|address(?:e[sd])?|refs?|references|related\s+to|relates\s+to|part\s+of|see):?\s+` +
	`(https?://(?:www\.)?github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+/issues/[0-9]+|(?:[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)?#[0-9]+)\b`)

// LinkedIssues returns the deduplicated issues linked from closing references
// and from linking keywords in the title and body.
func LinkedIssues(pr PullRequest, repository ref.Repository) []ref.Issue {
	seen := map[string]bool{}
	var issues []ref.Issue
	add := func(issue ref.Issue) {
		key := issue.String() + "#" + strconv.Itoa(issue.Number)
		if seen[key] {
			return
		}
		seen[key] = true
		issues = append(issues, issue)
	}

	for _, closing := range pr.ClosingIssues {
		repo := repository
		if closing.Repository.NameWithOwner != "" {
			parsed, err := ref.ParseRepository(closing.Repository.NameWithOwner)
			if err != nil {
				continue
			}
			repo = parsed
		}
		add(ref.Issue{Repository: repo, Number: closing.Number})
	}

	text := pr.Title + "\n" + pr.Body
	for _, match := range linkedIssuePattern.FindAllStringSubmatch(text, -1) {
		issue, err := ref.ParseIssue(match[1], repository)
		if err != nil {
			continue
		}
		add(issue)
	}
	return issues
}

// Issues fetches every linked issue. An unreadable issue is recorded with
// FetchError instead of failing the collection.
func (c *Client) Issues(ctx context.Context, pr PullRequest) ([]Issue, error) {
	refs := LinkedIssues(pr, c.Repo)
	issues := make([]Issue, 0, len(refs))
	for _, issueRef := range refs {
		args := []string{"issue", "view", strconv.Itoa(issueRef.Number), "--repo", issueRef.String(), "--json", issueFields}
		result, err := c.Runner.Run(ctx, c.Dir, "gh", args...)
		if err != nil {
			return nil, err
		}
		issue := Issue{Repository: issueRef.Repository, Number: issueRef.Number}
		if result.ExitCode != 0 {
			issue.FetchError = strings.TrimSpace(string(result.Stderr))
			if issue.FetchError == "" {
				issue.FetchError = "gh issue view failed"
			}
			issues = append(issues, issue)
			continue
		}
		if err := json.Unmarshal(result.Stdout, &issue); err != nil {
			return nil, exit.Errorf(exit.Failure, "gh issue view %s#%d: %v", issueRef.Repository, issueRef.Number, err)
		}
		issues = append(issues, issue)
	}
	return issues, nil
}
