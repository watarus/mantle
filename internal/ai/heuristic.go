package ai

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/watarus/mantle/internal/portfolio"
)

// Heuristic is a deterministic, explainable risk-adjusted allocator. It scores
// each asset by carry-per-unit-risk (APY / volatility) and allocates the
// non-cash budget proportionally, keeping a liquidity floor in the cash leg.
// It needs no API key and is the fallback whenever the LLM is unavailable.
type Heuristic struct {
	// CashFloorBps is the minimum weight reserved for the cash leg (assets[0]).
	CashFloorBps uint16
}

// NewHeuristic returns a Heuristic with a sensible 10% cash floor.
func NewHeuristic() *Heuristic { return &Heuristic{CashFloorBps: 1000} }

func (h *Heuristic) Name() string { return "heuristic" }

func (h *Heuristic) Decide(_ context.Context, st *portfolio.State) (*portfolio.Decision, error) {
	n := len(st.Assets)
	if n == 0 {
		return nil, fmt.Errorf("ai: no assets to allocate")
	}

	scores := make([]float64, n)
	for i, a := range st.Assets {
		// Risk-adjusted carry: reward yield, penalize volatility.
		vol := float64(a.VolatilityBps)
		if vol < 1 {
			vol = 1
		}
		scores[i] = float64(a.APYBps) / math.Sqrt(vol)
	}

	weights := normalizeToBps(scores, h.CashFloorBps)
	confidence := confidenceFromScores(scores)

	return &portfolio.Decision{
		WeightsBps:    weights,
		Rationale:     h.explain(st, scores, weights),
		ConfidenceBps: confidence,
		Source:        h.Name(),
	}, nil
}

// confidenceFromScores maps score dispersion to a 0..10_000 confidence: a clear
// winner yields high confidence, a flat field yields moderate confidence.
func confidenceFromScores(scores []float64) uint16 {
	var sum, max float64
	for _, s := range scores {
		sum += s
		if s > max {
			max = s
		}
	}
	if sum == 0 || max == 0 {
		return 3000
	}
	mean := sum / float64(len(scores))
	spread := (max - mean) / max // 0 (flat) .. ~1 (one dominant)
	conf := 4000 + spread*5000
	if conf > 9000 {
		conf = 9000
	}
	return uint16(conf)
}

func (h *Heuristic) explain(st *portfolio.State, scores []float64, weights []uint16) string {
	var b strings.Builder
	b.WriteString("Risk-adjusted carry allocation (APY / sqrt(volatility)). ")
	fmt.Fprintf(&b, "Cash floor %d bps reserved for liquidity. ", h.CashFloorBps)
	for i, a := range st.Assets {
		fmt.Fprintf(&b, "%s: apy=%d bps vol=%d bps score=%.2f -> %d bps; ",
			a.Symbol, a.APYBps, a.VolatilityBps, scores[i], weights[i])
	}
	return strings.TrimSpace(b.String())
}
