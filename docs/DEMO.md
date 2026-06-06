# Demo video script (~2.5 minutes)

Goal: show a real autonomous agent making and recording an RWA allocation
decision on-chain, reacting to a market regime change, and proving the on-chain
audit trail.

## Setup (off-camera)

```bash
# terminal 1: local chain
anvil

# terminal 2: deploy + agent (or just run ./scripts/e2e.sh live)
cd contracts
PRIVATE_KEY=0xac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80 \
  forge script script/Deploy.s.sol:Deploy --rpc-url http://localhost:8545 \
  --broadcast --private-key 0xac0974...
cd ..
go build -o bin/mantle-agent ./cmd/mantle-agent
export MANTLE_RPC_URL=http://localhost:8545
export VAULT_ADDRESS=<printed>
export AGENT_PRIVATE_KEY=0xac0974...
```

> For a Mantle Sepolia recording, deploy to `https://rpc.sepolia.mantle.xyz`
> instead and show the block explorer.

## Beat 1 — The problem (15s)

> "RWAs brought real yield on-chain. But who decides how to allocate across
> them, and can you trust an AI to do it? Only if every decision is auditable."

## Beat 2 — The starting portfolio (20s)

```bash
bin/mantle-agent status
```

Point out: $1,000,000 sitting 100% in cash (mUSDY). The agent hasn't acted yet —
`Decisions 0 recorded on-chain`.

## Beat 3 — The agent decides and acts (35s)

```bash
bin/mantle-agent once
```

Narrate the output:
- the **rationale** — risk-adjusted carry, treasury favored, cash floor kept;
- **confidence** and **max drift**;
- `Action: rebalanced … gas … block …` — a real on-chain transaction.

```bash
bin/mantle-agent status
```

The portfolio is now allocated across mUSDY / mETH / mUSDY-T at the agent's
target weights. Total value dipped slightly — that's the realistic swap-fee cost
of rebalancing.

## Beat 4 — It doesn't churn (15s)

```bash
bin/mantle-agent once
```

> "Run it again and it does nothing — drift is 2 bps, inside tolerance. The
> agent doesn't waste fees on noise."

## Beat 5 — Market regime change (30s)

Simulate an mETH yield spike (oracle update), then let the agent react:

```bash
cast send $METH "setApyBps(uint256)" 2500 --rpc-url $MANTLE_RPC_URL --private-key $AGENT_PRIVATE_KEY
cast send $METH "setVolatilityBps(uint256)" 900 --rpc-url $MANTLE_RPC_URL --private-key $AGENT_PRIVATE_KEY
bin/mantle-agent once
```

> "mETH's yield just jumped to 25%. The agent re-perceives and rotates capital
> into mETH — autonomously."

## Beat 6 — The immutable trace (20s)

```bash
bin/mantle-agent decisions
```

> "And here's the point of the whole hackathon: every decision the AI made is
> permanently on-chain — weights, confidence, a hash of its reasoning, and the
> value impact. A fully auditable AI portfolio manager. Human vs. AI, on Mantle."

## Beat 7 — Claude brain (optional, 15s)

Show `AI_PROVIDER=claude ANTHROPIC_API_KEY=… bin/mantle-agent once` producing a
natural-language thesis from the LLM, with the heuristic as the safety net.

## Closing card

> Mantle Autonomous Yield Agent · AI × RWA · The Turing Test Hackathon 2026
> github.com/watarus/mantle
