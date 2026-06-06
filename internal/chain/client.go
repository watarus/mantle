// Package chain is the on-chain interface for the agent: it reads vault and
// asset state from Mantle and submits rebalance transactions. It wraps
// go-ethereum's bound-contract API over ABIs embedded from the Foundry build.
package chain

import (
	"context"
	"crypto/ecdsa"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
)

// Client is a connection to Mantle bound to a specific YieldVault.
type Client struct {
	eth     *ethclient.Client
	chainID *big.Int
	vault   common.Address
	vaultC  *bind.BoundContract

	key  *ecdsa.PrivateKey
	from common.Address // zero in read-only mode
}

// Decision mirrors the on-chain YieldVault.Decision struct.
type Decision struct {
	Timestamp        uint64
	BlockNumber      uint64
	TotalValueBefore *big.Int
	TotalValueAfter  *big.Int
	ConfidenceBps    uint16
	RationaleHash    [32]byte
	WeightsBps       []uint16
}

// New connects to the RPC endpoint and binds to the vault. privKeyHex may be
// empty for read-only access.
func New(ctx context.Context, rpcURL, vaultAddr, privKeyHex string) (*Client, error) {
	eth, err := ethclient.DialContext(ctx, rpcURL)
	if err != nil {
		return nil, fmt.Errorf("chain: dial %s: %w", rpcURL, err)
	}
	chainID, err := eth.ChainID(ctx)
	if err != nil {
		return nil, fmt.Errorf("chain: fetch chain id: %w", err)
	}
	if !common.IsHexAddress(vaultAddr) {
		return nil, fmt.Errorf("chain: invalid vault address %q", vaultAddr)
	}
	addr := common.HexToAddress(vaultAddr)

	c := &Client{
		eth:     eth,
		chainID: chainID,
		vault:   addr,
		vaultC:  bind.NewBoundContract(addr, yieldVaultABI, eth, eth, eth),
	}

	if privKeyHex != "" {
		key, err := crypto.HexToECDSA(strings.TrimPrefix(privKeyHex, "0x"))
		if err != nil {
			return nil, fmt.Errorf("chain: parse private key: %w", err)
		}
		c.key = key
		c.from = crypto.PubkeyToAddress(key.PublicKey)
	}
	return c, nil
}

// Close releases the underlying RPC connection.
func (c *Client) Close() { c.eth.Close() }

// ChainID returns the connected chain id.
func (c *Client) ChainID() int64 { return c.chainID.Int64() }

// From returns the agent address (zero if read-only).
func (c *Client) From() common.Address { return c.from }

// ReadOnly reports whether the client can send transactions.
func (c *Client) ReadOnly() bool { return c.key == nil }

// ---------------------------------------------------------------------------
// Vault reads
// ---------------------------------------------------------------------------

func (c *Client) callVault(ctx context.Context, method string, args ...interface{}) ([]interface{}, error) {
	var out []interface{}
	err := retryRPC(ctx, func() error {
		out = nil
		return c.vaultC.Call(&bind.CallOpts{Context: ctx}, &out, method, args...)
	})
	if err != nil {
		return nil, fmt.Errorf("chain: call vault.%s: %w", method, err)
	}
	return out, nil
}

// retryRPC retries fn with exponential backoff when the public RPC rate-limits
// us (HTTP 429 / "rate limit"). Other errors return immediately.
func retryRPC(ctx context.Context, fn func() error) error {
	const maxAttempts = 6
	backoff := 250 * time.Millisecond
	var err error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if err = fn(); err == nil || !isRateLimited(err) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
		}
		backoff *= 2
	}
	return err
}

func isRateLimited(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "429") || strings.Contains(s, "rate limit") ||
		strings.Contains(s, "too many requests")
}

// TotalValue returns the portfolio value in the numeraire (1e18-scaled).
func (c *Client) TotalValue(ctx context.Context) (*big.Int, error) {
	out, err := c.callVault(ctx, "totalValue")
	if err != nil {
		return nil, err
	}
	return out[0].(*big.Int), nil
}

// AssetsLength returns the number of held assets.
func (c *Client) AssetsLength(ctx context.Context) (int, error) {
	out, err := c.callVault(ctx, "assetsLength")
	if err != nil {
		return 0, err
	}
	return int(out[0].(*big.Int).Int64()), nil
}

// AssetAt returns the asset address at index i.
func (c *Client) AssetAt(ctx context.Context, i int) (common.Address, error) {
	out, err := c.callVault(ctx, "assets", big.NewInt(int64(i)))
	if err != nil {
		return common.Address{}, err
	}
	return out[0].(common.Address), nil
}

// CurrentWeightsBps returns the live allocation weights aligned with assets.
func (c *Client) CurrentWeightsBps(ctx context.Context) ([]uint16, error) {
	out, err := c.callVault(ctx, "currentWeightsBps")
	if err != nil {
		return nil, err
	}
	return out[0].([]uint16), nil
}

// TargetWeightBps returns the on-chain target weight for an asset.
func (c *Client) TargetWeightBps(ctx context.Context, asset common.Address) (uint16, error) {
	out, err := c.callVault(ctx, "targetWeightBps", asset)
	if err != nil {
		return 0, err
	}
	return uint16(out[0].(*big.Int).Uint64()), nil
}

// Agent returns the authorized agent address.
func (c *Client) Agent(ctx context.Context) (common.Address, error) {
	out, err := c.callVault(ctx, "agent")
	if err != nil {
		return common.Address{}, err
	}
	return out[0].(common.Address), nil
}

