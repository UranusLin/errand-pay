// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {Test, Vm, console} from "forge-std/Test.sol";
import {StdInvariant} from "forge-std/StdInvariant.sol";
import {AgentVault} from "../../src/AgentVault.sol";
import {PaymentChannel} from "../../src/PaymentChannel.sol";
import {Escrow} from "../../src/Escrow.sol";
import {VaultTypes} from "../../src/libraries/VaultTypes.sol";
import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {MockTUSD8} from "../mocks/MockTUSD8.sol";
import {Sigs} from "../utils/Sigs.sol";

/// @notice Drives random sequences of session and owner operations against one vault shared
/// by two tasks, and keeps ghost accounting of every token movement it caused.
contract VaultHandler is Test {
    AgentVault public immutable vault;
    MockTUSD8 public immutable token;
    PaymentChannel public immutable channel;
    Escrow public immutable escrow;

    uint256 internal immutable ownerPk;
    uint256 internal immutable merchantPk;
    address public immutable payee;
    address public immutable merchant;

    bytes32[2] public taskIds;
    uint256[2] internal sessionPks;
    uint256 internal ownerNonce;
    uint256[2] internal sessionNonce;
    uint256 internal orderSeq;

    uint128 public immutable threshold;
    uint128 public immutable maxPerPurchase;

    // ---- ghosts
    uint256 public ghostOut; // tokens the vault sent out (channel deposits, hot, escrow)
    uint256 public ghostIn; // tokens returned to the vault (channel refunds, escrow refunds)
    uint256 public ghostWithdrawn; // owner withdrawals
    mapping(bytes32 => bool) public ghostCartPaid; // orderKey => CartPaid observed
    bytes32[] internal _orderKeys; // every orderKey a payCart was attempted for
    bytes32[] internal _channels;
    uint256[] internal _approvalIds;

    // ---- call counters (successes)
    mapping(string => uint256) public ok;

    bytes32 internal constant CART_PAID_TOPIC =
        keccak256("CartPaid(bytes32,bytes32,address,bytes32,uint128)");

    constructor(
        AgentVault vault_,
        uint256 ownerPk_,
        uint256 merchantPk_,
        address payee_,
        bytes32[2] memory taskIds_,
        uint256[2] memory sessionPks_
    ) {
        vault = vault_;
        token = MockTUSD8(address(vault_.token()));
        channel = vault_.channel();
        escrow = vault_.escrow();
        ownerPk = ownerPk_;
        merchantPk = merchantPk_;
        payee = payee_;
        merchant = vm.addr(merchantPk_);
        taskIds = taskIds_;
        sessionPks = sessionPks_;
        threshold = vault_.rules().autoApproveThreshold;
        maxPerPurchase = vault_.getTask(taskIds_[0]).maxPerPurchase;
    }

    // ------------------------------------------------------------ helpers

    function orderKeys() external view returns (bytes32[] memory) {
        return _orderKeys;
    }

    function _auth(uint256 t, bytes32 actionHash) internal returns (AgentVault.SessionAuth memory) {
        uint256 n = ++sessionNonce[t];
        uint64 dl = uint64(block.timestamp + 1 hours);
        bytes32 digest = Sigs.sessionOpDigest(address(vault), taskIds[t], actionHash, n, dl);
        (uint8 v, bytes32 r, bytes32 s) = vm.sign(sessionPks[t], digest);
        return AgentVault.SessionAuth(taskIds[t], n, dl, abi.encodePacked(r, s, v));
    }

    /// @dev Count CartPaid logs emitted by the vault and mark their orderKeys; returns the
    /// total amount those logs reported.
    function _observeCartPaid() internal returns (uint256 paid) {
        Vm.Log[] memory logs = vm.getRecordedLogs();
        for (uint256 k = 0; k < logs.length; k++) {
            if (logs[k].emitter != address(vault) || logs[k].topics[0] != CART_PAID_TOPIC) {
                continue;
            }
            bytes32 orderKey = logs[k].topics[2];
            (, uint128 amount) = abi.decode(logs[k].data, (bytes32, uint128));
            ghostCartPaid[orderKey] = true;
            paid += amount;
        }
    }

    // --------------------------------------------------------- session ops

    function openChannel(uint256 taskSeed, uint128 amount, bytes32 salt) external {
        uint256 t = taskSeed % 2;
        amount = uint128(bound(amount, 1, 3e6));
        AgentVault.SessionAuth memory a =
            _auth(t, keccak256(abi.encode(AgentVault.openChannel.selector, payee, amount, salt)));
        try vault.openChannel(a, payee, amount, salt) returns (bytes32 id) {
            ghostOut += amount;
            _channels.push(id);
            ok["openChannel"]++;
        } catch {}
    }

    function topUpChannel(uint256 taskSeed, uint256 chSeed, uint128 amount) external {
        uint256 t = taskSeed % 2;
        bytes32[] memory ids = vault.taskChannels(taskIds[t]);
        if (ids.length == 0) return;
        bytes32 id = ids[chSeed % ids.length];
        amount = uint128(bound(amount, 1, 3e6));
        AgentVault.SessionAuth memory a =
            _auth(t, keccak256(abi.encode(AgentVault.topUpChannel.selector, id, amount)));
        try vault.topUpChannel(a, id, amount) {
            ghostOut += amount;
            ok["topUpChannel"]++;
        } catch {}
    }

    function fundHot(uint256 taskSeed, uint128 amount) external {
        uint256 t = taskSeed % 2;
        amount = uint128(bound(amount, 1, 2e6));
        AgentVault.SessionAuth memory a =
            _auth(t, keccak256(abi.encode(AgentVault.fundHot.selector, amount)));
        try vault.fundHot(a, amount) {
            ghostOut += amount;
            ok["fundHot"]++;
        } catch {}
    }

    function payCart(uint256 taskSeed, uint128 amount, bool over) external {
        uint256 t = taskSeed % 2;
        amount = over
            ? uint128(bound(amount, threshold + 1, maxPerPurchase))
            : uint128(bound(amount, 1, threshold));
        bytes32 orderId = keccak256(abi.encode("order", ++orderSeq));
        VaultTypes.Cart memory c = VaultTypes.Cart({
            taskId: taskIds[t],
            intentHash: vault.getTask(taskIds[t]).intentHash,
            orderId: orderId,
            merchant: merchant,
            amount: amount,
            itemsHash: keccak256("items"),
            fulfillBy: uint64(block.timestamp + 3 days),
            expiry: uint64(block.timestamp + 1 hours)
        });
        bytes32 cartHash = vault.cartHashOf(c);
        (uint8 v, bytes32 r, bytes32 s) = vm.sign(merchantPk, cartHash);
        AgentVault.SessionAuth memory a =
            _auth(t, keccak256(abi.encode(AgentVault.payCart.selector, cartHash)));
        _orderKeys.push(escrow.orderKeyOf(address(vault), orderId));

        vm.recordLogs();
        try vault.payCart(a, c, abi.encodePacked(r, s, v)) returns (uint256 id) {
            ghostOut += _observeCartPaid();
            if (id == 0) {
                ok["payCart.under"]++;
            } else {
                _approvalIds.push(id);
                ok["payCart.over"]++;
            }
        } catch {
            vm.getRecordedLogs();
        }
    }

    // ----------------------------------------------------------- owner ops

    function approve(uint256 seed) external {
        if (_approvalIds.length == 0) return;
        uint256 id = _approvalIds[seed % _approvalIds.length];
        vm.recordLogs();
        vm.prank(vault.owner());
        try vault.approve(id) {
            ghostOut += _observeCartPaid();
            ok["approve"]++;
        } catch {
            vm.getRecordedLogs();
        }
    }

    function reject(uint256 seed) external {
        if (_approvalIds.length == 0) return;
        uint256 id = _approvalIds[seed % _approvalIds.length];
        vm.prank(vault.owner());
        try vault.reject(id) {
            ok["reject"]++;
        } catch {}
    }

    /// @dev Lets the approval's TTL lapse (if it has not already), then expires it. The warp
    /// can cross a daily-window boundary, which exercises `_release`'s window check.
    function expireApproval(uint256 seed) external {
        if (_approvalIds.length == 0) return;
        uint256 id = _approvalIds[seed % _approvalIds.length];
        AgentVault.Approval memory ap = vault.getApproval(id);
        uint256 lapse = uint256(ap.createdAt) + vault.APPROVAL_TTL() + 1;
        if (ap.status == AgentVault.ApprovalStatus.Pending && block.timestamp < lapse) {
            vm.warp(lapse);
        }
        try vault.expireApproval(id) {
            ok["expireApproval"]++;
        } catch {}
    }

    /// @dev Relayed through `executeOwnerOp` so owner signatures are exercised too.
    function requestCloseChannel(uint256 seed) external {
        if (_channels.length == 0) return;
        bytes32 id = _channels[seed % _channels.length];
        bytes memory data = abi.encodeCall(AgentVault.requestCloseChannel, (id));
        uint256 n = ++ownerNonce;
        uint64 dl = uint64(block.timestamp + 1 hours);
        bytes memory sig = Sigs.ownerOpSig(vault, ownerPk, data, n, dl);
        try vault.executeOwnerOp(data, n, dl, sig) {
            ok["requestCloseChannel"]++;
        } catch {}
    }

    function withdrawChannel(uint256 seed) external {
        if (_channels.length == 0) return;
        bytes32 id = _channels[seed % _channels.length];
        PaymentChannel.Channel memory ch = channel.getChannel(id);
        try vault.withdrawChannel(id) {
            ghostIn += ch.deposit - ch.settled;
            ok["withdrawChannel"]++;
        } catch {}
    }

    /// @dev Payee redeems a voucher from the channel's session key; reduces the later refund.
    function settleChannel(uint256 seed, uint128 delta) external {
        if (_channels.length == 0) return;
        bytes32 id = _channels[seed % _channels.length];
        PaymentChannel.Channel memory ch = channel.getChannel(id);
        if (ch.finalized || ch.deposit == ch.settled) return;
        uint128 cum = ch.settled + uint128(bound(delta, 1, ch.deposit - ch.settled));
        uint256 t = vault.channelTask(id) == taskIds[0] ? 0 : 1;
        bytes memory v = Sigs.voucherSig(channel, sessionPks[t], id, cum);
        vm.prank(payee);
        try channel.settle(id, cum, v) {
            ok["settleChannel"]++;
        } catch {}
    }

    /// @dev Merchant cancels a funded order: escrow refunds the vault.
    function merchantCancel(uint256 seed) external {
        if (_orderKeys.length == 0) return;
        bytes32 key = _orderKeys[seed % _orderKeys.length];
        Escrow.Order memory o = escrow.getOrder(key);
        vm.prank(merchant);
        try escrow.cancel(key) {
            ghostIn += o.amount;
            ok["merchantCancel"]++;
        } catch {}
    }

    function ownerWithdraw(uint128 amount) external {
        amount = uint128(bound(amount, 1, 1e6));
        address owner = vault.owner();
        vm.prank(owner);
        try vault.withdraw(owner, amount) {
            ghostWithdrawn += amount;
            ok["ownerWithdraw"]++;
        } catch {}
    }

    function warp(uint256 dt) external {
        vm.warp(block.timestamp + bound(dt, 1, 30 hours));
        ok["warp"]++;
    }
}

