// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {Test} from "forge-std/Test.sol";
import {MockTUSD8} from "./mocks/MockTUSD8.sol";

contract MockTUSD8Test is Test {
    bytes32 constant RECEIVE_TYPEHASH = keccak256(
        "ReceiveWithAuthorization(address from,address to,uint256 value,uint256 validAfter,uint256 validBefore,bytes32 nonce)"
    );
    bytes32 constant TRANSFER_TYPEHASH = keccak256(
        "TransferWithAuthorization(address from,address to,uint256 value,uint256 validAfter,uint256 validBefore,bytes32 nonce)"
    );

    MockTUSD8 t;
    uint256 aliceKey = 0xA11CE;
    address alice;
    address bob = makeAddr("bob");
    address carol = makeAddr("carol");
    bytes32 n = keccak256("nonce-1");

    function setUp() public {
        alice = vm.addr(aliceKey);
        t = new MockTUSD8(address(this));
        t.mint(alice, 100e6);
    }

    function _sign(
        bytes32 typehash,
        address from,
        address to,
        uint256 value,
        uint256 validAfter,
        uint256 validBefore,
        bytes32 nonce
    ) internal view returns (uint8 v, bytes32 r, bytes32 s) {
        bytes32 structHash = keccak256(
            abi.encode(typehash, from, to, value, validAfter, validBefore, nonce)
        );
        bytes32 digest = keccak256(abi.encodePacked("\x19\x01", t.DOMAIN_SEPARATOR(), structHash));
        (v, r, s) = vm.sign(aliceKey, digest);
    }

    function _sigBytes(bytes32 typehash, address to, uint256 value, uint256 validBefore)
        internal
        view
        returns (bytes memory)
    {
        (uint8 v, bytes32 r, bytes32 s) = _sign(typehash, alice, to, value, 0, validBefore, n);
        return abi.encodePacked(r, s, v);
    }

    function test_metadata() public view {
        assertEq(t.name(), "tUSD8");
        assertEq(t.version(), "2");
        assertEq(t.decimals(), 6);
    }

    function test_mint_onlyMinter() public {
        vm.prank(carol);
        vm.expectRevert();
        t.mint(carol, 1);
    }

    function test_receiveWithAuthorization_bytes() public {
        uint256 vb = block.timestamp + 1 hours;
        bytes memory sig = _sigBytes(RECEIVE_TYPEHASH, bob, 5e6, vb);
        vm.prank(bob);
        t.receiveWithAuthorization(alice, bob, 5e6, 0, vb, n, sig);
        assertEq(t.balanceOf(bob), 5e6);
        assertTrue(t.authorizationState(alice, n));
    }

    function test_receiveWithAuthorization_vrs() public {
        uint256 vb = block.timestamp + 1 hours;
        (uint8 v, bytes32 r, bytes32 s) = _sign(RECEIVE_TYPEHASH, alice, bob, 5e6, 0, vb, n);
        vm.prank(bob);
        t.receiveWithAuthorization(alice, bob, 5e6, 0, vb, n, v, r, s);
        assertEq(t.balanceOf(bob), 5e6);
    }

    function test_transferWithAuthorization_bytes_and_vrs() public {
        uint256 vb = block.timestamp + 1 hours;
        bytes memory sig = _sigBytes(TRANSFER_TYPEHASH, bob, 5e6, vb);
        vm.prank(carol); // anyone may relay a transfer
        t.transferWithAuthorization(alice, bob, 5e6, 0, vb, n, sig);
        assertEq(t.balanceOf(bob), 5e6);

        bytes32 n2 = keccak256("nonce-2");
        (uint8 v, bytes32 r, bytes32 s) = _sign(TRANSFER_TYPEHASH, alice, bob, 1e6, 0, vb, n2);
        t.transferWithAuthorization(alice, bob, 1e6, 0, vb, n2, v, r, s);
        assertEq(t.balanceOf(bob), 6e6);
    }

    function test_receive_revertsWhenCallerNotPayee() public {
        bytes memory sig = _sigBytes(RECEIVE_TYPEHASH, bob, 5e6, type(uint256).max);
        vm.prank(carol);
        vm.expectRevert();
        t.receiveWithAuthorization(alice, bob, 5e6, 0, type(uint256).max, n, sig);
    }

    function test_authorization_replayReverts() public {
        uint256 vb = block.timestamp + 1 hours;
        bytes memory sig = _sigBytes(RECEIVE_TYPEHASH, bob, 5e6, vb);
        vm.startPrank(bob);
        t.receiveWithAuthorization(alice, bob, 5e6, 0, vb, n, sig);
        vm.expectRevert();
        t.receiveWithAuthorization(alice, bob, 5e6, 0, vb, n, sig);
        vm.stopPrank();
    }

    function test_authorization_timeWindow() public {
        vm.warp(1000);
        bytes memory sig = _sigBytes(RECEIVE_TYPEHASH, bob, 5e6, 2000);
        vm.prank(bob);
        vm.warp(2000); // now == validBefore -> expired
        vm.expectRevert();
        t.receiveWithAuthorization(alice, bob, 5e6, 0, 2000, n, sig);
    }

    function test_authorization_wrongSignerReverts() public {
        uint256 vb = block.timestamp + 1 hours;
        bytes memory sig = _sigBytes(RECEIVE_TYPEHASH, bob, 5e6, vb);
        vm.prank(bob);
        vm.expectRevert();
        t.receiveWithAuthorization(carol, bob, 5e6, 0, vb, n, sig);
    }

    function test_contractSigner_notSupported() public {
        address wallet = address(new MockTUSD8(address(this))); // any address with code
        t.mint(wallet, 10e6);
        uint256 vb = block.timestamp + 1 hours;
        bytes memory sig = _sigBytes(RECEIVE_TYPEHASH, bob, 5e6, vb);
        vm.prank(bob);
        vm.expectRevert();
        t.receiveWithAuthorization(wallet, bob, 5e6, 0, vb, n, sig);
    }
}
