// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

/// @notice Subset of EIP-3009 used by Errand (EOA signatures, 65-byte r||s||v).
interface IEIP3009 {
    function receiveWithAuthorization(
        address from,
        address to,
        uint256 value,
        uint256 validAfter,
        uint256 validBefore,
        bytes32 nonce,
        bytes calldata signature
    ) external;
}
