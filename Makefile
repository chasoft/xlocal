SHELL := /usr/bin/env bash
export PATH := $(HOME)/.local/go/bin:$(HOME)/go/bin:$(PATH)

INSTALL_DIR ?= $(HOME)/.local/bin
BIN_PATH := ./bin/localias

.PHONY: help build install test vet dev clean

help: ## Show available commands
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  make %-10s %s\n", $$1, $$2}'

build: ## Build localias binary with version & commit ldflags
	@mkdir -p ./bin
	@ldflags="$$(./scripts/golang-ldflags.sh)"; \
	go build -ldflags "$$ldflags" -o "$(BIN_PATH)" ./cmd/localias
	@echo "Built $(BIN_PATH) ($$($(BIN_PATH) --version))"

install: build ## Build, install to ~/.local/bin/localias, and grant port 80/443 capability (Linux)
	@mkdir -p "$(INSTALL_DIR)"
	@install -m 0755 "$(BIN_PATH)" "$(INSTALL_DIR)/localias"
	@if [ "$$(uname -s)" = "Linux" ]; then \
		echo "Granting cap_net_bind_service (ports 80/443) to $(INSTALL_DIR)/localias..."; \
		sudo setcap 'cap_net_bind_service=+ep' "$(INSTALL_DIR)/localias"; \
	fi
	@echo "Installed $$($(INSTALL_DIR)/localias --version) -> $(INSTALL_DIR)/localias"

test: ## Run all Go tests
	go test ./...

vet: ## Run go vet across all packages
	go vet ./...

dev: ## Run localias from source without installing
	go run ./cmd/localias

clean: ## Remove build artifacts
	rm -rf ./bin ./result
