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
var aggregateCommand = &cli.Command{
	Name:   "aggregate",
	Usage:  "Aggregate pull request metrics from stdin",
	Action: runAggregate,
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

// runAggregate executes the pr aggregate command to analyze pull request data from stdin.
//
//nolint:funlen // It's fine.
func runAggregate(ctx *cli.Context) error {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))
	aggregator := pr.Aggregator{Logger: logger}

	aggregateRequest := parseAggregateInput(ctx)

	ch := make(chan pr.PullRequest)
	result := pr.Aggregation{}

	group, _ := errgroup.WithContext(ctx.Context)

	group.Go(func() error { return readPullRequestsFromStdin(ch) })
	group.Go(func() error {
		var err error
		result, err = aggregator.Aggregate(aggregateRequest, ch)

		return err
	})

	if err := group.Wait(); err != nil {
		return fmt.Errorf("runAggregate: failed to perform aggregation, %w", err)
	}

	return writeAggregationToStdout(result)
}

func parseAggregateInput(ctx *cli.Context) pr.AggregationRequest {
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

	return pr.AggregationRequest{
		AggregationLevel: level,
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

func writeAggregationToStdout(result pr.Aggregation) error {
	encoder := json.NewEncoder(os.Stdout)

	if err := encoder.Encode(result); err != nil {
		return fmt.Errorf("writeAggregationToStdout: failed to encode to json, %w", err)
	}

	return nil
}
