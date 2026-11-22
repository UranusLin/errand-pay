// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

/// @notice EIP-712 types shared by AgentVault and off-chain signers. The typehash strings are
/// mirrored verbatim by the Go services; do not change them.
library VaultTypes {
    struct Rules {
        uint128 dailyLimit;
        uint128 autoApproveThreshold;
        bool paused;
    }

    struct OwnerOp {
        bytes32 dataHash;
        uint256 nonce;
        uint64 deadline;
    }

    struct Intent {
        bytes32 taskId;
        address sessionKey;
        uint128 budget;
        uint128 hotAllowance;
        uint64 expiry;
        address[] merchants;
        uint128 maxPerPurchase;
        bytes32 constraintsHash;
    }

    struct SessionOp {
        bytes32 taskId;
        bytes32 actionHash;
        uint256 nonce;
        uint64 deadline;
    }

    struct Cart {
        bytes32 taskId;
        bytes32 intentHash;
        bytes32 orderId;
        address merchant;
        uint128 amount;
        bytes32 itemsHash;
        uint64 fulfillBy;
        uint64 expiry;
    }

    bytes32 internal constant OWNER_OP_TYPEHASH =
        keccak256("OwnerOp(bytes32 dataHash,uint256 nonce,uint64 deadline)");

    bytes32 internal constant INTENT_TYPEHASH = keccak256(
        "Intent(bytes32 taskId,address sessionKey,uint128 budget,uint128 hotAllowance,uint64 expiry,address[] merchants,uint128 maxPerPurchase,bytes32 constraintsHash)"
    );

    bytes32 internal constant SESSION_OP_TYPEHASH =
        keccak256("SessionOp(bytes32 taskId,bytes32 actionHash,uint256 nonce,uint64 deadline)");

    bytes32 internal constant CART_TYPEHASH = keccak256(
        "Cart(bytes32 taskId,bytes32 intentHash,bytes32 orderId,address merchant,uint128 amount,bytes32 itemsHash,uint64 fulfillBy,uint64 expiry)"
    );

    function hashOwnerOp(OwnerOp memory o) internal pure returns (bytes32) {
        return keccak256(abi.encode(OWNER_OP_TYPEHASH, o.dataHash, o.nonce, o.deadline));
    }

    /// @dev EIP-712 encodes address[] as keccak256 of the concatenated 32-byte padded elements.
    function hashIntent(Intent memory i) internal pure returns (bytes32) {
        return keccak256(
            abi.encode(
                INTENT_TYPEHASH,
                i.taskId,
                i.sessionKey,
                i.budget,
                i.hotAllowance,
                i.expiry,
                keccak256(abi.encodePacked(i.merchants)),
                i.maxPerPurchase,
                i.constraintsHash
            )
        );
    }

    function hashSessionOp(SessionOp memory s) internal pure returns (bytes32) {
        return
            keccak256(abi.encode(SESSION_OP_TYPEHASH, s.taskId, s.actionHash, s.nonce, s.deadline));
    }

    function hashCart(Cart memory c) internal pure returns (bytes32) {
        return keccak256(
            abi.encode(
                CART_TYPEHASH,
                c.taskId,
                c.intentHash,
                c.orderId,
                c.merchant,
                c.amount,
                c.itemsHash,
                c.fulfillBy,
                c.expiry
            )
        );
    }
}
