// Package main is the entrypoint for the github-metrics CLI application.
package main

import (
	"context"
	"log"
	"os"

	"github.com/urfave/cli/v2"

	"github.com/ar3s3ru/github-metrics/cmd/pr"
	"github.com/ar3s3ru/github-metrics/cmd/version"
)

func main() {
	app := &cli.App{ //nolint:exhaustruct // Other fields are unnecessary.
		Name:        "github-metrics",
		Usage:       "Extract various metrics from GitHub repositories",
		Description: "A CLI tool to analyze GitHub repositories and extract metrics such as time to merge for pull requests",
		Authors: []*cli.Author{
			{
				Name:  "ar3s3ru",
				Email: "ar3s3ru@users.noreply.github.com",
			},
		},
		Commands: []*cli.Command{
			version.Command,
			pr.Command,
		},
	}

	ctx := context.Background()
	if err := app.RunContext(ctx, os.Args); err != nil {
		log.Fatal(err)
	}
}
