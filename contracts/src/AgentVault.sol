// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {SafeERC20} from "@openzeppelin/contracts/token/ERC20/utils/SafeERC20.sol";
import {ReentrancyGuard} from "@openzeppelin/contracts/utils/ReentrancyGuard.sol";
import {EIP712} from "@openzeppelin/contracts/utils/cryptography/EIP712.sol";
import {SignatureChecker} from "@openzeppelin/contracts/utils/cryptography/SignatureChecker.sol";
import {ECDSA} from "@openzeppelin/contracts/utils/cryptography/ECDSA.sol";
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

    struct Task {
        address sessionKey;
        uint128 budget;
        uint128 spent;
        uint128 hotAllowance;
        uint128 hotUsed;
        uint128 maxPerPurchase;
        uint64 expiry;
        bytes32 intentHash;
        bool closed;
    }

    struct SessionAuth {
        bytes32 taskId;
        uint256 nonce;
        uint64 deadline;
        bytes signature;
    }

    /// @dev Bounds `closeTask`'s loop so a leaked session key cannot make it run out of gas.
    uint256 public constant MAX_CHANNELS_PER_TASK = 16;

    mapping(bytes32 => Task) private _tasks;
    mapping(bytes32 => mapping(address => bool)) public taskMerchant;
    mapping(bytes32 => bytes32[]) private _taskChannels;
    mapping(bytes32 => bytes32) public channelTask;

    enum ApprovalStatus {
        None,
        Pending,
        Approved,
        Rejected,
        Expired
    }

    struct Approval {
        bytes32 taskId;
        bytes32 orderId;
        address merchant;
        uint128 amount;
        uint64 fulfillBy;
        uint64 createdAt;
        ApprovalStatus status;
    }

    /// @notice How long an over-threshold cart waits for the owner before it can be expired.
    uint64 public constant APPROVAL_TTL = 1 days;

    mapping(bytes32 => bool) public usedCart;
    mapping(uint256 => Approval) private _approvals;
    uint256 public approvalCount;

    event RulesUpdated(VaultTypes.Rules rules);
    event PayeeSet(address indexed payee, bool allowed);
    event Paused(bool paused);
    event Withdrawn(address indexed to, uint128 amount);
    event TaskCreated(
        bytes32 indexed taskId,
        address indexed sessionKey,
        uint128 budget,
        uint64 expiry,
        bytes32 intentHash
    );
    event TaskClosed(bytes32 indexed taskId, uint128 spent);
    event TaskRevoked(bytes32 indexed taskId);
    event ChannelOpened(
        bytes32 indexed taskId, bytes32 indexed channelId, address indexed payee, uint128 deposit
    );
    event HotFunded(bytes32 indexed taskId, uint128 amount);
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
    error TaskExists();
    error BadTask();
    error TaskNotFound();
    error TaskIsClosed();
    error TaskExpired();
    error BudgetExceeded();
    error HotAllowanceExceeded();
    error ChannelNotInTask();
    error TooManyChannels();
    error IntentMismatch();
    error OverIntentMax();
    error CartExpired();
    error CartUsed();
    error ApprovalExpired();
    error BadApprovalStatus();
    error ChannelClosing();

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

    function withdraw(address to, uint128 amount) external nonReentrant onlyOwnerOrSelf {
        if (to == address(0)) revert ZeroAddress();
        emit Withdrawn(to, amount);
        token.safeTransfer(to, amount);
    }

    // ---------------------------------------------------------------- tasks

    /// @notice Create a task from an IntentMandate. Relayed through `executeOwnerOp`, the
    /// owner's OwnerOp signature over this call is the signed mandate. `intentHash` is the
    /// EIP-712 struct hash of the intent (carts reference it).
    function createTask(VaultTypes.Intent calldata intent) external onlyOwnerOrSelf {
        bytes32 taskId = intent.taskId;
        if (_tasks[taskId].sessionKey != address(0)) revert TaskExists();
        if (
            taskId == bytes32(0) || intent.budget == 0 || intent.sessionKey == address(0)
                || intent.hotAllowance > intent.budget
                // forge-lint: disable-next-line(block-timestamp)
                || intent.expiry <= block.timestamp
        ) {
            revert BadTask();
        }

        bytes32 intentHash = VaultTypes.hashIntent(intent);
        Task storage t = _tasks[taskId];
        t.sessionKey = intent.sessionKey;
        t.budget = intent.budget;
        t.hotAllowance = intent.hotAllowance;
        t.maxPerPurchase = intent.maxPerPurchase;
        t.expiry = intent.expiry;
        t.intentHash = intentHash;
        uint256 n = intent.merchants.length;
        for (uint256 k = 0; k < n; ++k) {
            taskMerchant[taskId][intent.merchants[k]] = true;
        }
        emit TaskCreated(taskId, intent.sessionKey, intent.budget, intent.expiry, intentHash);
    }

    /// @notice Stop the session key immediately. Channels stay open (see `closeTask`).
    function revokeTask(bytes32 taskId) external onlyOwnerOrSelf {
        Task storage t = _existing(taskId);
        t.closed = true;
        emit TaskRevoked(taskId);
    }

    /// @notice Close the task and start the payer exit on every live channel it opened.
    /// Already-finalized channels and ones with a pending close request are skipped.
    /// @dev Effects precede the calls, which go only to the immutable channel contract and
    /// move no funds, so no reentrancy guard (keeps it callable through `executeOwnerOp`).
    function closeTask(bytes32 taskId) external onlyOwnerOrSelf {
        Task storage t = _existing(taskId);
        t.closed = true;
        emit TaskClosed(taskId, t.spent);
        bytes32[] storage ids = _taskChannels[taskId];
        uint256 n = ids.length;
        for (uint256 k = 0; k < n; ++k) {
            PaymentChannel.Channel memory ch = channel.getChannel(ids[k]);
            if (ch.finalized || ch.closeRequestedAt != 0) continue;
            channel.requestClose(ids[k]);
        }
    }

    /// @notice Start the payer exit on a single vault channel, independent of `closeTask`.
    /// Already-requested channels are a no-op; finalized ones revert in the channel.
    function requestCloseChannel(bytes32 channelId) external onlyOwnerOrSelf {
        if (channelTask[channelId] == bytes32(0)) revert ChannelNotInTask();
        channel.requestClose(channelId);
    }

    // ---------------------------------------------------------- session ops

    /// @notice Open an MPP channel to an allowlisted payee, funded from the task budget.
    /// actionHash = keccak256(abi.encode(openChannel.selector, payee, deposit, salt)).
    function openChannel(SessionAuth calldata a, address payee, uint128 deposit, bytes32 salt)
        external
        nonReentrant
        returns (bytes32 channelId)
    {
        Task storage t =
            _useSession(a, keccak256(abi.encode(this.openChannel.selector, payee, deposit, salt)));
        if (!isPayee[payee]) revert NotAllowedPayee();
        if (_taskChannels[a.taskId].length >= MAX_CHANNELS_PER_TASK) revert TooManyChannels();
        _charge(t, deposit);

        token.forceApprove(address(channel), deposit);
        channelId = channel.open(payee, address(token), deposit, salt, t.sessionKey);
        channelTask[channelId] = a.taskId;
        _taskChannels[a.taskId].push(channelId);
        emit ChannelOpened(a.taskId, channelId, payee, deposit);
    }

    /// @notice Add funds to a channel this task opened. Reverts once a close is pending, so a
    /// session key cannot undo the owner's `requestCloseChannel`/`closeTask` (a top-up would
    /// clear the channel's close request).
    /// actionHash = keccak256(abi.encode(topUpChannel.selector, channelId, amount)).
    function topUpChannel(SessionAuth calldata a, bytes32 channelId, uint128 amount)
        external
        nonReentrant
    {
        Task storage t = _useSession(
            a, keccak256(abi.encode(this.topUpChannel.selector, channelId, amount))
        );
        if (channelTask[channelId] != a.taskId) revert ChannelNotInTask();
        PaymentChannel.Channel memory ch = channel.getChannel(channelId);
        if (ch.closeRequestedAt != 0) revert ChannelClosing();
        if (!isPayee[ch.payee]) revert NotAllowedPayee();
        _charge(t, amount);

        token.forceApprove(address(channel), amount);
        channel.topUp(channelId, amount);
    }

    /// @notice Send part of the hot allowance to the session key for direct (x402) payments.
    /// actionHash = keccak256(abi.encode(fundHot.selector, amount)).
    function fundHot(SessionAuth calldata a, uint128 amount) external nonReentrant {
        Task storage t = _useSession(a, keccak256(abi.encode(this.fundHot.selector, amount)));
        if (uint256(t.hotUsed) + amount > t.hotAllowance) revert HotAllowanceExceeded();
        t.hotUsed += amount;
        _charge(t, amount);

        emit HotFunded(a.taskId, amount);
        token.safeTransfer(t.sessionKey, amount);
    }

    /// @notice Permissionless: after the grace period, pull a channel's refund back to the vault.
    /// @dev Stateless here; the immutable channel enforces payer, grace period and finality.
    function withdrawChannel(bytes32 channelId) external {
        if (channelTask[channelId] == bytes32(0)) revert ChannelNotInTask();
        channel.withdraw(channelId);
    }

    // ------------------------------------------------------------- commerce

    /// @notice Pay a merchant-signed CartMandate from the task budget. At or under the vault's
    /// auto-approve threshold the order is funded in Escrow at once (returns 0); above it the
    /// amount is reserved and an approval is queued for the owner (returns its id).
    /// actionHash = keccak256(abi.encode(payCart.selector, cartHashOf(cart))).
    function payCart(
        SessionAuth calldata a,
        VaultTypes.Cart calldata cart,
        bytes calldata merchantSig
    ) external nonReentrant returns (uint256 approvalId) {
        bytes32 cartHash = cartHashOf(cart);
        Task storage t = _useSession(a, keccak256(abi.encode(this.payCart.selector, cartHash)));
        if (cart.taskId != a.taskId || cart.intentHash != t.intentHash) revert IntentMismatch();
        if (!taskMerchant[a.taskId][cart.merchant] || !isPayee[cart.merchant]) {
            revert NotAllowedPayee();
        }
        if (cart.amount > t.maxPerPurchase) revert OverIntentMax();
        // forge-lint: disable-next-line(block-timestamp)
        if (block.timestamp > cart.expiry) revert CartExpired();
        (address signer, ECDSA.RecoverError err,) = ECDSA.tryRecover(cartHash, merchantSig);
        if (err != ECDSA.RecoverError.NoError || signer != cart.merchant) {
            revert InvalidSignature();
        }
        if (usedCart[cartHash]) revert CartUsed();
        usedCart[cartHash] = true;
        _charge(t, cart.amount);

        if (cart.amount <= _rules.autoApproveThreshold) {
            _fundEscrow(a.taskId, cart.orderId, cart.merchant, cart.amount, cart.fulfillBy);
            return 0;
        }
        approvalId = ++approvalCount;
        _approvals[approvalId] = Approval({
            taskId: a.taskId,
            orderId: cart.orderId,
            merchant: cart.merchant,
            amount: cart.amount,
            fulfillBy: cart.fulfillBy,
            // forge-lint: disable-next-line(unsafe-typecast)
            createdAt: uint64(block.timestamp), // safe: timestamps fit in uint64
            status: ApprovalStatus.Pending
        });
        emit ApprovalRequested(approvalId, a.taskId, cart.orderId, cart.merchant, cart.amount);
    }

    /// @notice Fund a queued cart. The amount was already reserved by `payCart`, so this does
    /// not re-charge, and it works while paused or after the task closed (explicit owner act).
    function approve(uint256 id) external nonReentrant onlyOwnerOrSelf {
        Approval storage ap = _pending(id);
        // forge-lint: disable-next-line(block-timestamp)
        if (block.timestamp > uint256(ap.createdAt) + APPROVAL_TTL) revert ApprovalExpired();
        ap.status = ApprovalStatus.Approved;
        emit ApprovalResolved(id, uint8(ApprovalStatus.Approved));
        _fundEscrow(ap.taskId, ap.orderId, ap.merchant, ap.amount, ap.fulfillBy);
    }

    function reject(uint256 id) external onlyOwnerOrSelf {
        _release(id, _pending(id), ApprovalStatus.Rejected);
    }

    /// @notice Permissionless: release the reservation of an approval left pending too long.
    function expireApproval(uint256 id) external {
        Approval storage ap = _pending(id);
        // forge-lint: disable-next-line(block-timestamp)
        if (block.timestamp <= uint256(ap.createdAt) + APPROVAL_TTL) revert BadApprovalStatus();
        _release(id, ap, ApprovalStatus.Expired);
    }

    /// @notice Release a fulfilled order to the merchant. Owner only; session keys cannot.
    function confirmOrder(bytes32 orderKey) external onlyOwnerOrSelf {
        escrow.confirm(orderKey);
    }

    function disputeOrder(bytes32 orderKey) external onlyOwnerOrSelf {
        escrow.dispute(orderKey);
    }

    function getApproval(uint256 id) external view returns (Approval memory) {
        return _approvals[id];
    }

    /// @notice Full EIP-712 digest of a Cart under this vault's domain; the merchant signs it.
    function cartHashOf(VaultTypes.Cart calldata cart) public view returns (bytes32) {
        return _hashTypedDataV4(VaultTypes.hashCart(cart));
    }

    // ----------------------------------------------------------- task views

    function getTask(bytes32 taskId) external view returns (Task memory) {
        return _tasks[taskId];
    }

    function taskChannels(bytes32 taskId) external view returns (bytes32[] memory) {
        return _taskChannels[taskId];
    }

    function intentHashOf(VaultTypes.Intent calldata intent) external pure returns (bytes32) {
        return VaultTypes.hashIntent(intent);
    }

    // ------------------------------------------------------------- internal

    function _setRules(VaultTypes.Rules memory r) internal {
        if (r.autoApproveThreshold > r.dailyLimit) revert ThresholdAboveLimit();
        bool pausedChanged = _rules.paused != r.paused;
        _rules = r;
        emit RulesUpdated(r);
        if (pausedChanged) emit Paused(r.paused);
    }

    function _existing(bytes32 taskId) internal view returns (Task storage t) {
        t = _tasks[taskId];
        if (t.sessionKey == address(0)) revert TaskNotFound();
    }

    /// @dev Validates a session-key action. Check order matters for callers' error handling:
    /// paused, exists, closed, expired, deadline, signature, nonce.
    function _useSession(SessionAuth calldata a, bytes32 actionHash)
        internal
        returns (Task storage t)
    {
        if (_rules.paused) revert VaultPaused();
        t = _existing(a.taskId);
        if (t.closed) revert TaskIsClosed();
        // forge-lint: disable-next-line(block-timestamp)
        if (block.timestamp > t.expiry) revert TaskExpired();
        // forge-lint: disable-next-line(block-timestamp)
        if (block.timestamp > a.deadline) revert Expired();
        address key = t.sessionKey;
        bytes32 digest = _hashTypedDataV4(
            VaultTypes.hashSessionOp(
                VaultTypes.SessionOp(a.taskId, actionHash, a.nonce, a.deadline)
            )
        );
        if (!SignatureChecker.isValidSignatureNow(key, digest, a.signature)) {
            revert InvalidSignature();
        }
        if (usedNonce[key][a.nonce]) revert NonceUsed();
        usedNonce[key][a.nonce] = true;
    }

    /// @dev Task budget then vault daily window.
    function _charge(Task storage t, uint128 amount) internal {
        if (uint256(t.spent) + amount > t.budget) revert BudgetExceeded();
        t.spent += amount;
        _spend(amount);
    }

    function _pending(uint256 id) internal view returns (Approval storage ap) {
        ap = _approvals[id];
        if (ap.status != ApprovalStatus.Pending) revert BadApprovalStatus();
    }

    /// @dev Undo `payCart`'s reservation. The window share is only returned if the approval
    /// was created in the current window; an old window's spend has already rolled off.
    function _release(uint256 id, Approval storage ap, ApprovalStatus status) internal {
        ap.status = status;
        uint128 amount = ap.amount;
        _tasks[ap.taskId].spent -= amount;
        if (ap.createdAt >= windowStart) {
            windowSpent = windowSpent > amount ? windowSpent - amount : 0;
        }
        emit ApprovalResolved(id, uint8(status));
    }

    function _fundEscrow(
        bytes32 taskId,
        bytes32 orderId,
        address merchant,
        uint128 amount,
        uint64 fulfillBy
    ) internal returns (bytes32 orderKey) {
        token.forceApprove(address(escrow), amount);
        // Callers are nonReentrant and settle their own state first; `_status` here is that
        // guard. Escrow is immutable and only pulls the approved amount.
        // forge-lint: disable-next-line(reentrancy-no-eth)
        orderKey = escrow.createOrder(orderId, merchant, amount, fulfillBy);
        emit CartPaid(taskId, orderKey, merchant, orderId, amount);
    }

    /// @dev Fixed 24h window that starts at the first spend after the previous window expired;
    /// up to ~2x dailyLimit can be spent across a window boundary (see docs/security.md).
    function _spend(uint128 amount) internal {
        if (block.timestamp >= uint256(windowStart) + 1 days) {
            // forge-lint: disable-next-line(unsafe-typecast)
            windowStart = uint64(block.timestamp); // safe: timestamps fit in uint64
            windowSpent = 0;
        }
        if (uint256(windowSpent) + amount > _rules.dailyLimit) revert DailyLimitExceeded();
        windowSpent += amount;
    }
}
