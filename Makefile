# PURPOSE: Build, test, and lint targets for go-midi-keyboard (c100midi).
# PURPOSE: Targets follow service-noun-action naming; everything builds with CGO_ENABLED=0.

GO        ?= go
BUILD_DIR := build
BINARY    := $(BUILD_DIR)/c100midi
export CGO_ENABLED := 0

.DEFAULT_GOAL := help

.PHONY: help
help: ## Show this help
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z0-9_-]+:.*?## / {printf "  %-22s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

.PHONY: go-code-vet
go-code-vet: ## Run go vet
	@echo "vetting..."
	@$(GO) vet ./...

.PHONY: go-code-lint
go-code-lint: ## Run golangci-lint
	@echo "linting..."
	@golangci-lint run ./...

.PHONY: go-tests-run
go-tests-run: ## Run all unit tests (no hardware needed)
	@echo "testing..."
	@$(GO) test ./...

.PHONY: go-binaries-build
go-binaries-build: go-code-vet go-code-lint go-tests-run ## Build c100midi into build/
	@echo "building $(BINARY)..."
	@mkdir -p $(BUILD_DIR)
	@$(GO) build -o $(BINARY) ./cmd/c100midi

.PHONY: go-modules-tidy
go-modules-tidy: ## Tidy go.mod and go.sum
	@$(GO) mod tidy

.PHONY: go-modules-check
go-modules-check: ## List dependency updates available
	@$(GO) list -m -u all
