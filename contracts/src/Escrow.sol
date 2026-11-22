// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {SafeERC20} from "@openzeppelin/contracts/token/ERC20/utils/SafeERC20.sol";
import {ReentrancyGuard} from "@openzeppelin/contracts/utils/ReentrancyGuard.sol";

/// @notice Order escrow: a buyer locks funds for a merchant, the merchant posts a proof of
/// fulfilment, and funds release after the buyer confirms or the dispute window lapses.
/// An arbiter settles disputed orders.
contract Escrow is ReentrancyGuard {
    using SafeERC20 for IERC20;

    enum Status {
        None,
        Funded,
        Fulfilled,
        Disputed,
        Released,
        Refunded
    }

    struct Order {
        bytes32 orderId;
        address buyer;
        address merchant;
        uint128 amount;
        uint64 fulfillBy;
        uint64 fulfilledAt;
        Status status;
        bytes32 proofHash;
    }

    IERC20 public immutable token;
    uint64 public immutable disputeWindow;
    address public immutable arbiter;

    mapping(bytes32 => Order) private _orders;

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

    error OrderExists();
    error BadStatus();
    error NotBuyer();
    error NotMerchant();
    error NotArbiter();
    error DeadlinePassed();
    error DeadlineNotPassed();
    error WindowOpen();
    error WindowClosed();
    error BadDeadline();
    error ZeroAmount();
    error ZeroAddress();
    error DepositNotReceived();

    constructor(IERC20 token_, uint64 disputeWindow_, address arbiter_) {
        if (address(token_) == address(0) || arbiter_ == address(0)) revert ZeroAddress();
        if (disputeWindow_ == 0) revert BadDeadline();
        token = token_;
        disputeWindow = disputeWindow_;
        arbiter = arbiter_;
    }

    /// @notice Orders are namespaced by buyer so a third party cannot burn a buyer's orderId.
    function orderKeyOf(address buyer, bytes32 orderId) public pure returns (bytes32) {
        return keccak256(abi.encode(buyer, orderId));
    }

    function getOrder(bytes32 orderKey) external view returns (Order memory) {
        return _orders[orderKey];
    }

    /// @notice Lock `amount` from `msg.sender` (needs prior approval) for `merchant`.
    function createOrder(bytes32 orderId, address merchant, uint128 amount, uint64 fulfillBy)
        external
        nonReentrant
        returns (bytes32 orderKey)
    {
        if (amount == 0) revert ZeroAmount();
        if (merchant == address(0)) revert ZeroAddress();
        // forge-lint: disable-next-line(block-timestamp)
        if (fulfillBy <= block.timestamp) revert BadDeadline();
        orderKey = orderKeyOf(msg.sender, orderId);
        Order storage o = _orders[orderKey];
        if (o.status != Status.None) revert OrderExists();

        o.orderId = orderId;
        o.buyer = msg.sender;
        o.merchant = merchant;
        o.amount = amount;
        o.fulfillBy = fulfillBy;
        o.status = Status.Funded;
        emit OrderCreated(orderKey, msg.sender, merchant, orderId, amount, fulfillBy);

        // Pull must deliver exactly `amount` (guards fee-on-transfer / phantom-success tokens).
        uint256 before = token.balanceOf(address(this));
        token.safeTransferFrom(msg.sender, address(this), amount);
        // forge-lint: disable-next-line(incorrect-strict-equality)
        if (token.balanceOf(address(this)) - before != amount) revert DepositNotReceived();
    }

    function markFulfilled(bytes32 orderKey, bytes32 proofHash) external {
        Order storage o = _orders[orderKey];
        if (o.status != Status.Funded) revert BadStatus();
        if (msg.sender != o.merchant) revert NotMerchant();
        // forge-lint: disable-next-line(block-timestamp)
        if (block.timestamp > o.fulfillBy) revert DeadlinePassed();
        o.status = Status.Fulfilled;
        // forge-lint: disable-next-line(unsafe-typecast)
        o.fulfilledAt = uint64(block.timestamp); // safe: timestamps fit in uint64
        o.proofHash = proofHash;
        emit OrderFulfilled(orderKey, proofHash);
    }

    function confirm(bytes32 orderKey) external nonReentrant {
        Order storage o = _orders[orderKey];
        if (o.status != Status.Fulfilled) revert BadStatus();
        if (msg.sender != o.buyer) revert NotBuyer();
        _release(orderKey, o);
    }

    function release(bytes32 orderKey) external nonReentrant {
        Order storage o = _orders[orderKey];
        if (o.status != Status.Fulfilled) revert BadStatus();
        // forge-lint: disable-next-line(block-timestamp)
        if (block.timestamp < uint256(o.fulfilledAt) + disputeWindow) revert WindowOpen();
        _release(orderKey, o);
    }

    function dispute(bytes32 orderKey) external {
        Order storage o = _orders[orderKey];
        if (o.status != Status.Fulfilled) revert BadStatus();
        if (msg.sender != o.buyer) revert NotBuyer();
        // forge-lint: disable-next-line(block-timestamp)
        if (block.timestamp >= uint256(o.fulfilledAt) + disputeWindow) revert WindowClosed();
        o.status = Status.Disputed;
        emit OrderDisputed(orderKey);
    }

    function resolve(bytes32 orderKey, bool refundBuyer) external nonReentrant {
        Order storage o = _orders[orderKey];
        if (o.status != Status.Disputed) revert BadStatus();
        if (msg.sender != arbiter) revert NotArbiter();
        if (refundBuyer) _refund(orderKey, o);
        else _release(orderKey, o);
    }

    function cancel(bytes32 orderKey) external nonReentrant {
        Order storage o = _orders[orderKey];
        if (o.status != Status.Funded && o.status != Status.Disputed) revert BadStatus();
        if (msg.sender != o.merchant) revert NotMerchant();
        _refund(orderKey, o);
    }

    function refund(bytes32 orderKey) external nonReentrant {
        Order storage o = _orders[orderKey];
        if (o.status != Status.Funded) revert BadStatus();
        // forge-lint: disable-next-line(block-timestamp)
        if (block.timestamp <= o.fulfillBy) revert DeadlineNotPassed();
        _refund(orderKey, o);
    }

    function _release(bytes32 orderKey, Order storage o) private {
        o.status = Status.Released;
        emit OrderReleased(orderKey);
        token.safeTransfer(o.merchant, o.amount);
    }

    function _refund(bytes32 orderKey, Order storage o) private {
        o.status = Status.Refunded;
        emit OrderRefunded(orderKey);
        token.safeTransfer(o.buyer, o.amount);
    }
}
