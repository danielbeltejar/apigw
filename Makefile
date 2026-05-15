.PHONY: build test test-race test-integration bench lint fmt vet ci podman-up podman-down podman-logs clean help

BINARY_NAME := apigw
DOCKERFILE := Dockerfile
COMPOSE_FILE := deploy/local/podman-compose.yaml
GO := go
PODMAN_COMPOSE := podman-compose

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'

build: ## Build the binary
	$(GO) build -ldflags="-w -s" -o bin/$(BINARY_NAME) ./cmd/gateway

test: ## Run unit tests
	$(GO) test ./... -v -count=1

test-race: ## Run unit tests with race detector
	$(GO) test ./... -race -count=1

test-integration: build podman-up ## Run integration tests against local Podman stack
	@echo "Waiting for services to be healthy..."
	@sleep 5
	$(GO) test ./tests/integration/... -v -count=1 || true
	$(MAKE) podman-down

bench: ## Run benchmarks
	$(GO) test -bench=. -benchmem -run=^$$ ./...

lint: ## Run golangci-lint
	which golangci-lint > /dev/null || (echo "Installing golangci-lint..." && go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest)
	$(shell go env GOPATH)/bin/golangci-lint run ./...

fmt: ## Format Go code
	gofmt -w .
	$(GO) run golang.org/x/tools/cmd/goimports@latest -w .

vet: ## Run go vet
	$(GO) vet ./...

ci: fmt vet lint test test-race ## Run full CI pipeline locally

podman-up: ## Start local Podman stack
	$(PODMAN_COMPOSE) -f $(COMPOSE_FILE) up --build -d

podman-down: ## Stop local Podman stack
	$(PODMAN_COMPOSE) -f $(COMPOSE_FILE) down -v

podman-logs: ## Tail logs from local Podman stack
	$(PODMAN_COMPOSE) -f $(COMPOSE_FILE) logs -f

clean: ## Remove build artifacts
	rm -rf bin/
	$(GO) clean -cache
