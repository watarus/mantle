// Package config loads runtime configuration for the Mantle autonomous yield
// agent from environment variables (and, via the cmd layer, CLI flags).
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Mantle Sepolia testnet defaults.
const (
	DefaultRPCURL   = "https://rpc.sepolia.mantle.xyz"
	DefaultChainID  = int64(5003)
	DefaultExplorer = "https://explorer.sepolia.mantle.xyz"

	DefaultModel = "claude-opus-4-8"
)

// Config holds all settings required to run the agent.
type Config struct {
	// Chain connection.
	RPCURL  string
	ChainID int64

	// Operator / agent key (hex, optional 0x prefix). Empty => read-only mode.
	PrivateKey string

	// Deployed YieldVault address.
	VaultAddress string

	// Autonomous loop cadence.
	PollInterval time.Duration

	// Decision engine: "claude" (LLM) or "heuristic" (deterministic).
	AIProvider      string
	AnthropicAPIKey string
	AnthropicModel  string

	// Guardrails.
	MinConfidenceBps uint16 // skip rebalance below this confidence
	MinDriftBps      uint16 // skip rebalance if max weight drift below this
	DryRun           bool   // compute decisions but never broadcast txs
}

// Load builds a Config from environment variables, applying sensible defaults.
func Load() *Config {
	c := &Config{
		RPCURL:           env("MANTLE_RPC_URL", DefaultRPCURL),
		ChainID:          envInt("MANTLE_CHAIN_ID", DefaultChainID),
		PrivateKey:       os.Getenv("AGENT_PRIVATE_KEY"),
		VaultAddress:     os.Getenv("VAULT_ADDRESS"),
		PollInterval:     envDuration("AGENT_POLL_INTERVAL", 30*time.Second),
		AIProvider:       env("AI_PROVIDER", defaultProvider()),
		AnthropicAPIKey:  os.Getenv("ANTHROPIC_API_KEY"),
		AnthropicModel:   env("ANTHROPIC_MODEL", DefaultModel),
		MinConfidenceBps: uint16(envInt("AGENT_MIN_CONFIDENCE_BPS", 3000)),
		MinDriftBps:      uint16(envInt("AGENT_MIN_DRIFT_BPS", 50)),
		DryRun:           envBool("AGENT_DRY_RUN", false),
	}
	return c
}

// ReadOnly reports whether the agent lacks a key and can only observe.
func (c *Config) ReadOnly() bool { return c.PrivateKey == "" }

// Validate checks the config is sufficient for the requested operation.
func (c *Config) Validate(needsKey bool) error {
	if c.RPCURL == "" {
		return fmt.Errorf("config: MANTLE_RPC_URL is required")
	}
	if c.VaultAddress == "" {
		return fmt.Errorf("config: VAULT_ADDRESS is required")
	}
	if needsKey && c.ReadOnly() {
		return fmt.Errorf("config: AGENT_PRIVATE_KEY is required to send transactions")
	}
	return nil
}

func defaultProvider() string {
	if os.Getenv("ANTHROPIC_API_KEY") != "" {
		return "claude"
	}
	return "heuristic"
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int64) int64 {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			return n
		}
	}
	return def
}

func envBool(key string, def bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}

func envDuration(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}
