// Package pr provides the pull request metrics analysis command.
package pr

import (
	"time"

	"github.com/urfave/cli/v2"
)

// Command is the pr subcommand definition.
//
//nolint:exhaustruct // Other fields are unnecessary.
var Command = &cli.Command{
	Name:    "pr",
	Aliases: []string{"pull-request"},
	Usage:   "Expose different functionalities for Pull Request analysis",
	Subcommands: []*cli.Command{
		fetchCommand,
		summarizeCommand,
	},
}

// PRMetric represents a pull request with its timing metrics.
//
//nolint:revive // This is deprecated.
type PRMetric struct {
	Number    int
	Title     string
	Author    string
	CreatedAt time.Time
	MergedAt  *time.Time
	URL       string
	Files     []string
}
