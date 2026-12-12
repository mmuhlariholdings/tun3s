# tun3s build targets. Run `make help` for the list.

BIN       := bin/tun3s
VERSION   ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT    ?= $(shell git rev-parse HEAD 2>/dev/null)
DATE      ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS   := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)
PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64

.PHONY: help build test cover lint fmt golden-update fixtures run demo build-all clean

help: ## Show this help
	@grep -E '^[a-z-]+:.*##' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-14s %s\n", $$1, $$2}'

build: ## Build bin/tun3s
	go build -trimpath -ldflags '$(LDFLAGS)' -o $(BIN) ./cmd/tun3s

test: ## Run all tests
	go test ./...

cover: ## Run tests with the race detector and print total coverage
	go test -race -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -1

lint: ## Run golangci-lint (includes the gofumpt check)
	golangci-lint run ./...

fmt: ## Format code with gofumpt
	golangci-lint fmt ./...

golden-update: ## Rewrite TUI golden snapshots after an intended UI change
	go test ./internal/tui/... -update

fixtures: ## Regenerate synthetic fixtures (tools/fixturegen arrives in M1)
	@if [ -d tools/fixturegen ]; then go run ./tools/fixturegen; else echo "fixturegen arrives in M1"; fi

run: build ## Build and run tun3s
	./$(BIN)

demo: build ## Build and run the UI demo with sample data
	./$(BIN) demo

build-all: ## Cross-compile for macOS and Linux (ADR-0016)
	@for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; out=dist/tun3s-$$os-$$arch; \
		echo "building $$out"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags '$(LDFLAGS)' -o $$out ./cmd/tun3s || exit 1; \
	done

clean: ## Remove build output
	rm -rf bin dist coverage.out
