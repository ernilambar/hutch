// Package ref parses and validates repository, pull request and issue references.
//
// Every reference is validated against strict patterns before use: owner and
// repository names may contain only ASCII letters, digits, dots, dashes and
// underscores; numbers are digits only. Owner and repository names are
// normalized to lowercase.
package ref

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

const (
	namePattern = `[A-Za-z0-9_.-]+`
	numberPart  = `([0-9]+)`
)

var (
	nameRE  = regexp.MustCompile(`^` + namePattern + `$`)
	shortRE = regexp.MustCompile(`^(` + namePattern + `)/(` + namePattern + `)#` + numberPart + `$`)
	issueRE = regexp.MustCompile(`^#` + numberPart + `$`)
	urlRE   = regexp.MustCompile(`^https?://(?:www\.)?github\.com/(` + namePattern + `)/(` + namePattern + `)/(pull|issues)/` + numberPart + `(?:[/?#].*)?$`)
)

// Repository identifies a GitHub repository. Owner and Repo are lowercase.
type Repository struct {
	Owner string
	Repo  string
}

// String returns the owner/repo form.
func (r Repository) String() string { return r.Owner + "/" + r.Repo }

// IsZero reports whether r is unset.
func (r Repository) IsZero() bool { return r.Owner == "" || r.Repo == "" }

// PR is a pull request reference.
type PR struct {
	Repository
	Number int
}

// Issue is an issue reference.
type Issue struct {
	Repository
	Number int
}

// ParseRepository parses an owner/repo reference.
func ParseRepository(s string) (Repository, error) {
	owner, repo, ok := strings.Cut(s, "/")
	if !ok || !validName(owner) || !validName(repo) {
		return Repository{}, fmt.Errorf("invalid repository %q: want owner/repo", s)
	}
	return Repository{Owner: strings.ToLower(owner), Repo: strings.ToLower(repo)}, nil
}

// ParsePR parses a pull request reference: a GitHub pull request URL or
// owner/repo#N. Anything after the URL path number is ignored.
func ParsePR(s string) (PR, error) {
	if m := urlRE.FindStringSubmatch(s); m != nil && m[3] == "pull" {
		return newPR(m[1], m[2], m[4], s)
	}
	if m := shortRE.FindStringSubmatch(s); m != nil {
		return newPR(m[1], m[2], m[3], s)
	}
	return PR{}, fmt.Errorf("invalid ref %q: want a GitHub pull request URL or owner/repo#N", s)
}

func newPR(owner, repo, number, raw string) (PR, error) {
	r, err := newRepository(owner, repo, raw)
	if err != nil {
		return PR{}, err
	}
	n, err := parseNumber(number, raw)
	if err != nil {
		return PR{}, err
	}
	return PR{Repository: r, Number: n}, nil
}

// ParseIssue parses an issue reference: owner/repo#N, #N or a GitHub issue URL.
// A #N reference uses fallback as its repository.
func ParseIssue(s string, fallback Repository) (Issue, error) {
	if m := urlRE.FindStringSubmatch(s); m != nil && m[3] == "issues" {
		return newIssue(m[1], m[2], m[4], s)
	}
	if m := shortRE.FindStringSubmatch(s); m != nil {
		return newIssue(m[1], m[2], m[3], s)
	}
	if m := issueRE.FindStringSubmatch(s); m != nil {
		number, err := parseNumber(m[1], s)
		if err != nil {
			return Issue{}, err
		}
		if fallback.IsZero() {
			return Issue{}, fmt.Errorf("invalid ref %q: no repository to resolve it against", s)
		}
		return Issue{Repository: fallback, Number: number}, nil
	}
	return Issue{}, fmt.Errorf("invalid ref %q: want owner/repo#N, #N or a GitHub issue URL", s)
}

func newIssue(owner, repo, number, raw string) (Issue, error) {
	r, err := newRepository(owner, repo, raw)
	if err != nil {
		return Issue{}, err
	}
	n, err := parseNumber(number, raw)
	if err != nil {
		return Issue{}, err
	}
	return Issue{Repository: r, Number: n}, nil
}

// newRepository normalizes a matched owner and repository. Names that would
// escape a directory when used as a path component are rejected.
func newRepository(owner, repo, raw string) (Repository, error) {
	if !validName(owner) || !validName(repo) {
		return Repository{}, fmt.Errorf("invalid ref %q: invalid owner or repository", raw)
	}
	return Repository{Owner: strings.ToLower(owner), Repo: strings.ToLower(repo)}, nil
}

func validName(s string) bool {
	if s == "." || s == ".." {
		return false
	}
	return nameRE.MatchString(s)
}

func parseNumber(s, raw string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("invalid ref %q: number must be a positive integer", raw)
	}
	return n, nil
}