// DecisionsLength returns the number of recorded decisions.
func (c *Client) DecisionsLength(ctx context.Context) (uint64, error) {
	out, err := c.callVault(ctx, "decisionsLength")
	if err != nil {
		return 0, err
	}
	return out[0].(*big.Int).Uint64(), nil
}

// GetDecision returns a recorded decision by id.
func (c *Client) GetDecision(ctx context.Context, id uint64) (*Decision, error) {
	out, err := c.callVault(ctx, "getDecision", new(big.Int).SetUint64(id))
	if err != nil {
		return nil, err
	}
	return &Decision{
		Timestamp:        out[0].(uint64),
		BlockNumber:      out[1].(uint64),
		TotalValueBefore: out[2].(*big.Int),
		TotalValueAfter:  out[3].(*big.Int),
		ConfidenceBps:    out[4].(uint16),
		RationaleHash:    out[5].([32]byte),
		WeightsBps:       out[6].([]uint16),
	}, nil
}

// ---------------------------------------------------------------------------
// Asset (MockRWA) reads
// ---------------------------------------------------------------------------

// AssetInfo is the on-chain metadata + signals for one RWA token.
type AssetInfo struct {
	Address       common.Address
	Symbol        string
	Decimals      uint8
	APYBps        uint64
	VolatilityBps uint64
	ExchangeRate  *big.Int
	Balance       *big.Int // vault's balance of this asset
}

// AssetInfoAt loads the full info for the asset at index i.
func (c *Client) AssetInfoAt(ctx context.Context, i int) (*AssetInfo, error) {
	addr, err := c.AssetAt(ctx, i)
	if err != nil {
		return nil, err
	}
	return c.AssetInfo(ctx, addr)
}

// AssetInfo loads the full info for a specific asset address.
func (c *Client) AssetInfo(ctx context.Context, addr common.Address) (*AssetInfo, error) {
	token := bind.NewBoundContract(addr, mockRWAABI, c.eth, c.eth, c.eth)
	opts := &bind.CallOpts{Context: ctx}

	read := func(method string, args ...interface{}) ([]interface{}, error) {
		var out []interface{}
		err := retryRPC(ctx, func() error {
			out = nil
			return token.Call(opts, &out, method, args...)
		})
		if err != nil {
			return nil, fmt.Errorf("chain: call %s.%s: %w", addr.Hex(), method, err)
		}
		return out, nil
	}

	info := &AssetInfo{Address: addr}
	if out, err := read("symbol"); err != nil {
		return nil, err
	} else {
		info.Symbol = out[0].(string)
	}
	if out, err := read("decimals"); err != nil {
		return nil, err
	} else {
		info.Decimals = out[0].(uint8)
	}
	if out, err := read("apyBps"); err != nil {
		return nil, err
	} else {
		info.APYBps = out[0].(*big.Int).Uint64()
	}
	if out, err := read("volatilityBps"); err != nil {
		return nil, err
	} else {
		info.VolatilityBps = out[0].(*big.Int).Uint64()
	}
	if out, err := read("exchangeRate"); err != nil {
		return nil, err
	} else {
		info.ExchangeRate = out[0].(*big.Int)
	}
	if out, err := read("balanceOf", c.vault); err != nil {
		return nil, err
	} else {
		info.Balance = out[0].(*big.Int)
	}
	return info, nil
}

// ---------------------------------------------------------------------------
// Writes
// ---------------------------------------------------------------------------

func (c *Client) transactor(ctx context.Context) (*bind.TransactOpts, error) {
	if c.key == nil {
		return nil, fmt.Errorf("chain: no key configured (read-only)")
	}
	opts, err := bind.NewKeyedTransactorWithChainID(c.key, c.chainID)
	if err != nil {
		return nil, fmt.Errorf("chain: build transactor: %w", err)
	}
	opts.Context = ctx
	return opts, nil
}

// Rebalance submits a rebalance transaction and waits for the receipt.
func (c *Client) Rebalance(
	ctx context.Context,
	weights []uint16,
	rationaleHash [32]byte,
	confidenceBps uint16,
) (common.Hash, *types.Receipt, error) {
	opts, err := c.transactor(ctx)
	if err != nil {
		return common.Hash{}, nil, err
	}
	tx, err := c.vaultC.Transact(opts, "rebalance", weights, rationaleHash, confidenceBps)
	if err != nil {
		return common.Hash{}, nil, fmt.Errorf("chain: send rebalance: %w", err)
	}
	rcpt, err := bind.WaitMined(ctx, c.eth, tx)
	if err != nil {
		return tx.Hash(), nil, fmt.Errorf("chain: wait rebalance %s: %w", tx.Hash().Hex(), err)
	}
	return tx.Hash(), rcpt, nil
}

// Harvest checkpoints accrued yield across all assets.
func (c *Client) Harvest(ctx context.Context) (common.Hash, *types.Receipt, error) {
	opts, err := c.transactor(ctx)
	if err != nil {
		return common.Hash{}, nil, err
	}
	tx, err := c.vaultC.Transact(opts, "harvest")
	if err != nil {
		return common.Hash{}, nil, fmt.Errorf("chain: send harvest: %w", err)
	}
	rcpt, err := bind.WaitMined(ctx, c.eth, tx)
	if err != nil {
		return tx.Hash(), nil, fmt.Errorf("chain: wait harvest %s: %w", tx.Hash().Hex(), err)
	}
	return tx.Hash(), rcpt, nil
}
