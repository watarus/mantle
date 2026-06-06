<div align="center">

# 🤖 Mantle Autonomous Yield Agent

### An AI strategist that manages an on-chain RWA portfolio on Mantle — and records every decision immutably on-chain.

**Submission for [The Turing Test Hackathon 2026](https://dorahacks.io/hackathon/mantleturingtesthackathon2026) · Track: AI × RWA**

**📤 Submitted BUIDL: https://dorahacks.io/buidl/44319**

[![CI](https://github.com/watarus/mantle/actions/workflows/ci.yml/badge.svg)](https://github.com/watarus/mantle/actions/workflows/ci.yml)
[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go)](go.mod)
[![Solidity](https://img.shields.io/badge/Solidity-0.8.24-363636?logo=solidity)](contracts/)
[![Mantle Sepolia](https://img.shields.io/badge/Mantle-Sepolia%205003-65B3AE)](https://explorer.sepolia.mantle.xyz)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

</div>

---

## The pitch in one paragraph

RWAs (tokenized treasuries, USDY, mETH) bring real, durable yield on-chain — but allocating across them is a continuous, data-driven decision that humans make slowly and emotionally. **Mantle Autonomous Yield Agent** puts that decision in the hands of an AI strategist. The agent perceives live on-chain signals (APY, volatility, drift), reasons about the optimal risk-adjusted allocation (via **Claude**, with a deterministic fallback), and executes a rebalance on a Mantle vault — **writing the target weights, a confidence score, and a hash of its reasoning into an immutable on-chain decision log**. That log is exactly the "immutable trace for evaluation" the Turing Test hackathon asks for: a transparent, auditable record of every choice an autonomous agent made with real capital.

> **Human vs. AI, on-chain and accountable.** Every rebalance is a signed, gas-paid, permanently recorded act — you can replay the agent's entire decision history from the chain alone.

---

## What's in the box

| Layer | Tech | What it does |
|---|---|---|
| **On-chain** | Solidity 0.8.24 · Foundry | `YieldVault` (AI-managed RWA portfolio with an on-chain decision log), `MockRWA` yield-bearing assets (mUSDY / mETH / mUSDY-T), `MockSwapRouter` (oracle-priced rebalancing venue) |
| **Agent** | Go 1.26 · go-ethereum | Autonomous observe → decide → act loop, on-chain reader/writer, CLI |
| **Brain** | Claude (Anthropic API) | Natural-language allocation strategist with prompt caching; deterministic risk-adjusted heuristic as fallback |
| **Proof** | GitHub Actions | Go build/vet/test · Foundry tests · full anvil end-to-end run on every push |

---

## Architecture

```
                       ┌──────────────────────────────────────────────┐
                       │              mantle-agent (Go)               │
                       │                                              │
   on-chain signals    │   ┌──────────┐   ┌──────────┐   ┌─────────┐  │   rebalance tx
  (APY, vol, drift) ───┼──▶│ signals  │──▶│   ai     │──▶│  agent  │──┼──▶ (weights, conf,
                       │   │ (perceive)│   │ (decide) │   │ (act)   │  │     rationaleHash)
                       │   └──────────┘   └────┬─────┘   └─────────┘  │
                       │                       │ Claude / heuristic   │
                       └───────────────────────┼──────────────────────┘
                                               │
        ┌──────────────────────────────────────▼──────────────────────────────┐
        │                         Mantle (chain 5003)                          │
        │   ┌────────────┐   swaps   ┌────────────────┐   reads/writes         │
        │   │ MockSwap   │◀─────────▶│   YieldVault   │  ── Decision[] log ──▶  │
        │   │  Router    │           │  (RWA basket)  │   (immutable trace)    │
        │   └────────────┘           └───────┬────────┘                        │
        │        ▲ oracle price              │ holds                           │
        │        └──────────────┬────────────┘                                 │
        │              ┌────────┴────────┬─────────────┐                       │
        │           mUSDY (cash)      mETH          mUSDY-T                     │
        │           MockRWA           MockRWA        MockRWA                    │
        └──────────────────────────────────────────────────────────────────────┘
```

Full design notes: **[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)**.

---

## How the agent thinks

Each cycle (`mantle-agent once`, or every `--interval` in `run`):

1. **Perceive** — read the vault and every asset: APY, volatility, balances, current vs. target weights, total value (`internal/signals`).
2. **Decide** — hand the snapshot to a `Strategist` (`internal/ai`):
   - **Claude** reasons in natural language and returns target weights + confidence + a one-line thesis, constrained to a strict JSON schema (liquidity floor, anti-concentration). Prompt caching keeps the static system prompt cheap.
   - **Heuristic** (fallback / no-API-key) scores each asset by `APY / √volatility`, reserves a cash floor, and normalizes to 10 000 bps.
3. **Guardrail** — skip if confidence is below the floor, or if max weight drift is within tolerance (don't churn fees on noise).
4. **Act** — submit `rebalance(weights, keccak256(rationale), confidenceBps)`. The vault rebalances real ERC-20 balances through the oracle-priced router and **appends an immutable `Decision`** (weights, confidence, rationale hash, value before/after, block, timestamp).

Replay the agent's mind from the chain: `mantle-agent decisions`.

---

## Quickstart — local end-to-end (60 seconds)

Requires [Go 1.26+](https://go.dev), [Foundry](https://book.getfoundry.sh/getting-started/installation), and `jq`.

```bash
git clone https://github.com/watarus/mantle && cd mantle
./scripts/e2e.sh      # boots anvil, deploys, runs a full decide→rebalance→record cycle
```

You'll see the agent move a 100%-cash portfolio into a risk-adjusted RWA allocation and log the decision on-chain. Example output:

```
Strategist : heuristic
Confidence : 6799 bps
Max drift  : 8171 bps
Target bps : [1829 1353 6818]
Rationale  : Risk-adjusted carry allocation (APY / √volatility) … mUSDY-T score=58.14 -> 6818 bps
Action     : rebalanced: drift 8171 bps, confidence 6799 bps, gas 475162, block 8
```

Run it again and the agent **correctly does nothing** — drift is now 2 bps, inside tolerance.

---

## Run against Mantle Sepolia

```bash
# 1. Fund a key with test MNT:  https://faucet.sepolia.mantle.xyz
# 2. Deploy the stack
cd contracts
PRIVATE_KEY=0xYOUR_KEY forge script script/Deploy.s.sol:Deploy \
  --rpc-url https://rpc.sepolia.mantle.xyz --broadcast --private-key 0xYOUR_KEY
# note the printed YieldVault address

# 3. Point the agent at it
cp .env.example .env   # then edit VAULT_ADDRESS, AGENT_PRIVATE_KEY, (optional) ANTHROPIC_API_KEY
export $(grep -v '^#' .env | xargs)

go build -o bin/mantle-agent ./cmd/mantle-agent
bin/mantle-agent status      # read-only portfolio view
bin/mantle-agent once        # one decision (uses Claude if ANTHROPIC_API_KEY set)
bin/mantle-agent run         # autonomous loop
bin/mantle-agent decisions   # on-chain decision history
```

Enable the LLM brain by setting `ANTHROPIC_API_KEY` and `AI_PROVIDER=claude` — no key still works fully via the heuristic.

---

## Deployed addresses (Mantle Sepolia, chain 5003)

| Contract | Address |
|---|---|
| YieldVault | [`0xe262d180fa8C88B6CBE1Ec160aBC1DD45bFCD274`](https://explorer.sepolia.mantle.xyz/address/0xe262d180fa8C88B6CBE1Ec160aBC1DD45bFCD274) |
| MockSwapRouter | [`0x3B7ae32103D3F666a8b33F9B06C5Fa7Aa42322C1`](https://explorer.sepolia.mantle.xyz/address/0x3B7ae32103D3F666a8b33F9B06C5Fa7Aa42322C1) |
| mUSDY (cash) | [`0xFF242268A31bF1276c4976FF7aD84Ecd4ea43B94`](https://explorer.sepolia.mantle.xyz/address/0xFF242268A31bF1276c4976FF7aD84Ecd4ea43B94) |
| mETH | [`0x694899F78A0c1f546F22e290a601De4713748CDB`](https://explorer.sepolia.mantle.xyz/address/0x694899F78A0c1f546F22e290a601De4713748CDB) |
| mUSDY-T | [`0x99b772725E4D5502086c0b943E61Cf151e628569`](https://explorer.sepolia.mantle.xyz/address/0x99b772725E4D5502086c0b943E61Cf151e628569) |

> Explorer: https://explorer.sepolia.mantle.xyz — see the `Rebalanced` events and `getDecision(id)` for the on-chain trace.

**Live proof** — the agent's first autonomous rebalance, recorded on-chain (decision #0): [`0x50887bbb6183238ab7e677b766dd5c2e5db9eeae0866fe329ddf0e3ac67a0b91`](https://explorer.sepolia.mantle.xyz/tx/0x50887bbb6183238ab7e677b766dd5c2e5db9eeae0866fe329ddf0e3ac67a0b91) — moved the portfolio from 100% cash to the risk-adjusted target `[1829, 1353, 6818]` bps (mUSDY / mETH / mUSDY-T), confidence 6799 bps.

### The decision is stored on-chain — verify it yourself

The decision isn't just an event in one transaction; it's a permanent entry in the vault's `Decision[]` log. Read it back straight from the chain with no tooling beyond `cast`:

```bash
cast call 0xe262d180fa8C88B6CBE1Ec160aBC1DD45bFCD274 \
  "getDecision(uint256)(uint64,uint64,uint256,uint256,uint16,bytes32,uint16[])" 0 \
  --rpc-url https://rpc.sepolia.mantle.xyz
```

returns the recorded decision #0:

```
timestamp        1780757439            # 2026-06-06 14:50:39 UTC
blockNumber      39606383
totalValueBefore 1000000.033           # portfolio value pre-rebalance
totalValueAfter  999182.93             # post (0.1% swap-fee cost)
confidenceBps    6799                  # agent confidence 67.99%
rationaleHash    0x41b2fc18…a4b0f0a8   # keccak256 commitment of the agent's thesis
weightsBps       [1829, 1353, 6818]    # mUSDY / mETH / mUSDY-T target allocation
```

`decisionsLength()` confirms the count grows with every rebalance, and the `rationaleHash` is a tamper-proof commitment — the agent cannot rewrite *why* it acted after the fact. Anyone can verify the thesis text matches:

```bash
cast keccak "Risk-adjusted carry allocation (APY / sqrt(volatility)). Cash floor 1000 bps reserved for liquidity. mUSDY: apy=50 bps vol=50 bps score=7.07 -> 1829 bps; mETH: apy=400 bps vol=1200 bps score=11.55 -> 1353 bps; mUSDY-T: apy=520 bps vol=80 bps score=58.14 -> 6818 bps;"
# -> 0x41b2fc18a460f649a82fd94a3c99bd304688ce387d382e1e334f3ea4a4b0f0a8  ✓ matches on-chain
```

---

## Repo layout

```
contracts/            Foundry project (Solidity 0.8.24)
  src/                YieldVault, MockRWA, MockSwapRouter, base/, interfaces/
  test/               forge tests (10, all green)
  script/Deploy.s.sol one-shot deployment
cmd/mantle-agent/     CLI entrypoint (status · once · run · decisions)
internal/
  config/             env/flag configuration
  portfolio/          shared domain types (State, Decision)
  chain/              go-ethereum client + embedded ABIs
  signals/            on-chain perception layer
  ai/                 Claude + heuristic strategists
  agent/              the autonomous loop + guardrails
scripts/e2e.sh        local anvil end-to-end demo
docs/                 ARCHITECTURE · PITCH · DEMO
```

---

## Why this fits "AI × RWA" and the Grand Champion criteria

- **Mantle ecosystem fit** — a native Mantle vault for the exact RWAs Mantle promotes (USDY, mETH), gas in MNT.
- **Completion** — fully working: 10 contract tests + Go tests + CI + a one-command live demo. Not a mockup.
- **Business potential** — autonomous RWA treasury management is a real, growing need; the on-chain decision log makes an AI manager *auditable*, which is what unlocks institutional trust.
- **The Turing Test thesis** — the agent's every move is an immutable on-chain trace, directly enabling the Human-vs-AI evaluation the hackathon is built around.

See **[docs/PITCH.md](docs/PITCH.md)** for the full BUIDL writeup and **[docs/DEMO.md](docs/DEMO.md)** for the demo-video script.

---

<div align="center">
Built for Mantle · The Turing Test Hackathon 2026
</div>
