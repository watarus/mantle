# DoraHacks submission packet — copy-paste ready

Hackathon: **The Turing Test Hackathon 2026** · Track: **AI × RWA**
Submit at: https://dorahacks.io/hackathon/mantleturingtesthackathon2026/buidl

---

## BUIDL fields

**Name**
```
Mantle Autonomous Yield Agent
```

**One-line tagline**
```
An AI strategist that autonomously manages an on-chain RWA portfolio on Mantle — and records every decision immutably on-chain.
```

**Track**
```
AI × RWA
```

**Description / Detail** (paste into the BUIDL description box)
```
Mantle Autonomous Yield Agent is an AI portfolio manager for tokenized real-world assets (RWAs) on Mantle. It closes the loop between perception, reasoning, and action — and makes every decision auditable on-chain.

The problem: RWAs (tokenized treasuries, USDY, mETH) brought durable yield on-chain, but allocating across them is a continuous, data-heavy decision. Humans rebalance slowly and emotionally, and nobody trusts a black-box AI with their treasury — trust requires an auditable trail.

The solution: a closed-loop autonomous agent that
1. Perceives live on-chain signals (APY, volatility, allocation drift, portfolio value);
2. Reasons about the optimal risk-adjusted allocation using Claude (constrained to a safety-bounded JSON policy), with a deterministic risk-adjusted heuristic as an always-on fallback;
3. Acts by rebalancing a Mantle YieldVault of RWA assets through an oracle-priced router;
4. Records the target weights, a confidence score, and a hash of its natural-language thesis into an immutable on-chain decision log.

Why it fits the Turing Test theme: every rebalance is a signed, gas-paid, permanently recorded act. getDecision(id) and the Rebalanced events expose the weights, confidence, reasoning hash, and value impact of every choice — the exact "immutable trace for evaluation" the hackathon is built around. You can benchmark the AI's allocation track record against a human's on the same vault, on-chain, with no trust assumptions.

What's live: YieldVault (with on-chain Decision[] log), MockRWA yield-bearing assets (mUSDY/mETH/mUSDY-T), and a MockSwapRouter, all deployed to Mantle Sepolia. A Go autonomous agent (mantle-agent) drives the observe→decide→act loop. The agent's first autonomous rebalance is already recorded on-chain. 10 Foundry tests, Go unit tests, and a one-command end-to-end demo all pass in CI.

Tech: Solidity 0.8.24 (Foundry), Go 1.26 (go-ethereum), Claude (Anthropic API) with prompt caching.
```

**GitHub repo**
```
https://github.com/watarus/mantle
```

**Deployed contract (Mantle Sepolia, chain 5003)**
```
YieldVault:     0xe262d180fa8C88B6CBE1Ec160aBC1DD45bFCD274
MockSwapRouter: 0x3B7ae32103D3F666a8b33F9B06C5Fa7Aa42322C1
mUSDY (cash):   0xFF242268A31bF1276c4976FF7aD84Ecd4ea43B94
mETH:           0x694899F78A0c1f546F22e290a601De4713748CDB
mUSDY-T:        0x99b772725E4D5502086c0b943E61Cf151e628569
Explorer:       https://explorer.sepolia.mantle.xyz/address/0xe262d180fa8C88B6CBE1Ec160aBC1DD45bFCD274
First on-chain decision (tx): https://explorer.sepolia.mantle.xyz/tx/0x50887bbb6183238ab7e677b766dd5c2e5db9eeae0866fe329ddf0e3ac67a0b91
```

**Demo video**
```
<YouTube/Loom link — record using docs/DEMO.md, ~2.5 min screen capture of:
 status -> once (live rebalance tx) -> decisions (on-chain trace) -> APY spike -> re-allocation>
```

---

## X (Twitter) submission thread

**Tweet 1**
```
🤖 Mantle Autonomous Yield Agent — my submission to #TheTuringTestHackathon (AI × RWA).

An AI strategist that autonomously manages an on-chain RWA portfolio on @Mantle_Official and records EVERY decision immutably on-chain.

Human vs. AI, fully auditable. 🧵
```

**Tweet 2**
```
The agent runs a closed loop:
① Perceive on-chain signals (APY, volatility, drift)
② Reason w/ Claude (risk-adjusted allocation, safety-bounded)
③ Act: rebalance a Mantle YieldVault of RWAs (mUSDY/mETH/treasury)
④ Record weights + confidence + reasoning hash on-chain
```

**Tweet 3**
```
Why it matters for the Turing Test:
every rebalance is a signed, gas-paid, permanent act.
getDecision(id) replays the AI's entire mind from the chain.
You can benchmark AI vs human allocation on the same vault — no trust assumptions.
```

**Tweet 4**
```
Live on Mantle Sepolia 👇
Vault: 0xe262d180fa8C88B6CBE1Ec160aBC1DD45bFCD274
First autonomous decision (on-chain): explorer.sepolia.mantle.xyz/tx/0x50887bbb...

Code (Go + Solidity, tests + CI): github.com/watarus/mantle
Demo: <video link>

#BuildOnMantle #AI #RWA
```

---

## Pre-submit checklist
- [x] GitHub repo pushed & public: https://github.com/watarus/mantle
- [ ] Demo video recorded (docs/DEMO.md) & uploaded; link added above
- [x] BUIDL created on DoraHacks: https://dorahacks.io/buidl/44319
- [x] BUIDL submitted to "The Turing Test Hackathon 2026" / AI × RWA track (under review)
- [ ] X thread posted; linked in the BUIDL if required
