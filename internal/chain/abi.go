package chain

import (
	_ "embed"
	"fmt"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"strings"
)

//go:embed abi/YieldVault.json
var yieldVaultABIJSON string

//go:embed abi/MockRWA.json
var mockRWAABIJSON string

//go:embed abi/MockSwapRouter.json
var mockSwapRouterABIJSON string

func mustABI(name, j string) abi.ABI {
	parsed, err := abi.JSON(strings.NewReader(j))
	if err != nil {
		panic(fmt.Sprintf("chain: parse %s ABI: %v", name, err))
	}
	return parsed
}

var (
	yieldVaultABI     = mustABI("YieldVault", yieldVaultABIJSON)
	mockRWAABI        = mustABI("MockRWA", mockRWAABIJSON)
	mockSwapRouterABI = mustABI("MockSwapRouter", mockSwapRouterABIJSON)
)
