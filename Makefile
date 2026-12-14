# tun3s build targets. Run `make help` for the list.

GO        ?= go
BIN       := bin/tun3s
VERSION   ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT    ?= $(shell git rev-parse HEAD 2>/dev/null)
DATE      ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS   := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)
PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64

.PHONY: help doctor check-go build test cover lint fmt golden-update fixtures run demo demo-gif build-all dist clean

help: ## Show this help
	@grep -E '^[a-z-]+:.*##' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-14s %s\n", $$1, $$2}'

doctor: ## Check the tools needed to build, test and lint
	@ok=1; \
	for t in $(GO) git make golangci-lint; do \
		if command -v $$t >/dev/null 2>&1; then \
			case $$t in \
				$(GO)) v=$$($(GO) env GOVERSION);; \
				golangci-lint) v=$$(golangci-lint version --short 2>/dev/null || golangci-lint --version | head -1);; \
				*) v=$$($$t --version | head -1);; \
			esac; \
			printf "  ok       %-14s %s\n" $$t "$$v"; \
		else \
			printf "  missing  %-14s see the Prerequisites section of README.md\n" $$t; \
			[ $$t = golangci-lint ] || ok=0; \
		fi; \
	done; \
	if [ $$ok = 1 ]; then echo "Ready to build. golangci-lint is only needed for make lint."; else echo "Install the missing tools first."; exit 1; fi

check-go:
	@command -v $(GO) >/dev/null 2>&1 || { \
		echo "Go is not installed or not on your PATH."; \
		echo "tun3s needs Go 1.24.5 or later: see the Prerequisites section of README.md,"; \
		echo "then run 'make doctor' to check your setup."; \
		exit 1; }

build: check-go ## Build bin/tun3s
	$(GO) build -trimpath -ldflags '$(LDFLAGS)' -o $(BIN) ./cmd/tun3s

test: check-go ## Run all tests
	$(GO) test ./...

cover: check-go ## Run tests with the race detector and print total coverage
	$(GO) test -race -coverprofile=coverage.out ./...
	$(GO) tool cover -func=coverage.out | tail -1

lint: ## Run golangci-lint (includes the gofumpt check)
	@command -v golangci-lint >/dev/null 2>&1 || { echo "golangci-lint is not installed: see the Prerequisites section of README.md."; exit 1; }
	golangci-lint run ./...

fmt: ## Format code with gofumpt
	golangci-lint fmt ./...

golden-update: check-go ## Rewrite TUI golden snapshots after an intended UI change
	$(GO) test ./internal/tui/... -update

fixtures: check-go ## Regenerate the synthetic fixtures and the training car
	$(GO) run ./tools/fixturegen -out testdata/fixtures -training training/car

run: build ## Build and run tun3s
	./$(BIN)

demo: build ## Build and run the UI demo with sample data
	./$(BIN) demo

demo-gif: build ## Render docs/demo.gif from docs/demo.tape (needs vhs, ttyd and ffmpeg)
	@command -v vhs >/dev/null 2>&1 || { echo "vhs is not installed: see https://github.com/charmbracelet/vhs"; exit 1; }
	vhs docs/demo.tape

build-all: check-go ## Cross-compile for macOS and Linux (ADR-0016)
	@for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; out=dist/tun3s-$$os-$$arch; \
		echo "building $$out"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o $$out ./cmd/tun3s || exit 1; \
	done

dist: build-all ## Package the build-all binaries as .tar.gz with a SHA256SUMS file
	@cd dist && files= && for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; name=tun3s-$(VERSION)-$$os-$$arch; \
		mkdir -p stage/$$name && cp tun3s-$$os-$$arch stage/$$name/tun3s && cp ../LICENSE ../README.md stage/$$name/ && \
		tar -C stage -czf $$name.tar.gz $$name || exit 1; \
		files="$$files $$name.tar.gz"; \
	done && \
	if command -v sha256sum >/dev/null 2>&1; then sha256sum $$files; else shasum -a 256 $$files; fi > SHA256SUMS && \
	cat SHA256SUMS

clean: ## Remove build output
	rm -rf bin dist coverage.out
