package portfolio

import (
	"math/big"
	"testing"
)

func TestDecisionSumBps(t *testing.T) {
	tests := []struct {
		name string
		in   []uint16
		want uint32
	}{
		{"given balanced weights then 10000", []uint16{4000, 3000, 3000}, 10_000},
		{"given empty then 0", nil, 0},
		{"given partial then partial sum", []uint16{1000, 2000}, 3000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := Decision{WeightsBps: tt.in}
			if got := d.SumBps(); got != tt.want {
				t.Errorf("SumBps() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestDecisionMaxDriftBps(t *testing.T) {
	st := &State{Assets: []AssetState{
		{CurrentWeightBps: 4000},
		{CurrentWeightBps: 3000},
		{CurrentWeightBps: 3000},
	}}

	tests := []struct {
		name    string
		weights []uint16
		want    uint16
	}{
		{"given no change then zero drift", []uint16{4000, 3000, 3000}, 0},
		{"given shift then max abs drift", []uint16{2000, 5000, 3000}, 2000},
		{"given small tweak then small drift", []uint16{4050, 2950, 3000}, 50},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := Decision{WeightsBps: tt.weights}
			if got := d.MaxDriftBps(st); got != tt.want {
				t.Errorf("MaxDriftBps() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestFloat(t *testing.T) {
	tests := []struct {
		name string
		in   *big.Int
		want float64
	}{
		{"given one unit then 1.0", big.NewInt(1e18), 1.0},
		{"given half unit then 0.5", big.NewInt(5e17), 0.5},
		{"given nil then 0", nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Float(tt.in); got != tt.want {
				t.Errorf("Float() = %v, want %v", got, tt.want)
			}
		})
	}
}
