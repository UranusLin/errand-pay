// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {Vm} from "forge-std/Vm.sol";
import {PaymentChannel} from "../../src/PaymentChannel.sol";
import {AgentVault} from "../../src/AgentVault.sol";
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

    /// @dev Same as `eip3009Sig` but for any token: takes its domain separator directly, so it
    /// can sign for the real tUSD8 on a fork.
    function eip3009SigFor(
        bytes32 domainSeparator,
        uint256 pk,
        bytes32 typehash,
        address from,
        address to,
        uint256 value,
        uint256 va,
        uint256 vb,
        bytes32 nonce
    ) internal pure returns (bytes memory) {
        bytes32 structHash = keccak256(abi.encode(typehash, from, to, value, va, vb, nonce));
        bytes32 digest = keccak256(abi.encodePacked("\x19\x01", domainSeparator, structHash));
        (uint8 v, bytes32 r, bytes32 s) = vm.sign(pk, digest);
        return abi.encodePacked(r, s, v);
    }

    /// @dev Independent of VaultTypes/AgentVault: literal strings only, so a wrong domain or
    /// type string in the contract is caught instead of mirrored.
    function vaultDomainSep(address vault) internal view returns (bytes32) {
        return keccak256(
            abi.encode(
                keccak256(
                    "EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)"
                ),
                keccak256("AgentVault"),
                keccak256("1"),
                block.chainid,
                vault
            )
        );
    }

    function vaultDigest(address vault, bytes32 structHash) internal view returns (bytes32) {
        return keccak256(abi.encodePacked("\x19\x01", vaultDomainSep(vault), structHash));
    }

    function ownerOpDigest(address vault, bytes memory data, uint256 nonce, uint64 deadline)
        internal
        view
        returns (bytes32)
    {
        return vaultDigest(
            vault,
            keccak256(
                abi.encode(
                    keccak256("OwnerOp(bytes32 dataHash,uint256 nonce,uint64 deadline)"),
                    keccak256(data),
                    nonce,
                    deadline
                )
            )
        );
    }

    function sessionOpDigest(
        address vault,
        bytes32 taskId,
        bytes32 actionHash,
        uint256 nonce,
        uint64 deadline
    ) internal view returns (bytes32) {
        return vaultDigest(
            vault,
            keccak256(
                abi.encode(
                    keccak256(
                        "SessionOp(bytes32 taskId,bytes32 actionHash,uint256 nonce,uint64 deadline)"
                    ),
                    taskId,
                    actionHash,
                    nonce,
                    deadline
                )
            )
        );
    }

    /// @dev Independent Intent struct hash: literal type string and a manual loop over the
    /// merchants (each left-padded to 32 bytes), not abi.encodePacked(address[]).
    function intentStructHash(
        bytes32 taskId,
        address sessionKey,
        uint128 budget,
        uint128 hotAllowance,
        uint64 expiry,
        address[] memory merchants,
        uint128 maxPerPurchase,
        bytes32 constraintsHash
    ) internal pure returns (bytes32) {
        bytes memory packed;
        for (uint256 k = 0; k < merchants.length; k++) {
            packed = bytes.concat(packed, bytes32(uint256(uint160(merchants[k]))));
        }
        return keccak256(
            abi.encode(
                keccak256(
                    "Intent(bytes32 taskId,address sessionKey,uint128 budget,uint128 hotAllowance,uint64 expiry,address[] merchants,uint128 maxPerPurchase,bytes32 constraintsHash)"
                ),
                taskId,
                sessionKey,
                budget,
                hotAllowance,
                expiry,
                keccak256(packed),
                maxPerPurchase,
                constraintsHash
            )
        );
    }

    function intentDigest(address vault, bytes32 intentStructHash_)
        internal
        view
        returns (bytes32)
    {
        return vaultDigest(vault, intentStructHash_);
    }

    function cartDigest(
        address vault,
        bytes32 taskId,
        bytes32 intentHash,
        bytes32 orderId,
        address merchant,
        uint128 amount,
        bytes32 itemsHash,
        uint64 fulfillBy,
        uint64 expiry
    ) internal view returns (bytes32) {
        return vaultDigest(
            vault,
            keccak256(
                abi.encode(
                    keccak256(
                        "Cart(bytes32 taskId,bytes32 intentHash,bytes32 orderId,address merchant,uint128 amount,bytes32 itemsHash,uint64 fulfillBy,uint64 expiry)"
                    ),
                    taskId,
                    intentHash,
                    orderId,
                    merchant,
                    amount,
                    itemsHash,
                    fulfillBy,
                    expiry
                )
            )
        );
    }

    function ownerOpSig(
        AgentVault vault,
        uint256 pk,
        bytes memory data,
        uint256 nonce,
        uint64 deadline
    ) internal view returns (bytes memory) {
        (uint8 v, bytes32 r, bytes32 s) =
            vm.sign(pk, ownerOpDigest(address(vault), data, nonce, deadline));
        return abi.encodePacked(r, s, v);
    }
}
