// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

import { ERC20 } from "./base/ERC20.sol";
import { Ownable } from "./base/Ownable.sol";

/// @title MockRWA
/// @notice A mock yield-bearing real-world-asset token used to emulate Mantle
///         RWAs such as USDY (Ondo) and mETH on testnet. Yield accrues linearly
///         via a configurable APY expressed in basis points. The exchange rate
///         (asset value per token, scaled by 1e18) grows over time, mirroring a
///         rebasing-by-price RWA. The agent reads `exchangeRate()` and `apyBps()`
///         as on-chain risk/return signals.
contract MockRWA is ERC20, Ownable {
    /// @notice Annual percentage yield in basis points (e.g. 500 = 5.00%).
    uint256 public apyBps;

    /// @notice Last timestamp at which the exchange rate was checkpointed.
    uint256 public lastAccrual;

    /// @notice Stored exchange rate at `lastAccrual`, scaled by 1e18.
    uint256 public storedRate;

    /// @notice Volatility hint in basis points, used by the agent as a risk
    ///         signal. Higher = riskier. Owner/oracle adjustable on testnet.
    uint256 public volatilityBps;

    /// @notice Addresses allowed to mint/burn (the vault and swap router).
    mapping(address => bool) public isMinter;

    uint256 private constant ONE = 1e18;
    uint256 private constant YEAR = 365 days;
    uint256 private constant BPS = 10_000;

    event ApyUpdated(uint256 oldApyBps, uint256 newApyBps);
    event VolatilityUpdated(uint256 oldVolBps, uint256 newVolBps);
    event Minted(address indexed to, uint256 amount);
    event MinterUpdated(address indexed minter, bool allowed);

    error NotMinter();

    modifier onlyMinter() {
        if (msg.sender != owner && !isMinter[msg.sender]) revert NotMinter();
        _;
    }

    constructor(string memory _name, string memory _symbol, uint256 _apyBps, uint256 _volatilityBps)
        ERC20(_name, _symbol, 18)
        Ownable(msg.sender)
    {
        apyBps = _apyBps;
        volatilityBps = _volatilityBps;
        storedRate = ONE;
        lastAccrual = block.timestamp;
    }

    /// @notice Current exchange rate (asset value per token), scaled by 1e18.
    ///         Grows linearly with elapsed time at the configured APY.
    function exchangeRate() public view returns (uint256) {
        uint256 elapsed = block.timestamp - lastAccrual;
        if (elapsed == 0 || apyBps == 0) return storedRate;
        uint256 growth = (storedRate * apyBps * elapsed) / (BPS * YEAR);
        return storedRate + growth;
    }

    /// @notice Checkpoint the exchange rate. Anyone may call; rate is monotonic.
    function accrue() public returns (uint256 rate) {
        rate = exchangeRate();
        storedRate = rate;
        lastAccrual = block.timestamp;
    }

    /// @notice Mint tokens. Callable by the owner or an authorized minter
    ///         (the vault for capital inflows, the swap router for swaps).
    function mint(address to, uint256 amount) external onlyMinter {
        _mint(to, amount);
        emit Minted(to, amount);
    }

    /// @notice Burn tokens from an account. Used by the swap router to convert
    ///         between assets at the oracle exchange rate.
    function burn(address from, uint256 amount) external onlyMinter {
        _burn(from, amount);
    }

    function setMinter(address minter, bool allowed) external onlyOwner {
        isMinter[minter] = allowed;
        emit MinterUpdated(minter, allowed);
    }

    function setApyBps(uint256 newApyBps) external onlyOwner {
        accrue();
        emit ApyUpdated(apyBps, newApyBps);
        apyBps = newApyBps;
    }

    function setVolatilityBps(uint256 newVolBps) external onlyOwner {
        emit VolatilityUpdated(volatilityBps, newVolBps);
        volatilityBps = newVolBps;
    }
}
