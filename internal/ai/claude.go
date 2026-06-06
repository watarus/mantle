package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/watarus/mantle/internal/portfolio"
)

const (
	anthropicURL     = "https://api.anthropic.com/v1/messages"
	anthropicVersion = "2023-06-01"
)

// systemPrompt is static across calls so it is marked for prompt caching. It
// defines the agent persona, the AI x RWA mandate, and the strict JSON schema.
const systemPrompt = `You are the autonomous portfolio strategist for an on-chain RWA yield vault on the Mantle network, competing in the Mantle "Turing Test" AI x RWA hackathon.

Your job: given the live portfolio state, decide target allocation weights across the held assets to maximize risk-adjusted yield while preserving liquidity and managing drawdown risk.

Principles:
- Reward yield (APY) but penalize volatility — favor durable, low-risk carry.
- Always keep a liquidity buffer in the cash/stable leg (assets[0]); never set it below 1000 bps (10%).
- Avoid over-concentration: no single asset above 6000 bps (60%) unless its risk-adjusted score is dominant.
- Be decisive but explain your thesis in one or two sentences.

You MUST respond with ONLY a single JSON object, no prose, no markdown fences, matching exactly:
{
  "weights_bps": [<int per asset, aligned with the input "assets" order>],
  "confidence_bps": <int 0..10000>,
  "rationale": "<one or two sentence natural-language thesis>"
}
The weights_bps array length MUST equal the number of assets and the values MUST sum to exactly 10000.`

// ClaudeStrategist asks Claude to allocate, with a deterministic fallback.
type ClaudeStrategist struct {
	apiKey   string
	model    string
	http     *http.Client
	fallback Strategist
	log      *slog.Logger
}

// NewClaude builds a Claude strategist. fallback is used whenever the API call
// fails or returns an unusable response.
func NewClaude(apiKey, model string, fallback Strategist, log *slog.Logger) *ClaudeStrategist {
	if log == nil {
		log = slog.Default()
	}
	if fallback == nil {
		fallback = NewHeuristic()
	}
	return &ClaudeStrategist{
		apiKey:   apiKey,
		model:    model,
		http:     &http.Client{Timeout: 60 * time.Second},
		fallback: fallback,
		log:      log,
	}
}

func (c *ClaudeStrategist) Name() string { return "claude" }

func (c *ClaudeStrategist) Decide(ctx context.Context, st *portfolio.State) (*portfolio.Decision, error) {
	d, err := c.decide(ctx, st)
	if err != nil {
		c.log.Warn("claude strategist failed, using fallback", "error", err)
		fb, ferr := c.fallback.Decide(ctx, st)
		if ferr != nil {
			return nil, ferr
		}
		fb.Source = c.fallback.Name() + " (claude-fallback)"
		return fb, nil
	}
	return d, nil
}

func (c *ClaudeStrategist) decide(ctx context.Context, st *portfolio.State) (*portfolio.Decision, error) {
	if c.apiKey == "" {
		return nil, fmt.Errorf("ai: ANTHROPIC_API_KEY not set")
	}
	userMsg, err := marshalState(st)
	if err != nil {
		return nil, err
	}

	reqBody := map[string]any{
		"model":      c.model,
		"max_tokens": 1024,
		"system": []map[string]any{{
			"type":          "text",
			"text":          systemPrompt,
			"cache_control": map[string]string{"type": "ephemeral"},
		}},
		"messages": []map[string]any{{
			"role":    "user",
			"content": userMsg,
		}},
	}
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("ai: marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, anthropicURL, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("ai: build request: %w", err)
	}
	req.Header.Set("content-type", "application/json")
	req.Header.Set("x-api-key", c.apiKey)
	req.Header.Set("anthropic-version", anthropicVersion)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ai: call anthropic: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ai: anthropic status %d: %s", resp.StatusCode, truncate(string(body), 300))
	}

	var apiResp struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(body, &apiResp); err != nil {
		return nil, fmt.Errorf("ai: decode response: %w", err)
	}
	var text strings.Builder
	for _, blk := range apiResp.Content {
		if blk.Type == "text" {
			text.WriteString(blk.Text)
		}
	}

	dec, err := parseDecision(text.String(), len(st.Assets))
	if err != nil {
		return nil, err
	}
	dec.Source = c.Name()
	return dec, nil
}

