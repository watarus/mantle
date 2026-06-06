// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

import { Test } from "forge-std/Test.sol";
import { MockRWA } from "../src/MockRWA.sol";
import { MockSwapRouter } from "../src/MockSwapRouter.sol";
import { YieldVault } from "../src/YieldVault.sol";

contract YieldVaultTest is Test {
    MockRWA cash; // mUSDY stable cash leg (low apy)
    MockRWA eth; // mETH yield leg
    MockRWA tbill; // mUSDY-T treasury leg
    MockSwapRouter router;
    YieldVault vault;

    address owner = address(this);
    address agent = address(0xA9E27);
    address alice = address(0xA11CE);

    uint256 constant E18 = 1e18;

    function setUp() public {
        cash = new MockRWA("Mock USDY", "mUSDY", 50, 50); // 0.5% apy, low vol
        eth = new MockRWA("Mock ETH", "mETH", 400, 1200); // 4% apy, high vol
        tbill = new MockRWA("Mock T-Bill", "mUSDY-T", 520, 80); // 5.2% apy, low vol

        router = new MockSwapRouter(0); // zero fee for deterministic accounting

        vault = new YieldVault(owner, router);

        // Router & vault need minter rights to swap / fund.
        cash.setMinter(address(router), true);
        eth.setMinter(address(router), true);
        tbill.setMinter(address(router), true);
        cash.setMinter(address(vault), true);
        eth.setMinter(address(vault), true);
        tbill.setMinter(address(vault), true);

        vault.addAsset(address(cash), 4000);
        vault.addAsset(address(eth), 3000);
        vault.addAsset(address(tbill), 3000);

        vault.setAgent(agent);
    }

    function _seed() internal {
        // Seed the portfolio entirely in cash, then let the agent allocate.
        vault.fund(address(cash), 1_000_000 * E18);
    }

    function test_setup_initialState() public view {
        assertEq(vault.assetsLength(), 3);
        assertEq(vault.agent(), agent);
        assertEq(address(vault.router()), address(router));
        assertEq(vault.pricePerShare(), E18);
    }

    function test_fund_increasesTotalValue() public {
        _seed();
        assertEq(vault.totalValue(), 1_000_000 * E18);
        assertEq(vault.assetValue(address(cash)), 1_000_000 * E18);
    }

    function test_rebalance_movesTowardTargetWeights() public {
        _seed();
        uint16[] memory w = new uint16[](3);
        w[0] = 4000;
        w[1] = 3000;
        w[2] = 3000;

        vm.prank(agent);
        uint256 id = vault.rebalance(w, keccak256("thesis: balanced base allocation"), 7500);

        assertEq(id, 0);
        assertEq(vault.decisionsLength(), 1);

        uint16[] memory cur = vault.currentWeightsBps();
        // Within 1 bp of target (integer rounding).
        assertApproxEqAbs(cur[0], 4000, 1);
        assertApproxEqAbs(cur[1], 3000, 1);
        assertApproxEqAbs(cur[2], 3000, 1);
    }

    function test_rebalance_recordsImmutableDecision() public {
        _seed();
        uint16[] memory w = new uint16[](3);
        w[0] = 2000;
        w[1] = 5000;
        w[2] = 3000;

        bytes32 hash = keccak256("thesis: risk-on, mETH momentum strong");
        vm.prank(agent);
        vault.rebalance(w, hash, 6200);

        (
            ,
            ,
            uint256 tvBefore,
            uint256 tvAfter,
            uint16 confidence,
            bytes32 rationaleHash,
            uint16[] memory weights
        ) = vault.getDecision(0);

        assertEq(confidence, 6200);
        assertEq(rationaleHash, hash);
        assertEq(weights[1], 5000);
        // Zero-fee router => value preserved across the rebalance.
        assertEq(tvBefore, tvAfter);
    }

    function test_rebalance_revertsOnBadWeightSum() public {
        _seed();
        uint16[] memory w = new uint16[](3);
        w[0] = 5000;
        w[1] = 3000;
        w[2] = 3000; // sums to 11000
        vm.prank(agent);
        vm.expectRevert(YieldVault.BadWeights.selector);
        vault.rebalance(w, bytes32(0), 5000);
    }

    function test_rebalance_revertsForNonAgent() public {
        _seed();
        uint16[] memory w = new uint16[](3);
        w[0] = 4000;
        w[1] = 3000;
        w[2] = 3000;
        vm.prank(alice);
        vm.expectRevert(YieldVault.NotAgent.selector);
        vault.rebalance(w, bytes32(0), 5000);
    }

    function test_yieldAccruesOverTime() public {
        _seed();
        // Allocate to the high-yield treasury leg.
        uint16[] memory w = new uint16[](3);
        w[0] = 1000;
        w[1] = 0;
        w[2] = 9000;
        vm.prank(agent);
        vault.rebalance(w, keccak256("max carry"), 8000);

        uint256 before = vault.totalValue();
        vm.warp(block.timestamp + 365 days);
        vault.harvest();
        uint256 afterValue = vault.totalValue();
        assertGt(afterValue, before, "yield should accrue");
    }

    function test_deposit_and_redeem_inKind() public {
        _seed();
        // Allocate across legs first.
        uint16[] memory w = new uint16[](3);
        w[0] = 4000;
        w[1] = 3000;
        w[2] = 3000;
        vm.prank(agent);
        vault.rebalance(w, keccak256("balanced"), 7000);

        // Give alice some cash and let her deposit.
        cash.setMinter(owner, true);
        cash.mint(alice, 100_000 * E18);
        vm.startPrank(alice);
        cash.approve(address(vault), type(uint256).max);
        uint256 shares = vault.deposit(100_000 * E18);
        vm.stopPrank();
        assertGt(shares, 0);

        uint256 ethBefore = eth.balanceOf(alice);
        vm.prank(alice);
        vault.redeem(shares);
        // In-kind redemption returns a slice of every asset, including mETH.
        assertGt(eth.balanceOf(alice), ethBefore);
        assertEq(vault.sharesOf(alice), 0);
    }

    function test_swapRouter_valuePreservingZeroFee() public {
        cash.setMinter(owner, true);
        cash.mint(address(this), 1000 * E18);
        cash.approve(address(router), type(uint256).max);
        uint256 valBefore = (cash.balanceOf(address(this)) * cash.exchangeRate()) / E18;
        uint256 out = router.swap(address(cash), address(eth), 1000 * E18);
        uint256 valAfter = (out * eth.exchangeRate()) / E18;
        assertApproxEqAbs(valAfter, valBefore, 1);
    }

    function test_swapRouter_feeReducesOutputValue() public {
        MockSwapRouter feeRouter = new MockSwapRouter(50); // 0.5%
        cash.setMinter(address(feeRouter), true);
        eth.setMinter(address(feeRouter), true);
        cash.setMinter(owner, true);
        cash.mint(address(this), 1000 * E18);
        cash.approve(address(feeRouter), type(uint256).max);
        uint256 valBefore = 1000 * E18;
        uint256 out = feeRouter.swap(address(cash), address(eth), 1000 * E18);
        uint256 valAfter = (out * eth.exchangeRate()) / E18;
        assertLt(valAfter, valBefore);
        assertApproxEqRel(valAfter, (valBefore * 9950) / 10000, 1e15);
    }
}
