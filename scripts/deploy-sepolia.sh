#!/usr/bin/env bash
# Deploy the vault stack to Mantle Sepolia, then verify end-to-end against the
# live chain and write the deployed addresses into the README. Reads PRIVATE_KEY
# (and optional ANTHROPIC_API_KEY/AI_PROVIDER) from .env.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
set -a; [ -f .env ] && . ./.env; set +a

RPC="${MANTLE_RPC_URL:-https://rpc.sepolia.mantle.xyz}"
EXPLORER="https://explorer.sepolia.mantle.xyz"
: "${PRIVATE_KEY:?set PRIVATE_KEY in .env}"
ADDR=$(cast wallet address --private-key "$PRIVATE_KEY")

echo "▸ deployer: $ADDR"
BAL=$(cast balance "$ADDR" --rpc-url "$RPC")
echo "▸ balance : $(cast from-wei "$BAL") MNT"
if [ "$BAL" = "0" ]; then
  echo "✗ wallet has 0 MNT — fund $ADDR on Mantle Sepolia first." >&2
  exit 1
fi

echo "▸ deploying…"
OUT=$(cd contracts && forge script script/Deploy.s.sol:Deploy \
  --rpc-url "$RPC" --broadcast --private-key "$PRIVATE_KEY" 2>&1)
echo "$OUT" | grep -E "(YieldVault|mUSDY|mETH|mUSDY-T|MockSwapRouter|totalValue)" || true

VAULT=$(echo "$OUT"        | grep "YieldVault "    | awk '{print $NF}')
ROUTER=$(echo "$OUT"       | grep "MockSwapRouter" | awk '{print $NF}')
CASH=$(echo "$OUT"         | grep "mUSDY (cash)"   | awk '{print $NF}')
ETH=$(echo "$OUT"          | grep "mETH " | head -1| awk '{print $NF}')
TBILL=$(echo "$OUT"        | grep "mUSDY-T"        | awk '{print $NF}')

echo "▸ writing deployments/sepolia.json"
mkdir -p deployments
cat > deployments/sepolia.json <<JSON
{
  "chainId": 5003,
  "network": "mantle-sepolia",
  "explorer": "$EXPLORER",
  "deployer": "$ADDR",
  "contracts": {
    "YieldVault": "$VAULT",
    "MockSwapRouter": "$ROUTER",
    "mUSDY": "$CASH",
    "mETH": "$ETH",
    "mUSDY-T": "$TBILL"
  }
}
JSON

echo "▸ updating README deployed-addresses table"
python3 - "$VAULT" "$ROUTER" "$CASH" "$ETH" "$TBILL" "$EXPLORER" <<'PY'
import re, sys
vault, router, cash, eth, tbill, explorer = sys.argv[1:7]
p = "README.md"
s = open(p).read()
rows = (
    "| Contract | Address |\n|---|---|\n"
    f"| YieldVault | [`{vault}`]({explorer}/address/{vault}) |\n"
    f"| MockSwapRouter | [`{router}`]({explorer}/address/{router}) |\n"
    f"| mUSDY (cash) | [`{cash}`]({explorer}/address/{cash}) |\n"
    f"| mETH | [`{eth}`]({explorer}/address/{eth}) |\n"
    f"| mUSDY-T | [`{tbill}`]({explorer}/address/{tbill}) |\n"
)
s = re.sub(r"\| Contract \| Address \|\n\|---\|---\|\n(?:\|.*\|\n)+", rows, s, count=1)
open(p, "w").write(s)
print("  README updated")
PY

echo "▸ live agent run against the deployed vault:"
go build -o bin/mantle-agent ./cmd/mantle-agent
export MANTLE_RPC_URL="$RPC" VAULT_ADDRESS="$VAULT" AGENT_PRIVATE_KEY="$PRIVATE_KEY"
bin/mantle-agent status
bin/mantle-agent once
bin/mantle-agent decisions

echo "✅ deployed & verified on Mantle Sepolia"
echo "   YieldVault: $EXPLORER/address/$VAULT"
