// Command mantle-agent is the autonomous AI yield strategist for the Mantle
// "Turing Test" hackathon (AI x RWA track). It observes an on-chain RWA vault,
// asks an AI strategist for an allocation, and records every rebalance decision
// immutably on Mantle.
//
// Subcommands:
//
//	mantle-agent status            # print live portfolio + recent decisions
//	mantle-agent once              # run a single decide-and-(maybe)-act cycle
//	mantle-agent run               # run the autonomous loop until interrupted
//	mantle-agent decisions [N]     # print the last N on-chain decisions
//
// Configuration is via environment variables (see internal/config) with a few
// global flags below.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/watarus/mantle/internal/agent"
	"github.com/watarus/mantle/internal/ai"
	"github.com/watarus/mantle/internal/chain"
	"github.com/watarus/mantle/internal/config"
	"github.com/watarus/mantle/internal/portfolio"
	"github.com/watarus/mantle/internal/signals"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg := config.Load()

	fs := flag.NewFlagSet("mantle-agent", flag.ContinueOnError)
	fs.StringVar(&cfg.VaultAddress, "vault", cfg.VaultAddress, "YieldVault address (or VAULT_ADDRESS)")
	fs.StringVar(&cfg.RPCURL, "rpc", cfg.RPCURL, "Mantle RPC URL (or MANTLE_RPC_URL)")
	fs.StringVar(&cfg.AIProvider, "ai", cfg.AIProvider, "decision engine: claude|heuristic")
	fs.DurationVar(&cfg.PollInterval, "interval", cfg.PollInterval, "autonomous loop cadence")
	fs.BoolVar(&cfg.DryRun, "dry-run", cfg.DryRun, "compute decisions but never broadcast")
	verbose := fs.Bool("v", false, "verbose (debug) logging")
	fs.Usage = usage(fs)

	if err := fs.Parse(os.Args[1:]); err != nil {
		return err
	}
	args := fs.Args()
	if len(args) == 0 {
		fs.Usage()
		return fmt.Errorf("a subcommand is required")
	}
	cmd := args[0]

	logLevel := slog.LevelInfo
	if *verbose {
		logLevel = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: logLevel}))

	// Root context cancelled on SIGINT/SIGTERM for graceful loop shutdown.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch cmd {
	case "status":
		return cmdStatus(ctx, cfg)
	case "decisions":
		n := 5
		if len(args) > 1 {
			if v, err := strconv.Atoi(args[1]); err == nil {
				n = v
			}
		}
		return cmdDecisions(ctx, cfg, n)
	case "once":
		return cmdOnce(ctx, cfg, log)
	case "run":
		return cmdRun(ctx, cfg, log)
	default:
		fs.Usage()
		return fmt.Errorf("unknown subcommand %q", cmd)
	}
}

func usage(fs *flag.FlagSet) func() {
	return func() {
		fmt.Fprintln(os.Stderr, "mantle-agent — autonomous AI yield strategist for Mantle (AI x RWA)")
		fmt.Fprintln(os.Stderr, "\nUsage:\n  mantle-agent [flags] <status|once|run|decisions [N]>")
		fmt.Fprintln(os.Stderr, "\nFlags:")
		fs.PrintDefaults()
		fmt.Fprintln(os.Stderr, "\nKey env vars: VAULT_ADDRESS, MANTLE_RPC_URL, AGENT_PRIVATE_KEY, ANTHROPIC_API_KEY")
	}
}

func dial(ctx context.Context, cfg *config.Config, needsKey bool) (*chain.Client, error) {
	if err := cfg.Validate(needsKey); err != nil {
		return nil, err
	}
	dctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	return chain.New(dctx, cfg.RPCURL, cfg.VaultAddress, cfg.PrivateKey)
}

func buildStrategist(cfg *config.Config, log *slog.Logger) ai.Strategist {
	if cfg.AIProvider == "claude" && cfg.AnthropicAPIKey != "" {
		return ai.NewClaude(cfg.AnthropicAPIKey, cfg.AnthropicModel, ai.NewHeuristic(), log)
	}
	return ai.NewHeuristic()
}

