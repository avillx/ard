SHELL := /bin/bash

.PHONY: help
help: ## Display this help text for Makefile
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z0-9_-]+:.*?##/ { printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)


.PHONY: lint
lint: ## Run all golangci-lint linters
	@golangci-lint run ./...


.PHONY: fix
fix: ## Run golangci-lint formatters
	@golangci-lint run --fix ./...

.PHONY: skill-lint
skill-lint: ## Format with ruff and lint with ty
	@echo "=> Running format and lint"
	@ruff format
	@ruff check ./skills
	@ty check ./skills
	@echo "=> Format and lints complete"

.PHONY: test
test: ## Run tests
	@go test ./...

.PHONY: build
build: ## Run build of ./cmd/agent
	@go build -ldflags="-s -w" -o ./build/ard ./cmd/agent/
