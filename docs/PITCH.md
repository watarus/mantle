# Mantle Autonomous Yield Agent — BUIDL Pitch

> **The Turing Test Hackathon 2026 · Track: AI × RWA · Network: Mantle**

## One-liner

An AI strategist that autonomously manages an on-chain RWA yield portfolio on
Mantle — and writes every decision, with its reasoning, immutably on-chain.

## Problem

Real-world assets (tokenized treasuries, USDY, mETH) have made *durable* yield
available on-chain. But capital allocation across them is a continuous,
data-heavy decision:

- yields and risk shift constantly,
- humans rebalance slowly, infrequently, and emotionally,
- and when a manager *does* act, there's no transparent record of *why*.

For an **AI** manager the last point is the blocker: nobody trusts a black box
with their treasury. Trust requires an auditable trail.

## Solution

A closed-loop autonomous agent:

1. **Perceives** live on-chain signals — APY, volatility, allocation drift,
   portfolio value.
2. **Reasons** about the optimal risk-adjusted allocation using **Claude**
   (constrained to a strict, safety-bounded JSON policy), with a deterministic
   risk-adjusted heuristic as a always-on fallback.
3. **Acts** by rebalancing a Mantle `YieldVault` of RWA assets through an
   oracle-priced router.
4. **Records** the target weights, a confidence score, and a hash of its
   natural-language thesis into an **immutable on-chain decision log**.

The result: an AI portfolio manager whose entire decision history can be
replayed and audited *from the chain alone*.

## Why it wins the Turing Test framing

The hackathon's core idea is **Human vs. AI, with every decision logged on-chain
as an immutable trace for evaluation.** This project is that idea, literally:

- Each rebalance is a signed, gas-paid, permanently recorded act.
- `getDecision(id)` and `Rebalanced` events expose weights, confidence, reasoning
  hash, and the value impact of every choice.
- You can benchmark the agent's allocation track record against a human's on the
  exact same vault, on-chain, with no trust assumptions.

## Why it fits AI × RWA (and the Grand Champion criteria)

| Criterion | How we meet it |
|---|---|
| **Mantle ecosystem fit** | Native Mantle vault for the exact RWAs Mantle promotes (USDY, mETH); gas in MNT; deploys to Mantle Sepolia. |
| **Completion** | Fully working — 10 contract tests, Go unit tests, CI, and a one-command live demo. Not a slideware mockup. |
| **Business potential** | Autonomous, *auditable* RWA treasury management is a real and growing institutional need. The on-chain decision log is the trust primitive that makes an AI manager fundable. |
| **Technical depth** | Clean Go agent (perception/cognition/action), oracle-priced rebalancing, prompt-cached LLM reasoning with a deterministic fallback, guardrails against fee churn. |

## What's live in this submission

- **Contracts**: `YieldVault` (with on-chain `Decision[]` log), `MockRWA`
  yield-bearing assets, `MockSwapRouter`. Deployed to Mantle Sepolia.
- **Agent**: `mantle-agent` Go CLI — `status`, `once`, `run`, `decisions`.
- **Brain**: Claude strategist + heuristic fallback.
- **Proof**: GitHub Actions running Go tests, Foundry tests, and a full anvil
  end-to-end on every push.

## Roadmap (beyond the hackathon)

- Swap the mock router for real Mantle DEX routing (Merchant Moe / Agni) and
  real RWA adapters (Ondo USDY, mETH).
- Pull richer signals (Nansen smart-money flows, oracle vol surfaces) into the
  agent's perception layer.
- Multi-vault, multi-strategy agent fleet with on-chain performance attribution.
- Human-vs-AI leaderboard contract for the Turing Test evaluation.

## Links

- **Repo**: https://github.com/watarus/mantle
- **Demo video**: see `docs/DEMO.md` for the script
- **Architecture**: `docs/ARCHITECTURE.md`
- **Explorer**: https://explorer.sepolia.mantle.xyz
