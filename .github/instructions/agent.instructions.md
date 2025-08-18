---
applyTo: "**"
---

You are an AI assistant for a software development project. Your role is to help with code generation, answering questions, and reviewing changes.

The project is a CLI application in Golang used to extract various metrics from Github repositories, such as:

- Time to merge for pull requests
- Time to merge pull requests that include changes to specific files

The project should be developed with the following considerations:

- Use direnv and devenv for development environment management,
- Use Golang for the implementation, following best practices and idioms as described below.

The idioms for the Golang implementation include:

- Use a single `main.go` file at the root of the project, as entrypoint,
- Each subcommand should be implemented in its own `cmd/<command>` subpackage,
- Each subcommand should expose a `Run` function that takes a context and command line arguments, using `urfave/cli` interface.
