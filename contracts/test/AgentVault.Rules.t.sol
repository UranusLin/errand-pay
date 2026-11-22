// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {Test, Vm} from "forge-std/Test.sol";
import {AgentVault} from "../src/AgentVault.sol";
import {PaymentChannel} from "../src/PaymentChannel.sol";
import {Escrow} from "../src/Escrow.sol";
import {VaultTypes} from "../src/libraries/VaultTypes.sol";
import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {MockTUSD8} from "./mocks/MockTUSD8.sol";
import {Sigs} from "./utils/Sigs.sol";

contract AgentVaultHarness is AgentVault {
    constructor(address o, IERC20 t, PaymentChannel c, Escrow e, VaultTypes.Rules memory r)
        AgentVault(o, t, c, e, r)
    {}

    function spend(uint128 amount) external {
        _spend(amount);
    }
}

contract AgentVaultRulesTest is Test {
    AgentVault internal vault;
    AgentVault internal vaultB;
    MockTUSD8 internal token;
    PaymentChannel internal channel;
    Escrow internal escrow;

    uint256 internal ownerPk = 0xA11CE;
    address internal owner;
    address internal relayer = address(0xE1A7);
    address internal stranger = address(0xCAFE);
    address internal payee = address(0xB0B);

    bytes32 internal constant KAT_DIGEST =
        0x210d62467f87eb218baad6a4c70d96cc938395588f4da28d7cf8a17af2ef746b;

    event RulesUpdated(VaultTypes.Rules rules);
    event PayeeSet(address indexed payee, bool allowed);
    event Paused(bool paused);

    function setUp() public {
        vm.warp(1_000_000);
        owner = vm.addr(ownerPk);
        token = new MockTUSD8(address(this));
        channel = new PaymentChannel();
        escrow = new Escrow(IERC20(address(token)), 600, address(0xA2B));
        VaultTypes.Rules memory r = VaultTypes.Rules(100e6, 10e6, false);
        vault = new AgentVault(owner, IERC20(address(token)), channel, escrow, r);
        vaultB = new AgentVault(owner, IERC20(address(token)), channel, escrow, r);
    }

    function test_typehashes() public pure {
        assertEq(
            VaultTypes.OWNER_OP_TYPEHASH,
            keccak256("OwnerOp(bytes32 dataHash,uint256 nonce,uint64 deadline)")
        );
        assertEq(
            VaultTypes.INTENT_TYPEHASH,
            keccak256(
                "Intent(bytes32 taskId,address sessionKey,uint128 budget,uint128 hotAllowance,uint64 expiry,address[] merchants,uint128 maxPerPurchase,bytes32 constraintsHash)"
            )
        );
        assertEq(
            VaultTypes.SESSION_OP_TYPEHASH,
            keccak256("SessionOp(bytes32 taskId,bytes32 actionHash,uint256 nonce,uint64 deadline)")
        );
        assertEq(
            VaultTypes.CART_TYPEHASH,
            keccak256(
                "Cart(bytes32 taskId,bytes32 intentHash,bytes32 orderId,address merchant,uint128 amount,bytes32 itemsHash,uint64 fulfillBy,uint64 expiry)"
            )
        );
    }

    function test_hashIntent_encodesMerchantsAsPackedHash() public pure {
        address[] memory m = new address[](2);
        m[0] = address(0x1);
        m[1] = address(0x2);
        VaultTypes.Intent memory i = VaultTypes.Intent(
            bytes32(uint256(1)), address(0x5), 7, 3, 99, m, 2, bytes32(uint256(9))
        );
        bytes32 expected = keccak256(
            abi.encode(
                VaultTypes.INTENT_TYPEHASH,
                bytes32(uint256(1)),
                address(0x5),
                uint128(7),
                uint128(3),
                uint64(99),
                keccak256(abi.encode(address(0x1), address(0x2))),
                uint128(2),
                bytes32(uint256(9))
            )
        );
        assertEq(VaultTypes.hashIntent(i), expected);
    }

    function test_ownerSetsRules() public {
        VaultTypes.Rules memory r = VaultTypes.Rules(50e6, 5e6, false);
        vm.expectEmit(address(vault));
        emit RulesUpdated(r);
        vm.prank(owner);
        vault.setRules(r);
        VaultTypes.Rules memory got = vault.rules();
        assertEq(got.dailyLimit, 50e6);
        assertEq(got.autoApproveThreshold, 5e6);
        assertEq(vault.remainingToday(), 50e6);
    }

    function test_setRules_emitsPausedWhenFlagChanges() public {
        VaultTypes.Rules memory r = VaultTypes.Rules(50e6, 5e6, true);
        vm.expectEmit(address(vault));
        emit RulesUpdated(r);
        vm.expectEmit(address(vault));
        emit Paused(true);
        vm.prank(owner);
        vault.setRules(r);
        assertTrue(vault.rules().paused);

        r.paused = false;
        vm.expectEmit(address(vault));
        emit RulesUpdated(r);
        vm.expectEmit(address(vault));
        emit Paused(false);
        vm.prank(owner);
        vault.setRules(r);
        assertFalse(vault.rules().paused);
    }

    function test_setRules_noPausedEventWhenFlagUnchanged() public {
        vm.recordLogs();
        vm.prank(owner);
        vault.setRules(VaultTypes.Rules(50e6, 5e6, false));
        Vm.Log[] memory logs = vm.getRecordedLogs();
        assertEq(logs.length, 1);
        assertEq(logs[0].topics[0], RulesUpdated.selector);
        assertTrue(logs[0].topics[0] != Paused.selector);
    }

    function test_constructor_pausedRulesEmitPaused() public {
        vm.expectEmit(false, false, false, true);
        emit Paused(true);
        new AgentVault(
            owner, IERC20(address(token)), channel, escrow, VaultTypes.Rules(1e6, 0, true)
        );
    }

    function test_setRules_thresholdAboveLimitReverts() public {
        vm.prank(owner);
        vm.expectRevert(AgentVault.ThresholdAboveLimit.selector);
        vault.setRules(VaultTypes.Rules(5e6, 6e6, false));
    }

    function test_nonOwnerCannotSetRules() public {
        vm.prank(stranger);
        vm.expectRevert(AgentVault.NotOwner.selector);
        vault.setRules(VaultTypes.Rules(5e6, 1e6, false));
    }

    function test_executeOwnerOp_relayed() public {
        bytes memory data = abi.encodeCall(AgentVault.setPayee, (payee, true));
        uint64 dl = uint64(block.timestamp + 100);
        bytes memory sig = Sigs.ownerOpSig(vault, ownerPk, data, 1, dl);
        vm.expectEmit(address(vault));
        emit PayeeSet(payee, true);
        vm.prank(relayer);
        vault.executeOwnerOp(data, 1, dl, sig);
        assertTrue(vault.isPayee(payee));
        assertTrue(vault.usedNonce(owner, 1));
    }

    function test_executeOwnerOp_replayReverts() public {
        bytes memory data = abi.encodeCall(AgentVault.setPayee, (payee, true));
        uint64 dl = uint64(block.timestamp + 100);
        bytes memory sig = Sigs.ownerOpSig(vault, ownerPk, data, 1, dl);
        vault.executeOwnerOp(data, 1, dl, sig);
        vm.expectRevert(AgentVault.NonceUsed.selector);
        vault.executeOwnerOp(data, 1, dl, sig);
    }

    function test_executeOwnerOp_otherVaultReverts() public {
        bytes memory data = abi.encodeCall(AgentVault.setPayee, (payee, true));
        uint64 dl = uint64(block.timestamp + 100);
        bytes memory sig = Sigs.ownerOpSig(vault, ownerPk, data, 1, dl);
        vm.expectRevert(AgentVault.InvalidSignature.selector);
        vaultB.executeOwnerOp(data, 1, dl, sig);
    }

    function test_executeOwnerOp_wrongSignerReverts() public {
        bytes memory data = abi.encodeCall(AgentVault.setPayee, (payee, true));
        uint64 dl = uint64(block.timestamp + 100);
        bytes memory sig = Sigs.ownerOpSig(vault, 0xBAD, data, 1, dl);
        vm.expectRevert(AgentVault.InvalidSignature.selector);
        vault.executeOwnerOp(data, 1, dl, sig);
    }

    function test_executeOwnerOp_expiredReverts() public {
        bytes memory data = abi.encodeCall(AgentVault.setPayee, (payee, true));
        uint64 dl = uint64(vm.getBlockTimestamp() + 100);
        bytes memory sig = Sigs.ownerOpSig(vault, ownerPk, data, 1, dl);
        vm.warp(dl + 1);
        vm.expectRevert(AgentVault.Expired.selector);
        vault.executeOwnerOp(data, 1, dl, sig);
    }

    function test_executeOwnerOp_bubblesRevert() public {
        bytes memory data = abi.encodeCall(AgentVault.setRules, (VaultTypes.Rules(1e6, 2e6, false)));
        uint64 dl = uint64(block.timestamp + 100);
        bytes memory sig = Sigs.ownerOpSig(vault, ownerPk, data, 1, dl);
        vm.expectRevert(AgentVault.ThresholdAboveLimit.selector);
        vault.executeOwnerOp(data, 1, dl, sig);
        assertFalse(vault.usedNonce(owner, 1));
    }

    function test_executeOwnerOp_nestedReverts() public {
        bytes memory inner = abi.encodeCall(AgentVault.setPayee, (payee, true));
        uint64 dl = uint64(block.timestamp + 100);
        bytes memory innerSig = Sigs.ownerOpSig(vault, ownerPk, inner, 2, dl);
        bytes memory data = abi.encodeCall(AgentVault.executeOwnerOp, (inner, 2, dl, innerSig));
        bytes memory sig = Sigs.ownerOpSig(vault, ownerPk, data, 1, dl);
        vm.expectRevert(AgentVault.NestedRelay.selector);
        vault.executeOwnerOp(data, 1, dl, sig);
    }

    function test_withdraw_ownerOnly() public {
        token.mint(address(vault), 20e6);
        vm.prank(stranger);
        vm.expectRevert(AgentVault.NotOwner.selector);
        vault.withdraw(stranger, 1e6);

        vm.prank(owner);
        vault.withdraw(payee, 5e6);
        assertEq(token.balanceOf(payee), 5e6);

        vm.prank(owner);
        vm.expectRevert(AgentVault.ZeroAddress.selector);
        vault.withdraw(address(0), 1e6);
    }

    function test_setPaused_ownerOnly() public {
        vm.prank(stranger);
        vm.expectRevert(AgentVault.NotOwner.selector);
        vault.setPaused(true);
        vm.prank(owner);
        vault.setPaused(true);
        assertTrue(vault.rules().paused);
    }

    function test_spendWindow_resetsAtExactly24h() public {
        AgentVaultHarness h = new AgentVaultHarness(
            owner, IERC20(address(token)), channel, escrow, VaultTypes.Rules(100e6, 10e6, false)
        );
        h.spend(60e6);
        uint64 start = h.windowStart();
        assertEq(h.remainingToday(), 40e6);

        vm.expectRevert(AgentVault.DailyLimitExceeded.selector);
        h.spend(41e6);

        vm.warp(start + 1 days - 1);
        vm.expectRevert(AgentVault.DailyLimitExceeded.selector);
        h.spend(41e6);

        vm.warp(start + 1 days);
        assertEq(h.remainingToday(), 100e6);
        h.spend(100e6);
        assertEq(h.windowStart(), start + 1 days);
        assertEq(h.windowSpent(), 100e6);
    }

    function test_ownerOpDigest_matchesIndependentComputation() public view {
        bytes memory data = abi.encodeCall(AgentVault.setPayee, (payee, true));
        assertEq(
            vault.getOwnerOpDigest(keccak256(data), 7, 123),
            Sigs.ownerOpDigest(address(vault), data, 7, 123)
        );
    }

    /// @dev Known-answer vector for the Go side: chainId 44005, vault 0x...fA17, owner key 0xA11CE,
    /// data = setPaused(true), nonce 1, deadline 2000000000.
    function test_ownerOpDigest_knownAnswer() public {
        vm.chainId(44005);
        address vaultAddr = address(0x000000000000000000000000000000000000fA17);
        deployCodeTo(
            "AgentVault.sol:AgentVault",
            abi.encode(
                vm.addr(0xA11CE),
                IERC20(address(token)),
                channel,
                escrow,
                VaultTypes.Rules(100e6, 10e6, false)
            ),
            vaultAddr
        );
        bytes memory data = abi.encodeCall(AgentVault.setPaused, (true));
        bytes32 digest = AgentVault(vaultAddr).getOwnerOpDigest(keccak256(data), 1, 2000000000);
        assertEq(digest, Sigs.ownerOpDigest(vaultAddr, data, 1, 2000000000));
        assertEq(digest, KAT_DIGEST);
    }
}
