package github

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/ernilambar/hutch/internal/exit"
	"github.com/ernilambar/hutch/internal/run"
)

// PageInfo is a GraphQL connection's pagination state.
type PageInfo struct {
	HasNextPage bool `json:"hasNextPage"`
}

// ThreadComment is one comment in a review thread.
type ThreadComment struct {
	Author    User   `json:"author"`
	Body      string `json:"body"`
	CreatedAt string `json:"createdAt"`
}

// ThreadComments is the comment connection of a review thread.
type ThreadComments struct {
	PageInfo PageInfo        `json:"pageInfo"`
	Nodes    []ThreadComment `json:"nodes"`
}

// Thread is an inline review thread.
type Thread struct {
	IsResolved   bool           `json:"isResolved"`
	IsOutdated   bool           `json:"isOutdated"`
	Path         string         `json:"path"`
	Line         *int           `json:"line"`
	OriginalLine *int           `json:"originalLine"`
	Comments     ThreadComments `json:"comments"`
}

// Discussion is the prior conversation on a pull request.
type Discussion struct {
	Comments  []Comment
	Reviews   []Review
	Threads   []Thread
	Truncated bool
}

type reviewThreadsData struct {
	Data struct {
		Repository struct {
			PullRequest struct {
				ReviewThreads struct {
					PageInfo PageInfo `json:"pageInfo"`
					Nodes    []Thread `json:"nodes"`
				} `json:"reviewThreads"`
			} `json:"pullRequest"`
		} `json:"repository"`
	} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

// Discussion fetches conversation comments, reviews and the first page of
// inline review threads.
func (c *Client) Discussion(ctx context.Context, number int) (Discussion, error) {
	args := []string{"pr", "view", strconv.Itoa(number), "--repo", c.Repo.String(), "--json", "comments,reviews"}
	result, err := c.Runner.Run(ctx, c.Dir, "gh", args...)
	if err != nil {
		return Discussion{}, err
	}
	if result.ExitCode != 0 {
		return Discussion{}, run.Fail("gh", args, result)
	}
	var payload struct {
		Comments []Comment `json:"comments"`
		Reviews  []Review  `json:"reviews"`
	}
	if err := json.Unmarshal(result.Stdout, &payload); err != nil {
		return Discussion{}, exit.Errorf(exit.Failure, "gh pr view %s#%d: %v", c.Repo, number, err)
	}

	threads, truncated, err := c.threads(ctx, number)
	if err != nil {
		return Discussion{}, err
	}
	return Discussion{
		Comments:  payload.Comments,
		Reviews:   payload.Reviews,
		Threads:   threads,
		Truncated: truncated,
	}, nil
}

// threadsQuery is the GraphQL query for the first page of review threads.
func (c *Client) threadsQuery(number int) string {
	return fmt.Sprintf(`query {
  repository(owner: %q, name: %q) {
    pullRequest(number: %d) {
      reviewThreads(first: 100) {
        pageInfo { hasNextPage }
        nodes {
          isResolved
          isOutdated
          path
          line
          originalLine
          comments(first: 100) {
            pageInfo { hasNextPage }
            nodes { author { login } body createdAt }
          }
        }
      }
    }
  }
}`, c.Repo.Owner, c.Repo.Repo, number)
}

// threads fetches the first page of review threads and reports whether either
// connection was truncated.
func (c *Client) threads(ctx context.Context, number int) ([]Thread, bool, error) {
	query := c.threadsQuery(number)
	args := []string{"api", "graphql", "-f", "query=" + query}
	result, err := c.Runner.Run(ctx, c.Dir, "gh", args...)
	if err != nil {
		return nil, false, err
	}
	if result.ExitCode != 0 {
		return nil, false, run.Fail("gh", args, result)
	}

	var response reviewThreadsData
	if err := json.Unmarshal(result.Stdout, &response); err != nil {
		return nil, false, exit.Errorf(exit.Failure, "gh api graphql %s#%d: %v", c.Repo, number, err)
	}
	if len(response.Errors) > 0 {
		messages := make([]string, len(response.Errors))
		for i, responseErr := range response.Errors {
			messages[i] = responseErr.Message
		}
		return nil, false, exit.Errorf(exit.Failure, "gh api graphql %s#%d: %s", c.Repo, number, strings.Join(messages, "; "))
	}

	threads := response.Data.Repository.PullRequest.ReviewThreads
	truncated := threads.PageInfo.HasNextPage
	for _, thread := range threads.Nodes {
		if thread.Comments.PageInfo.HasNextPage {
			truncated = true
			break
		}
	}
	return threads.Nodes, truncated, nil
}
