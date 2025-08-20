package pr

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"

	"github.com/hashicorp/go-multierror"
	"github.com/shurcooL/githubv4"
	"github.com/urfave/cli/v2"
	"golang.org/x/oauth2"
	"golang.org/x/sync/errgroup"

	"github.com/ar3s3ru/github-metrics/internal/pr"
)

//nolint:exhaustruct // Other fields are unnecessary.
var fetchCommand = &cli.Command{
	Name:   "fetch",
	Usage:  "Fetch pull request data from GitHub API",
	Action: runFetch,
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
		&cli.StringFlag{
			Name:    "files-regex",
			Aliases: []string{"f"},
			Usage:   "Filter PRs that include changes to files matching this regex pattern",
		},
		&cli.IntFlag{
			Name:  "limit",
			Usage: "Maximum number of pull requests to fetch (default: 100, max: 1000)",
			Value: 1000, //nolint:mnd // 1000 is the maximum limit for fetching PRs.
		},
	},
}

// runFetch executes the pr fetch command to retrieve pull request data from GitHub.
func runFetch(ctx *cli.Context) error {
	fetchRequest, token, err := parseFetchInput(ctx)
	if err != nil {
		return err
	}

	//nolint:exhaustruct // Other fields are unnecessary.
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))
	client := createGitHubClient(token)

	fetcher := pr.Fetcher{
		GitHubClient: client,
		Logger:       logger,
	}

	out := make(chan pr.PullRequest)

	group, cctx := errgroup.WithContext(ctx.Context)
	group.Go(func() error { return fetcher.Fetch(cctx, fetchRequest, out) })
	group.Go(func() error { return writePullRequestsToStdout(out) })

	return group.Wait()
}

// parseFetchInput parses the command line flags into a FetchRequest and
// a GitHub token, returning all the errors encountered if any.
func parseFetchInput(ctx *cli.Context) (pr.FetchRequest, string, error) {
	var result error

	owner := ctx.String("owner")
	repo := ctx.String("repo")
	token := ctx.String("token")
	limit := ctx.Int("limit")
	filesRegex := ctx.String("files-regex")

	// Validate required fields
	if owner == "" {
		result = multierror.Append(result, fmt.Errorf("fetch: owner is required"))
	}

	if repo == "" {
		result = multierror.Append(result, fmt.Errorf("fetch: repository name is required"))
	}

	if token == "" {
		result = multierror.Append(result, fmt.Errorf("fetch: GitHub token is required. Set GITHUB_TOKEN environment variable or use --token flag"))
	}

	// Validate limit
	if limit <= 0 || limit > 10000 {
		result = multierror.Append(result, fmt.Errorf("fetch: limit must be between 1 and 10000"))
	}

	if result != nil {
		return pr.FetchRequest{}, "", result
	}

	fetchRequest := pr.FetchRequest{
		Owner:      githubv4.String(owner),
		Repository: githubv4.String(repo),
		FilesRegex: filesRegex,
		Limit:      limit,
	}

	return fetchRequest, token, nil
}

// createGitHubClient creates an authenticated GitHub GraphQL client.
func createGitHubClient(token string) *githubv4.Client {
	//nolint:exhaustruct // Other fields are unnecessary.
	src := oauth2.StaticTokenSource(&oauth2.Token{AccessToken: token})
	httpClient := oauth2.NewClient(context.Background(), src)

	return githubv4.NewClient(httpClient)
}

func writePullRequestsToStdout(ch <-chan pr.PullRequest) error {
	encoder := json.NewEncoder(os.Stdout)

	for pr := range ch {
		if err := encoder.Encode(pr); err != nil {
			return fmt.Errorf("writeToStdout: failed to encode pull request: %w", err)
		}
	}

	return nil
}