contract AgentVaultInvariantTest is StdInvariant, Test {
    AgentVault internal vault;
    MockTUSD8 internal token;
    PaymentChannel internal channel;
    Escrow internal escrow;
    VaultHandler internal handler;

    uint256 internal constant OWNER_PK = 0xA11CE;
    uint256 internal constant MERCHANT_PK = 0x3E3C;
    address internal constant PAYEE = address(0xB0B);
    uint128 internal constant FUNDED = 1_000e6;
    uint128 internal constant DAILY = 30e6; // below the two budgets combined, so it binds
    uint128 internal constant THRESHOLD = 2e6;
    uint128 internal constant MAX_PER = 4e6;
    uint128 internal constant BUDGET = 20e6;
    uint128 internal constant HOT = 3e6;

    bytes32[2] internal taskIds = [keccak256("task-a"), keccak256("task-b")];

    function setUp() public {
        vm.warp(1_000_000);
        address owner = vm.addr(OWNER_PK);
        address merchant = vm.addr(MERCHANT_PK);
        token = new MockTUSD8(address(this));
        channel = new PaymentChannel();
        escrow = new Escrow(IERC20(address(token)), 600, address(0xA2B));
        vault = new AgentVault(
            owner,
            IERC20(address(token)),
            channel,
            escrow,
            VaultTypes.Rules(DAILY, THRESHOLD, false)
        );
        token.mint(address(vault), FUNDED);

        uint256[2] memory sessionPks = [uint256(0x5E55A), uint256(0x5E55B)];
        address[] memory m = new address[](1);
        m[0] = merchant;
        vm.startPrank(owner);
        vault.setPayee(PAYEE, true);
        vault.setPayee(merchant, true);
        for (uint256 k = 0; k < 2; k++) {
            vault.createTask(
                VaultTypes.Intent(
                    taskIds[k],
                    vm.addr(sessionPks[k]),
                    BUDGET,
                    HOT,
                    uint64(block.timestamp + 365 days), // beyond any cumulative warp
                    m,
                    MAX_PER,
                    keccak256("constraints")
                )
            );
        }
        vm.stopPrank();

        handler = new VaultHandler(vault, OWNER_PK, MERCHANT_PK, PAYEE, taskIds, sessionPks);

        bytes4[] memory sel = new bytes4[](14);
        sel[0] = VaultHandler.openChannel.selector;
        sel[1] = VaultHandler.topUpChannel.selector;
        sel[2] = VaultHandler.fundHot.selector;
        sel[3] = VaultHandler.payCart.selector;
        sel[4] = VaultHandler.payCart.selector; // weight carts higher
        sel[5] = VaultHandler.approve.selector;
        sel[6] = VaultHandler.reject.selector;
        sel[7] = VaultHandler.expireApproval.selector;
        sel[8] = VaultHandler.requestCloseChannel.selector;
        sel[9] = VaultHandler.withdrawChannel.selector;
        sel[10] = VaultHandler.settleChannel.selector;
        sel[11] = VaultHandler.merchantCancel.selector;
        sel[12] = VaultHandler.ownerWithdraw.selector;
        sel[13] = VaultHandler.warp.selector;
        targetSelector(FuzzSelector({addr: address(handler), selectors: sel}));
        targetContract(address(handler));
    }

    function invariant_taskBounds() public view {
        for (uint256 k = 0; k < 2; k++) {
            AgentVault.Task memory t = vault.getTask(taskIds[k]);
            assertLe(t.spent, t.budget, "spent > budget");
            assertLe(t.hotUsed, t.hotAllowance, "hotUsed > hotAllowance");
        }
    }

    function invariant_dailyWindow() public view {
        assertLe(vault.windowSpent(), vault.rules().dailyLimit, "windowSpent > dailyLimit");
    }

    function invariant_balanceMatchesGhosts() public view {
        assertEq(
            token.balanceOf(address(vault)),
            uint256(FUNDED) + handler.ghostIn() - handler.ghostOut() - handler.ghostWithdrawn(),
            "vault balance != ghost accounting"
        );
    }

    /// @dev An escrow order for the vault exists iff the vault emitted CartPaid for it.
    function invariant_escrowOrdersMatchCartPaid() public view {
        bytes32[] memory keys = handler.orderKeys();
        for (uint256 k = 0; k < keys.length; k++) {
            bool exists = escrow.getOrder(keys[k]).status != Escrow.Status.None;
            assertEq(exists, handler.ghostCartPaid(keys[k]), "order/CartPaid mismatch");
        }
    }

    /// @dev Printed once per run so the report can show the handler is not vacuous.
    function afterInvariant() external view {
        string[14] memory names = [
            "openChannel",
            "topUpChannel",
            "fundHot",
            "payCart.under",
            "payCart.over",
            "approve",
            "reject",
            "expireApproval",
            "requestCloseChannel",
            "withdrawChannel",
            "settleChannel",
            "merchantCancel",
            "ownerWithdraw",
            "warp"
        ];
        string memory line = "ok:";
        for (uint256 k = 0; k < names.length; k++) {
            line = string.concat(line, " ", names[k], "=", vm.toString(handler.ok(names[k])));
        }
        console.log(line);
    }
}
