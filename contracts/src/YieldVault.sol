// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

import { IMockRWA } from "./interfaces/IMockRWA.sol";
import { MockSwapRouter } from "./MockSwapRouter.sol";
import { Ownable } from "./base/Ownable.sol";

/// @title YieldVault
/// @notice An on-chain, AI-managed RWA yield portfolio for the Mantle "Turing
///         Test" hackathon (AI x RWA track).
///
///         The vault holds a basket of mock RWA assets (e.g. a stable cash leg
///         `mUSDY`, plus yield/risk legs `mETH`, `mUSDY-T`). An off-chain
///         autonomous agent observes on-chain signals (APY, volatility,
///         drift-from-target) and periodically calls `rebalance`, supplying new
///         target weights together with a hash of its reasoning and a confidence
///         score. Every decision is recorded immutably on-chain — the "immutable
///         trace" the hackathon judges evaluate.
///
///         Capital accounting uses ERC4626-style shares: depositors add the cash
///         asset and receive shares proportional to portfolio value; redemptions
///         are paid in-kind (a proportional slice of every held asset), which is
///         value-preserving and needs no forced liquidation.
contract YieldVault is Ownable {
    // --------------------------------------------------------------------- //
    //                               Storage                                 //
    // --------------------------------------------------------------------- //

    /// @notice Held assets. `assets[0]` is the numeraire / cash leg used as the
    ///         routing hub for rebalances and the deposit asset.
    address[] public assets;
    mapping(address => bool) public isAsset;

    /// @notice Target allocation per asset, in basis points (sum == 10_000).
    mapping(address => uint256) public targetWeightBps;

    /// @notice The autonomous agent authorized to rebalance.
    address public agent;

    /// @notice Oracle-priced swap venue used to execute rebalances.
    MockSwapRouter public router;

    // ERC4626-lite share accounting.
    uint256 public totalShares;
    mapping(address => uint256) public sharesOf;

    /// @notice An immutable record of one agent rebalancing decision.
    struct Decision {
        uint64 timestamp;
        uint64 blockNumber;
        uint256 totalValueBefore;
        uint256 totalValueAfter;
        uint16 confidenceBps;
        bytes32 rationaleHash; // keccak256 of the agent's natural-language thesis
        uint16[] weightsBps; // target weights, aligned with `assets`
    }

    Decision[] public decisions;

    uint256 private constant ONE = 1e18;
    uint256 private constant BPS = 10_000;

    // --------------------------------------------------------------------- //
    //                                Events                                 //
    // --------------------------------------------------------------------- //

    event AgentUpdated(address indexed previousAgent, address indexed newAgent);
    event RouterUpdated(address indexed previousRouter, address indexed newRouter);
    event AssetAdded(address indexed asset, uint256 weightBps);
    event Funded(address indexed asset, uint256 amount);
    event Deposited(address indexed user, uint256 assets, uint256 shares);
    event Redeemed(address indexed user, uint256 shares);
    event Harvested(uint256 totalValue);
    event Rebalanced(
        uint256 indexed decisionId,
        bytes32 indexed rationaleHash,
        uint16 confidenceBps,
        uint256 totalValueBefore,
        uint256 totalValueAfter
    );

    error NotAgent();
    error UnknownAsset();
    error BadWeights();
    error NoAssets();

    // --------------------------------------------------------------------- //
    //                              Construction                             //
    // --------------------------------------------------------------------- //

    constructor(address _owner, MockSwapRouter _router) Ownable(_owner) {
        router = _router;
        agent = _owner; // owner acts as agent until a dedicated key is set
        emit RouterUpdated(address(0), address(_router));
        emit AgentUpdated(address(0), _owner);
    }

    modifier onlyAgent() {
        if (msg.sender != agent && msg.sender != owner) revert NotAgent();
        _;
    }

    // --------------------------------------------------------------------- //
    //                            Admin / setup                              //
    // --------------------------------------------------------------------- //

    function setAgent(address newAgent) external onlyOwner {
        require(newAgent != address(0), "zero agent");
        emit AgentUpdated(agent, newAgent);
        agent = newAgent;
    }

    function setRouter(MockSwapRouter newRouter) external onlyOwner {
        emit RouterUpdated(address(router), address(newRouter));
        router = newRouter;
    }

    /// @notice Register an asset and its initial target weight. Weights across
    ///         all assets must sum to 10_000 once setup is complete (enforced on
    ///         rebalance, not here, so assets can be added incrementally).
    function addAsset(address asset, uint256 weightBps) external onlyOwner {
        require(!isAsset[asset], "already added");
        require(weightBps <= BPS, "weight too high");
        isAsset[asset] = true;
        assets.push(asset);
        targetWeightBps[asset] = weightBps;
        // Approve the router to pull this asset during swaps (defensive; the
        // router burns directly via its minter role, but approval keeps the
        // vault compatible with a real DEX router too).
        IMockRWA(asset).approve(address(router), type(uint256).max);
        emit AssetAdded(asset, weightBps);
    }

    /// @notice Mint `amount` of `asset` directly into the vault to simulate a
    ///         capital inflow on testnet. The vault must be a minter on `asset`.
    function fund(address asset, uint256 amount) external onlyOwner {
        if (!isAsset[asset]) revert UnknownAsset();
        IMockRWA(asset).mint(address(this), amount);
        emit Funded(asset, amount);
    }

    // --------------------------------------------------------------------- //
    //                               Views                                   //
    // --------------------------------------------------------------------- //

    function assetsLength() external view returns (uint256) {
        return assets.length;
    }

    function decisionsLength() external view returns (uint256) {
        return decisions.length;
    }

    /// @notice Value of one asset's vault holding, denominated in the common
    ///         numeraire (1e18 == one unit of account).
    function assetValue(address asset) public view returns (uint256) {
        uint256 bal = IMockRWA(asset).balanceOf(address(this));
        return (bal * IMockRWA(asset).exchangeRate()) / ONE;
    }

    /// @notice Total portfolio value across all assets, in the numeraire.
    function totalValue() public view returns (uint256 total) {
        uint256 n = assets.length;
        for (uint256 i = 0; i < n; i++) {
            total += assetValue(assets[i]);
        }
    }

    /// @notice Current allocation weights (bps) aligned with `assets`.
    function currentWeightsBps() external view returns (uint16[] memory weights) {
        uint256 tv = totalValue();
        uint256 n = assets.length;
        weights = new uint16[](n);
        if (tv == 0) return weights;
        for (uint256 i = 0; i < n; i++) {
            weights[i] = uint16((assetValue(assets[i]) * BPS) / tv);
        }
    }

    /// @notice Price of one share in the numeraire (1e18-scaled). 1e18 if empty.
    function pricePerShare() public view returns (uint256) {
        if (totalShares == 0) return ONE;
        return (totalValue() * ONE) / totalShares;
    }

    function getDecision(uint256 id)
        external
        view
        returns (
            uint64 timestamp,
            uint64 blockNumber,
            uint256 totalValueBefore,
            uint256 totalValueAfter,
            uint16 confidenceBps,
            bytes32 rationaleHash,
            uint16[] memory weightsBps
        )
    {
        Decision storage d = decisions[id];
        return (
            d.timestamp,
            d.blockNumber,
            d.totalValueBefore,
            d.totalValueAfter,
            d.confidenceBps,
            d.rationaleHash,
            d.weightsBps
        );
    }

    // --------------------------------------------------------------------- //
    //                          Deposits / redemptions                       //
    // --------------------------------------------------------------------- //

    /// @notice Deposit `amount` of the cash asset (`assets[0]`) and mint shares.
    function deposit(uint256 amount) external returns (uint256 shares) {
        if (assets.length == 0) revert NoAssets();
        require(amount > 0, "zero amount");
        address cash = assets[0];

        uint256 tvBefore = totalValue();
        IMockRWA(cash).transferFrom(msg.sender, address(this), amount);
        uint256 addedValue = (amount * IMockRWA(cash).exchangeRate()) / ONE;

        shares = totalShares == 0 || tvBefore == 0
            ? addedValue
            : (addedValue * totalShares) / tvBefore;

        totalShares += shares;
        sharesOf[msg.sender] += shares;
        emit Deposited(msg.sender, amount, shares);
    }

    /// @notice Redeem `shares` for a proportional in-kind slice of every asset.
    function redeem(uint256 shares) external {
        require(shares > 0 && shares <= sharesOf[msg.sender], "bad shares");
        uint256 supply = totalShares;

        sharesOf[msg.sender] -= shares;
        totalShares -= shares;

        uint256 n = assets.length;
        for (uint256 i = 0; i < n; i++) {
            address asset = assets[i];
            uint256 bal = IMockRWA(asset).balanceOf(address(this));
            uint256 out = (bal * shares) / supply;
            if (out > 0) IMockRWA(asset).transfer(msg.sender, out);
        }
        emit Redeemed(msg.sender, shares);
    }

    // --------------------------------------------------------------------- //
    //                              Yield harvest                            //
    // --------------------------------------------------------------------- //

    /// @notice Checkpoint accrued yield on every asset so portfolio value and
    ///         share price reflect the latest exchange rates.
    function harvest() public {
        uint256 n = assets.length;
        for (uint256 i = 0; i < n; i++) {
            IMockRWA(assets[i]).accrue();
        }
        emit Harvested(totalValue());
    }

    // --------------------------------------------------------------------- //
    //                          Agent rebalancing                            //
    // --------------------------------------------------------------------- //

    /// @notice Execute an AI-driven rebalance toward `newWeightsBps`, recording
    ///         the decision (weights, confidence, reasoning hash) on-chain.
    /// @param newWeightsBps Target weights aligned with `assets`; must sum 10_000.
    /// @param rationaleHash keccak256 of the agent's natural-language thesis.
    /// @param confidenceBps Agent confidence in this allocation (0..10_000).
    function rebalance(uint16[] calldata newWeightsBps, bytes32 rationaleHash, uint16 confidenceBps)
        external
        onlyAgent
        returns (uint256 decisionId)
    {
        uint256 n = assets.length;
        if (n == 0) revert NoAssets();
        if (newWeightsBps.length != n) revert BadWeights();
        if (confidenceBps > BPS) revert BadWeights();

        uint256 sum;
        for (uint256 i = 0; i < n; i++) {
            sum += newWeightsBps[i];
            targetWeightBps[assets[i]] = newWeightsBps[i];
        }
        if (sum != BPS) revert BadWeights();

        // Refresh yield, then execute the reallocation through the cash hub.
        harvest();
        uint256 tvBefore = totalValue();
        _reallocate(newWeightsBps, tvBefore);
        uint256 tvAfter = totalValue();

        decisionId = decisions.length;
        uint16[] memory stored = new uint16[](n);
        for (uint256 i = 0; i < n; i++) {
            stored[i] = newWeightsBps[i];
        }
        decisions.push(
            Decision({
                timestamp: uint64(block.timestamp),
                blockNumber: uint64(block.number),
                totalValueBefore: tvBefore,
                totalValueAfter: tvAfter,
                confidenceBps: confidenceBps,
                rationaleHash: rationaleHash,
                weightsBps: stored
            })
        );

        emit Rebalanced(decisionId, rationaleHash, confidenceBps, tvBefore, tvAfter);
    }

    /// @dev Two-pass rebalance through the cash leg (`assets[0]`): first sell
    ///      every over-allocated non-cash asset into cash, then buy every
    ///      under-allocated non-cash asset from cash. Residual settles in cash.
    function _reallocate(uint16[] calldata weights, uint256 tv) internal {
        if (tv == 0) return;
        uint256 n = assets.length;
        address cash = assets[0];

        // Pass 1: sell overweight legs into cash.
        for (uint256 i = 1; i < n; i++) {
            address asset = assets[i];
            uint256 curVal = assetValue(asset);
            uint256 tgtVal = (tv * weights[i]) / BPS;
            if (curVal > tgtVal) {
                uint256 excessVal = curVal - tgtVal;
                uint256 amountIn = (excessVal * ONE) / IMockRWA(asset).exchangeRate();
                if (amountIn > 0) router.swap(asset, cash, amountIn);
            }
        }

        // Pass 2: buy underweight legs from available cash.
        for (uint256 i = 1; i < n; i++) {
            address asset = assets[i];
            uint256 curVal = assetValue(asset);
            uint256 tgtVal = (tv * weights[i]) / BPS;
            if (tgtVal > curVal) {
                uint256 needVal = tgtVal - curVal;
                uint256 cashRate = IMockRWA(cash).exchangeRate();
                uint256 amountIn = (needVal * ONE) / cashRate;
                uint256 cashBal = IMockRWA(cash).balanceOf(address(this));
                if (amountIn > cashBal) amountIn = cashBal; // clamp for fee drift
                if (amountIn > 0) router.swap(cash, asset, amountIn);
            }
        }
    }
}
