// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

/// @title IMockRWA
/// @notice Subset of the MockRWA / ERC20 surface the vault and router rely on.
interface IMockRWA {
    function decimals() external view returns (uint8);
    function balanceOf(address account) external view returns (uint256);
    function transfer(address to, uint256 amount) external returns (bool);
    function transferFrom(address from, address to, uint256 amount) external returns (bool);
    function approve(address spender, uint256 amount) external returns (bool);

    function exchangeRate() external view returns (uint256);
    function apyBps() external view returns (uint256);
    function volatilityBps() external view returns (uint256);
    function accrue() external returns (uint256);

    function mint(address to, uint256 amount) external;
    function burn(address from, uint256 amount) external;
}
