.PHONY: all build test fmt vet lint clean run sim matrix strategy-cli webui help

GO ?= go
GOFLAGS ?=
BINARY_DIR ?= bin

CMDS := engine matrix strategy-cli webui

all: build

## build: Build all command binaries into ./bin
build:
	@mkdir -p $(BINARY_DIR)
	@for cmd in $(CMDS); do \
		echo "building ./$(BINARY_DIR)/$$cmd"; \
		$(GO) build $(GOFLAGS) -o $(BINARY_DIR)/$$cmd ./cmd/$$cmd; \
	done

## test: Run all tests
test:
	$(GO) test $(GOFLAGS) ./...

## fmt: Format Go source files
fmt:
	$(GO) fmt ./...

## vet: Run go vet
vet:
	$(GO) vet $(GOFLAGS) ./...

## lint: Run golangci-lint (requires golangci-lint in PATH)
lint:
	golangci-lint run ./...

## run: Run the simulator with default strategies (override with ARGS="...")
run: sim

## sim: Run the simulator (override with ARGS="...")
sim:
	$(GO) run $(GOFLAGS) ./cmd/engine $(ARGS)

## matrix: Run a round-robin strategy matrix (override with ARGS="...")
matrix:
	$(GO) run $(GOFLAGS) ./cmd/matrix $(ARGS)

## strategy-cli: Run the strategy CLI (override with ARGS="...")
strategy-cli:
	$(GO) run $(GOFLAGS) ./cmd/strategy-cli $(ARGS)

## webui: Run the web UI backend on :8080
webui:
	$(GO) run $(GOFLAGS) ./cmd/webui

## clean: Remove built binaries
clean:
	rm -rf $(BINARY_DIR)

## help: Show this help
help:
	@echo "Available targets:"
	@sed -n 's/^## //p' $(MAKEFILE_LIST)
	@echo ""
	@echo "Examples:"
	@echo "  make test"
	@echo "  make sim ARGS='-p1 chapel_money -p2 big_money_ultimate -trials 10000'"
	@echo "  make matrix ARGS='-strategies chapel_money,big_money_ultimate,smithy_money -trials 200 -out matrix-results.json'"
	@echo "  make strategy-cli ARGS='validate -name chapel_money'"
