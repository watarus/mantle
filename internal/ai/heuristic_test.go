package ai

import (
	"math/big"
	"testing"

	"github.com/watarus/mantle/internal/portfolio"
)

func stateWith(assets ...portfolio.AssetState) *portfolio.State {
	tv := big.NewInt(0)
	for _, a := range assets {
		if a.ValueWei != nil {
			tv = new(big.Int).Add(tv, a.ValueWei)
		}
	}
	return &portfolio.State{TotalValueWei: tv, Assets: assets}
}

func TestHeuristicDecide(t *testing.T) {
	ctx := t.Context()
	h := NewHeuristic()

	tests := []struct {
		name  string
		state *portfolio.State
		check func(t *testing.T, d *portfolio.Decision)
	}{
		{
			name: "given high-yield low-vol treasury then it is favored over volatile leg",
			state: stateWith(
				portfolio.AssetState{Symbol: "mUSDY", APYBps: 50, VolatilityBps: 50, ValueWei: big.NewInt(4e17)},
				portfolio.AssetState{Symbol: "mETH", APYBps: 400, VolatilityBps: 1200, ValueWei: big.NewInt(3e17)},
				portfolio.AssetState{Symbol: "mUSDY-T", APYBps: 520, VolatilityBps: 80, ValueWei: big.NewInt(3e17)},
			),
			check: func(t *testing.T, d *portfolio.Decision) {
				// Treasury (idx 2) has best carry/risk; should outweigh mETH (idx 1).
				if d.WeightsBps[2] <= d.WeightsBps[1] {
					t.Errorf("treasury %d should outweigh mETH %d", d.WeightsBps[2], d.WeightsBps[1])
				}
			},
		},
		{
			name: "given any state then weights sum to 10000 and cash floor honored",
			state: stateWith(
				portfolio.AssetState{Symbol: "mUSDY", APYBps: 10, VolatilityBps: 10, ValueWei: big.NewInt(1e18)},
				portfolio.AssetState{Symbol: "mETH", APYBps: 900, VolatilityBps: 2000, ValueWei: big.NewInt(0)},
			),
			check: func(t *testing.T, d *portfolio.Decision) {
				if d.SumBps() != 10_000 {
					t.Errorf("sum = %d, want 10000", d.SumBps())
				}
				if d.WeightsBps[0] < h.CashFloorBps {
					t.Errorf("cash %d below floor %d", d.WeightsBps[0], h.CashFloorBps)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, err := h.Decide(ctx, tt.state)
			if err != nil {
				t.Fatalf("Decide: %v", err)
			}
			if d.Source != "heuristic" {
				t.Errorf("source = %q, want heuristic", d.Source)
			}
			if d.Rationale == "" {
				t.Error("rationale should not be empty")
			}
			if d.ConfidenceBps == 0 || d.ConfidenceBps > 10_000 {
				t.Errorf("confidence %d out of (0,10000]", d.ConfidenceBps)
			}
			tt.check(t, d)
		})
	}
}

func TestHeuristicDecide_NoAssets(t *testing.T) {
	ctx := t.Context()
	_, err := NewHeuristic().Decide(ctx, &portfolio.State{TotalValueWei: big.NewInt(0)})
	if err == nil {
		t.Fatal("expected error for empty asset set")
	}
}
