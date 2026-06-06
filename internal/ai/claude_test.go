package ai

import "testing"

func TestExtractJSON(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"given clean object then returned as-is", `{"a":1}`, `{"a":1}`},
		{"given prose around object then object extracted", "sure:\n{\"a\":1}\ndone", `{"a":1}`},
		{"given nested object then balanced extraction", `pre {"a":{"b":2}} post`, `{"a":{"b":2}}`},
		{"given no object then empty", "no json here", ""},
		{"given markdown fence then object extracted", "```json\n{\"x\":3}\n```", `{"x":3}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := extractJSON(tt.in); got != tt.want {
				t.Errorf("extractJSON(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestParseDecision(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		nAssets int
		wantErr bool
		wantW   []uint16
	}{
		{
			name:    "given valid decision then parsed",
			text:    `{"weights_bps":[4000,3000,3000],"confidence_bps":7200,"rationale":"balanced"}`,
			nAssets: 3,
			wantW:   []uint16{4000, 3000, 3000},
		},
		{
			name:    "given prose-wrapped json then parsed",
			text:    "Here is my call:\n{\"weights_bps\":[5000,5000],\"confidence_bps\":6000,\"rationale\":\"two-way\"}",
			nAssets: 2,
			wantW:   []uint16{5000, 5000},
		},
		{
			name:    "given wrong weight count then error",
			text:    `{"weights_bps":[10000],"confidence_bps":5000,"rationale":"x"}`,
			nAssets: 3,
			wantErr: true,
		},
		{
			name:    "given weights not summing to 10000 then error",
			text:    `{"weights_bps":[4000,4000,4000],"confidence_bps":5000,"rationale":"x"}`,
			nAssets: 3,
			wantErr: true,
		},
		{
			name:    "given confidence over cap then clamped",
			text:    `{"weights_bps":[10000],"confidence_bps":99999,"rationale":"x"}`,
			nAssets: 1,
			wantW:   []uint16{10000},
		},
		{
			name:    "given no json then error",
			text:    "I cannot help with that",
			nAssets: 2,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, err := parseDecision(tt.text, tt.nAssets)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %+v", d)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(d.WeightsBps) != len(tt.wantW) {
				t.Fatalf("weights len = %d, want %d", len(d.WeightsBps), len(tt.wantW))
			}
			for i := range tt.wantW {
				if d.WeightsBps[i] != tt.wantW[i] {
					t.Errorf("weights[%d] = %d, want %d", i, d.WeightsBps[i], tt.wantW[i])
				}
			}
			if d.ConfidenceBps > 10_000 {
				t.Errorf("confidence %d not clamped", d.ConfidenceBps)
			}
		})
	}
}
