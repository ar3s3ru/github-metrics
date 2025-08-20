package pr

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"

	"github.com/urfave/cli/v2"
	"golang.org/x/sync/errgroup"

	"github.com/ar3s3ru/github-metrics/internal/pr"
)

//nolint:exhaustruct // Other fields are unnecessary.
var summarizeCommand = &cli.Command{
	Name:   "summarize",
	Usage:  "Summarize pull request lead times into different time buckets",
	Action: runSummarize,
	Flags: []cli.Flag{
		&cli.BoolFlag{
			Name:  "per-quarter",
			Usage: "Aggregate metrics per quarter",
		},
		&cli.BoolFlag{
			Name:  "per-month",
			Usage: "Aggregate metrics per month",
		},
		&cli.BoolFlag{
			Name:  "per-year",
			Usage: "Aggregate metrics per year",
		},
	},
}

// runSummarize executes the pr aggregate command to analyze pull request data from stdin.
func runSummarize(ctx *cli.Context) error {
	//nolint:exhaustruct // Other fields are unnecessary.
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))
	summarizer := pr.Summarizer{Logger: logger}

	summaryRequest := parseSummaryInput(ctx)

	ch := make(chan pr.PullRequest)
	result := pr.Summary{} //nolint:exhaustruct // Initializer.

	group, _ := errgroup.WithContext(ctx.Context)

	group.Go(func() error { return readPullRequestsFromStdin(ch) })
	group.Go(func() error {
		var err error

		result, err = summarizer.Aggregate(summaryRequest, ch)

		return err
	})

	if err := group.Wait(); err != nil {
		return fmt.Errorf("runSummarize: failed to perform aggregation, %w", err)
	}

	return writeJSONToStdout(result)
}

func parseAggregationLevel(ctx *cli.Context) pr.AggregationLevel {
	level := pr.AggregationLevelTotal

	perQuarter := ctx.Bool("per-quarter")
	perMonth := ctx.Bool("per-month")
	perYear := ctx.Bool("per-year")

	switch {
	case perMonth:
		level = pr.AggregationLevelByMonth
	case perQuarter:
		level = pr.AggregationLevelByQuarter
	case perYear:
		level = pr.AggregationLevelByYear
	}

	return level
}

func parseSummaryInput(ctx *cli.Context) pr.SummaryRequest {
	return pr.SummaryRequest{
		Level:           parseAggregationLevel(ctx),
		IncludeMatching: false,
	}
}

func readPullRequestsFromStdin(out chan<- pr.PullRequest) error {
	defer close(out)

	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		var pullRequest pr.PullRequest
		if err := json.Unmarshal(scanner.Bytes(), &pullRequest); err != nil {
			return fmt.Errorf("readPullRequestsFromStdin: failed to unmarshal from json, %w", err)
		}

		out <- pullRequest
	}

	return nil
}

func writeJSONToStdout(v any) error {
	encoder := json.NewEncoder(os.Stdout)

	if err := encoder.Encode(v); err != nil {
		return fmt.Errorf("writeJSONToStdout: failed to encode to json, %w", err)
	}

	return nil
}
