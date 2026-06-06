# Mantle Autonomous Yield Agent — developer tasks
.DEFAULT_GOAL := help
SHELL := /bin/bash

BIN      := bin/mantle-agent
PKG      := ./...
CONTRACTS:= contracts
RPC      ?= https://rpc.sepolia.mantle.xyz

.PHONY: help
help: ## Show this help
	@grep -E '^[a-zA-Z0-9_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

## ── Go agent ──────────────────────────────────────────────

.PHONY: build
build: ## Build the agent binary into bin/
	@mkdir -p bin
	go build -o $(BIN) ./cmd/mantle-agent

.PHONY: test
test: ## Run Go unit tests
	go test -race $(PKG)

.PHONY: vet
vet: ## Run go vet
	go vet $(PKG)

.PHONY: tidy
tidy: ## Tidy go.mod
	go mod tidy

.PHONY: status
status: build ## Print live vault status (needs VAULT_ADDRESS, MANTLE_RPC_URL)
	$(BIN) status

.PHONY: once
once: build ## Run a single decide-and-act cycle
	$(BIN) once

.PHONY: run
run: build ## Run the autonomous loop
	$(BIN) run

## ── Contracts ─────────────────────────────────────────────

.PHONY: contracts-build
contracts-build: ## Compile contracts
	cd $(CONTRACTS) && forge build

.PHONY: contracts-test
contracts-test: ## Run Foundry tests
	cd $(CONTRACTS) && forge test -vv

.PHONY: abi
abi: contracts-build ## Re-extract ABIs into the Go embed dir
	@for c in YieldVault MockRWA MockSwapRouter; do \
		jq '.abi' $(CONTRACTS)/out/$$c.sol/$$c.json > internal/chain/abi/$$c.json; \
		echo "updated internal/chain/abi/$$c.json"; \
	done

.PHONY: deploy
deploy: ## Deploy to Mantle Sepolia (needs PRIVATE_KEY env)
	cd $(CONTRACTS) && forge script script/Deploy.s.sol:Deploy \
		--rpc-url $(RPC) --broadcast --private-key $$PRIVATE_KEY -vvv

## ── Local end-to-end (anvil) ──────────────────────────────

.PHONY: anvil
anvil: ## Start a local anvil node
	anvil

.PHONY: e2e
e2e: ## Full local demo against anvil (see scripts/e2e.sh)
	./scripts/e2e.sh

.PHONY: ci
ci: vet test contracts-test ## Everything CI runs
	@echo "CI checks passed"
