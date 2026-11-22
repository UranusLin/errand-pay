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
        bytes32 indexed orderId,
        address indexed buyer,
        address indexed merchant,
        uint128 amount,
        uint64 fulfillBy
    );
    event OrderFulfilled(bytes32 indexed orderId, bytes32 proofHash);
    event OrderReleased(bytes32 indexed orderId);
    event OrderDisputed(bytes32 indexed orderId);
    event OrderRefunded(bytes32 indexed orderId);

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
        token = token_;
        disputeWindow = disputeWindow_;
        arbiter = arbiter_;
    }

    function getOrder(bytes32 orderId) external view returns (Order memory) {
        return _orders[orderId];
    }

    /// @notice Lock `amount` from `msg.sender` (needs prior approval) for `merchant`.
    function createOrder(bytes32 orderId, address merchant, uint128 amount, uint64 fulfillBy)
        external
        nonReentrant
    {
        if (amount == 0) revert ZeroAmount();
        if (merchant == address(0)) revert ZeroAddress();
        // forge-lint: disable-next-line(block-timestamp)
        if (fulfillBy <= block.timestamp) revert BadDeadline();
        Order storage o = _orders[orderId];
        if (o.status != Status.None) revert OrderExists();

        o.buyer = msg.sender;
        o.merchant = merchant;
        o.amount = amount;
        o.fulfillBy = fulfillBy;
        o.status = Status.Funded;
        emit OrderCreated(orderId, msg.sender, merchant, amount, fulfillBy);

        // Pull must deliver exactly `amount` (guards fee-on-transfer / phantom-success tokens).
        uint256 before = token.balanceOf(address(this));
        token.safeTransferFrom(msg.sender, address(this), amount);
        // forge-lint: disable-next-line(incorrect-strict-equality)
        if (token.balanceOf(address(this)) - before != amount) revert DepositNotReceived();
    }

    function markFulfilled(bytes32 orderId, bytes32 proofHash) external {
        Order storage o = _orders[orderId];
        if (o.status != Status.Funded) revert BadStatus();
        if (msg.sender != o.merchant) revert NotMerchant();
        // forge-lint: disable-next-line(block-timestamp)
        if (block.timestamp > o.fulfillBy) revert DeadlinePassed();
        o.status = Status.Fulfilled;
        // forge-lint: disable-next-line(unsafe-typecast)
        o.fulfilledAt = uint64(block.timestamp); // safe: timestamps fit in uint64
        o.proofHash = proofHash;
        emit OrderFulfilled(orderId, proofHash);
    }

    function confirm(bytes32 orderId) external nonReentrant {
        Order storage o = _orders[orderId];
        if (o.status != Status.Fulfilled) revert BadStatus();
        if (msg.sender != o.buyer) revert NotBuyer();
        _release(orderId, o);
    }

    function release(bytes32 orderId) external nonReentrant {
        Order storage o = _orders[orderId];
        if (o.status != Status.Fulfilled) revert BadStatus();
        // forge-lint: disable-next-line(block-timestamp)
        if (block.timestamp < uint256(o.fulfilledAt) + disputeWindow) revert WindowOpen();
        _release(orderId, o);
    }

    function dispute(bytes32 orderId) external {
        Order storage o = _orders[orderId];
        if (o.status != Status.Fulfilled) revert BadStatus();
        if (msg.sender != o.buyer) revert NotBuyer();
        // forge-lint: disable-next-line(block-timestamp)
        if (block.timestamp >= uint256(o.fulfilledAt) + disputeWindow) revert WindowClosed();
        o.status = Status.Disputed;
        emit OrderDisputed(orderId);
    }

    function resolve(bytes32 orderId, bool refundBuyer) external nonReentrant {
        Order storage o = _orders[orderId];
        if (o.status != Status.Disputed) revert BadStatus();
        if (msg.sender != arbiter) revert NotArbiter();
        if (refundBuyer) _refund(orderId, o);
        else _release(orderId, o);
    }

    function cancel(bytes32 orderId) external nonReentrant {
        Order storage o = _orders[orderId];
        if (o.status != Status.Funded && o.status != Status.Disputed) revert BadStatus();
        if (msg.sender != o.merchant) revert NotMerchant();
        _refund(orderId, o);
    }

    function refund(bytes32 orderId) external nonReentrant {
        Order storage o = _orders[orderId];
        if (o.status != Status.Funded) revert BadStatus();
        // forge-lint: disable-next-line(block-timestamp)
        if (block.timestamp <= o.fulfillBy) revert DeadlineNotPassed();
        _refund(orderId, o);
    }

    function _release(bytes32 orderId, Order storage o) private {
        o.status = Status.Released;
        emit OrderReleased(orderId);
        token.safeTransfer(o.merchant, o.amount);
    }

    function _refund(bytes32 orderId, Order storage o) private {
        o.status = Status.Refunded;
        emit OrderRefunded(orderId);
        token.safeTransfer(o.buyer, o.amount);
    }
}
