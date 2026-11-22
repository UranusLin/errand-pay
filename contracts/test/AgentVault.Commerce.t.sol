// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {Test} from "forge-std/Test.sol";
import {AgentVault} from "../src/AgentVault.sol";
import {PaymentChannel} from "../src/PaymentChannel.sol";
import {Escrow} from "../src/Escrow.sol";
import {VaultTypes} from "../src/libraries/VaultTypes.sol";
import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {MockTUSD8} from "./mocks/MockTUSD8.sol";
import {Sigs} from "./utils/Sigs.sol";

contract AgentVaultCommerceTest is Test {
    AgentVault internal vault;
    MockTUSD8 internal token;
    PaymentChannel internal channel;
    Escrow internal escrow;

    uint256 internal ownerPk = 0xA11CE;
    uint256 internal sessionPk = 0x5E55;
    uint256 internal merchantPk = 0x3E3C;
    uint256 internal otherMerchantPk = 0x0743;
    address internal owner;
    address internal sessionKey;
    address internal merchant;
    address internal otherMerchant;
    address internal relayer = address(0xE1A7);
    address internal stranger = address(0xCAFE);
    address internal arbiter = address(0xA2B);

    bytes32 internal constant TASK = keccak256("task-1");
    uint128 internal constant FUNDED = 1_000e6;
    uint128 internal constant DAILY = 10e6;
    uint128 internal constant THRESHOLD = 2e6;
    uint128 internal constant MAX_PER = 3e6;
    uint128 internal constant BUDGET = 3e6;
    uint64 internal constant DISPUTE_WINDOW = 600;

    uint256 internal ownerNonce;
    uint256 internal sessionNonce;
    uint256 internal orderSeq;
    bytes32 internal intentHash;

    event ApprovalRequested(
        uint256 indexed id,
        bytes32 indexed taskId,
        bytes32 orderId,
        address merchant,
        uint128 amount
    );
    event ApprovalResolved(uint256 indexed id, uint8 status);
    event CartPaid(
        bytes32 indexed taskId,
        bytes32 indexed orderKey,
        address indexed merchant,
        bytes32 orderId,
        uint128 amount
    );

    function setUp() public {
        vm.warp(1_000_000);
        owner = vm.addr(ownerPk);
        sessionKey = vm.addr(sessionPk);
        merchant = vm.addr(merchantPk);
        otherMerchant = vm.addr(otherMerchantPk);
        token = new MockTUSD8(address(this));
        channel = new PaymentChannel();
        escrow = new Escrow(IERC20(address(token)), DISPUTE_WINDOW, arbiter);
        vault = new AgentVault(
            owner,
            IERC20(address(token)),
            channel,
            escrow,
            VaultTypes.Rules(DAILY, THRESHOLD, false)
        );
        token.mint(address(vault), FUNDED);
        vm.startPrank(owner);
        vault.setPayee(merchant, true);
        vault.setPayee(otherMerchant, true);
        vm.stopPrank();

        address[] memory m = new address[](1);
        m[0] = merchant;
        VaultTypes.Intent memory i = VaultTypes.Intent(
            TASK,
            sessionKey,
            BUDGET,
            0,
            uint64(vm.getBlockTimestamp() + 7 days),
            m,
            MAX_PER,
            keccak256("constraints")
        );
        intentHash = Sigs.intentStructHash(
            i.taskId,
            i.sessionKey,
            i.budget,
            i.hotAllowance,
            i.expiry,
            i.merchants,
            i.maxPerPurchase,
            i.constraintsHash
        );
        vm.prank(owner);
        vault.createTask(i);
    }

    // -------------------------------------------------------------- helpers

    function _cart(uint128 amount) internal returns (VaultTypes.Cart memory c) {
        c = VaultTypes.Cart({
            taskId: TASK,
            intentHash: intentHash,
            orderId: keccak256(abi.encode("order", ++orderSeq)),
            merchant: merchant,
            amount: amount,
            itemsHash: keccak256("items"),
            fulfillBy: uint64(vm.getBlockTimestamp() + 3 days),
            expiry: uint64(vm.getBlockTimestamp() + 1 hours)
        });
    }

    function _digest(VaultTypes.Cart memory c) internal view returns (bytes32) {
        return Sigs.cartDigest(
            address(vault),
            c.taskId,
            c.intentHash,
            c.orderId,
            c.merchant,
            c.amount,
            c.itemsHash,
            c.fulfillBy,
            c.expiry
        );
    }

    function _signCart(VaultTypes.Cart memory c, uint256 pk) internal view returns (bytes memory) {
        (uint8 v, bytes32 r, bytes32 s) = vm.sign(pk, _digest(c));
        return abi.encodePacked(r, s, v);
    }

    function _auth(VaultTypes.Cart memory c) internal returns (AgentVault.SessionAuth memory a) {
        bytes32 actionHash = keccak256(abi.encode(AgentVault.payCart.selector, _digest(c)));
        uint256 n = ++sessionNonce;
        uint64 dl = uint64(vm.getBlockTimestamp() + 10 days);
        bytes32 digest = Sigs.sessionOpDigest(address(vault), c.taskId, actionHash, n, dl);
        (uint8 v, bytes32 r, bytes32 s) = vm.sign(sessionPk, digest);
        a = AgentVault.SessionAuth(c.taskId, n, dl, abi.encodePacked(r, s, v));
    }

    function _pay(VaultTypes.Cart memory c) internal returns (uint256) {
        AgentVault.SessionAuth memory a = _auth(c);
        bytes memory sig = _signCart(c, merchantPk);
        vm.prank(relayer);
        return vault.payCart(a, c, sig);
    }

    function _expectPayRevert(VaultTypes.Cart memory c, bytes memory sig, bytes4 err) internal {
        AgentVault.SessionAuth memory a = _auth(c);
        vm.prank(relayer);
        vm.expectRevert(err);
        vault.payCart(a, c, sig);
    }

    function _key(bytes32 orderId) internal view returns (bytes32) {
        return escrow.orderKeyOf(address(vault), orderId);
    }

    function _spent() internal view returns (uint128) {
        return vault.getTask(TASK).spent;
    }

    // ------------------------------------------------------------ hashing

    function test_cartHashOf_matchesIndependentDigest() public {
        VaultTypes.Cart memory c = _cart(1e6);
        assertEq(vault.cartHashOf(c), _digest(c));
    }

    // ---------------------------------------------------- immediate payment

    function test_payCart_underThreshold_fundsEscrow() public {
        VaultTypes.Cart memory c = _cart(THRESHOLD);
        bytes32 key = _key(c.orderId);

        vm.expectEmit(true, true, true, true, address(vault));
        emit CartPaid(TASK, key, merchant, c.orderId, THRESHOLD);
        uint256 id = _pay(c);

        assertEq(id, 0);
        assertEq(vault.approvalCount(), 0);
        assertEq(token.balanceOf(address(escrow)), THRESHOLD);
        assertEq(token.balanceOf(address(vault)), FUNDED - THRESHOLD);
        Escrow.Order memory o = escrow.getOrder(key);
        assertEq(uint8(o.status), uint8(Escrow.Status.Funded));
        assertEq(o.buyer, address(vault));
        assertEq(o.merchant, merchant);
        assertEq(o.amount, THRESHOLD);
        assertEq(o.fulfillBy, c.fulfillBy);
        assertEq(_spent(), THRESHOLD);
        assertEq(vault.windowSpent(), THRESHOLD);
        assertTrue(vault.usedCart(_digest(c)));
        assertEq(token.allowance(address(vault), address(escrow)), 0);
    }

    // ------------------------------------------------------------ approvals

    function test_payCart_overThreshold_createsApproval_thenApprove() public {
        VaultTypes.Cart memory c = _cart(MAX_PER);

        vm.expectEmit(true, true, false, true, address(vault));
        emit ApprovalRequested(1, TASK, c.orderId, merchant, MAX_PER);
        uint256 id = _pay(c);

        assertEq(id, 1);
        assertEq(vault.approvalCount(), 1);
        AgentVault.Approval memory ap = vault.getApproval(id);
        assertEq(ap.taskId, TASK);
        assertEq(ap.orderId, c.orderId);
        assertEq(ap.merchant, merchant);
        assertEq(ap.amount, MAX_PER);
        assertEq(ap.fulfillBy, c.fulfillBy);
        assertEq(ap.createdAt, uint64(vm.getBlockTimestamp()));
        assertEq(uint8(ap.status), uint8(AgentVault.ApprovalStatus.Pending));
        // Reserved but not yet moved.
        assertEq(token.balanceOf(address(escrow)), 0);
        assertEq(_spent(), MAX_PER);
        assertEq(vault.windowSpent(), MAX_PER);

        // Approve works while paused.
        vm.prank(owner);
        vault.setPaused(true);

        bytes32 key = _key(c.orderId);
        vm.expectEmit(true, false, false, true, address(vault));
        emit ApprovalResolved(id, uint8(AgentVault.ApprovalStatus.Approved));
        vm.expectEmit(true, true, true, true, address(vault));
        emit CartPaid(TASK, key, merchant, c.orderId, MAX_PER);
        vm.prank(owner);
        vault.approve(id);

        assertEq(uint8(vault.getApproval(id).status), uint8(AgentVault.ApprovalStatus.Approved));
        assertEq(token.balanceOf(address(escrow)), MAX_PER);
        assertEq(uint8(escrow.getOrder(key).status), uint8(Escrow.Status.Funded));
        // No double charge.
        assertEq(_spent(), MAX_PER);
        assertEq(vault.windowSpent(), MAX_PER);
    }

    function test_approve_viaOwnerOpRelay() public {
        uint256 id = _pay(_cart(MAX_PER));
        bytes memory data = abi.encodeCall(AgentVault.approve, (id));
        uint256 n = ++ownerNonce;
        uint64 dl = uint64(vm.getBlockTimestamp() + 1 hours);
        bytes memory sig = Sigs.ownerOpSig(vault, ownerPk, data, n, dl);
        vm.prank(relayer);
        vault.executeOwnerOp(data, n, dl, sig);
        assertEq(uint8(vault.getApproval(id).status), uint8(AgentVault.ApprovalStatus.Approved));
        assertEq(token.balanceOf(address(escrow)), MAX_PER);
    }

    function test_approve_worksOnClosedTask() public {
        uint256 id = _pay(_cart(MAX_PER));
        vm.prank(owner);
        vault.closeTask(TASK);
        vm.prank(owner);
        vault.approve(id);
        assertEq(token.balanceOf(address(escrow)), MAX_PER);
    }

    function test_approve_worksOnExpiredTask() public {
        bytes32 task2 = keccak256("task-2");
        address[] memory m = new address[](1);
        m[0] = merchant;
        VaultTypes.Intent memory i = VaultTypes.Intent(
            task2,
            sessionKey,
            BUDGET,
            0,
            uint64(vm.getBlockTimestamp() + 2 hours),
            m,
            MAX_PER,
            keccak256("constraints")
        );
        vm.prank(owner);
        vault.createTask(i);

        VaultTypes.Cart memory c = _cart(MAX_PER);
        c.taskId = task2;
        c.intentHash = vault.intentHashOf(i);
        uint256 id = _pay(c);

        vm.warp(vm.getBlockTimestamp() + 3 hours); // task expired, approval still within TTL
        vm.prank(owner);
        vault.approve(id);
        assertEq(token.balanceOf(address(escrow)), MAX_PER);
        assertEq(uint8(escrow.getOrder(_key(c.orderId)).status), uint8(Escrow.Status.Funded));
    }

    function test_approve_strangerReverts() public {
        uint256 id = _pay(_cart(MAX_PER));
        vm.prank(stranger);
        vm.expectRevert(AgentVault.NotOwner.selector);
        vault.approve(id);
    }

    function test_approve_twiceReverts() public {
        uint256 id = _pay(_cart(MAX_PER));
        vm.startPrank(owner);
        vault.approve(id);
        vm.expectRevert(AgentVault.BadApprovalStatus.selector);
        vault.approve(id);
        vm.expectRevert(AgentVault.BadApprovalStatus.selector);
        vault.reject(id);
        vm.stopPrank();
    }

    function test_approve_unknownIdReverts() public {
        vm.prank(owner);
        vm.expectRevert(AgentVault.BadApprovalStatus.selector);
        vault.approve(42);
    }

    function test_approve_atTtlBoundaryWorks() public {
        uint256 id = _pay(_cart(MAX_PER));
        vm.warp(vm.getBlockTimestamp() + 1 days); // exactly createdAt + 1 day is still approvable
        vm.prank(owner);
        vault.approve(id);
        assertEq(uint8(vault.getApproval(id).status), uint8(AgentVault.ApprovalStatus.Approved));
    }

    function test_approve_afterOneDayReverts() public {
        uint256 id = _pay(_cart(MAX_PER));
        vm.warp(vm.getBlockTimestamp() + 1 days + 1);
        vm.prank(owner);
        vm.expectRevert(AgentVault.ApprovalExpired.selector);
        vault.approve(id);
    }

    /// @dev Documents ruling: if the cart's fulfillBy has passed, Escrow's BadDeadline
    /// bubbles out of approve; the owner can still reject to release the reservation.
    function test_approve_afterFulfillByBubblesEscrowRevert() public {
        VaultTypes.Cart memory c = _cart(MAX_PER);
        c.fulfillBy = uint64(vm.getBlockTimestamp() + 1 hours);
        uint256 id = _pay(c);
        vm.warp(vm.getBlockTimestamp() + 2 hours);
        vm.prank(owner);
        vm.expectRevert(Escrow.BadDeadline.selector);
        vault.approve(id);

        vm.prank(owner);
        vault.reject(id);
        assertEq(_spent(), 0);
        assertEq(vault.windowSpent(), 0);
    }

    function test_reject_releasesBudgetAndWindow() public {
        uint256 id = _pay(_cart(MAX_PER));
        assertEq(_spent(), MAX_PER);
        assertEq(vault.windowSpent(), MAX_PER);

        vm.expectEmit(true, false, false, true, address(vault));
        emit ApprovalResolved(id, uint8(AgentVault.ApprovalStatus.Rejected));
        vm.prank(owner);
        vault.reject(id);

        assertEq(uint8(vault.getApproval(id).status), uint8(AgentVault.ApprovalStatus.Rejected));
        assertEq(_spent(), 0);
        assertEq(vault.windowSpent(), 0);
        assertEq(token.balanceOf(address(escrow)), 0);
        assertEq(token.balanceOf(address(vault)), FUNDED);

        // Budget is usable again.
        _pay(_cart(THRESHOLD));
        assertEq(_spent(), THRESHOLD);
    }

    function test_reject_strangerReverts() public {
        uint256 id = _pay(_cart(MAX_PER));
        vm.prank(stranger);
        vm.expectRevert(AgentVault.NotOwner.selector);
        vault.reject(id);
    }

    function test_reject_fromPreviousWindow_doesNotUnderflow() public {
        uint128 big = 2.5e6;
        uint256 id = _pay(_cart(big));
        assertEq(vault.windowSpent(), big);

        // New window, spend the remaining budget there.
        vm.warp(vm.getBlockTimestamp() + 1 days + 1);
        uint128 small = BUDGET - big;
        _pay(_cart(small));
        assertEq(vault.windowSpent(), small);
        assertEq(_spent(), BUDGET);

        vm.prank(owner);
        vault.reject(id);
        assertEq(vault.windowSpent(), small); // old window's reservation is not subtracted
        assertEq(_spent(), small);
    }

    function test_expireApproval_after24h() public {
        uint256 id = _pay(_cart(MAX_PER));

        vm.warp(vm.getBlockTimestamp() + 1 days);
        vm.prank(stranger);
        vm.expectRevert(AgentVault.BadApprovalStatus.selector);
        vault.expireApproval(id);

        vm.warp(vm.getBlockTimestamp() + 1);
        vm.expectEmit(true, false, false, true, address(vault));
        emit ApprovalResolved(id, uint8(AgentVault.ApprovalStatus.Expired));
        vm.prank(stranger);
        vault.expireApproval(id);

        assertEq(uint8(vault.getApproval(id).status), uint8(AgentVault.ApprovalStatus.Expired));
        assertEq(_spent(), 0);
        assertEq(vault.windowSpent(), 0);

        vm.prank(stranger);
        vm.expectRevert(AgentVault.BadApprovalStatus.selector);
        vault.expireApproval(id);
        vm.prank(owner);
        vm.expectRevert(AgentVault.BadApprovalStatus.selector);
        vault.approve(id);
    }

    // ---------------------------------------------------------- cart checks

    function test_payCart_merchantNotInIntentReverts() public {
        // Allowlisted payee, but not in the task's intent.
        VaultTypes.Cart memory c = _cart(1e6);
        c.merchant = otherMerchant;
        _expectPayRevert(c, _signCart(c, otherMerchantPk), AgentVault.NotAllowedPayee.selector);
    }

    function test_payCart_merchantNotPayeeReverts() public {
        // In the intent, but removed from the vault allowlist.
        vm.prank(owner);
        vault.setPayee(merchant, false);
        VaultTypes.Cart memory c = _cart(1e6);
        _expectPayRevert(c, _signCart(c, merchantPk), AgentVault.NotAllowedPayee.selector);
    }

    function test_payCart_wrongIntentHashReverts() public {
        VaultTypes.Cart memory c = _cart(1e6);
        c.intentHash = keccak256("other intent");
        _expectPayRevert(c, _signCart(c, merchantPk), AgentVault.IntentMismatch.selector);
    }

    function test_payCart_wrongTaskIdReverts() public {
        VaultTypes.Cart memory c = _cart(1e6);
        c.taskId = keccak256("task-2");
        bytes memory sig = _signCart(c, merchantPk);
        // Session auth is for TASK, the cart names another task.
        bytes32 actionHash = keccak256(abi.encode(AgentVault.payCart.selector, _digest(c)));
        uint256 n = ++sessionNonce;
        uint64 dl = uint64(vm.getBlockTimestamp() + 1 days);
        (uint8 v, bytes32 r, bytes32 s) =
            vm.sign(sessionPk, Sigs.sessionOpDigest(address(vault), TASK, actionHash, n, dl));
        AgentVault.SessionAuth memory a =
            AgentVault.SessionAuth(TASK, n, dl, abi.encodePacked(r, s, v));
        vm.prank(relayer);
        vm.expectRevert(AgentVault.IntentMismatch.selector);
        vault.payCart(a, c, sig);
    }

    function test_payCart_overIntentMaxReverts() public {
        VaultTypes.Cart memory c = _cart(MAX_PER + 1);
        _expectPayRevert(c, _signCart(c, merchantPk), AgentVault.OverIntentMax.selector);
    }

    function test_payCart_forgedMerchantSigReverts() public {
        VaultTypes.Cart memory c = _cart(1e6);
        _expectPayRevert(c, _signCart(c, otherMerchantPk), AgentVault.InvalidSignature.selector);
        _expectPayRevert(c, hex"1234", AgentVault.InvalidSignature.selector);
    }

    function test_payCart_replayReverts() public {
        VaultTypes.Cart memory c = _cart(1e6);
        _pay(c);
        _expectPayRevert(c, _signCart(c, merchantPk), AgentVault.CartUsed.selector);
    }

    function test_payCart_expiredCartReverts() public {
        VaultTypes.Cart memory c = _cart(1e6);
        vm.warp(c.expiry + 1);
        _expectPayRevert(c, _signCart(c, merchantPk), AgentVault.CartExpired.selector);
    }

    function test_payCart_sessionSigForOtherCartReverts() public {
        VaultTypes.Cart memory c = _cart(1e6);
        AgentVault.SessionAuth memory a = _auth(c);
        VaultTypes.Cart memory c2 = _cart(1e6); // different orderId
        bytes memory sig = _signCart(c2, merchantPk);
        vm.prank(relayer);
        vm.expectRevert(AgentVault.InvalidSignature.selector);
        vault.payCart(a, c2, sig);
    }

    function test_payCart_pausedReverts() public {
        vm.prank(owner);
        vault.setPaused(true);
        VaultTypes.Cart memory c = _cart(1e6);
        _expectPayRevert(c, _signCart(c, merchantPk), AgentVault.VaultPaused.selector);
    }

    function test_payCart_budgetExceededReverts() public {
        _pay(_cart(2e6));
        VaultTypes.Cart memory c = _cart(1e6 + 1);
        _expectPayRevert(c, _signCart(c, merchantPk), AgentVault.BudgetExceeded.selector);
    }

    // --------------------------------------------------------- order flow

    function test_sessionKeyCannotConfirmOrder() public {
        VaultTypes.Cart memory c = _cart(1e6);
        _pay(c);
        bytes32 key = _key(c.orderId);
        vm.prank(merchant);
        escrow.markFulfilled(key, keccak256("proof"));

        vm.prank(sessionKey);
        vm.expectRevert(AgentVault.NotOwner.selector);
        vault.confirmOrder(key);
        vm.prank(sessionKey);
        vm.expectRevert(AgentVault.NotOwner.selector);
        vault.disputeOrder(key);
    }

    function test_ownerConfirm_releasesToMerchant() public {
        VaultTypes.Cart memory c = _cart(1e6);
        _pay(c);
        bytes32 key = _key(c.orderId);
        vm.prank(merchant);
        escrow.markFulfilled(key, keccak256("proof"));

        vm.prank(owner);
        vault.confirmOrder(key);
        assertEq(token.balanceOf(merchant), 1e6);
        assertEq(uint8(escrow.getOrder(key).status), uint8(Escrow.Status.Released));
    }

    function test_ownerDispute_thenArbiterRefunds() public {
        VaultTypes.Cart memory c = _cart(1e6);
        _pay(c);
        bytes32 key = _key(c.orderId);
        vm.prank(merchant);
        escrow.markFulfilled(key, keccak256("proof"));

        vm.prank(owner);
        vault.disputeOrder(key);
        assertEq(uint8(escrow.getOrder(key).status), uint8(Escrow.Status.Disputed));

        vm.prank(arbiter);
        escrow.resolve(key, true);
        assertEq(token.balanceOf(address(vault)), FUNDED);
    }

    function test_refundFromEscrow_returnsToVault() public {
        VaultTypes.Cart memory c = _cart(1e6);
        _pay(c);
        bytes32 key = _key(c.orderId);
        assertEq(token.balanceOf(address(vault)), FUNDED - 1e6);

        vm.warp(c.fulfillBy + 1);
        vm.prank(stranger);
        escrow.refund(key);
        assertEq(token.balanceOf(address(vault)), FUNDED);
        assertEq(uint8(escrow.getOrder(key).status), uint8(Escrow.Status.Refunded));
    }
}
