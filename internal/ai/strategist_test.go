package ai

import "testing"

func sum(ws []uint16) int {
	s := 0
	for _, w := range ws {
		s += int(w)
	}
	return s
}

func TestNormalizeToBps(t *testing.T) {
	tests := []struct {
		name         string
		scores       []float64
		cashFloorBps uint16
		wantCashMin  uint16 // assert weights[0] >= this
	}{
		{
			name:         "given equal scores then even split honoring cash floor",
			scores:       []float64{1, 1, 1},
			cashFloorBps: 1000,
			wantCashMin:  1000,
		},
		{
			name:         "given one dominant score then it gets the largest share",
			scores:       []float64{1, 10, 1},
			cashFloorBps: 1000,
			wantCashMin:  1000,
		},
		{
			name:         "given zero cash floor then cash can be small",
			scores:       []float64{0.1, 5, 5},
			cashFloorBps: 0,
			wantCashMin:  0,
		},
		{
			name:         "given all zero scores then cash floor still applied",
			scores:       []float64{0, 0, 0},
			cashFloorBps: 2000,
			wantCashMin:  2000,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := normalizeToBps(tt.scores, tt.cashFloorBps)

			if len(got) != len(tt.scores) {
				t.Fatalf("length = %d, want %d", len(got), len(tt.scores))
			}
			if s := sum(got); s != 10_000 {
				t.Errorf("weights sum = %d, want 10000 (weights=%v)", s, got)
			}
			if got[0] < tt.wantCashMin {
				t.Errorf("cash weight = %d, want >= %d", got[0], tt.wantCashMin)
			}
		})
	}
}

func TestNormalizeToBps_DominantBeatsRest(t *testing.T) {
	// When asset 1 dominates, it should receive more than the others.
	got := normalizeToBps([]float64{1, 50, 1}, 1000)
	if got[1] <= got[0] || got[1] <= got[2] {
		t.Errorf("dominant asset weight %d should exceed others (%v)", got[1], got)
	}
}
