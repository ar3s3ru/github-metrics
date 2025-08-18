# GitHub Metrics CLI Makefile

# Version information
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
DATE ?= $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")

# Build information
LDFLAGS = -ldflags "-X github.com/ar3s3ru/github-metrics/cmd/version.Version=$(VERSION) -X github.com/ar3s3ru/github-metrics/cmd/version.Commit=$(COMMIT) -X github.com/ar3s3ru/github-metrics/cmd/version.Date=$(DATE)"

# Default target
.DEFAULT_GOAL := build

# Build the application
.PHONY: build
build:
	go build $(LDFLAGS) -o bin/github-metrics ./main.go

# Build for multiple platforms
.PHONY: build-all
build-all:
	GOOS=linux GOARCH=amd64 go build $(LDFLAGS) -o bin/github-metrics-linux-amd64 ./main.go
	GOOS=darwin GOARCH=amd64 go build $(LDFLAGS) -o bin/github-metrics-darwin-amd64 ./main.go
	GOOS=darwin GOARCH=arm64 go build $(LDFLAGS) -o bin/github-metrics-darwin-arm64 ./main.go
	GOOS=windows GOARCH=amd64 go build $(LDFLAGS) -o bin/github-metrics-windows-amd64.exe ./main.go

# Run the application
.PHONY: run
run:
	go run $(LDFLAGS) ./main.go

# Test the application
.PHONY: test
test:
	go test -v -race ./...

# Run linting
.PHONY: lint
lint:
	golangci-lint run

# Format code
.PHONY: fmt
fmt:
	go fmt ./...
	goimports -w .

# Clean build artifacts
.PHONY: clean
clean:
	rm -rf bin/

# Install the application
.PHONY: install
install:
	go install ./...

# Show help
.PHONY: help
help:
	@echo "Available targets:"
	@echo "  build      - Build the application"
	@echo "  build-all  - Build for multiple platforms"
	@echo "  run        - Run the application"
	@echo "  test       - Run tests"
	@echo "  lint       - Run linting"
	@echo "  fmt        - Format code"
	@echo "  clean      - Clean build artifacts"
	@echo "  install    - Install the application"
	@echo "  help       - Show this help"
