// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {Vm} from "forge-std/Vm.sol";
import {PaymentChannel} from "../../src/PaymentChannel.sol";
import {AgentVault} from "../../src/AgentVault.sol";
import {VaultTypes} from "../../src/libraries/VaultTypes.sol";
import {MockTUSD8} from "../mocks/MockTUSD8.sol";

/// @notice Signature helpers for tests. Output is 65-byte r||s||v.
library Sigs {
    Vm private constant vm = Vm(address(uint160(uint256(keccak256("hevm cheat code")))));

    function voucherSig(PaymentChannel channel, uint256 pk, bytes32 id, uint128 cum)
        internal
        view
        returns (bytes memory)
    {
        (uint8 v, bytes32 r, bytes32 s) = vm.sign(pk, channel.getVoucherDigest(id, cum));
        return abi.encodePacked(r, s, v);
    }

    function eip3009Sig(
        MockTUSD8 token,
        uint256 pk,
        bytes32 typehash,
        address from,
        address to,
        uint256 value,
        uint256 va,
        uint256 vb,
        bytes32 nonce
    ) internal view returns (bytes memory) {
        bytes32 structHash = keccak256(abi.encode(typehash, from, to, value, va, vb, nonce));
        bytes32 digest =
            keccak256(abi.encodePacked("\x19\x01", token.DOMAIN_SEPARATOR(), structHash));
        (uint8 v, bytes32 r, bytes32 s) = vm.sign(pk, digest);
        return abi.encodePacked(r, s, v);
    }

    function ownerOpSig(
        AgentVault vault,
        uint256 pk,
        bytes memory data,
        uint256 nonce,
        uint64 deadline
    ) internal view returns (bytes memory) {
        bytes32 digest = vault.getOwnerOpDigest(keccak256(data), nonce, deadline);
        (uint8 v, bytes32 r, bytes32 s) = vm.sign(pk, digest);
        return abi.encodePacked(r, s, v);
    }
}
