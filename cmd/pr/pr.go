// Package pr provides the pull request metrics analysis command.
package pr

import (
	"context"
	"fmt"
	"math"
	"os"
	"regexp"
	"sort"
	"time"

	"github.com/shurcooL/githubv4"
	"github.com/urfave/cli/v2"
	"golang.org/x/oauth2"
)

// Command is the pr subcommand definition.
//
//nolint:exhaustruct // Other fields are unnecessary.
var Command = &cli.Command{
	Name:    "pr",
	Aliases: []string{"pull-request"},
	Usage:   "Analyze pull request metrics",
	Action:  run,
	Flags: []cli.Flag{
		&cli.StringFlag{
			Name:     "owner",
			Aliases:  []string{"o"},
			Usage:    "GitHub repository owner",
			Required: true,
		},
		&cli.StringFlag{
			Name:     "repo",
			Aliases:  []string{"r"},
			Usage:    "GitHub repository name",
			Required: true,
		},
		&cli.StringFlag{
			Name:    "token",
			Aliases: []string{"t"},
			Usage:   "GitHub personal access token",
			EnvVars: []string{"GITHUB_TOKEN"},
		},
		&cli.StringSliceFlag{
			Name:    "files-regex",
			Aliases: []string{"f"},
			Usage:   "Filter PRs that include changes to files matching these regex patterns (can be used multiple times)",
		},
		&cli.StringFlag{
			Name:  "since",
			Usage: "Analyze PRs since this date (RFC3339 format, e.g., 2023-01-01T00:00:00Z)",
		},
		&cli.StringFlag{
			Name:  "until",
			Usage: "Analyze PRs until this date (RFC3339 format, e.g., 2023-12-31T23:59:59Z)",
		},
		&cli.IntFlag{
			Name:  "limit",
			Usage: "Maximum number of pull requests to fetch (default: 100, max: 1000)",
			Value: 100,
		},
	},
}

// PRMetric represents a pull request with its timing metrics.
type PRMetric struct {
	Number     int
	Title      string
	Author     string
	CreatedAt  time.Time
	MergedAt   *time.Time
	URL        string
	Files      []string
}