// marshalState renders the portfolio as compact JSON for the user message.
func marshalState(st *portfolio.State) (string, error) {
	type assetView struct {
		Symbol           string `json:"symbol"`
		APYBps           uint64 `json:"apy_bps"`
		VolatilityBps    uint64 `json:"volatility_bps"`
		ValueUnits       string `json:"value_units"`
		CurrentWeightBps uint16 `json:"current_weight_bps"`
		TargetWeightBps  uint16 `json:"target_weight_bps"`
	}
	view := struct {
		ChainID       int64       `json:"chain_id"`
		TotalValue    string      `json:"total_value_units"`
		DecisionCount uint64      `json:"prior_decisions"`
		Assets        []assetView `json:"assets"`
		Instruction   string      `json:"instruction"`
	}{
		ChainID:       st.ChainID,
		TotalValue:    fmt.Sprintf("%.4f", portfolio.Float(st.TotalValueWei)),
		DecisionCount: st.DecisionCount,
		Instruction:   "Allocate target weights (bps, sum=10000) across the assets below, aligned with this order.",
	}
	for _, a := range st.Assets {
		view.Assets = append(view.Assets, assetView{
			Symbol:           a.Symbol,
			APYBps:           a.APYBps,
			VolatilityBps:    a.VolatilityBps,
			ValueUnits:       fmt.Sprintf("%.4f", portfolio.Float(a.ValueWei)),
			CurrentWeightBps: a.CurrentWeightBps,
			TargetWeightBps:  a.TargetWeightBps,
		})
	}
	b, err := json.Marshal(view)
	if err != nil {
		return "", fmt.Errorf("ai: marshal state: %w", err)
	}
	return string(b), nil
}

// parseDecision extracts and validates the JSON decision from the model output.
func parseDecision(text string, nAssets int) (*portfolio.Decision, error) {
	raw := extractJSON(text)
	if raw == "" {
		return nil, fmt.Errorf("ai: no JSON object in model output: %q", truncate(text, 200))
	}
	var parsed struct {
		WeightsBps    []int  `json:"weights_bps"`
		ConfidenceBps int    `json:"confidence_bps"`
		Rationale     string `json:"rationale"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return nil, fmt.Errorf("ai: parse decision JSON: %w", err)
	}
	if len(parsed.WeightsBps) != nAssets {
		return nil, fmt.Errorf("ai: model returned %d weights, want %d", len(parsed.WeightsBps), nAssets)
	}
	weights := make([]uint16, nAssets)
	sum := 0
	for i, w := range parsed.WeightsBps {
		if w < 0 || w > 10_000 {
			return nil, fmt.Errorf("ai: weight %d out of range: %d", i, w)
		}
		weights[i] = uint16(w)
		sum += w
	}
	if sum != 10_000 {
		return nil, fmt.Errorf("ai: weights sum to %d, want 10000", sum)
	}
	conf := parsed.ConfidenceBps
	if conf < 0 {
		conf = 0
	}
	if conf > 10_000 {
		conf = 10_000
	}
	return &portfolio.Decision{
		WeightsBps:    weights,
		Rationale:     strings.TrimSpace(parsed.Rationale),
		ConfidenceBps: uint16(conf),
	}, nil
}

// extractJSON returns the first balanced {...} object found in s.
func extractJSON(s string) string {
	start := strings.IndexByte(s, '{')
	if start < 0 {
		return ""
	}
	depth := 0
	for i := start; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return s[start : i+1]
			}
		}
	}
	return ""
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
