// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

import { Script } from "forge-std/Script.sol";
import { console2 } from "forge-std/console2.sol";
import { MockRWA } from "../src/MockRWA.sol";
import { MockSwapRouter } from "../src/MockSwapRouter.sol";
import { YieldVault } from "../src/YieldVault.sol";

/// @notice Deploys the full AI-managed RWA vault stack to Mantle Sepolia.
///
/// Usage:
///   forge script script/Deploy.s.sol:Deploy \
///     --rpc-url mantle_sepolia --broadcast --private-key $PRIVATE_KEY
///
/// Env:
///   AGENT_ADDRESS  (optional) autonomous agent key authorized to rebalance.
///                  Defaults to the deployer.
///   SWAP_FEE_BPS   (optional) router fee in bps. Defaults to 10 (0.10%).
contract Deploy is Script {
    function run() external {
        uint256 pk = vm.envUint("PRIVATE_KEY");
        address deployer = vm.addr(pk);
        address agent = vm.envOr("AGENT_ADDRESS", deployer);
        uint256 feeBps = vm.envOr("SWAP_FEE_BPS", uint256(10));

        vm.startBroadcast(pk);

        // 1. Mock RWA assets (cash leg + two yield legs).
        MockRWA cash = new MockRWA("Mock USDY", "mUSDY", 50, 50); // 0.5% apy
        MockRWA eth = new MockRWA("Mock mETH", "mETH", 400, 1200); // 4% apy, vol
        MockRWA tbill = new MockRWA("Mock Treasury", "mUSDY-T", 520, 80); // 5.2% apy

        // 2. Oracle-priced swap venue.
        MockSwapRouter router = new MockSwapRouter(feeBps);

        // 3. The AI-managed vault.
        YieldVault vault = new YieldVault(deployer, router);

        // 4. Wire minter permissions (router for swaps, vault for funding).
        cash.setMinter(address(router), true);
        eth.setMinter(address(router), true);
        tbill.setMinter(address(router), true);
        cash.setMinter(address(vault), true);
        eth.setMinter(address(vault), true);
        tbill.setMinter(address(vault), true);

        // 5. Register assets with an initial conservative target allocation.
        vault.addAsset(address(cash), 4000); // 40% cash
        vault.addAsset(address(eth), 2000); // 20% mETH
        vault.addAsset(address(tbill), 4000); // 40% treasury

        // 6. Seed the portfolio with starting capital (entirely in cash).
        vault.fund(address(cash), 1_000_000 ether);

        // 7. Hand control to the autonomous agent key.
        vault.setAgent(agent);

        vm.stopBroadcast();

        console2.log("=== Mantle Autonomous Yield Agent: deployment ===");
        console2.log("deployer     ", deployer);
        console2.log("agent        ", agent);
        console2.log("MockSwapRouter", address(router));
        console2.log("mUSDY (cash) ", address(cash));
        console2.log("mETH         ", address(eth));
        console2.log("mUSDY-T      ", address(tbill));
        console2.log("YieldVault   ", address(vault));
        console2.log("totalValue   ", vault.totalValue());
    }
}