// GraphQL query structures
type pullRequestQuery struct {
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

// run executes the pr command to analyze pull request metrics.
func run(ctx *cli.Context) error {
	owner := ctx.String("owner")
	repo := ctx.String("repo")
	token := ctx.String("token")
	fileRegexes := ctx.StringSlice("files-regex")
	since := ctx.String("since")
	until := ctx.String("until")
	limit := ctx.Int("limit")

	if token == "" {
		return fmt.Errorf("GitHub token is required. Set GITHUB_TOKEN environment variable or use --token flag")
	}

	// Validate limit
	if limit <= 0 || limit > 1000 {
		return fmt.Errorf("limit must be between 1 and 1000")
	}

	// Parse time filters
	var sinceTime, untilTime *time.Time
	if since != "" {
		t, err := time.Parse(time.RFC3339, since)
		if err != nil {
			return fmt.Errorf("invalid since date format: %w", err)
		}
		sinceTime = &t
	}

	if until != "" {
		t, err := time.Parse(time.RFC3339, until)
		if err != nil {
			return fmt.Errorf("invalid until date format: %w", err)
		}
		untilTime = &t
	}

	// Create GitHub client
	client := createGitHubClient(token)

	// Fetch pull requests with server-side filtering
	prs, err := fetchPullRequests(context.Background(), client, owner, repo, sinceTime, untilTime, limit)
	if err != nil {
		return fmt.Errorf("failed to fetch pull requests: %w", err)
	}

	fmt.Fprintf(os.Stderr, "Fetched %d PRs from API\n", len(prs))

	// Filter by file patterns if specified
	if len(fileRegexes) > 0 {
		originalCount := len(prs)
		prs = filterPRsByFileRegex(prs, fileRegexes)
		fmt.Fprintf(os.Stderr, "After file filtering: %d PRs (from %d)\n", len(prs), originalCount)
	}

	if len(prs) == 0 {
		fmt.Fprintf(os.Stderr, "No PRs found matching criteria\n")
		return nil
	}

	// Sort by creation time
	sort.Slice(prs, func(i, j int) bool {
		return prs[i].CreatedAt.Before(prs[j].CreatedAt)
	})

	// Calculate time differences and statistics
	var diffs []time.Duration
	for _, pr := range prs {
		if pr.MergedAt != nil {
			diff := pr.MergedAt.Sub(pr.CreatedAt)
			diffs = append(diffs, diff)
		}
	}

	// Output analysis
	fmt.Println("Analysis completed:")
	if len(diffs) > 0 {
		stats := calculateStatistics(diffs)
		fmt.Println("Diff metrics:")
		fmt.Printf("Average: %s\n", stats.Average)
		fmt.Printf("Max: %s\n", stats.Max)
		fmt.Printf("Min: %s\n", stats.Min)
		fmt.Printf("p75: %s\n", stats.P75)
		fmt.Printf("p95: %s\n", stats.P95)
	} else {
		fmt.Println("Diff metrics: No merged PRs to calculate statistics")
	}

	fmt.Println()
	fmt.Println("Entries:")
	// Output in the specified format: <create-time> <merge-time> [<pr-number>] <author-username>: <title>
	for _, pr := range prs {
		createdStr := pr.CreatedAt.Format("2006-01-02T15:04:05Z")
		mergedStr := "N/A"
		if pr.MergedAt != nil {
			mergedStr = pr.MergedAt.Format("2006-01-02T15:04:05Z")
		}

		fmt.Printf("%s %s [#%d] %s: %s\n",
			createdStr, mergedStr, pr.Number, pr.Author, pr.Title)
	}

	return nil
}

// createGitHubClient creates an authenticated GitHub GraphQL client.
func createGitHubClient(token string) *githubv4.Client {
	src := oauth2.StaticTokenSource(
		&oauth2.Token{AccessToken: token},
	)
	httpClient := oauth2.NewClient(context.Background(), src)
	return githubv4.NewClient(httpClient)
}

// fetchPullRequests fetches merged pull requests from the repository with server-side filtering.
func fetchPullRequests(ctx context.Context, client *githubv4.Client, owner, repo string, since, until *time.Time, limit int) ([]PRMetric, error) {
	var allPRs []PRMetric
	var cursor *githubv4.String
	remainingLimit := limit

	// Calculate page size (GitHub GraphQL API allows max 100 per request)
	pageSize := 100
	if remainingLimit < pageSize {
		pageSize = remainingLimit
	}

	for remainingLimit > 0 {
		// Adjust page size for the last request
		if remainingLimit < pageSize {
			pageSize = remainingLimit
		}

		var query pullRequestQuery
		variables := map[string]interface{}{
			"owner":  githubv4.String(owner),
			"name":   githubv4.String(repo),
			"cursor": cursor,
			"first":  githubv4.Int(pageSize),
		}

		err := client.Query(ctx, &query, variables)
		if err != nil {
			return nil, fmt.Errorf("GraphQL query failed: %w", err)
		}

		fmt.Fprintf(os.Stderr, "API returned %d PRs in this page\n", len(query.Repository.PullRequests.Nodes))

		// Process PRs from this page
		pageAdded := 0
		for _, pr := range query.Repository.PullRequests.Nodes {
			// Only include merged PRs
			if pr.MergedAt == nil {
				fmt.Fprintf(os.Stderr, "Skipping PR #%d (not merged)\n", pr.Number)
				continue
			}

			// Apply time filters - since we're ordering by creation date DESC,
			// we can use this for efficient early termination
			if since != nil && pr.CreatedAt.Before(*since) {
				// All subsequent PRs will be older, so we can stop here
				fmt.Fprintf(os.Stderr, "Stopping at PR #%d (created %s, before since %s)\n",
					pr.Number, pr.CreatedAt.Format(time.RFC3339), since.Format(time.RFC3339))
				return allPRs, nil
			}

			if until != nil && pr.CreatedAt.After(*until) {
				// Skip this PR but continue checking others
				fmt.Fprintf(os.Stderr, "Skipping PR #%d (created %s, after until %s)\n",
					pr.Number, pr.CreatedAt.Format(time.RFC3339), until.Format(time.RFC3339))
				continue
			}

			// Extract file paths
			var filePaths []string
			for _, file := range pr.Files.Nodes {
				filePaths = append(filePaths, file.Path)
			}

			metric := PRMetric{
				Number:    pr.Number,
				Title:     pr.Title,
				Author:    pr.Author.Login,
				CreatedAt: pr.CreatedAt,
				MergedAt:  pr.MergedAt,
				URL:       pr.URL,
				Files:     filePaths,
			}

			allPRs = append(allPRs, metric)
			pageAdded++
			remainingLimit--

			fmt.Fprintf(os.Stderr, "Added PR #%d: %s (created: %s, merged: %s)\n",
				pr.Number, pr.Title, pr.CreatedAt.Format(time.RFC3339),
				func() string {
					if pr.MergedAt != nil {
						return pr.MergedAt.Format(time.RFC3339)
					}
					return "nil"
				}())

			// If we've reached our limit, stop
			if remainingLimit <= 0 {
				return allPRs, nil
			}
		}

		// If we didn't add any PRs from this page due to time filtering,
		// and we have a 'since' filter, we can stop early
		if pageAdded == 0 && since != nil {
			break
		}

		// Check if we need to fetch more pages
		if !query.Repository.PullRequests.PageInfo.HasNextPage {
			break
		}
		cursor = &query.Repository.PullRequests.PageInfo.EndCursor
	}

	return allPRs, nil
}

// filterPRsByFileRegex filters PRs that include changes to files matching the given regex patterns.
func filterPRsByFileRegex(prs []PRMetric, patterns []string) []PRMetric {
	var filtered []PRMetric

	// Compile regex patterns once
	var regexes []*regexp.Regexp
	for _, pattern := range patterns {
		regex, err := regexp.Compile(pattern)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: invalid regex pattern '%s': %v\n", pattern, err)
			continue
		}
		regexes = append(regexes, regex)
	}

	if len(regexes) == 0 {
		fmt.Fprintf(os.Stderr, "Warning: no valid regex patterns found\n")
		return prs // Return all PRs if no valid patterns
	}

	for _, pr := range prs {
		if matchesAnyRegex(pr.Files, regexes) {
			filtered = append(filtered, pr)
		}
	}

	return filtered
}

