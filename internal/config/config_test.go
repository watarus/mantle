package config

import "testing"

func TestValidate(t *testing.T) {
	tests := []struct {
		name     string
		cfg      Config
		needsKey bool
		wantErr  bool
	}{
		{
			name:    "given rpc and vault then ok for read-only",
			cfg:     Config{RPCURL: DefaultRPCURL, VaultAddress: "0xabc"},
			wantErr: false,
		},
		{
			name:    "given missing vault then error",
			cfg:     Config{RPCURL: DefaultRPCURL},
			wantErr: true,
		},
		{
			name:    "given missing rpc then error",
			cfg:     Config{VaultAddress: "0xabc"},
			wantErr: true,
		},
		{
			name:     "given needs key but read-only then error",
			cfg:      Config{RPCURL: DefaultRPCURL, VaultAddress: "0xabc"},
			needsKey: true,
			wantErr:  true,
		},
		{
			name:     "given needs key and key present then ok",
			cfg:      Config{RPCURL: DefaultRPCURL, VaultAddress: "0xabc", PrivateKey: "0xdead"},
			needsKey: true,
			wantErr:  false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.cfg.Validate(tt.needsKey)
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestLoadDefaults(t *testing.T) {
	// With no env set for these keys, Load applies Mantle Sepolia defaults.
	t.Setenv("MANTLE_RPC_URL", "")
	t.Setenv("MANTLE_CHAIN_ID", "")
	c := Load()
	if c.RPCURL != DefaultRPCURL {
		t.Errorf("RPCURL = %q, want %q", c.RPCURL, DefaultRPCURL)
	}
	if c.ChainID != DefaultChainID {
		t.Errorf("ChainID = %d, want %d", c.ChainID, DefaultChainID)
	}
	if !c.ReadOnly() {
		t.Error("expected read-only when no key set")
	}
}

func TestProviderDefault(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("AI_PROVIDER", "")
	if got := Load().AIProvider; got != "heuristic" {
		t.Errorf("AIProvider = %q, want heuristic when no API key", got)
	}
}
