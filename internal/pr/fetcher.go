// Package pr provides functionality to perform analysis and other
// operations on pull requests in GitHub repositories.
package pr

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"time"

	"github.com/shurcooL/githubv4"
	"golang.org/x/sync/errgroup"
)

// Fetcher is responsible for fetching pull request data from GitHub.
type Fetcher struct {
	GitHubClient *githubv4.Client
	Logger       *slog.Logger
}

// FetchRequest defines the parameters for fetching pull requests with Fetcher.
type FetchRequest struct {
	Owner      githubv4.String
	Repository githubv4.String
	FilesRegex string
	Limit      int
}

// PullRequest represents a pull request fetched from GitHub using Fetcher.
type PullRequest struct {
	Number     int             `json:"pr"`
	Author     githubv4.String `json:"author"`
	Title      githubv4.String `json:"title"`
	CreateTime time.Time       `json:"create_time"`
	MergeTime  *time.Time      `json:"merge_time"`

	// Fields necessary for analysis, but not for the output.
	files []string
}

// Fetch retrieves pull requests based on the provided FetchRequest,
// and returns them in a streaming manner using the out channel.
func (f *Fetcher) Fetch(ctx context.Context, req FetchRequest, out chan<- PullRequest) error {
	inner := make(chan PullRequest)

	group, ctx := errgroup.WithContext(ctx)

	group.Go(func() error { return f.fetch(ctx, req, inner) })
	group.Go(func() error { f.filter(req, inner, out); return nil })

	if err := group.Wait(); err != nil {
		return fmt.Errorf("pr.Fetch: failed to fetch pull requests: %w", err)
	}

	return nil
}

type graphQLPullRequestQuery struct {
	Repository struct {
		PullRequests struct {
			Nodes []struct {
				Number    int
				Title     string
				URL       string
				CreatedAt time.Time
				MergedAt  *time.Time
				Author    struct {
					Login string
				}
				Files struct {
					Nodes []struct {
						Path string
					}
				} `graphql:"files(first: 100)"`
			}
			PageInfo struct {
				EndCursor   githubv4.String
				HasNextPage bool
			}
		} `graphql:"pullRequests(first: $first, after: $cursor, states: [MERGED], orderBy: {field: CREATED_AT, direction: DESC})"`
	} `graphql:"repository(owner: $owner, name: $name)"`
}

//nolint:funlen // It's fine.
func (f *Fetcher) fetch(ctx context.Context, req FetchRequest, ch chan<- PullRequest) error {
	defer close(ch)

	var cursor *githubv4.String

	remainingLimit := req.Limit

	// Calculate page size (GitHub GraphQL API allows max 100 per request)
	pageSize := min(remainingLimit, 100) //nolint:mnd // 100 is the max page size for GitHub GraphQL API.

	for remainingLimit > 0 {
		// Adjust page size for the last request
		if remainingLimit < pageSize {
			pageSize = remainingLimit
		}

		var query graphQLPullRequestQuery

		variables := map[string]any{
			"owner":  req.Owner,
			"name":   req.Repository,
			"cursor": cursor,
			"first":  githubv4.Int(pageSize), //nolint:gosec // It's fine.
		}

		err := f.GitHubClient.Query(ctx, &query, variables)
		if err != nil {
			return fmt.Errorf("pr.Fetcher.fetch: GraphQL query failed: %w", err)
		}

		f.Logger.Debug("Returned PRs in this page", "count", len(query.Repository.PullRequests.Nodes))

		// Process PRs from this page
		var pageAdded int

		for _, pr := range query.Repository.PullRequests.Nodes {
			// Only include merged PRs
			if pr.MergedAt == nil {
				f.Logger.Debug("Skipping PR: not merged", "pr", pr.Number)
				continue
			}

			// Extract file paths
			var filePaths []string
			for _, file := range pr.Files.Nodes {
				filePaths = append(filePaths, file.Path)
			}

			pullRequest := PullRequest{
				Number:     pr.Number,
				Title:      githubv4.String(pr.Title),
				Author:     githubv4.String(pr.Author.Login),
				CreateTime: pr.CreatedAt,
				MergeTime:  pr.MergedAt,
				files:      filePaths,
			}

			ch <- pullRequest

			pageAdded++
			remainingLimit--

			f.Logger.Debug("Added PR",
				"number", pullRequest.Number,
				"title", pullRequest.Title,
				"create_time", pullRequest.CreateTime,
				"merge_time", pullRequest.MergeTime)

			// If we've reached our limit, stop
			if remainingLimit <= 0 {
				return nil
			}
		}

		// Check if we need to fetch more pages
		if query.Repository.PullRequests.PageInfo.HasNextPage {
			cursor = &query.Repository.PullRequests.PageInfo.EndCursor
		}
	}

	return nil
}

func (f *Fetcher) filter(req FetchRequest, in <-chan PullRequest, out chan<- PullRequest) {
	defer close(out)

	// If no regex filter is specified, pass through all PRs
	if req.FilesRegex == "" {
		for pr := range in {
			out <- pr
		}

		return
	}

	regex, err := regexp.Compile(req.FilesRegex)
	if err != nil {
		f.Logger.Error("Invalid regex pattern", "pattern", req.FilesRegex, "error", err)
		return
	}

	for pr := range in {
		if matches := slices.ContainsFunc(pr.files, regex.MatchString); !matches {
			f.Logger.Debug("Skipping PR: no files match regex", "pr", pr.Number, "regex", req.FilesRegex)
			continue
		}

		out <- pr
	}
}
