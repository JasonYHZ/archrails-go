GO ?= go
GOLANGCI_LINT ?= golangci-lint
SQLC ?= sqlc

GOLANGCI_LINT_VERSION := v2.15.0
SQLC_VERSION := v1.31.1

.PHONY: arch-test arch-check callgraph callgraph-check fmt fmt-check lint sqlc-gen sqlc-check test check build clean

arch-test:
	$(GO) test -v ./tools/archguard

arch-check:
	$(GO) run ./tools/archguard -root . -check-graph-drift docs/CALL_GRAPH.html

callgraph:
	$(GO) run ./tools/archguard -root . -graph-html docs/CALL_GRAPH.html

callgraph-check:
	$(GO) run ./tools/archguard -root . -check-graph-drift docs/CALL_GRAPH.html

fmt:
	@if command -v $(GOLANGCI_LINT) >/dev/null 2>&1; then \
		$(GOLANGCI_LINT) fmt; \
	else \
		gofmt -s -w cmd internal tools; \
	fi

fmt-check:
	@if command -v $(GOLANGCI_LINT) >/dev/null 2>&1; then \
		$(GOLANGCI_LINT) fmt --diff; \
	else \
		unformatted="$$(gofmt -l cmd internal tools)"; \
		if [ -n "$$unformatted" ]; then \
			echo "Unformatted files:"; \
			echo "$$unformatted"; \
			exit 1; \
		fi; \
	fi

lint:
	@if command -v $(GOLANGCI_LINT) >/dev/null 2>&1; then \
		$(GOLANGCI_LINT) run; \
	else \
		echo "golangci-lint ($(GOLANGCI_LINT_VERSION)) not installed; running go vet fallback"; \
		$(GO) vet ./...; \
	fi

sqlc-gen:
	$(SQLC) generate

sqlc-check:
	@if command -v $(SQLC) >/dev/null 2>&1; then \
		$(SQLC) compile; \
		$(SQLC) diff; \
	else \
		echo "sqlc ($(SQLC_VERSION)) not installed; skipping local sqlc compile/diff (enforced in CI)"; \
	fi

test:
	$(GO) test -race -count=1 ./...

check: arch-test arch-check fmt-check lint sqlc-check test

build: check
	mkdir -p bin
	$(GO) build -o bin/app ./cmd/app

clean:
	rm -rf bin
