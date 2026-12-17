package github

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/ernilambar/hutch/internal/exit"
	"github.com/ernilambar/hutch/internal/ref"
	"github.com/ernilambar/hutch/internal/run"
)

var testRepo = ref.Repository{Owner: "owner", Repo: "repo"}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func newClient(fake *run.Fake) *Client {
	return &Client{Runner: fake, Repo: testRepo, Dir: "/clone"}
}

const testNumber = 7

func prViewKey() string {
	return run.Key("gh", "pr", "view", strconv.Itoa(testNumber), "--repo", testRepo.String(), "--json", prFields)
}

func checksKey(required bool) string {
	args := []string{"pr", "checks", strconv.Itoa(testNumber), "--repo", testRepo.String()}
	if required {
		args = append(args, "--required")
	}
	args = append(args, "--json", checkFields)
	return run.Key("gh", args...)
}

func headOIDKey() string {
	return run.Key("gh", "pr", "view", strconv.Itoa(testNumber), "--repo", testRepo.String(), "--json", "headRefOid")
}

func issueKey(number int, repository ref.Repository) string {
	return run.Key("gh", "issue", "view", strconv.Itoa(number), "--repo", repository.String(), "--json", issueFields)
}

func baseCheckKey(base string) string {
	return run.Key("git", "check-ref-format", "--branch", base)
}

func TestPullRequestState(t *testing.T) {
	tests := []struct {
		fixture   string
		wantDraft bool
		wantCode  int
		want      string
	}{
		{"pr-open.json", false, exit.OK, ""},
		{"pr-draft.json", true, exit.OK, ""},
		{"pr-merged.json", false, exit.Closed, "merged"},
		{"pr-closed.json", false, exit.Closed, "closed"},
	}
	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			fake := &run.Fake{Responses: map[string]run.Result{
				prViewKey():          {Stdout: fixture(t, tt.fixture)},
				baseCheckKey("main"): {},
			}}
			pr, err := newClient(fake).PullRequest(context.Background(), 7)
			if got := exit.Code(err); got != tt.wantCode {
				t.Fatalf("exit code = %d, want %d (error %v)", got, tt.wantCode, err)
			}
			if tt.want != "" {
				if err == nil || !strings.Contains(err.Error(), tt.want) {
					t.Errorf("error = %v, want it to contain %q", err, tt.want)
				}
				return
			}
			if pr.IsDraft != tt.wantDraft {
				t.Errorf("IsDraft = %v, want %v", pr.IsDraft, tt.wantDraft)
			}
			if pr.BaseRefName != "main" || pr.HeadRefOid == "" {
				t.Errorf("PullRequest = %+v, want base and head", pr)
			}
		})
	}
}

