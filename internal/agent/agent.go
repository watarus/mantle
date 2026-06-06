// Package agent wires perception (signals) to cognition (ai) to action (chain):
// it observes the vault, asks the strategist for an allocation, applies safety
// guardrails, and — unless in read-only/dry-run mode — submits the rebalance,
// recording every decision immutably on-chain.
package agent

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/watarus/mantle/internal/ai"
	"github.com/watarus/mantle/internal/chain"
	"github.com/watarus/mantle/internal/config"
	"github.com/watarus/mantle/internal/portfolio"
	"github.com/watarus/mantle/internal/signals"
)

// Agent is the autonomous rebalancing loop.
type Agent struct {
	client     *chain.Client
	strategist ai.Strategist
	cfg        *config.Config
	log        *slog.Logger
}

// New constructs an Agent.
func New(client *chain.Client, strategist ai.Strategist, cfg *config.Config, log *slog.Logger) *Agent {
	if log == nil {
		log = slog.Default()
	}
	return &Agent{client: client, strategist: strategist, cfg: cfg, log: log}
}

// Result captures the outcome of one decision cycle.
type Result struct {
	State    *portfolio.State
	Decision *portfolio.Decision
	DriftBps uint16
	Acted    bool        // true if a rebalance tx was submitted
	Reason   string      // human-readable explanation of action/inaction
	TxHash   common.Hash // set when Acted
}

// RunOnce executes a single observe -> decide -> act cycle.
func (a *Agent) RunOnce(ctx context.Context) (*Result, error) {
	state, err := signals.Collect(ctx, a.client, a.cfg.VaultAddress)
	if err != nil {
		return nil, fmt.Errorf("agent: collect signals: %w", err)
	}

	decision, err := a.strategist.Decide(ctx, state)
	if err != nil {
		return nil, fmt.Errorf("agent: strategist decide: %w", err)
	}
	if sum := decision.SumBps(); sum != 10_000 {
		return nil, fmt.Errorf("agent: strategist returned weights summing to %d, want 10000", sum)
	}

	res := &Result{State: state, Decision: decision, DriftBps: decision.MaxDriftBps(state)}

	// Guardrail: confidence floor.
	if decision.ConfidenceBps < a.cfg.MinConfidenceBps {
		res.Reason = fmt.Sprintf("skip: confidence %d bps < floor %d bps",
			decision.ConfidenceBps, a.cfg.MinConfidenceBps)
		return res, nil
	}
	// Guardrail: drift tolerance — avoid churning on noise.
	if res.DriftBps < a.cfg.MinDriftBps {
		res.Reason = fmt.Sprintf("skip: max drift %d bps < tolerance %d bps",
			res.DriftBps, a.cfg.MinDriftBps)
		return res, nil
	}
	// Read-only / dry-run: report but do not broadcast.
	if a.cfg.DryRun || a.client.ReadOnly() {
		mode := "dry-run"
		if a.client.ReadOnly() {
			mode = "read-only"
		}
		res.Reason = fmt.Sprintf("%s: would rebalance (drift %d bps, confidence %d bps)",
			mode, res.DriftBps, decision.ConfidenceBps)
		return res, nil
	}

	// Act: record the decision on-chain.
	rationaleHash := crypto.Keccak256Hash([]byte(decision.Rationale))
	txHash, rcpt, err := a.client.Rebalance(ctx, decision.WeightsBps, rationaleHash, decision.ConfidenceBps)
	if err != nil {
		return res, fmt.Errorf("agent: rebalance: %w", err)
	}
	res.Acted = true
	res.TxHash = txHash
	res.Reason = fmt.Sprintf("rebalanced: drift %d bps, confidence %d bps, gas %d, block %d",
		res.DriftBps, decision.ConfidenceBps, rcpt.GasUsed, rcpt.BlockNumber.Uint64())
	return res, nil
}

// Run executes RunOnce on the configured cadence until ctx is cancelled. An
// error in any single cycle is logged but does not stop the loop.
func (a *Agent) Run(ctx context.Context) error {
	a.log.Info("agent starting",
		"vault", a.cfg.VaultAddress,
		"chain_id", a.client.ChainID(),
		"strategist", a.strategist.Name(),
		"interval", a.cfg.PollInterval.String(),
		"read_only", a.client.ReadOnly(),
		"dry_run", a.cfg.DryRun,
	)

	ticker := time.NewTicker(a.cfg.PollInterval)
	defer ticker.Stop()

	a.cycle(ctx) // run immediately, then on each tick

	for {
		select {
		case <-ctx.Done():
			a.log.Info("agent stopped", "reason", ctx.Err())
			return ctx.Err()
		case <-ticker.C:
			a.cycle(ctx)
		}
	}
}

func (a *Agent) cycle(ctx context.Context) {
	res, err := a.RunOnce(ctx)
	if err != nil {
		a.log.Error("decision cycle failed", "error", err)
		return
	}
	attrs := []any{
		"total_value", fmt.Sprintf("%.2f", portfolio.Float(res.State.TotalValueWei)),
		"drift_bps", res.DriftBps,
		"confidence_bps", res.Decision.ConfidenceBps,
		"source", res.Decision.Source,
		"acted", res.Acted,
		"reason", res.Reason,
	}
	if res.Acted {
		attrs = append(attrs, "tx", res.TxHash.Hex())
	}
	a.log.Info("decision cycle", attrs...)
}
