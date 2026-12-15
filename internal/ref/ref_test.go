package ref

import (
	"strings"
	"testing"
)

func TestParseRepository(t *testing.T) {
	tests := []struct {
		in    string
		want  Repository
		valid bool
	}{
		{"owner/repo", Repository{"owner", "repo"}, true},
		{"Owner/Repo", Repository{"owner", "repo"}, true},
		{"my-org/my_repo.v2", Repository{"my-org", "my_repo.v2"}, true},
		{"9/9", Repository{"9", "9"}, true},
		{"", Repository{}, false},
		{"owner", Repository{}, false},
		{"owner/repo/extra", Repository{}, false},
		{"owner/repo#1", Repository{}, false},
		{"owner repo/x", Repository{}, false},
		{"owner/repo;ls", Repository{}, false},
		{"../repo", Repository{}, false},
		{".", Repository{}, false},
		{"owner/..", Repository{}, false},
		{"owner/.", Repository{}, false},
		{"owner/", Repository{}, false},
		{"/repo", Repository{}, false},
		{"ünicode/repo", Repository{}, false},
	}
	for _, tt := range tests {
		got, err := ParseRepository(tt.in)
		if tt.valid {
			if err != nil {
				t.Errorf("ParseRepository(%q) error: %v", tt.in, err)
				continue
			}
			if got != tt.want {
				t.Errorf("ParseRepository(%q) = %+v, want %+v", tt.in, got, tt.want)
			}
			continue
		}
		if err == nil {
			t.Errorf("ParseRepository(%q) = %+v, want error", tt.in, got)
		}
	}
}

func TestParsePR(t *testing.T) {
	tests := []struct {
		in    string
		want  PR
		valid bool
	}{
		// Short form.
		{"owner/repo#123", PR{Repository{"owner", "repo"}, 123}, true},
		{"Owner/Repo#7", PR{Repository{"owner", "repo"}, 7}, true},
		{"owner/repo#007", PR{Repository{"owner", "repo"}, 7}, true},

		// URLs.
		{"https://github.com/owner/repo/pull/123", PR{Repository{"owner", "repo"}, 123}, true},
		{"http://github.com/owner/repo/pull/123", PR{Repository{"owner", "repo"}, 123}, true},
		{"https://www.github.com/owner/repo/pull/123", PR{Repository{"owner", "repo"}, 123}, true},
		{"https://github.com/My-Owner/My.Repo/pull/9", PR{Repository{"my-owner", "my.repo"}, 9}, true},
		{"https://github.com/owner/repo/pull/123/", PR{Repository{"owner", "repo"}, 123}, true},
		{"https://github.com/owner/repo/pull/123/files", PR{Repository{"owner", "repo"}, 123}, true},
		{"https://github.com/owner/repo/pull/123/commits", PR{Repository{"owner", "repo"}, 123}, true},
		{"https://github.com/owner/repo/pull/123?foo=bar", PR{Repository{"owner", "repo"}, 123}, true},
		{"https://github.com/owner/repo/pull/123#discussion_r1", PR{Repository{"owner", "repo"}, 123}, true},

		// Invalid.
		{"", PR{}, false},
		{"123", PR{}, false},
		{"#123", PR{}, false},
		{"owner/repo", PR{}, false},
		{"owner/repo#", PR{}, false},
		{"owner/repo#abc", PR{}, false},
		{"owner/repo#0", PR{}, false},
		{"owner/repo#-1", PR{}, false},
		{"owner/repo#1x", PR{}, false},
		{"owner/repo#1; rm -rf /", PR{}, false},
		{"$(id)/repo#1", PR{}, false},
		{"owner/repo#999999999999999999999", PR{}, false},
		{"github.com/owner/repo/pull/1", PR{}, false},
		{"https://gitlab.com/owner/repo/pull/1", PR{}, false},
		{"https://github.com/owner/repo/issues/1", PR{}, false},
		{"https://github.com/owner/repo/pull/abc", PR{}, false},
		{"https://github.com/owner/repo/pull/1 extra", PR{}, false},
		{"https://github.com/../repo/pull/1", PR{}, false},
		{"../repo#1", PR{}, false},
		{"https://github.com/owner/repo/commit/abc", PR{}, false},
	}
	for _, tt := range tests {
		got, err := ParsePR(tt.in)
		if tt.valid {
			if err != nil {
				t.Errorf("ParsePR(%q) error: %v", tt.in, err)
				continue
			}
			if got != tt.want {
				t.Errorf("ParsePR(%q) = %+v, want %+v", tt.in, got, tt.want)
			}
			continue
		}
		if err == nil {
			t.Errorf("ParsePR(%q) = %+v, want error", tt.in, got)
		}
	}
}

func TestParsePRErrorMentionsForms(t *testing.T) {
	_, err := ParsePR("nope")
	if err == nil {
		t.Fatal("ParsePR(nope) = nil, want error")
	}
	for _, want := range []string{"pull request URL", "owner/repo#N"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("ParsePR error = %q, want it to contain %q", err, want)
		}
	}
}

func TestParseIssue(t *testing.T) {
	fallback := Repository{Owner: "owner", Repo: "repo"}
	tests := []struct {
		name     string
		in       string
		fallback Repository
		want     Issue
		valid    bool
	}{
		{"short with repo", "owner/repo#45", fallback, Issue{fallback, 45}, true},
		{"short other repo", "Other/Repo#45", fallback, Issue{Repository{"other", "repo"}, 45}, true},
		{"short without repo", "#45", fallback, Issue{fallback, 45}, true},
		{"short without fallback", "#45", Repository{}, Issue{}, false},
		{"url", "https://github.com/owner/repo/issues/45", Repository{}, Issue{Repository{"owner", "repo"}, 45}, true},
		{"url fragment", "https://github.com/owner/repo/issues/45#issuecomment-9", Repository{}, Issue{Repository{"owner", "repo"}, 45}, true},
		{"url query", "https://github.com/owner/repo/issues/45?foo=1", Repository{}, Issue{Repository{"owner", "repo"}, 45}, true},
		{"empty", "", fallback, Issue{}, false},
		{"bare number", "45", fallback, Issue{}, false},
		{"zero", "#0", fallback, Issue{}, false},
		{"non numeric", "owner/repo#x", fallback, Issue{}, false},
		{"pull url", "https://github.com/owner/repo/pull/1", fallback, Issue{}, false},
		{"other host", "https://gitlab.com/owner/repo/issues/1", fallback, Issue{}, false},
		{"shell chars", "owner/repo#1;ls", fallback, Issue{}, false},
		{"dotdot", "../repo#1", fallback, Issue{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseIssue(tt.in, tt.fallback)
			if !tt.valid {
				if err == nil {
					t.Fatalf("ParseIssue(%q) = %+v, want error", tt.in, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseIssue(%q) error: %v", tt.in, err)
			}
			if got != tt.want {
				t.Errorf("ParseIssue(%q) = %+v, want %+v", tt.in, got, tt.want)
			}
		})
	}
}

func TestRepositoryString(t *testing.T) {
	r := Repository{Owner: "my-org", Repo: "my.repo"}
	if got, want := r.String(), "my-org/my.repo"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}
