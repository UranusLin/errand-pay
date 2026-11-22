// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {SafeERC20} from "@openzeppelin/contracts/token/ERC20/utils/SafeERC20.sol";
import {EIP712} from "@openzeppelin/contracts/utils/cryptography/EIP712.sol";
import {SignatureChecker} from "@openzeppelin/contracts/utils/cryptography/SignatureChecker.sol";
import {ReentrancyGuard} from "@openzeppelin/contracts/utils/ReentrancyGuard.sol";
import {IEIP3009} from "./interfaces/IEIP3009.sol";

/// @notice MPP `evm` session escrow. A payer locks a deposit for a payee; the payee redeems
/// cumulative EIP-712 vouchers signed by the channel's authorized signer.
contract PaymentChannel is EIP712, ReentrancyGuard {
    using SafeERC20 for IERC20;

    struct Channel {
        address payer;
        address payee;
        address token;
        address authorizedSigner;
        uint128 deposit;
        uint128 settled;
        uint64 closeRequestedAt;
        bool finalized;
    }

    uint64 public constant CLOSE_GRACE_PERIOD = 900;
    bytes32 public constant VOUCHER_TYPEHASH =
        keccak256("Voucher(bytes32 channelId,uint128 cumulativeAmount)");

    mapping(bytes32 => Channel) private _channels;

    event Opened(
        bytes32 indexed channelId,
        address indexed payer,
        address indexed payee,
        address token,
        address authorizedSigner,
        uint128 deposit,
        bytes32 salt
    );
    event ToppedUp(bytes32 indexed channelId, uint128 additionalDeposit, uint128 newDeposit);
    event Settled(bytes32 indexed channelId, uint128 cumulativeAmount, uint128 delta);
    event CloseRequested(bytes32 indexed channelId, uint64 at);
    event Closed(bytes32 indexed channelId, uint128 settled, uint128 refunded);

    error ChannelExists();
    error ChannelNotFound();
    error ChannelFinalized();
    error NotPayer();
    error NotPayee();
    error InvalidSignature();
    error AmountNotIncreasing();
    error AmountExceedsDeposit();
    error GraceNotElapsed();
    error CloseNotRequested();
    error ZeroDeposit();
    error DepositNotReceived();

    constructor() EIP712("EVM Payment Channel", "1") {}

    // ---------------------------------------------------------------- views

    function computeChannelId(
        address payer,
        address payee,
        address token,
        bytes32 salt,
        address authorizedSigner
    ) public view returns (bytes32) {
        return keccak256(
            abi.encode(payer, payee, token, salt, authorizedSigner, address(this), block.chainid)
        );
    }

    function getChannel(bytes32 channelId) external view returns (Channel memory) {
        return _channels[channelId];
    }

    function getVoucherDigest(bytes32 channelId, uint128 cumulativeAmount)
        public
        view
        returns (bytes32)
    {
        return
            _hashTypedDataV4(keccak256(abi.encode(VOUCHER_TYPEHASH, channelId, cumulativeAmount)));
    }

    // ----------------------------------------------------------------- open

    /// @notice Open a channel funded by `msg.sender` (needs prior ERC-20 approval).
    /// `authorizedSigner == address(0)` means the payer signs vouchers.
    function open(
        address payee,
        address token,
        uint128 deposit,
        bytes32 salt,
        address authorizedSigner
    ) external nonReentrant returns (bytes32 channelId) {
        channelId = _create(msg.sender, payee, token, deposit, salt, authorizedSigner);
        _pull(token, msg.sender, deposit);
    }

    /// @notice Open a channel funded by an EIP-3009 authorization signed by `payer`.
    /// The authorization nonce is derived from the channel parameters (signer defaulted to payer).
    function openWithAuthorization(
        address payer,
        address payee,
        address token,
        uint128 deposit,
        bytes32 salt,
        address authorizedSigner,
        uint256 validAfter,
        uint256 validBefore,
        bytes calldata signature
    ) external nonReentrant returns (bytes32 channelId) {
        if (authorizedSigner == address(0)) authorizedSigner = payer;
        channelId = _create(payer, payee, token, deposit, salt, authorizedSigner);
        bytes32 nonce = keccak256(abi.encode(payer, payee, token, salt, authorizedSigner));
        uint256 before = IERC20(token).balanceOf(address(this));
        // The flagged `_status` write is nonReentrant's own exit reset; credit state is final and
        // `_verifyReceived` reverts the whole call unless exactly the amount arrived.
        // forge-lint: disable-start(reentrancy-no-eth)
        IEIP3009(token)
            .receiveWithAuthorization(
                payer, address(this), deposit, validAfter, validBefore, nonce, signature
            );
        // forge-lint: disable-end(reentrancy-no-eth)
        _verifyReceived(token, before, deposit);
    }

    function _create(
        address payer,
        address payee,
        address token,
        uint128 deposit,
        bytes32 salt,
        address authorizedSigner
    ) private returns (bytes32 channelId) {
        if (deposit == 0) revert ZeroDeposit();
        if (authorizedSigner == address(0)) authorizedSigner = payer;
        channelId = computeChannelId(payer, payee, token, salt, authorizedSigner);
        Channel storage ch = _channels[channelId];
        if (ch.payer != address(0)) revert ChannelExists();
        ch.payer = payer;
        ch.payee = payee;
        ch.token = token;
        ch.authorizedSigner = authorizedSigner;
        ch.deposit = deposit;
        emit Opened(channelId, payer, payee, token, authorizedSigner, deposit, salt);
    }

    // --------------------------------------------------------------- top up

    function topUp(bytes32 channelId, uint128 additionalDeposit) external nonReentrant {
        Channel storage ch = _live(channelId);
        if (msg.sender != ch.payer) revert NotPayer();
        _credit(channelId, ch, additionalDeposit);
        _pull(ch.token, msg.sender, additionalDeposit);
    }

    function topUpWithAuthorization(
        bytes32 channelId,
        uint128 additionalDeposit,
        bytes32 topUpSalt,
        uint256 validAfter,
        uint256 validBefore,
        bytes calldata signature
    ) external nonReentrant {
        Channel storage ch = _live(channelId);
        address payer = ch.payer;
        _credit(channelId, ch, additionalDeposit);
        bytes32 nonce = keccak256(abi.encode(channelId, additionalDeposit, payer, topUpSalt));
        address token = ch.token;
        uint256 before = IERC20(token).balanceOf(address(this));
        // The flagged `_status` write is nonReentrant's own exit reset; credit state is final and
        // `_verifyReceived` reverts the whole call unless exactly the amount arrived.
        // forge-lint: disable-start(reentrancy-no-eth)
        IEIP3009(token)
            .receiveWithAuthorization(
                payer, address(this), additionalDeposit, validAfter, validBefore, nonce, signature
            );
        // forge-lint: disable-end(reentrancy-no-eth)
        _verifyReceived(token, before, additionalDeposit);
    }

    function _credit(bytes32 channelId, Channel storage ch, uint128 additionalDeposit) private {
        if (additionalDeposit == 0) revert ZeroDeposit();
        uint128 newDeposit = ch.deposit + additionalDeposit;
        ch.deposit = newDeposit;
        ch.closeRequestedAt = 0;
        emit ToppedUp(channelId, additionalDeposit, newDeposit);
    }

    // ------------------------------------------------------- settle / close

    function settle(bytes32 channelId, uint128 cumulativeAmount, bytes calldata signature)
        external
        nonReentrant
    {
        Channel storage ch = _live(channelId);
        if (msg.sender != ch.payee) revert NotPayee();
        uint128 settled = ch.settled;
        if (cumulativeAmount <= settled) revert AmountNotIncreasing();
        if (cumulativeAmount > ch.deposit) revert AmountExceedsDeposit();
        _checkVoucher(ch, channelId, cumulativeAmount, signature);

        uint128 delta = cumulativeAmount - settled;
        ch.settled = cumulativeAmount;
        emit Settled(channelId, cumulativeAmount, delta);
        IERC20(ch.token).safeTransfer(ch.payee, delta);
    }

    /// @notice Final settlement by the payee; refunds the unspent remainder to the payer.
    /// An empty signature is accepted only when `cumulativeAmount == settled`.
    function close(bytes32 channelId, uint128 cumulativeAmount, bytes calldata signature)
        external
        nonReentrant
    {
        Channel storage ch = _live(channelId);
        if (msg.sender != ch.payee) revert NotPayee();
        uint128 settled = ch.settled;
        if (cumulativeAmount < settled) revert AmountNotIncreasing();
        uint128 deposit = ch.deposit;
        if (cumulativeAmount > deposit) revert AmountExceedsDeposit();
        if (!(cumulativeAmount == settled && signature.length == 0)) {
            _checkVoucher(ch, channelId, cumulativeAmount, signature);
        }

        uint128 delta = cumulativeAmount - settled;
        uint128 refund = deposit - cumulativeAmount;
        ch.settled = cumulativeAmount;
        ch.finalized = true;
        if (delta != 0) emit Settled(channelId, cumulativeAmount, delta);
        emit Closed(channelId, cumulativeAmount, refund);

        IERC20 token = IERC20(ch.token);
        if (delta != 0) token.safeTransfer(ch.payee, delta);
        if (refund != 0) token.safeTransfer(ch.payer, refund);
    }

    // ------------------------------------------------- payer-initiated exit

    function requestClose(bytes32 channelId) external {
        Channel storage ch = _live(channelId);
        if (msg.sender != ch.payer) revert NotPayer();
        if (ch.closeRequestedAt == 0) {
            // forge-lint: disable-next-line(unsafe-typecast)
            uint64 at = uint64(block.timestamp); // safe: timestamps fit in uint64 for ~584bn years
            ch.closeRequestedAt = at;
            emit CloseRequested(channelId, at);
        }
    }

    function withdraw(bytes32 channelId) external nonReentrant {
        Channel storage ch = _live(channelId);
        if (msg.sender != ch.payer) revert NotPayer();
        uint64 requestedAt = ch.closeRequestedAt;
        if (requestedAt == 0) revert CloseNotRequested();
        // forge-lint: disable-next-line(block-timestamp)
        if (block.timestamp < uint256(requestedAt) + CLOSE_GRACE_PERIOD) revert GraceNotElapsed();

        uint128 refund = ch.deposit - ch.settled;
        ch.finalized = true;
        emit Closed(channelId, ch.settled, refund);
        if (refund != 0) IERC20(ch.token).safeTransfer(ch.payer, refund);
    }

    // ------------------------------------------------------------ internals

    /// @dev State is written first; the pull then must deliver exactly `amount` or the whole
    /// transaction (including the credit) reverts. Guards against phantom-success and
    /// fee-on-transfer tokens. All callers are nonReentrant.
    function _pull(address token, address from, uint128 amount) private {
        uint256 before = IERC20(token).balanceOf(address(this));
        IERC20(token).safeTransferFrom(from, address(this), amount);
        _verifyReceived(token, before, amount);
    }

    function _verifyReceived(address token, uint256 before, uint128 amount) private view {
        // forge-lint: disable-next-line(incorrect-strict-equality)
        if (IERC20(token).balanceOf(address(this)) - before != amount) revert DepositNotReceived();
    }

    function _live(bytes32 channelId) private view returns (Channel storage ch) {
        ch = _channels[channelId];
        if (ch.payer == address(0)) revert ChannelNotFound();
        if (ch.finalized) revert ChannelFinalized();
    }

    function _checkVoucher(
        Channel storage ch,
        bytes32 channelId,
        uint128 cumulativeAmount,
        bytes calldata signature
    ) private view {
        if (!SignatureChecker.isValidSignatureNow(
                ch.authorizedSigner, getVoucherDigest(channelId, cumulativeAmount), signature
            )) {
            revert InvalidSignature();
        }
    }
}
