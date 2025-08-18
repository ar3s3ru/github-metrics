// Package version provides version information for the github-metrics CLI.
package version

import (
	"fmt"

	"github.com/urfave/cli/v2"
)

// These variables will be injected at build time.
var (
	Version = "dev"
	Commit  = "unknown"
	Date    = "unknown"
)

// Command is the version subcommand definition.
//
//nolint:exhaustruct // Other fields are unnecessary.
var Command = &cli.Command{
	Name:   "version",
	Usage:  "Display version information",
	Action: run,
}

// run executes the version command.
func run(_ *cli.Context) error {
	fmt.Printf("github-metrics version %s\n", Version)
	fmt.Printf("Commit: %s\n", Commit)
	fmt.Printf("Built: %s\n", Date)

	return nil
}
