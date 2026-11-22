// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {Test} from "forge-std/Test.sol";
import {PaymentChannel} from "../src/PaymentChannel.sol";
import {MockTUSD8} from "./mocks/MockTUSD8.sol";
import {PhantomToken, NoopAuthToken, FeeToken} from "./mocks/BadTokens.sol";
import {Sigs} from "./utils/Sigs.sol";

/// @dev Minimal ERC-1271 wallet: valid iff the signature is the 65-byte sig of `owner`.
contract Mock1271Wallet {
    bytes4 internal constant MAGIC = 0x1626ba7e;
    address public immutable owner;

    constructor(address owner_) {
        owner = owner_;
    }

    function isValidSignature(bytes32 hash, bytes calldata sig) external view returns (bytes4) {
        if (sig.length != 65) return 0xffffffff;
        bytes32 r = bytes32(sig[0:32]);
        bytes32 s = bytes32(sig[32:64]);
        uint8 v = uint8(sig[64]);
        address rec = ecrecover(hash, v, r, s);
        return rec == owner ? MAGIC : bytes4(0xffffffff);
    }
}

contract PaymentChannelTest is Test {
    PaymentChannel internal pc;
    MockTUSD8 internal token;

    uint256 internal payerPk = 0xA11CE;
    uint256 internal signerPk = 0x5167;
    address internal payer;
    address internal signer;
    address internal payee = address(0xB0B);
    address internal relayer = address(0xCAFE);

    uint128 internal constant DEPOSIT = 10e6;
    bytes32 internal constant SALT = keccak256("salt");
    uint256 internal constant N =
        0xFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFEBAAEDCE6AF48A03BBFD25E8CD0364141;

    function setUp() public {
        pc = new PaymentChannel();
        token = new MockTUSD8(address(this));
        payer = vm.addr(payerPk);
        signer = vm.addr(signerPk);
        token.mint(payer, 100e6);
        vm.prank(payer);
        token.approve(address(pc), type(uint256).max);
    }

    function _open() internal returns (bytes32 id) {
        vm.prank(payer);
        id = pc.open(payee, address(token), DEPOSIT, SALT, signer);
    }

    function _sig(bytes32 id, uint128 cum) internal view returns (bytes memory) {
        return Sigs.voucherSig(pc, signerPk, id, cum);
    }

    function test_open_storesChannelAndPullsFunds() public {
        bytes32 id = _open();
        assertEq(id, pc.computeChannelId(payer, payee, address(token), SALT, signer));
        assertEq(token.balanceOf(address(pc)), DEPOSIT);
        assertEq(token.balanceOf(payer), 100e6 - DEPOSIT);
        PaymentChannel.Channel memory ch = pc.getChannel(id);
        assertEq(ch.payer, payer);
        assertEq(ch.payee, payee);
        assertEq(ch.token, address(token));
        assertEq(ch.authorizedSigner, signer);
        assertEq(ch.deposit, DEPOSIT);
        assertEq(ch.settled, 0);
        assertEq(ch.closeRequestedAt, 0);
        assertFalse(ch.finalized);
    }

    function test_open_zeroSignerDefaultsToPayer() public {
        vm.prank(payer);
        bytes32 id = pc.open(payee, address(token), DEPOSIT, SALT, address(0));
        assertEq(pc.getChannel(id).authorizedSigner, payer);
    }

    function test_open_zeroDepositReverts() public {
        vm.prank(payer);
        vm.expectRevert(PaymentChannel.ZeroDeposit.selector);
        pc.open(payee, address(token), 0, SALT, signer);
    }

    function test_open_duplicateReverts() public {
        _open();
        vm.prank(payer);
        vm.expectRevert(PaymentChannel.ChannelExists.selector);
        pc.open(payee, address(token), DEPOSIT, SALT, signer);
    }

    function test_openWithAuthorization_usesDerivedNonce() public {
        bytes32 nonce = keccak256(abi.encode(payer, payee, address(token), SALT, signer));
        bytes memory sig = Sigs.eip3009Sig(
            token,
            payerPk,
            token.RECEIVE_WITH_AUTHORIZATION_TYPEHASH(),
            payer,
            address(pc),
            DEPOSIT,
            0,
            block.timestamp + 1 hours,
            nonce
        );
        vm.prank(relayer);
        bytes32 id = pc.openWithAuthorization(
            payer, payee, address(token), DEPOSIT, SALT, signer, 0, block.timestamp + 1 hours, sig
        );
        assertTrue(token.authorizationState(payer, nonce));
        assertEq(token.balanceOf(address(pc)), DEPOSIT);
        assertEq(pc.getChannel(id).payer, payer);
        assertEq(pc.getChannel(id).deposit, DEPOSIT);
    }

    function test_openWithAuthorization_wrongNonceReverts() public {
        bytes memory sig = Sigs.eip3009Sig(
            token,
            payerPk,
            token.RECEIVE_WITH_AUTHORIZATION_TYPEHASH(),
            payer,
            address(pc),
            DEPOSIT,
            0,
            block.timestamp + 1 hours,
            bytes32(uint256(1))
        );
        vm.prank(relayer);
        vm.expectRevert(MockTUSD8.InvalidSignature.selector);
        pc.openWithAuthorization(
            payer, payee, address(token), DEPOSIT, SALT, signer, 0, block.timestamp + 1 hours, sig
        );
    }

    function test_topUpWithAuthorization() public {
        bytes32 id = _open();
        bytes32 topSalt = keccak256("top");
        bytes32 nonce = keccak256(abi.encode(id, uint128(2e6), payer, topSalt));
        bytes memory sig = Sigs.eip3009Sig(
            token,
            payerPk,
            token.RECEIVE_WITH_AUTHORIZATION_TYPEHASH(),
            payer,
            address(pc),
            2e6,
            0,
            block.timestamp + 1 hours,
            nonce
        );
        vm.prank(relayer);
        pc.topUpWithAuthorization(id, 2e6, topSalt, 0, block.timestamp + 1 hours, sig);
        assertEq(pc.getChannel(id).deposit, DEPOSIT + 2e6);
        assertTrue(token.authorizationState(payer, nonce));
    }

    function test_topUp_addsDeposit() public {
        bytes32 id = _open();
        vm.prank(payer);
        pc.topUp(id, 1e6);
        assertEq(pc.getChannel(id).deposit, DEPOSIT + 1e6);
        assertEq(token.balanceOf(address(pc)), DEPOSIT + 1e6);
    }

    function test_topUp_onlyPayer() public {
        bytes32 id = _open();
        vm.prank(payee);
        vm.expectRevert(PaymentChannel.NotPayer.selector);
        pc.topUp(id, 1e6);
    }

    function test_settle_paysDelta() public {
        bytes32 id = _open();
        vm.startPrank(payee);
        pc.settle(id, 3e6, _sig(id, 3e6));
        assertEq(token.balanceOf(payee), 3e6);
        pc.settle(id, 5e6, _sig(id, 5e6));
        vm.stopPrank();
        assertEq(token.balanceOf(payee), 5e6);
        assertEq(pc.getChannel(id).settled, 5e6);
    }

    function test_settle_nonIncreasingReverts() public {
        bytes32 id = _open();
        vm.startPrank(payee);
        pc.settle(id, 5e6, _sig(id, 5e6));
        bytes memory sig = _sig(id, 5e6);
        vm.expectRevert(PaymentChannel.AmountNotIncreasing.selector);
        pc.settle(id, 5e6, sig);
        vm.stopPrank();
    }

    function test_settle_exceedsDepositReverts() public {
        bytes32 id = _open();
        bytes memory sig = _sig(id, DEPOSIT + 1);
        vm.prank(payee);
        vm.expectRevert(PaymentChannel.AmountExceedsDeposit.selector);
        pc.settle(id, DEPOSIT + 1, sig);
    }

    function test_settle_wrongSignerReverts() public {
        bytes32 id = _open();
        bytes memory sig = Sigs.voucherSig(pc, 0xBAD, id, 1e6);
        vm.prank(payee);
        vm.expectRevert(PaymentChannel.InvalidSignature.selector);
        pc.settle(id, 1e6, sig);
    }

    function test_settle_highSReverts() public {
        bytes32 id = _open();
        bytes memory sig = _sig(id, 1e6);
        bytes32 r;
        bytes32 s;
        uint8 v;
        assembly {
            r := mload(add(sig, 32))
            s := mload(add(sig, 64))
            v := byte(0, mload(add(sig, 96)))
        }
        bytes memory bad = abi.encodePacked(r, bytes32(N - uint256(s)), v ^ 1);
        vm.prank(payee);
        vm.expectRevert(PaymentChannel.InvalidSignature.selector);
        pc.settle(id, 1e6, bad);
    }

    function test_settle_onlyPayee() public {
        bytes32 id = _open();
        bytes memory sig = _sig(id, 1e6);
        vm.prank(relayer);
        vm.expectRevert(PaymentChannel.NotPayee.selector);
        pc.settle(id, 1e6, sig);
    }

    function test_settle_unknownChannelReverts() public {
        vm.prank(payee);
        vm.expectRevert(PaymentChannel.ChannelNotFound.selector);
        pc.settle(bytes32(uint256(1)), 1e6, "");
    }

    function test_close_refundsRemainderAndFinalizes() public {
        bytes32 id = _open();
        bytes memory sig = _sig(id, 4e6);
        vm.prank(payee);
        pc.close(id, 4e6, sig);
        assertEq(token.balanceOf(payee), 4e6);
        assertEq(token.balanceOf(payer), 100e6 - DEPOSIT + 6e6);
        assertEq(token.balanceOf(address(pc)), 0);
        assertTrue(pc.getChannel(id).finalized);

        bytes memory sig5 = _sig(id, 5e6);
        vm.prank(payee);
        vm.expectRevert(PaymentChannel.ChannelFinalized.selector);
        pc.settle(id, 5e6, sig5);

        vm.prank(payer);
        vm.expectRevert(PaymentChannel.ChannelFinalized.selector);
        pc.topUp(id, 1e6);

        vm.prank(payer);
        vm.expectRevert(PaymentChannel.ChannelExists.selector);
        pc.open(payee, address(token), DEPOSIT, SALT, signer);
    }

    function test_close_atSettledWithoutSignature() public {
        bytes32 id = _open();
        vm.startPrank(payee);
        pc.settle(id, 4e6, _sig(id, 4e6));
        pc.close(id, 4e6, "");
        vm.stopPrank();
        assertEq(token.balanceOf(payee), 4e6);
        assertEq(token.balanceOf(payer), 100e6 - 4e6);
        assertTrue(pc.getChannel(id).finalized);
    }

    function test_close_belowSettledReverts() public {
        bytes32 id = _open();
        vm.startPrank(payee);
        pc.settle(id, 4e6, _sig(id, 4e6));
        bytes memory sig = _sig(id, 3e6);
        vm.expectRevert(PaymentChannel.AmountNotIncreasing.selector);
        pc.close(id, 3e6, sig);
        vm.stopPrank();
    }

    function test_close_unsignedAboveSettledReverts() public {
        bytes32 id = _open();
        vm.prank(payee);
        vm.expectRevert(PaymentChannel.InvalidSignature.selector);
        pc.close(id, 1e6, "");
    }

    function test_close_onlyPayee() public {
        bytes32 id = _open();
        vm.prank(payer);
        vm.expectRevert(PaymentChannel.NotPayee.selector);
        pc.close(id, 0, "");
    }

    function test_topUp_resetsCloseRequest() public {
        bytes32 id = _open();
        vm.startPrank(payer);
        pc.requestClose(id);
        assertEq(pc.getChannel(id).closeRequestedAt, uint64(block.timestamp));
        pc.topUp(id, 1e6);
        vm.stopPrank();
        assertEq(pc.getChannel(id).closeRequestedAt, 0);
    }

    function test_requestClose_onlyPayer() public {
        bytes32 id = _open();
        vm.prank(payee);
        vm.expectRevert(PaymentChannel.NotPayer.selector);
        pc.requestClose(id);
    }

    function test_withdraw_withoutRequestReverts() public {
        bytes32 id = _open();
        vm.prank(payer);
        vm.expectRevert(PaymentChannel.CloseNotRequested.selector);
        pc.withdraw(id);
    }

    function test_withdraw_beforeGraceReverts() public {
        bytes32 id = _open();
        uint256 t0 = block.timestamp;
        vm.prank(payer);
        pc.requestClose(id);
        vm.warp(t0 + 899);
        vm.prank(payer);
        vm.expectRevert(PaymentChannel.GraceNotElapsed.selector);
        pc.withdraw(id);
    }

    function test_withdraw_atGraceSucceeds() public {
        bytes32 id = _open();
        bytes memory sig = _sig(id, 3e6);
        vm.prank(payee);
        pc.settle(id, 3e6, sig);
        uint256 t0 = block.timestamp;
        vm.prank(payer);
        pc.requestClose(id);
        vm.warp(t0 + 900);
        vm.prank(payer);
        pc.withdraw(id);
        assertEq(token.balanceOf(payer), 100e6 - 3e6);
        assertEq(token.balanceOf(address(pc)), 0);
        assertTrue(pc.getChannel(id).finalized);
    }

    function test_settleDuringGrace_allowed() public {
        bytes32 id = _open();
        vm.prank(payer);
        pc.requestClose(id);
        vm.warp(block.timestamp + 899);
        bytes memory sig = _sig(id, 2e6);
        vm.prank(payee);
        pc.settle(id, 2e6, sig);
        assertEq(token.balanceOf(payee), 2e6);
    }

    function test_erc1271AuthorizedSigner() public {
        Mock1271Wallet wallet = new Mock1271Wallet(signer);
        vm.prank(payer);
        bytes32 id = pc.open(payee, address(token), DEPOSIT, SALT, address(wallet));
        bytes memory sig = _sig(id, 2e6);
        vm.prank(payee);
        pc.settle(id, 2e6, sig);
        assertEq(token.balanceOf(payee), 2e6);
    }

    function test_openWithAuthorization_noopAuthReverts() public {
        NoopAuthToken bad = new NoopAuthToken();
        vm.prank(relayer);
        vm.expectRevert(PaymentChannel.DepositNotReceived.selector);
        pc.openWithAuthorization(
            payer, payee, address(bad), DEPOSIT, SALT, signer, 0, block.timestamp + 1 hours, ""
        );
    }

    function test_open_phantomTokenReverts() public {
        PhantomToken bad = new PhantomToken();
        vm.prank(payer);
        vm.expectRevert(PaymentChannel.DepositNotReceived.selector);
        pc.open(payee, address(bad), DEPOSIT, SALT, signer);
    }

    function test_topUpWithAuthorization_noopAuthReverts() public {
        NoopAuthToken bad = new NoopAuthToken();
        bad.mint(payer, 100e6);
        vm.startPrank(payer);
        bad.approve(address(pc), type(uint256).max);
        bytes32 id = pc.open(payee, address(bad), DEPOSIT, SALT, signer);
        vm.stopPrank();
        vm.prank(relayer);
        vm.expectRevert(PaymentChannel.DepositNotReceived.selector);
        pc.topUpWithAuthorization(id, 1e6, bytes32(0), 0, block.timestamp + 1 hours, "");
    }

    function test_open_feeOnTransferReverts() public {
        FeeToken fee = new FeeToken();
        fee.mint(payer, 100e6);
        vm.startPrank(payer);
        fee.approve(address(pc), type(uint256).max);
        vm.expectRevert(PaymentChannel.DepositNotReceived.selector);
        pc.open(payee, address(fee), DEPOSIT, SALT, signer);
        vm.stopPrank();
    }
}
