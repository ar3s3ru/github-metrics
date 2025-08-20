package pr

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/urfave/cli/v2"
	"golang.org/x/sync/errgroup"

	"github.com/ar3s3ru/github-metrics/internal/pr"
)

//nolint:exhaustruct // Other fields are unnecessary.
var sumCommand = &cli.Command{
	Name:   "sum",
	Usage:  "Sums alll pull request lead times into different time buckets",
	Action: runSum,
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

// runSum executes the pr aggregate command to analyze pull request data from stdin.
func runSum(ctx *cli.Context) error {
	//nolint:exhaustruct // Other fields are unnecessary.
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))
	summer := pr.Summer{Logger: logger}

	sumRequest := parseSumInput(ctx)

	ch := make(chan pr.PullRequest)
	result := pr.Sum{} //nolint:exhaustruct // Initializer.

	group, _ := errgroup.WithContext(ctx.Context)

	group.Go(func() error { return readPullRequestsFromStdin(ch) })
	group.Go(func() error {
		var err error

		result, err = summer.Sum(sumRequest, ch)

		return err
	})

	if err := group.Wait(); err != nil {
		return fmt.Errorf("runSummarize: failed to perform aggregation, %w", err)
	}

	return writeJSONToStdout(result)
}

func parseSumInput(ctx *cli.Context) pr.SumRequest {
	return pr.SumRequest{
		Level:           parseAggregationLevel(ctx),
		IncludeMatching: false,
	}
}