func TestPullRequestRepositoryDisplay(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want string
	}{
		{"canonical casing", "https://github.com/Owner/Repo/pull/7", "Owner/Repo"},
		{"matching lowercase", "https://github.com/owner/repo/pull/7", "owner/repo"},
		{"different repository falls back", "https://github.com/Other/Repo/pull/7", "owner/repo"},
		{"different host falls back", "https://example.com/Owner/Repo/pull/7", "owner/repo"},
		{"empty falls back", "", "owner/repo"},
		{"malformed falls back", "://bad", "owner/repo"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pr := PullRequest{URL: tt.url}
			if got := pr.RepositoryDisplay(testRepo); got != tt.want {
				t.Errorf("RepositoryDisplay() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPullRequestURLAndReviewDecision(t *testing.T) {
	fake := &run.Fake{Responses: map[string]run.Result{
		prViewKey():          {Stdout: fixture(t, "pr-open.json")},
		baseCheckKey("main"): {},
	}}
	pr, err := newClient(fake).PullRequest(context.Background(), 7)
	if err != nil {
		t.Fatalf("PullRequest() error: %v", err)
	}
	if got, want := pr.RepositoryDisplay(testRepo), "Owner/Repo"; got != want {
		t.Errorf("RepositoryDisplay() = %q, want %q", got, want)
	}
	if pr.ReviewDecision != "REVIEW_REQUIRED" {
		t.Errorf("ReviewDecision = %q, want REVIEW_REQUIRED", pr.ReviewDecision)
	}
}

func TestPullRequestValidation(t *testing.T) {
	tests := []struct {
		name      string
		responses map[string]run.Result
		want      string
	}{
		{
			name: "bad head",
			responses: map[string]run.Result{
				prViewKey(): {Stdout: fixture(t, "pr-bad-head.json")},
			},
			want: "head commit",
		},
		{
			name: "bad base",
			responses: map[string]run.Result{
				prViewKey():              {Stdout: fixture(t, "pr-bad-base.json")},
				baseCheckKey("bad..ref"): {ExitCode: 1},
			},
			want: "base branch",
		},
		{
			name: "gh failure",
			responses: map[string]run.Result{
				prViewKey(): {ExitCode: 1, Stderr: []byte("HTTP 404: Not Found\n")},
			},
			want: "404",
		},
		{
			name: "malformed json",
			responses: map[string]run.Result{
				prViewKey(): {Stdout: []byte("{oops")},
			},
			want: "invalid character",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := newClient(&run.Fake{Responses: tt.responses}).PullRequest(context.Background(), 7)
			if got := exit.Code(err); got != exit.Failure {
				t.Fatalf("exit code = %d, want %d (error %v)", got, exit.Failure, err)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestChecks(t *testing.T) {
	t.Run("required and all", func(t *testing.T) {
		fake := &run.Fake{Responses: map[string]run.Result{
			checksKey(true):  {Stdout: fixture(t, "checks-required.json")},
			checksKey(false): {Stdout: fixture(t, "checks-all.json")},
		}}
		checks, err := newClient(fake).Checks(context.Background(), 7)
		if err != nil {
			t.Fatalf("Checks() error: %v", err)
		}
		if len(checks.Required) != 1 || checks.Required[0].Bucket != "fail" {
			t.Errorf("Required = %+v, want one failing check", checks.Required)
		}
		if len(checks.All) != 2 {
			t.Errorf("All = %+v, want two checks", checks.All)
		}
	})

	t.Run("no checks is data", func(t *testing.T) {
		fake := &run.Fake{Responses: map[string]run.Result{
			checksKey(true):  {ExitCode: 1, Stderr: []byte("no required checks reported\n")},
			checksKey(false): {ExitCode: 1, Stderr: []byte("no checks reported\n")},
		}}
		checks, err := newClient(fake).Checks(context.Background(), 7)
		if err != nil {
			t.Fatalf("Checks() error: %v", err)
		}
		if len(checks.Required) != 0 || len(checks.All) != 0 {
			t.Errorf("Checks = %+v, want empty", checks)
		}
	})

	t.Run("malformed json", func(t *testing.T) {
		fake := &run.Fake{Responses: map[string]run.Result{
			checksKey(true): {Stdout: []byte("{")},
		}}
		if _, err := newClient(fake).Checks(context.Background(), 7); exit.Code(err) != exit.Failure {
			t.Fatalf("exit code = %d, want %d", exit.Code(err), exit.Failure)
		}
	})

	t.Run("nonzero error is not no checks", func(t *testing.T) {
		fake := &run.Fake{Responses: map[string]run.Result{
			checksKey(true):  {ExitCode: 1, Stderr: []byte("HTTP 401: Bad credentials\n")},
			checksKey(false): {Stdout: []byte("[]")},
		}}
		if _, err := newClient(fake).Checks(context.Background(), 7); exit.Code(err) != exit.Failure {
			t.Fatalf("exit code = %d, want %d (error %v)", exit.Code(err), exit.Failure, err)
		} else if !strings.Contains(err.Error(), "Bad credentials") {
			t.Errorf("error = %v, want the gh stderr", err)
		}
	})

	t.Run("nonzero with valid json is data", func(t *testing.T) {
		fake := &run.Fake{Responses: map[string]run.Result{
			checksKey(true):  {ExitCode: 1, Stdout: fixture(t, "checks-required.json")},
			checksKey(false): {ExitCode: 1, Stdout: fixture(t, "checks-all.json")},
		}}
		checks, err := newClient(fake).Checks(context.Background(), 7)
		if err != nil {
			t.Fatalf("Checks() error: %v", err)
		}
		if len(checks.Required) != 1 || len(checks.All) != 2 {
			t.Errorf("Checks = %+v, want one required and two all checks", checks)
		}
	})
}

func TestLinkedIssues(t *testing.T) {
	closing := ClosingIssue{Number: 44, Title: "closing"}
	closing.Repository.NameWithOwner = "owner/repo"
	invalid := ClosingIssue{Number: 99}
	invalid.Repository.NameWithOwner = "bad//name"
	pr := PullRequest{
		Title:         "Fix things",
		Body:          "Fixes #45\ncloses other/repo#46\nResolves #45\nFixes #45",
		ClosingIssues: []ClosingIssue{closing, invalid},
	}
	got := LinkedIssues(pr, testRepo)
	want := []ref.Issue{
		{Repository: testRepo, Number: 44},
		{Repository: testRepo, Number: 45},
		{Repository: ref.Repository{Owner: "other", Repo: "repo"}, Number: 46},
	}
	if len(got) != len(want) {
		t.Fatalf("LinkedIssues() = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("issue %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestHeadOID(t *testing.T) {
	head := strings.Repeat("a", 40)
	t.Run("valid", func(t *testing.T) {
		fake := &run.Fake{Responses: map[string]run.Result{
			headOIDKey(): {Stdout: []byte(`{"headRefOid":"` + head + `"}`)},
		}}
		got, err := newClient(fake).HeadOID(context.Background(), 7)
		if err != nil {
			t.Fatalf("HeadOID() error: %v", err)
		}
		if got != head {
			t.Errorf("HeadOID() = %q, want %q", got, head)
		}
	})
	t.Run("invalid", func(t *testing.T) {
		fake := &run.Fake{Responses: map[string]run.Result{
			headOIDKey(): {Stdout: []byte(`{"headRefOid":"nope"}`)},
		}}
		if _, err := newClient(fake).HeadOID(context.Background(), 7); exit.Code(err) != exit.Failure {
			t.Fatalf("exit code = %d, want %d", exit.Code(err), exit.Failure)
		}
	})
	t.Run("failure", func(t *testing.T) {
		fake := &run.Fake{Responses: map[string]run.Result{
			headOIDKey(): {ExitCode: 1, Stderr: []byte("boom\n")},
		}}
		if _, err := newClient(fake).HeadOID(context.Background(), 7); exit.Code(err) != exit.Failure {
			t.Fatalf("exit code = %d, want %d", exit.Code(err), exit.Failure)
		}
	})
}

func TestLinkedIssuesKeywords(t *testing.T) {
	keywords := []string{"fix", "fixes", "fixed", "close", "closes", "closed", "resolve", "resolves", "resolved",
		"address", "addresses", "addressed", "ref", "refs", "references", "related to", "relates to", "part of", "see"}
	for _, keyword := range keywords {
		t.Run(keyword, func(t *testing.T) {
			got := LinkedIssues(PullRequest{Body: keyword + " #45"}, testRepo)
			if len(got) != 1 || got[0].Repository != testRepo || got[0].Number != 45 {
				t.Errorf("LinkedIssues(%q) = %+v, want owner/repo#45", keyword, got)
			}
		})
	}

	closing := ClosingIssue{Number: 45}
	closing.Repository.NameWithOwner = "owner/repo"
	pr := PullRequest{
		Title: "Fixes: #45",
		Body: "Close https://github.com/other/repo/issues/46\n" +
			"resolved: other/repo#47\n" +
			"fixed #45\n" +
			"prefixes #48 and unfixed #49 and prefs #50 and unseen #51",
		ClosingIssues: []ClosingIssue{closing},
	}
	got := LinkedIssues(pr, testRepo)
	want := []ref.Issue{
		{Repository: testRepo, Number: 45},
		{Repository: ref.Repository{Owner: "other", Repo: "repo"}, Number: 46},
		{Repository: ref.Repository{Owner: "other", Repo: "repo"}, Number: 47},
	}
	if len(got) != len(want) {
		t.Fatalf("LinkedIssues() = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("issue %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestIssues(t *testing.T) {
	otherRepo := ref.Repository{Owner: "other", Repo: "repo"}
	fake := &run.Fake{Responses: map[string]run.Result{
		prViewKey():             {Stdout: fixture(t, "pr-open.json")},
		baseCheckKey("main"):    {},
		issueKey(45, testRepo):  {Stdout: fixture(t, "issue-45.json")},
		issueKey(46, otherRepo): {Stdout: fixture(t, "issue-46.json")},
	}}
	client := newClient(fake)
	pr, err := client.PullRequest(context.Background(), 7)
	if err != nil {
		t.Fatalf("PullRequest() error: %v", err)
	}
	issues, err := client.Issues(context.Background(), pr)
	if err != nil {
		t.Fatalf("Issues() error: %v", err)
	}
	if len(issues) != 2 {
		t.Fatalf("Issues() = %+v, want two issues", issues)
	}
	if issues[0].Title != "Widget bug" || len(issues[0].Comments) != 1 {
		t.Errorf("issue 45 = %+v, want its title and comment", issues[0])
	}
	if issues[1].Repository != otherRepo || issues[1].Title != "Other bug" {
		t.Errorf("issue 46 = %+v, want the other repository's issue", issues[1])
	}
}

func TestNoLinkedIssues(t *testing.T) {
	pr := PullRequest{Title: "Tidy up", Body: "No issue links here."}
	if got := LinkedIssues(pr, testRepo); len(got) != 0 {
		t.Errorf("LinkedIssues() = %+v, want none", got)
	}
	fake := &run.Fake{Responses: map[string]run.Result{}}
	issues, err := newClient(fake).Issues(context.Background(), pr)
	if err != nil {
		t.Fatalf("Issues() error: %v", err)
	}
	if len(issues) != 0 || len(fake.Calls) != 0 {
		t.Errorf("Issues() = %+v after %d calls, want none", issues, len(fake.Calls))
	}
}

func TestIssuesFetchFailureIsRecorded(t *testing.T) {
	otherRepo := ref.Repository{Owner: "other", Repo: "repo"}
	fake := &run.Fake{Responses: map[string]run.Result{
		prViewKey():             {Stdout: fixture(t, "pr-open.json")},
		baseCheckKey("main"):    {},
		issueKey(45, testRepo):  {Stdout: fixture(t, "issue-45.json")},
		issueKey(46, otherRepo): {ExitCode: 1, Stderr: []byte("could not resolve to an Issue\n")},
	}}
	client := newClient(fake)
	pr, err := client.PullRequest(context.Background(), 7)
	if err != nil {
		t.Fatalf("PullRequest() error: %v", err)
	}
	issues, err := client.Issues(context.Background(), pr)
	if err != nil {
		t.Fatalf("Issues() error: %v", err)
	}
	if len(issues) != 2 {
		t.Fatalf("Issues() = %+v, want two issues", issues)
	}
	if issues[1].FetchError == "" || !strings.Contains(issues[1].FetchError, "could not resolve") {
		t.Errorf("FetchError = %q, want the gh message", issues[1].FetchError)
	}
}

func TestDiscussion(t *testing.T) {
	graphqlKey := func(client *Client, threads []byte) map[string]run.Result {
		return map[string]run.Result{
			run.Key("gh", "pr", "view", "7", "--repo", testRepo.String(), "--json", "comments,reviews"): {Stdout: fixture(t, "comments-reviews.json")},
			run.Key("gh", "api", "graphql", "-f", "query="+client.threadsQuery(7)):                      {Stdout: threads},
		}
	}

	t.Run("threads", func(t *testing.T) {
		client := newClient(nil)
		client.Runner = &run.Fake{Responses: graphqlKey(client, fixture(t, "threads.json"))}
		discussion, err := client.Discussion(context.Background(), 7)
		if err != nil {
			t.Fatalf("Discussion() error: %v", err)
		}
		if len(discussion.Comments) != 1 || len(discussion.Reviews) != 1 {
			t.Errorf("Discussion = %+v, want one comment and one review", discussion)
		}
		if len(discussion.Threads) != 1 || discussion.Threads[0].IsResolved {
			t.Errorf("Threads = %+v, want one unresolved thread", discussion.Threads)
		}
		if discussion.Threads[0].Line == nil || *discussion.Threads[0].Line != 4 {
			t.Errorf("Line = %v, want 4", discussion.Threads[0].Line)
		}
		if discussion.Truncated {
			t.Error("Truncated = true, want false")
		}
	})

	t.Run("outdated null line", func(t *testing.T) {
		client := newClient(nil)
		client.Runner = &run.Fake{Responses: graphqlKey(client, fixture(t, "threads-outdated.json"))}
		discussion, err := client.Discussion(context.Background(), 7)
		if err != nil {
			t.Fatalf("Discussion() error: %v", err)
		}
		if len(discussion.Threads) != 2 {
			t.Fatalf("Threads = %+v, want two", discussion.Threads)
		}
		if discussion.Threads[0].Line != nil {
			t.Errorf("Line = %v, want nil", *discussion.Threads[0].Line)
		}
		if discussion.Threads[0].OriginalLine == nil || *discussion.Threads[0].OriginalLine != 12 {
			t.Errorf("OriginalLine = %v, want 12", discussion.Threads[0].OriginalLine)
		}
		if discussion.Threads[1].OriginalLine != nil {
			t.Errorf("OriginalLine = %v, want nil", *discussion.Threads[1].OriginalLine)
		}
	})

	t.Run("truncated", func(t *testing.T) {
		client := newClient(nil)
		client.Runner = &run.Fake{Responses: graphqlKey(client, fixture(t, "threads-truncated.json"))}
		discussion, err := client.Discussion(context.Background(), 7)
		if err != nil {
			t.Fatalf("Discussion() error: %v", err)
		}
		if !discussion.Truncated {
			t.Error("Truncated = false, want true")
		}
	})

	t.Run("graphql errors", func(t *testing.T) {
		client := newClient(nil)
		client.Runner = &run.Fake{Responses: graphqlKey(client, []byte(`{"errors":[{"message":"boom"}]}`))}
		_, err := client.Discussion(context.Background(), 7)
		if exit.Code(err) != exit.Failure || !strings.Contains(err.Error(), "boom") {
			t.Fatalf("error = %v, want an exit 5 error containing boom", err)
		}
	})

	t.Run("graphql failure", func(t *testing.T) {
		client := newClient(nil)
		responses := graphqlKey(client, nil)
		for key := range responses {
			if strings.HasPrefix(key, "gh api") {
				responses[key] = run.Result{ExitCode: 1, Stderr: []byte("HTTP 502")}
			}
		}
		client.Runner = &run.Fake{Responses: responses}
		if _, err := client.Discussion(context.Background(), 7); exit.Code(err) != exit.Failure {
			t.Fatalf("exit code = %d, want %d", exit.Code(err), exit.Failure)
		}
	})
}

func TestDiscussionMutationRepoName(t *testing.T) {
	repository := ref.Repository{Owner: "graphql-mutations", Repo: "mutation-testing"}
	client := &Client{Repo: repository, Dir: "/clone"}
	client.Runner = &run.Fake{Responses: map[string]run.Result{
		run.Key("gh", "pr", "view", "7", "--repo", repository.String(), "--json", "comments,reviews"): {Stdout: fixture(t, "comments-reviews.json")},
		run.Key("gh", "api", "graphql", "-f", "query="+client.threadsQuery(7)):                        {Stdout: fixture(t, "threads.json")},
	}}
	if _, err := client.Discussion(context.Background(), 7); err != nil {
		t.Fatalf("Discussion() error: %v", err)
	}
	if !strings.Contains(client.threadsQuery(7), "graphql-mutations") {
		t.Error("threadsQuery() is missing the repository name with mutation")
	}
}

func TestThreadsQuery(t *testing.T) {
	client := newClient(nil)
	query := client.threadsQuery(7)
	for _, want := range []string{`repository(owner: "owner", name: "repo")`, "pullRequest(number: 7)", "reviewThreads(first: 100)", "originalLine"} {
		if !strings.Contains(query, want) {
			t.Errorf("threadsQuery() missing %q", want)
		}
	}
	if strings.Contains(strings.ToLower(query), "mutation") {
		t.Error("threadsQuery() must not contain a mutation")
	}
}
