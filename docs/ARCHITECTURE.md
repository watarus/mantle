# Architecture

This document explains how the Mantle Autonomous Yield Agent is built and why
each piece exists.

## Goals

1. **Autonomy** — an agent that manages an on-chain RWA portfolio with no human
   in the loop, on a schedule.
2. **Accountability** — every decision is recorded immutably on-chain (the
   hackathon's "immutable trace for evaluation").
3. **Realism without capital** — fully demonstrable on testnet, with no exchange
   API keys or seeded liquidity, yet modelling real yield, volatility and
   rebalancing cost.
4. **Determinism for CI** — the whole system builds and passes tests with no API
   key and no network, so correctness is verifiable.

## System diagram

```mermaid
flowchart LR
    subgraph Agent["mantle-agent (Go)"]
        S[signals\nperceive] --> A[ai\ndecide]
        A --> G[agent\nguardrails + act]
    end

    subgraph Brain["Strategist"]
        C[Claude API]
        H[Heuristic\nAPY / √vol]
        C -.fallback.-> H
    end
    A --- Brain

    subgraph Chain["Mantle (chain 5003)"]
        V[YieldVault\n+ Decision log]
        R[MockSwapRouter\noracle-priced]
        T1[mUSDY cash]
        T2[mETH]
        T3[mUSDY-T]
        V <--> R
        V --- T1 & T2 & T3
    end

    S -- reads --> V
    G -- rebalance tx --> V
    R <-- price --> T1 & T2 & T3
```

## On-chain layer (`contracts/`)

### `YieldVault.sol`
The AI-managed portfolio.

- Holds a basket of RWA assets. `assets[0]` is the **cash/numeraire leg**, used
  both as the deposit asset and as the routing hub for rebalances.
- **Decision log** — `rebalance(uint16[] weights, bytes32 rationaleHash, uint16
  confidenceBps)` is the only mutating agent entrypoint. It validates the
  weights (sum == 10 000), refreshes yield, reallocates real balances, and
  **appends an immutable `Decision`** capturing weights, confidence, the keccak
  hash of the agent's natural-language thesis, value before/after, block and
  timestamp. This is the auditable trace.
- **Roles** — `owner` (operator) can set the `agent` key, so the autonomous key
  can be rotated without redeploying. Only `agent`/`owner` may rebalance.
- **Capital** — ERC4626-style shares: `deposit` the cash leg to mint shares;
  `redeem` returns a proportional **in-kind** slice of every asset (value
  preserving, no forced liquidation).
- **Accounting** — value is `Σ balanceᵢ · exchangeRateᵢ / 1e18`. No external
  oracle needed on testnet; the mock assets *are* the price source.

### `MockRWA.sol`
A yield-bearing RWA mock (stands in for USDY, mETH, tokenized treasuries).

- `exchangeRate()` grows linearly at a configurable `apyBps`, emulating a
  price-rebasing RWA. `accrue()` checkpoints it.
- Exposes `apyBps` and `volatilityBps` as the **on-chain risk/return signals**
  the agent reads. On testnet these are owner/oracle adjustable so you can
  simulate market regimes (see the demo).
- Minter role lets the vault (capital inflow) and router (swaps) mint/burn.

### `MockSwapRouter.sol`
The rebalancing venue. On mainnet this role is a real Mantle DEX (Merchant Moe,
Agni) or Byreal routing; on testnet it swaps **value-preservingly at each
asset's `exchangeRate()`**, minting/burning so no seeded pools are required. A
configurable `feeBps` emulates slippage/spread, so the agent pays a realistic
cost for churn (visible as the small value decrease after a rebalance).

### Rebalance mechanics
`_reallocate` is a two-pass rebalance through the cash hub: sell every
overweight non-cash leg into cash, then buy every underweight leg from cash.
Residual settles in cash. Value-preserving modulo router fees.

## Agent layer (`internal/`, `cmd/`)

Clean separation, no import cycles (shared types live in `portfolio`):

| Package | Responsibility |
|---|---|
| `config` | Load settings from env + flags; Mantle Sepolia defaults; read-only detection |
| `portfolio` | Domain types: `State`, `AssetState`, `Decision`; drift/sum helpers |
| `chain` | go-ethereum client over ABIs embedded from the Foundry build; typed reads + `rebalance`/`harvest` writes |
| `signals` | Assemble a `portfolio.State` snapshot from the chain (perception) |
| `ai` | `Strategist` interface; `Claude` (LLM, JSON-schema-constrained, prompt-cached) and `Heuristic` (deterministic) |
| `agent` | The loop: observe → decide → guardrails → act; structured logging |
| `cmd/mantle-agent` | CLI: `status`, `once`, `run`, `decisions` |

### Why ABIs are embedded, not abigen'd
The Go client loads the contract ABIs via `go:embed` from `internal/chain/abi/`
(extracted from the Foundry build by `make abi`) and uses go-ethereum's
`bind.BoundContract`. This keeps the repo buildable with a plain `go build`,
with no codegen step or network dependency.

### Guardrails
Two cheap filters prevent value-destroying churn:
- **Confidence floor** (`AGENT_MIN_CONFIDENCE_BPS`) — ignore low-conviction calls.
- **Drift tolerance** (`AGENT_MIN_DRIFT_BPS`) — if the proposed allocation is
  within tolerance of the current one, do nothing (don't pay swap fees on noise).

`--dry-run` and read-only mode compute and report decisions without broadcasting.

## Decision engine

```
Claude path:  state → JSON → Claude (system prompt cached) → JSON{weights,conf,rationale}
              → validated (len, sum=10000, range) → Decision
              → on any failure, fall back to ↓
Heuristic:    scoreᵢ = APYᵢ / √volᵢ → reserve cash floor → normalize to 10000 bps
              → confidence from score dispersion
```

The heuristic guarantees the system is always live and testable; Claude adds
genuine natural-language reasoning when a key is present.

## Testing & CI

- **Contracts** — 10 Foundry tests: setup, funding, rebalance correctness,
  immutable-decision recording, weight-sum and access-control reverts, yield
  accrual, deposit/redeem in-kind, router value-preservation and fee behavior.
- **Go** — table-driven unit tests (`t.Context()`) for the heuristic, weight
  normalization, Claude response parsing/extraction, drift/sum math, and config.
- **End-to-end** — `scripts/e2e.sh` boots anvil, deploys, and drives a full
  decide→rebalance→record cycle. Runs in CI on every push.
