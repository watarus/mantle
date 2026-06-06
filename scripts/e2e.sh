#!/usr/bin/env bash
# End-to-end local demo: spin up anvil, deploy the vault stack, and drive the
# autonomous agent through a full observe -> decide -> rebalance -> record cycle.
#
# Requires: foundry (anvil, forge, cast), go, jq.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

RPC="http://localhost:8545"
# anvil's well-known account #0 (test-only key, safe to hardcode).
KEY="0xac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80"

cleanup() { pkill -f "anvil" 2>/dev/null || true; }
trap cleanup EXIT

echo "▸ starting anvil…"
pkill -f "anvil" 2>/dev/null || true
sleep 1
anvil --silent >/tmp/anvil.e2e.log 2>&1 &
sleep 3

echo "▸ deploying contracts…"
DEPLOY_OUT=$(cd contracts && PRIVATE_KEY=$KEY forge script script/Deploy.s.sol:Deploy \
	--rpc-url "$RPC" --broadcast --private-key "$KEY" 2>&1)
VAULT=$(echo "$DEPLOY_OUT" | grep "YieldVault " | awk '{print $NF}')
echo "  vault: $VAULT"

echo "▸ building agent…"
go build -o bin/mantle-agent ./cmd/mantle-agent

export MANTLE_RPC_URL="$RPC"
export VAULT_ADDRESS="$VAULT"
export AGENT_PRIVATE_KEY="$KEY"

echo "▸ status (before):"
bin/mantle-agent status

echo "▸ running one autonomous cycle (decide + rebalance):"
bin/mantle-agent once

echo "▸ status (after):"
bin/mantle-agent status

echo "▸ on-chain decision trace:"
bin/mantle-agent decisions

echo "✅ e2e complete"
