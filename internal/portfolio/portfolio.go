// Package portfolio defines the core domain types shared across the chain,
// signals, AI and agent layers: the observed on-chain state and an agent
// allocation decision. Keeping these here avoids import cycles between the
// reader (signals/chain) and the decision engine (ai).
package portfolio

import (
	"math/big"
	"time"
)

// AssetState is a snapshot of one held RWA asset.
type AssetState struct {
	Address          string
	Symbol           string
	Decimals         uint8
	APYBps           uint64   // annual yield in basis points
	VolatilityBps    uint64   // risk hint in basis points
	ExchangeRate     *big.Int // asset value per token, 1e18-scaled
	Balance          *big.Int // vault's raw token balance
	ValueWei         *big.Int // balance * exchangeRate / 1e18 (numeraire)
	CurrentWeightBps uint16   // value / totalValue
	TargetWeightBps  uint16   // on-chain target weight
}

// State is a full snapshot of the vault at a point in time.
type State struct {
	VaultAddress  string
	ChainID       int64
	TotalValueWei *big.Int
	Assets        []AssetState
	DecisionCount uint64
	BlockNumber   uint64
	ObservedAt    time.Time
}

// Float converts a 1e18-scaled big.Int to a human float (lossy; display only).
func Float(wei *big.Int) float64 {
	if wei == nil {
		return 0
	}
	f := new(big.Float).SetInt(wei)
	f.Quo(f, big.NewFloat(1e18))
	v, _ := f.Float64()
	return v
}

// Decision is an agent's proposed allocation, aligned with State.Assets order.
type Decision struct {
	WeightsBps    []uint16 // must sum to 10_000, one per asset
	Rationale     string   // natural-language thesis
	ConfidenceBps uint16   // 0..10_000
	Source        string   // "claude" | "heuristic"
}

// MaxDriftBps returns the largest absolute difference between the decision's
// target weights and the current on-chain weights, in basis points. Used as a
// guardrail to avoid churning the portfolio (and paying swap fees) on noise.
func (d Decision) MaxDriftBps(st *State) uint16 {
	var maxDrift uint16
	for i, a := range st.Assets {
		if i >= len(d.WeightsBps) {
			break
		}
		var drift int32 = int32(d.WeightsBps[i]) - int32(a.CurrentWeightBps)
		if drift < 0 {
			drift = -drift
		}
		if uint16(drift) > maxDrift {
			maxDrift = uint16(drift)
		}
	}
	return maxDrift
}

// SumBps returns the sum of the decision's weights (should be 10_000).
func (d Decision) SumBps() uint32 {
	var s uint32
	for _, w := range d.WeightsBps {
		s += uint32(w)
	}
	return s
}