func cmdStatus(ctx context.Context, cfg *config.Config) error {
	c, err := dial(ctx, cfg, false)
	if err != nil {
		return err
	}
	defer c.Close()

	st, err := signals.Collect(ctx, c, cfg.VaultAddress)
	if err != nil {
		return err
	}

	fmt.Printf("Vault       %s\n", st.VaultAddress)
	fmt.Printf("Chain       %d (%s)\n", st.ChainID, config.DefaultExplorer)
	fmt.Printf("Total value %.4f units\n", portfolio.Float(st.TotalValueWei))
	fmt.Printf("Decisions   %d recorded on-chain\n\n", st.DecisionCount)

	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "ASSET\tAPY(bps)\tVOL(bps)\tVALUE\tCURRENT(bps)\tTARGET(bps)")
	for _, a := range st.Assets {
		fmt.Fprintf(w, "%s\t%d\t%d\t%.2f\t%d\t%d\n",
			a.Symbol, a.APYBps, a.VolatilityBps, portfolio.Float(a.ValueWei),
			a.CurrentWeightBps, a.TargetWeightBps)
	}
	return w.Flush()
}

func cmdDecisions(ctx context.Context, cfg *config.Config, n int) error {
	c, err := dial(ctx, cfg, false)
	if err != nil {
		return err
	}
	defer c.Close()

	total, err := c.DecisionsLength(ctx)
	if err != nil {
		return err
	}
	if total == 0 {
		fmt.Println("no decisions recorded yet")
		return nil
	}
	start := uint64(0)
	if total > uint64(n) {
		start = total - uint64(n)
	}
	fmt.Printf("Showing decisions %d..%d of %d\n\n", start, total-1, total)
	for id := start; id < total; id++ {
		d, err := c.GetDecision(ctx, id)
		if err != nil {
			return err
		}
		ts := time.Unix(int64(d.Timestamp), 0).UTC().Format(time.RFC3339)
		fmt.Printf("#%d  block %d  %s  confidence %d bps\n", id, d.BlockNumber, ts, d.ConfidenceBps)
		fmt.Printf("    weights(bps): %v\n", d.WeightsBps)
		fmt.Printf("    value: %.2f -> %.2f  rationaleHash: 0x%x\n\n",
			portfolio.Float(d.TotalValueBefore), portfolio.Float(d.TotalValueAfter), d.RationaleHash)
	}
	return nil
}

func cmdOnce(ctx context.Context, cfg *config.Config, log *slog.Logger) error {
	c, err := dial(ctx, cfg, false)
	if err != nil {
		return err
	}
	defer c.Close()

	a := agent.New(c, buildStrategist(cfg, log), cfg, log)
	res, err := a.RunOnce(ctx)
	if err != nil {
		return err
	}
	printResult(res)
	return nil
}

func cmdRun(ctx context.Context, cfg *config.Config, log *slog.Logger) error {
	c, err := dial(ctx, cfg, !cfg.DryRun)
	if err != nil {
		return err
	}
	defer c.Close()

	a := agent.New(c, buildStrategist(cfg, log), cfg, log)
	err = a.Run(ctx)
	if err == context.Canceled || err == context.DeadlineExceeded {
		return nil // clean shutdown
	}
	return err
}

func printResult(res *agent.Result) {
	d := res.Decision
	fmt.Printf("Strategist : %s\n", d.Source)
	fmt.Printf("Confidence : %d bps\n", d.ConfidenceBps)
	fmt.Printf("Max drift  : %d bps\n", res.DriftBps)
	fmt.Printf("Target bps : %v\n", d.WeightsBps)
	fmt.Printf("Rationale  : %s\n", d.Rationale)
	fmt.Printf("Action     : %s\n", res.Reason)
	if res.Acted {
		fmt.Printf("Tx         : %s/tx/%s\n", config.DefaultExplorer, res.TxHash.Hex())
	}
}
