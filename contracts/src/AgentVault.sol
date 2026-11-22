// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {SafeERC20} from "@openzeppelin/contracts/token/ERC20/utils/SafeERC20.sol";
import {ReentrancyGuard} from "@openzeppelin/contracts/utils/ReentrancyGuard.sol";
import {EIP712} from "@openzeppelin/contracts/utils/cryptography/EIP712.sol";
import {SignatureChecker} from "@openzeppelin/contracts/utils/cryptography/SignatureChecker.sol";
import {PaymentChannel} from "./PaymentChannel.sol";
import {Escrow} from "./Escrow.sol";
import {VaultTypes} from "./libraries/VaultTypes.sol";

/// @notice Per-user agent vault. This part holds spending rules, the daily spend window,
/// payee allowlist and owner operations, which may be relayed with an owner signature.
contract AgentVault is EIP712, ReentrancyGuard {
    using SafeERC20 for IERC20;

    address public immutable owner;
    IERC20 public immutable token;
    PaymentChannel public immutable channel;
    Escrow public immutable escrow;

    VaultTypes.Rules private _rules;
    mapping(address => bool) public isPayee;
    mapping(address => mapping(uint256 => bool)) public usedNonce;

    uint64 public windowStart;
    uint128 public windowSpent;

    event RulesUpdated(VaultTypes.Rules rules);
    event PayeeSet(address indexed payee, bool allowed);
    event Paused(bool paused);
    event Withdrawn(address indexed to, uint128 amount);

    error NotOwner();
    error NonceUsed();
    error Expired();
    error InvalidSignature();
    error DailyLimitExceeded();
    error VaultPaused();
    error NotAllowedPayee();
    error ThresholdAboveLimit();
    error NestedRelay();
    error ZeroAddress();

    modifier onlyOwnerOrSelf() {
        if (msg.sender != owner && msg.sender != address(this)) revert NotOwner();
        _;
    }

    constructor(
        address owner_,
        IERC20 token_,
        PaymentChannel channel_,
        Escrow escrow_,
        VaultTypes.Rules memory initialRules
    ) EIP712("AgentVault", "1") {
        if (owner_ == address(0)) revert ZeroAddress();
        owner = owner_;
        token = token_;
        channel = channel_;
        escrow = escrow_;
        _setRules(initialRules);
    }

    // ---------------------------------------------------------------- views

    function rules() external view returns (VaultTypes.Rules memory) {
        return _rules;
    }

    function remainingToday() public view returns (uint128) {
        if (block.timestamp >= uint256(windowStart) + 1 days) return _rules.dailyLimit;
        if (windowSpent >= _rules.dailyLimit) return 0;
        return _rules.dailyLimit - windowSpent;
    }

    function getOwnerOpDigest(bytes32 dataHash, uint256 nonce, uint64 deadline)
        external
        view
        returns (bytes32)
    {
        return
            _hashTypedDataV4(VaultTypes.hashOwnerOp(VaultTypes.OwnerOp(dataHash, nonce, deadline)));
    }

    // ---------------------------------------------------------- relayed ops

    /// @notice Execute an owner-only vault call on behalf of the owner, authorised by an
    /// EIP-712 signature over `OwnerOp(keccak256(data), nonce, deadline)`. Anyone may relay.
    function executeOwnerOp(
        bytes calldata data,
        uint256 nonce,
        uint64 deadline,
        bytes calldata signature
    ) external {
        if (block.timestamp > deadline) revert Expired();
        if (data.length >= 4 && bytes4(data[:4]) == this.executeOwnerOp.selector) {
            revert NestedRelay();
        }
        bytes32 digest = _hashTypedDataV4(
            VaultTypes.hashOwnerOp(VaultTypes.OwnerOp(keccak256(data), nonce, deadline))
        );
        if (!SignatureChecker.isValidSignatureNow(owner, digest, signature)) {
            revert InvalidSignature();
        }
        if (usedNonce[owner][nonce]) revert NonceUsed();
        usedNonce[owner][nonce] = true;

        // slither-disable-next-line low-level-calls
        (bool ok, bytes memory ret) = address(this).call(data);
        if (!ok) {
            assembly ("memory-safe") {
                revert(add(ret, 32), mload(ret))
            }
        }
    }

    // --------------------------------------------------------- owner config

    function setRules(VaultTypes.Rules calldata newRules) external onlyOwnerOrSelf {
        _setRules(newRules);
    }

    function setPayee(address payee, bool allowed) external onlyOwnerOrSelf {
        isPayee[payee] = allowed;
        emit PayeeSet(payee, allowed);
    }

    function setPaused(bool paused_) external onlyOwnerOrSelf {
        _rules.paused = paused_;
        emit Paused(paused_);
    }

    function withdraw(address to, uint128 amount) external onlyOwnerOrSelf nonReentrant {
        if (to == address(0)) revert ZeroAddress();
        emit Withdrawn(to, amount);
        token.safeTransfer(to, amount);
    }

    // ------------------------------------------------------------- internal

    function _setRules(VaultTypes.Rules memory r) internal {
        if (r.autoApproveThreshold > r.dailyLimit) revert ThresholdAboveLimit();
        _rules = r;
        emit RulesUpdated(r);
    }

    /// @dev Rolling 24h window: resets once a full day has elapsed since it opened.
    function _spend(uint128 amount) internal {
        if (block.timestamp >= uint256(windowStart) + 1 days) {
            windowStart = uint64(block.timestamp);
            windowSpent = 0;
        }
        if (uint256(windowSpent) + amount > _rules.dailyLimit) revert DailyLimitExceeded();
        windowSpent += amount;
    }
}