// matchesAnyRegex checks if any file in the PR matches any of the given regex patterns.
func matchesAnyRegex(files []string, regexes []*regexp.Regexp) bool {
	for _, file := range files {
		for _, regex := range regexes {
			if regex.MatchString(file) {
				return true
			}
		}
	}
	return false
}

// DiffStatistics holds statistical information about PR time differences.
type DiffStatistics struct {
	Average time.Duration
	Max     time.Duration
	Min     time.Duration
	P75     time.Duration
	P95     time.Duration
}

// calculateStatistics computes various statistics for a slice of time durations.
func calculateStatistics(diffs []time.Duration) DiffStatistics {
	if len(diffs) == 0 {
		return DiffStatistics{}
	}

	// Sort durations for percentile calculations
	sortedDiffs := make([]time.Duration, len(diffs))
	copy(sortedDiffs, diffs)
	sort.Slice(sortedDiffs, func(i, j int) bool {
		return sortedDiffs[i] < sortedDiffs[j]
	})

	// Calculate min and max
	min := sortedDiffs[0]
	max := sortedDiffs[len(sortedDiffs)-1]

	// Calculate average
	var total time.Duration
	for _, diff := range diffs {
		total += diff
	}
	average := total / time.Duration(len(diffs))

	// Calculate 75th percentile
	p75Index := int(math.Ceil(float64(len(sortedDiffs)) * 0.75)) - 1
	if p75Index < 0 {
		p75Index = 0
	}
	if p75Index >= len(sortedDiffs) {
		p75Index = len(sortedDiffs) - 1
	}
	p75 := sortedDiffs[p75Index]

	// Calculate 95th percentile
	p95Index := int(math.Ceil(float64(len(sortedDiffs)) * 0.95)) - 1
	if p95Index < 0 {
		p95Index = 0
	}
	if p95Index >= len(sortedDiffs) {
		p95Index = len(sortedDiffs) - 1
	}
	p95 := sortedDiffs[p95Index]

	return DiffStatistics{
		Average: average,
		Max:     max,
		Min:     min,
		P75:     p75,
		P95:     p95,
	}
}
