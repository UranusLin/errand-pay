// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {AgentVault} from "./AgentVault.sol";
import {PaymentChannel} from "./PaymentChannel.sol";
import {Escrow} from "./Escrow.sol";
import {VaultTypes} from "./libraries/VaultTypes.sol";

/// @notice Deploys one AgentVault per owner at a deterministic CREATE2 address. Permissionless:
/// a relayer may deploy a vault on behalf of any owner, who stays the sole owner.
contract AgentVaultFactory {
    IERC20 public immutable token;
    PaymentChannel public immutable channel;
    Escrow public immutable escrow;

    uint128 public immutable defaultDailyLimit;
    uint128 public immutable defaultAutoApproveThreshold;
    bool public immutable defaultPaused;

    event VaultCreated(address indexed owner, address vault);

    error VaultExists();
    error ZeroAddress();
    error TokenMismatch();

    constructor(
        IERC20 token_,
        PaymentChannel channel_,
        Escrow escrow_,
        VaultTypes.Rules memory defaultRules
    ) {
        if (
            address(token_) == address(0) || address(channel_) == address(0)
                || address(escrow_) == address(0)
        ) revert ZeroAddress();
        if (escrow_.token() != token_) revert TokenMismatch();
        token = token_;
        channel = channel_;
        escrow = escrow_;
        defaultDailyLimit = defaultRules.dailyLimit;
        defaultAutoApproveThreshold = defaultRules.autoApproveThreshold;
        defaultPaused = defaultRules.paused;
    }

    function createVault(address owner) external returns (AgentVault vault) {
        if (isDeployed(owner)) revert VaultExists();
        vault = new AgentVault{salt: _salt(owner)}(owner, token, channel, escrow, _rules());
        // forge-lint: disable-next-line(reentrancy-events)
        emit VaultCreated(owner, address(vault)); // AgentVault constructor is trusted, no callbacks
    }

    /// @notice Address of `owner`'s vault, whether or not it has been deployed yet.
    function vaultOf(address owner) public view returns (address) {
        bytes32 initCodeHash = keccak256(
            bytes.concat(
                type(AgentVault).creationCode, abi.encode(owner, token, channel, escrow, _rules())
            )
        );
        return address(
            uint160(
                uint256(
                    keccak256(
                        abi.encodePacked(bytes1(0xff), address(this), _salt(owner), initCodeHash)
                    )
                )
            )
        );
    }

    function isDeployed(address owner) public view returns (bool) {
        return vaultOf(owner).code.length != 0;
    }

    function _salt(address owner) private pure returns (bytes32) {
        return bytes32(uint256(uint160(owner)));
    }

    function _rules() private view returns (VaultTypes.Rules memory) {
        return VaultTypes.Rules(defaultDailyLimit, defaultAutoApproveThreshold, defaultPaused);
    }
}
