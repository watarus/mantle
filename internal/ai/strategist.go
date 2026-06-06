// Package ai contains the agent's decision engine — the "brain" that turns an
// observed portfolio.State into an allocation Decision. Two implementations are
// provided: a deterministic risk-adjusted Heuristic (always available, used in
// tests and as an LLM fallback) and a Claude-backed strategist that reasons in
// natural language.
package ai

import (
	"context"

	"github.com/watarus/mantle/internal/portfolio"
)

// Strategist produces an allocation decision from an observed portfolio state.
type Strategist interface {
	// Name identifies the engine (recorded as Decision.Source).
	Name() string
	// Decide returns target weights (summing to 10_000), a rationale and a
	// confidence score. It must return weights aligned with st.Assets.
	Decide(ctx context.Context, st *portfolio.State) (*portfolio.Decision, error)
}

// normalizeToBps scales raw non-negative scores into integer basis-point
// weights summing to exactly 10_000, honouring a floor on the first (cash) leg.
func normalizeToBps(scores []float64, cashFloorBps uint16) []uint16 {
	n := len(scores)
	weights := make([]uint16, n)
	if n == 0 {
		return weights
	}

	budget := 10_000
	if int(cashFloorBps) <= budget {
		budget -= int(cashFloorBps)
	} else {
		cashFloorBps = 10_000
		budget = 0
	}

	var total float64
	for _, s := range scores {
		if s > 0 {
			total += s
		}
	}

	acc := 0
	if total > 0 {
		for i, s := range scores {
			if s <= 0 {
				continue
			}
			w := int(float64(budget) * s / total)
			weights[i] = uint16(w)
			acc += w
		}
	}
	// Cash floor goes to leg 0.
	weights[0] += cashFloorBps
	acc += int(cashFloorBps)

	// Distribute any rounding remainder to the highest-scoring leg.
	if rem := 10_000 - acc; rem != 0 {
		best := 0
		for i := 1; i < n; i++ {
			if scores[i] > scores[best] {
				best = i
			}
		}
		weights[best] = uint16(int(weights[best]) + rem)
	}
	return weights
}
