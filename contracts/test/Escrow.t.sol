// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {Test} from "forge-std/Test.sol";
import {Escrow} from "../src/Escrow.sol";
import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {MockTUSD8} from "./mocks/MockTUSD8.sol";
import {PhantomToken, FeeToken} from "./mocks/BadTokens.sol";

contract EscrowTest is Test {
    Escrow internal esc;
    MockTUSD8 internal token;

    address internal buyer = address(0xB1);
    address internal merchant = address(0xB0B);
    address internal arbiter = address(0xA2B);
    address internal stranger = address(0xCAFE);

    bytes32 internal constant ID = keccak256("order-1");
    bytes32 internal constant PROOF = keccak256("proof");
    uint128 internal constant AMOUNT = 10e6;
    uint64 internal constant WINDOW = 600;
    uint64 internal fulfillBy;
    bytes32 internal KEY;

    event OrderCreated(
        bytes32 indexed orderKey,
        address indexed buyer,
        address indexed merchant,
        bytes32 orderId,
        uint128 amount,
        uint64 fulfillBy
    );
    event OrderFulfilled(bytes32 indexed orderKey, bytes32 proofHash);
    event OrderReleased(bytes32 indexed orderKey);
    event OrderDisputed(bytes32 indexed orderKey);
    event OrderRefunded(bytes32 indexed orderKey);

    function setUp() public {
        vm.warp(1_000_000);
        token = new MockTUSD8(address(this));
        esc = new Escrow(IERC20(address(token)), WINDOW, arbiter);
        token.mint(buyer, 100e6);
        vm.prank(buyer);
        token.approve(address(esc), type(uint256).max);
        fulfillBy = uint64(block.timestamp + 1 days);
        KEY = esc.orderKeyOf(buyer, ID);
    }

    function _create() internal {
        vm.prank(buyer);
        esc.createOrder(ID, merchant, AMOUNT, fulfillBy);
    }

    function _fulfill() internal returns (uint64 at) {
        _create();
        vm.prank(merchant);
        esc.markFulfilled(KEY, PROOF);
        at = uint64(vm.getBlockTimestamp());
    }

    function test_happyPath_confirm() public {
        vm.expectEmit(true, true, true, true, address(esc));
        emit OrderCreated(KEY, buyer, merchant, ID, AMOUNT, fulfillBy);
        _create();
        assertEq(token.balanceOf(address(esc)), AMOUNT);
        assertEq(token.balanceOf(buyer), 90e6);

        vm.expectEmit(true, false, false, true, address(esc));
        emit OrderFulfilled(KEY, PROOF);
        vm.prank(merchant);
        esc.markFulfilled(KEY, PROOF);

        vm.expectEmit(true, false, false, false, address(esc));
        emit OrderReleased(KEY);
        vm.prank(buyer);
        esc.confirm(KEY);

        assertEq(token.balanceOf(merchant), AMOUNT);
        assertEq(token.balanceOf(address(esc)), 0);
        Escrow.Order memory o = esc.getOrder(KEY);
        assertEq(uint8(o.status), uint8(Escrow.Status.Released));
        assertEq(o.proofHash, PROOF);
        assertEq(o.orderId, ID);
        assertEq(o.buyer, buyer);
        assertEq(o.merchant, merchant);
        assertEq(o.amount, AMOUNT);
    }

    function test_release_atWindowEnd() public {
        uint64 at = _fulfill();
        vm.warp(at + WINDOW - 1);
        vm.prank(stranger);
        vm.expectRevert(Escrow.WindowOpen.selector);
        esc.release(KEY);

        vm.warp(at + WINDOW);
        vm.expectEmit(true, false, false, false, address(esc));
        emit OrderReleased(KEY);
        vm.prank(stranger);
        esc.release(KEY);
        assertEq(token.balanceOf(merchant), AMOUNT);
    }

    function test_markFulfilled_atDeadlineOk_afterReverts() public {
        _create();
        vm.warp(fulfillBy);
        vm.prank(merchant);
        esc.markFulfilled(KEY, PROOF);

        bytes32 id2 = keccak256("order-2");
        bytes32 key2 = esc.orderKeyOf(buyer, id2);
        vm.prank(buyer);
        esc.createOrder(id2, merchant, AMOUNT, fulfillBy + 100);
        vm.warp(fulfillBy + 101);
        vm.prank(merchant);
        vm.expectRevert(Escrow.DeadlinePassed.selector);
        esc.markFulfilled(key2, PROOF);
    }

    function test_refund_afterDeadlineWhenUnfulfilled() public {
        _create();
        vm.warp(fulfillBy);
        vm.expectRevert(Escrow.DeadlineNotPassed.selector);
        esc.refund(KEY);

        vm.warp(fulfillBy + 1);
        vm.expectEmit(true, false, false, false, address(esc));
        emit OrderRefunded(KEY);
        vm.prank(stranger);
        esc.refund(KEY);
        assertEq(token.balanceOf(buyer), 100e6);
        assertEq(uint8(esc.getOrder(KEY).status), uint8(Escrow.Status.Refunded));
    }

    function test_dispute_thenArbiterRefunds() public {
        _fulfill();
        vm.expectEmit(true, false, false, false, address(esc));
        emit OrderDisputed(KEY);
        vm.prank(buyer);
        esc.dispute(KEY);
        assertEq(uint8(esc.getOrder(KEY).status), uint8(Escrow.Status.Disputed));

        vm.prank(arbiter);
        esc.resolve(KEY, true);
        assertEq(token.balanceOf(buyer), 100e6);
        assertEq(token.balanceOf(address(esc)), 0);
        assertEq(uint8(esc.getOrder(KEY).status), uint8(Escrow.Status.Refunded));
    }

    function test_dispute_thenArbiterPaysMerchant() public {
        _fulfill();
        vm.prank(buyer);
        esc.dispute(KEY);
        vm.prank(arbiter);
        esc.resolve(KEY, false);
        assertEq(token.balanceOf(merchant), AMOUNT);
        assertEq(uint8(esc.getOrder(KEY).status), uint8(Escrow.Status.Released));
        // terminal
        vm.prank(arbiter);
        vm.expectRevert(Escrow.BadStatus.selector);
        esc.resolve(KEY, true);
    }

    function test_dispute_afterWindowReverts() public {
        uint64 at = _fulfill();
        vm.warp(at + WINDOW);
        vm.prank(buyer);
        vm.expectRevert(Escrow.WindowClosed.selector);
        esc.dispute(KEY);
        // last second still ok on a fresh order
        bytes32 id2 = keccak256("order-2");
        bytes32 key2 = esc.orderKeyOf(buyer, id2);
        vm.prank(buyer);
        esc.createOrder(id2, merchant, AMOUNT, fulfillBy);
        vm.prank(merchant);
        esc.markFulfilled(key2, PROOF);
        vm.warp(block.timestamp + WINDOW - 1);
        vm.prank(buyer);
        esc.dispute(key2);
    }

    function test_cancel_byMerchantRefunds() public {
        _create();
        vm.expectEmit(true, false, false, false, address(esc));
        emit OrderRefunded(KEY);
        vm.prank(merchant);
        esc.cancel(KEY);
        assertEq(token.balanceOf(buyer), 100e6);
        assertEq(uint8(esc.getOrder(KEY).status), uint8(Escrow.Status.Refunded));
    }

    function test_cancel_fromDisputedRefunds() public {
        _fulfill();
        vm.prank(buyer);
        esc.dispute(KEY);
        vm.prank(merchant);
        esc.cancel(KEY);
        assertEq(token.balanceOf(buyer), 100e6);
    }

    function test_cancel_fromFulfilledReverts() public {
        _fulfill();
        vm.prank(merchant);
        vm.expectRevert(Escrow.BadStatus.selector);
        esc.cancel(KEY);
    }

    function test_duplicateOrderIdReverts() public {
        _create();
        vm.prank(buyer);
        vm.expectRevert(Escrow.OrderExists.selector);
        esc.createOrder(ID, merchant, AMOUNT, fulfillBy);
    }

    function test_constructor_zeroDisputeWindowReverts() public {
        vm.expectRevert(Escrow.BadDeadline.selector);
        new Escrow(IERC20(address(token)), 0, arbiter);
    }

    function test_createOrder_badInputs() public {
        vm.startPrank(buyer);
        vm.expectRevert(Escrow.BadDeadline.selector);
        esc.createOrder(ID, merchant, AMOUNT, uint64(block.timestamp));
        vm.expectRevert(Escrow.ZeroAmount.selector);
        esc.createOrder(ID, merchant, 0, fulfillBy);
        vm.expectRevert(Escrow.ZeroAddress.selector);
        esc.createOrder(ID, address(0), AMOUNT, fulfillBy);
        vm.stopPrank();
    }

    function test_onlyRolesEnforced() public {
        _create();
        vm.prank(merchant);
        esc.markFulfilled(KEY, PROOF);

        vm.prank(stranger);
        vm.expectRevert(Escrow.NotBuyer.selector);
        esc.confirm(KEY);
        vm.prank(stranger);
        vm.expectRevert(Escrow.NotBuyer.selector);
        esc.dispute(KEY);

        bytes32 id2 = keccak256("order-2");
        bytes32 key2 = esc.orderKeyOf(buyer, id2);
        vm.prank(buyer);
        esc.createOrder(id2, merchant, AMOUNT, fulfillBy);
        vm.prank(stranger);
        vm.expectRevert(Escrow.NotMerchant.selector);
        esc.markFulfilled(key2, PROOF);
        vm.prank(stranger);
        vm.expectRevert(Escrow.NotMerchant.selector);
        esc.cancel(key2);

        vm.prank(buyer);
        esc.dispute(KEY);
        vm.prank(stranger);
        vm.expectRevert(Escrow.NotArbiter.selector);
        esc.resolve(KEY, true);
    }

    function test_badStatusTransitions() public {
        vm.expectRevert(Escrow.BadStatus.selector);
        esc.release(KEY);
        _create();
        vm.prank(buyer);
        vm.expectRevert(Escrow.BadStatus.selector);
        esc.confirm(KEY);
        vm.prank(merchant);
        esc.markFulfilled(KEY, PROOF);
        vm.prank(merchant);
        vm.expectRevert(Escrow.BadStatus.selector);
        esc.markFulfilled(KEY, PROOF);
        vm.warp(fulfillBy + 1);
        vm.expectRevert(Escrow.BadStatus.selector);
        esc.refund(KEY); // fulfilled orders cannot be refunded by deadline
    }

    function test_createOrder_feeTokenReverts() public {
        FeeToken ft = new FeeToken();
        Escrow e = new Escrow(IERC20(address(ft)), WINDOW, arbiter);
        ft.mint(buyer, 100e6);
        vm.startPrank(buyer);
        ft.approve(address(e), type(uint256).max);
        vm.expectRevert(Escrow.DepositNotReceived.selector);
        e.createOrder(ID, merchant, AMOUNT, fulfillBy);
        vm.stopPrank();
    }

    function test_createOrder_phantomTokenReverts() public {
        PhantomToken pt = new PhantomToken();
        Escrow e = new Escrow(IERC20(address(pt)), WINDOW, arbiter);
        vm.prank(buyer);
        vm.expectRevert(Escrow.DepositNotReceived.selector);
        e.createOrder(ID, merchant, AMOUNT, fulfillBy);
    }

    function test_sameOrderIdDifferentBuyers_independent() public {
        token.mint(stranger, 10);
        vm.startPrank(stranger);
        token.approve(address(esc), type(uint256).max);
        bytes32 atkKey = esc.createOrder(ID, stranger, 1, fulfillBy);
        esc.cancel(atkKey);
        vm.stopPrank();
        assertTrue(atkKey != KEY);

        _create(); // victim's same orderId still works
        assertEq(esc.getOrder(KEY).buyer, buyer);
        assertEq(uint8(esc.getOrder(KEY).status), uint8(Escrow.Status.Funded));
        assertEq(uint8(esc.getOrder(atkKey).status), uint8(Escrow.Status.Refunded));
    }
}
