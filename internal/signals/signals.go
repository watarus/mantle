// Package signals assembles a portfolio.State snapshot by reading the vault and
// every held asset from the chain. This is the agent's "perception" layer: the
// on-chain signals (APY, volatility, balances, drift) the strategist reasons on.
package signals

import (
	"context"
	"fmt"
	"math/big"
	"time"

	"github.com/watarus/mantle/internal/chain"
	"github.com/watarus/mantle/internal/portfolio"
)

// Collect reads a full snapshot of the vault from the chain client.
func Collect(ctx context.Context, c *chain.Client, vaultAddr string) (*portfolio.State, error) {
	n, err := c.AssetsLength(ctx)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, fmt.Errorf("signals: vault has no assets")
	}

	tv, err := c.TotalValue(ctx)
	if err != nil {
		return nil, err
	}
	decisions, err := c.DecisionsLength(ctx)
	if err != nil {
		return nil, err
	}

	assets := make([]portfolio.AssetState, 0, n)
	for i := 0; i < n; i++ {
		info, err := c.AssetInfoAt(ctx, i)
		if err != nil {
			return nil, err
		}
		value := valueOf(info.Balance, info.ExchangeRate)
		target, err := c.TargetWeightBps(ctx, info.Address)
		if err != nil {
			return nil, err
		}
		assets = append(assets, portfolio.AssetState{
			Address:          info.Address.Hex(),
			Symbol:           info.Symbol,
			Decimals:         info.Decimals,
			APYBps:           info.APYBps,
			VolatilityBps:    info.VolatilityBps,
			ExchangeRate:     info.ExchangeRate,
			Balance:          info.Balance,
			ValueWei:         value,
			CurrentWeightBps: weightBps(value, tv),
			TargetWeightBps:  target,
		})
	}

	return &portfolio.State{
		VaultAddress:  vaultAddr,
		ChainID:       c.ChainID(),
		TotalValueWei: tv,
		Assets:        assets,
		DecisionCount: decisions,
		ObservedAt:    time.Now(),
	}, nil
}

// valueOf computes balance * exchangeRate / 1e18.
func valueOf(balance, rate *big.Int) *big.Int {
	if balance == nil || rate == nil {
		return big.NewInt(0)
	}
	v := new(big.Int).Mul(balance, rate)
	return v.Div(v, big.NewInt(1e18))
}

// weightBps computes value / total in basis points.
func weightBps(value, total *big.Int) uint16 {
	if total == nil || total.Sign() == 0 {
		return 0
	}
	w := new(big.Int).Mul(value, big.NewInt(10_000))
	w.Div(w, total)
	return uint16(w.Uint64())
}
