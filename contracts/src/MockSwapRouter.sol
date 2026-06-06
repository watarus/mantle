// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

import { IMockRWA } from "./interfaces/IMockRWA.sol";
import { Ownable } from "./base/Ownable.sol";

/// @title MockSwapRouter
/// @notice Oracle-priced, value-preserving swap venue for the mock RWA assets.
///         On a real deployment this role is filled by Mantle DEXs (Merchant
///         Moe, Agni) or Byreal routing; on testnet we mint/burn at each asset's
///         `exchangeRate()` so rebalances move real ERC20 balances without
///         needing seeded liquidity pools. A configurable fee (bps) emulates
///         slippage/spread so the agent's decisions have a realistic cost.
contract MockSwapRouter is Ownable {
    /// @notice Swap fee in basis points applied to the output value.
    uint256 public feeBps;

    uint256 private constant ONE = 1e18;
    uint256 private constant BPS = 10_000;

    event Swapped(
        address indexed caller,
        address indexed fromAsset,
        address indexed toAsset,
        uint256 amountIn,
        uint256 amountOut
    );
    event FeeUpdated(uint256 oldFeeBps, uint256 newFeeBps);

    constructor(uint256 _feeBps) Ownable(msg.sender) {
        require(_feeBps <= BPS, "fee too high");
        feeBps = _feeBps;
    }

    function setFeeBps(uint256 newFeeBps) external onlyOwner {
        require(newFeeBps <= BPS, "fee too high");
        emit FeeUpdated(feeBps, newFeeBps);
        feeBps = newFeeBps;
    }

    /// @notice Quote the output amount for a swap at current oracle rates.
    function quote(address fromAsset, address toAsset, uint256 amountIn)
        public
        view
        returns (uint256 amountOut)
    {
        uint256 rateFrom = IMockRWA(fromAsset).exchangeRate();
        uint256 rateTo = IMockRWA(toAsset).exchangeRate();
        uint256 valueIn = (amountIn * rateFrom) / ONE;
        uint256 valueOut = valueIn - (valueIn * feeBps) / BPS;
        amountOut = (valueOut * ONE) / rateTo;
    }

    /// @notice Swap `amountIn` of `fromAsset` for `toAsset` at oracle rates.
    ///         Burns the input from the caller and mints the output to it; the
    ///         router must be an authorized minter on both assets.
    function swap(address fromAsset, address toAsset, uint256 amountIn)
        external
        returns (uint256 amountOut)
    {
        require(fromAsset != toAsset, "same asset");
        require(amountIn > 0, "zero amountIn");
        amountOut = quote(fromAsset, toAsset, amountIn);

        IMockRWA(fromAsset).burn(msg.sender, amountIn);
        IMockRWA(toAsset).mint(msg.sender, amountOut);

        emit Swapped(msg.sender, fromAsset, toAsset, amountIn, amountOut);
    }
}
