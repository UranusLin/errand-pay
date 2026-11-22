// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {Test} from "forge-std/Test.sol";
import {AgentVault} from "../src/AgentVault.sol";
import {PaymentChannel} from "../src/PaymentChannel.sol";
import {Escrow} from "../src/Escrow.sol";
import {VaultTypes} from "../src/libraries/VaultTypes.sol";
import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {MockTUSD8} from "./mocks/MockTUSD8.sol";
import {Sigs} from "./utils/Sigs.sol";

contract AgentVaultTasksTest is Test {
    AgentVault internal vault;
    MockTUSD8 internal token;
    PaymentChannel internal channel;
    Escrow internal escrow;

    uint256 internal ownerPk = 0xA11CE;
    uint256 internal sessionPk = 0x5E55;
    address internal owner;
    address internal sessionKey;
    address internal relayer = address(0xE1A7);
    address internal stranger = address(0xCAFE);
    address internal payee = address(0xB0B);
    address internal merchant = address(0x3E3C);

    bytes32 internal constant TASK = keccak256("task-1");
    uint128 internal constant FUNDED = 1_000e6;

    uint256 internal ownerNonce;
    uint256 internal sessionNonce;

    event TaskCreated(
        bytes32 indexed taskId,
        address indexed sessionKey,
        uint128 budget,
        uint64 expiry,
        bytes32 intentHash
    );
    event ChannelOpened(
        bytes32 indexed taskId, bytes32 indexed channelId, address indexed payee, uint128 deposit
    );

    function setUp() public {
        vm.warp(1_000_000);
        owner = vm.addr(ownerPk);
        sessionKey = vm.addr(sessionPk);
        token = new MockTUSD8(address(this));
        channel = new PaymentChannel();
        escrow = new Escrow(IERC20(address(token)), 600, address(0xA2B));
        vault = new AgentVault(
            owner, IERC20(address(token)), channel, escrow, VaultTypes.Rules(100e6, 10e6, false)
        );
        token.mint(address(vault), FUNDED);
        vm.prank(owner);
        vault.setPayee(payee, true);
    }

    // -------------------------------------------------------------- helpers

    function _intent(bytes32 taskId, uint128 budget, uint128 hot, uint64 expiry)
        internal
        view
        returns (VaultTypes.Intent memory i)
    {
        address[] memory m = new address[](1);
        m[0] = merchant;
        i = VaultTypes.Intent(
            taskId, sessionKey, budget, hot, expiry, m, 25e6, keccak256("constraints")
        );
    }

    function _defaultIntent() internal view returns (VaultTypes.Intent memory) {
        return _intent(TASK, 50e6, 5e6, uint64(block.timestamp + 1 days));
    }

    function _relayCreate(VaultTypes.Intent memory i) internal {
        bytes memory data = abi.encodeCall(AgentVault.createTask, (i));
        uint256 n = ++ownerNonce;
        uint64 dl = uint64(block.timestamp + 1 hours);
        bytes memory sig = Sigs.ownerOpSig(vault, ownerPk, data, n, dl);
        vm.prank(relayer);
        vault.executeOwnerOp(data, n, dl, sig);
    }

    function _auth(bytes32 taskId, bytes32 actionHash, uint256 pk)
        internal
        returns (AgentVault.SessionAuth memory a)
    {
        uint256 n = ++sessionNonce;
        uint64 dl = uint64(block.timestamp + 10 days);
        bytes32 digest = Sigs.sessionOpDigest(address(vault), taskId, actionHash, n, dl);
        (uint8 v, bytes32 r, bytes32 s) = vm.sign(pk, digest);
        a = AgentVault.SessionAuth(taskId, n, dl, abi.encodePacked(r, s, v));
    }

    function _openHash(address p, uint128 deposit, bytes32 salt) internal pure returns (bytes32) {
        return keccak256(abi.encode(AgentVault.openChannel.selector, p, deposit, salt));
    }

    function _open(bytes32 taskId, uint128 deposit, bytes32 salt) internal returns (bytes32 id) {
        AgentVault.SessionAuth memory a = _auth(taskId, _openHash(payee, deposit, salt), sessionPk);
        vm.prank(relayer);
        id = vault.openChannel(a, payee, deposit, salt);
    }

    function _hotAuth(bytes32 taskId, uint128 amount)
        internal
        returns (AgentVault.SessionAuth memory)
    {
        return _auth(taskId, keccak256(abi.encode(AgentVault.fundHot.selector, amount)), sessionPk);
    }

    // ---------------------------------------------------------- createTask

    function test_createTask_viaOwnerSignature() public {
        VaultTypes.Intent memory i = _defaultIntent();
        bytes32 expectedHash = Sigs.intentStructHash(
            i.taskId,
            i.sessionKey,
            i.budget,
            i.hotAllowance,
            i.expiry,
            i.merchants,
            i.maxPerPurchase,
            i.constraintsHash
        );
        vm.expectEmit(true, true, false, true, address(vault));
        emit TaskCreated(TASK, sessionKey, 50e6, i.expiry, expectedHash);
        _relayCreate(i);

        AgentVault.Task memory t = vault.getTask(TASK);
        assertEq(t.sessionKey, sessionKey);
        assertEq(t.budget, 50e6);
        assertEq(t.spent, 0);
        assertEq(t.hotAllowance, 5e6);
        assertEq(t.hotUsed, 0);
        assertEq(t.maxPerPurchase, 25e6);
        assertEq(t.expiry, i.expiry);
        assertEq(t.intentHash, vault.intentHashOf(i));
        assertEq(t.intentHash, expectedHash);
        assertFalse(t.closed);
        assertTrue(vault.taskMerchant(TASK, merchant));
        assertFalse(vault.taskMerchant(TASK, stranger));
    }

    function test_intentHashOf_matchesIndependentStructHash() public view {
        address[] memory m = new address[](3);
        m[0] = address(0x1);
        m[1] = address(0xdead);
        m[2] = merchant;
        VaultTypes.Intent memory i =
            VaultTypes.Intent(TASK, sessionKey, 7e6, 1e6, 123_456, m, 2e6, bytes32(uint256(9)));
        assertEq(
            vault.intentHashOf(i),
            Sigs.intentStructHash(TASK, sessionKey, 7e6, 1e6, 123_456, m, 2e6, bytes32(uint256(9)))
        );
        // Typed-data digest for off-chain signers is the struct hash under the vault domain.
        assertEq(
            Sigs.intentDigest(address(vault), vault.intentHashOf(i)),
            keccak256(
                abi.encodePacked(
                    "\x19\x01", Sigs.vaultDomainSep(address(vault)), vault.intentHashOf(i)
                )
            )
        );
    }

    function test_createTask_noMerchantsAllowed() public {
        VaultTypes.Intent memory i = _defaultIntent();
        i.merchants = new address[](0);
        vm.prank(owner);
        vault.createTask(i);
        assertEq(vault.getTask(TASK).sessionKey, sessionKey);
    }

    function test_createTask_existsReverts() public {
        _relayCreate(_defaultIntent());
        vm.prank(owner);
        vm.expectRevert(AgentVault.TaskExists.selector);
        vault.createTask(_defaultIntent());
    }

    function test_createTask_existsRevertsAfterRevoke() public {
        _relayCreate(_defaultIntent());
        vm.prank(owner);
        vault.revokeTask(TASK);
        vm.prank(owner);
        vm.expectRevert(AgentVault.TaskExists.selector);
        vault.createTask(_defaultIntent());
    }

    function test_createTask_badParamsRevert() public {
        VaultTypes.Intent memory i;

        i = _defaultIntent();
        i.budget = 0;
        vm.prank(owner);
        vm.expectRevert(AgentVault.BadTask.selector);
        vault.createTask(i);

        i = _defaultIntent();
        i.expiry = uint64(block.timestamp);
        vm.prank(owner);
        vm.expectRevert(AgentVault.BadTask.selector);
        vault.createTask(i);

        i = _defaultIntent();
        i.sessionKey = address(0);
        vm.prank(owner);
        vm.expectRevert(AgentVault.BadTask.selector);
        vault.createTask(i);

        i = _defaultIntent();
        i.hotAllowance = i.budget + 1;
        vm.prank(owner);
        vm.expectRevert(AgentVault.BadTask.selector);
        vault.createTask(i);

        i = _defaultIntent();
        i.taskId = bytes32(0);
        vm.prank(owner);
        vm.expectRevert(AgentVault.BadTask.selector);
        vault.createTask(i);
    }

    function test_createTask_strangerReverts() public {
        VaultTypes.Intent memory i = _defaultIntent();
        vm.prank(stranger);
        vm.expectRevert(AgentVault.NotOwner.selector);
        vault.createTask(i);
    }

    // --------------------------------------------------------- openChannel

    function test_openChannel_bySessionKey() public {
        _relayCreate(_defaultIntent());
        bytes32 salt = keccak256("s1");
        bytes32 expectedId =
            channel.computeChannelId(address(vault), payee, address(token), salt, sessionKey);
        AgentVault.SessionAuth memory a = _auth(TASK, _openHash(payee, 10e6, salt), sessionPk);

        vm.expectEmit(true, true, true, true, address(vault));
        emit ChannelOpened(TASK, expectedId, payee, 10e6);
        vm.prank(relayer);
        bytes32 id = vault.openChannel(a, payee, 10e6, salt);

        assertEq(id, expectedId);
        PaymentChannel.Channel memory ch = channel.getChannel(id);
        assertEq(ch.payer, address(vault));
        assertEq(ch.payee, payee);
        assertEq(ch.authorizedSigner, sessionKey);
        assertEq(ch.deposit, 10e6);
        assertEq(vault.getTask(TASK).spent, 10e6);
        assertEq(vault.windowSpent(), 10e6);
        assertEq(vault.channelTask(id), TASK);
        bytes32[] memory ids = vault.taskChannels(TASK);
        assertEq(ids.length, 1);
        assertEq(ids[0], id);
        assertEq(token.balanceOf(address(vault)), FUNDED - 10e6);
        assertEq(token.allowance(address(vault), address(channel)), 0);
    }

    function test_openChannel_capReverts() public {
        _relayCreate(_intent(TASK, 50e6, 0, uint64(block.timestamp + 1 days)));
        uint256 cap = vault.MAX_CHANNELS_PER_TASK();
        assertEq(cap, 16);
        for (uint256 k = 0; k < cap; ++k) {
            _open(TASK, 1, bytes32(k + 1));
        }
        assertEq(vault.taskChannels(TASK).length, 16);
        bytes32 salt = bytes32(cap + 1);
        AgentVault.SessionAuth memory a = _auth(TASK, _openHash(payee, 1, salt), sessionPk);
        vm.prank(relayer);
        vm.expectRevert(AgentVault.TooManyChannels.selector);
        vault.openChannel(a, payee, 1, salt);
    }

    function test_openChannel_payeeNotAllowedReverts() public {
        _relayCreate(_defaultIntent());
        bytes32 salt = keccak256("s1");
        AgentVault.SessionAuth memory a = _auth(TASK, _openHash(stranger, 1e6, salt), sessionPk);
        vm.prank(relayer);
        vm.expectRevert(AgentVault.NotAllowedPayee.selector);
        vault.openChannel(a, stranger, 1e6, salt);
    }

    function test_openChannel_overBudgetReverts() public {
        _relayCreate(_intent(TASK, 20e6, 0, uint64(block.timestamp + 1 days)));
        _open(TASK, 15e6, keccak256("a"));
        AgentVault.SessionAuth memory a =
            _auth(TASK, _openHash(payee, 6e6, keccak256("b")), sessionPk);
        vm.prank(relayer);
        vm.expectRevert(AgentVault.BudgetExceeded.selector);
        vault.openChannel(a, payee, 6e6, keccak256("b"));
    }

    function test_openChannel_overDailyLimitReverts() public {
        _relayCreate(_intent(TASK, 500e6, 0, uint64(block.timestamp + 3 days)));
        _open(TASK, 60e6, keccak256("a"));
        AgentVault.SessionAuth memory a =
            _auth(TASK, _openHash(payee, 50e6, keccak256("b")), sessionPk);
        vm.prank(relayer);
        vm.expectRevert(AgentVault.DailyLimitExceeded.selector);
        vault.openChannel(a, payee, 50e6, keccak256("b"));
    }

    function test_openChannel_unknownTaskReverts() public {
        AgentVault.SessionAuth memory a =
            _auth(TASK, _openHash(payee, 1e6, keccak256("a")), sessionPk);
        vm.prank(relayer);
        vm.expectRevert(AgentVault.TaskNotFound.selector);
        vault.openChannel(a, payee, 1e6, keccak256("a"));
    }

    // --------------------------------------------------------- session ops

    function test_sessionOp_replayReverts() public {
        _relayCreate(_defaultIntent());
        bytes32 salt = keccak256("s1");
        AgentVault.SessionAuth memory a = _auth(TASK, _openHash(payee, 1e6, salt), sessionPk);
        vm.prank(relayer);
        vault.openChannel(a, payee, 1e6, salt);
        vm.prank(relayer);
        vm.expectRevert(AgentVault.NonceUsed.selector);
        vault.openChannel(a, payee, 1e6, salt);
    }

    function test_sessionOp_actionTamperReverts() public {
        _relayCreate(_defaultIntent());
        bytes32 salt = keccak256("s1");
        AgentVault.SessionAuth memory a = _auth(TASK, _openHash(payee, 1e6, salt), sessionPk);
        vm.prank(relayer);
        vm.expectRevert(AgentVault.InvalidSignature.selector);
        vault.openChannel(a, payee, 2e6, salt);
    }

    function test_sessionOp_wrongKeyReverts() public {
        _relayCreate(_defaultIntent());
        bytes32 salt = keccak256("s1");
        AgentVault.SessionAuth memory a = _auth(TASK, _openHash(payee, 1e6, salt), 0xBAD);
        vm.prank(relayer);
        vm.expectRevert(AgentVault.InvalidSignature.selector);
        vault.openChannel(a, payee, 1e6, salt);
    }

    function test_sessionOp_otherTaskSigReverts() public {
        _relayCreate(_defaultIntent());
        _relayCreate(_intent(keccak256("task-2"), 50e6, 0, uint64(block.timestamp + 1 days)));
        bytes32 salt = keccak256("s1");
        AgentVault.SessionAuth memory a = _auth(TASK, _openHash(payee, 1e6, salt), sessionPk);
        a.taskId = keccak256("task-2");
        vm.prank(relayer);
        vm.expectRevert(AgentVault.InvalidSignature.selector);
        vault.openChannel(a, payee, 1e6, salt);
    }

    function test_sessionOp_deadlinePassedReverts() public {
        _relayCreate(_intent(TASK, 50e6, 0, uint64(block.timestamp + 30 days)));
        bytes32 salt = keccak256("s1");
        AgentVault.SessionAuth memory a = _auth(TASK, _openHash(payee, 1e6, salt), sessionPk);
        vm.warp(uint256(a.deadline) + 1);
        vm.prank(relayer);
        vm.expectRevert(AgentVault.Expired.selector);
        vault.openChannel(a, payee, 1e6, salt);
    }

    function test_paused_blocksSessionOps() public {
        _relayCreate(_defaultIntent());
        vm.prank(owner);
        vault.setPaused(true);
        bytes32 salt = keccak256("s1");
        AgentVault.SessionAuth memory a = _auth(TASK, _openHash(payee, 1e6, salt), sessionPk);
        vm.prank(relayer);
        vm.expectRevert(AgentVault.VaultPaused.selector);
        vault.openChannel(a, payee, 1e6, salt);

        AgentVault.SessionAuth memory h = _hotAuth(TASK, 1e6);
        vm.prank(relayer);
        vm.expectRevert(AgentVault.VaultPaused.selector);
        vault.fundHot(h, 1e6);
    }

    function test_expiredTask_blocksSessionOps() public {
        uint64 expiry = uint64(vm.getBlockTimestamp() + 1 days);
        _relayCreate(_intent(TASK, 50e6, 0, expiry));
        AgentVault.SessionAuth memory ok =
            _auth(TASK, _openHash(payee, 1e6, keccak256("a")), sessionPk);
        AgentVault.SessionAuth memory late =
            _auth(TASK, _openHash(payee, 1e6, keccak256("b")), sessionPk);

        vm.warp(expiry);
        vm.prank(relayer);
        vault.openChannel(ok, payee, 1e6, keccak256("a"));

        vm.warp(uint256(expiry) + 1);
        vm.prank(relayer);
        vm.expectRevert(AgentVault.TaskExpired.selector);
        vault.openChannel(late, payee, 1e6, keccak256("b"));
    }

    function test_revokedTask_blocks() public {
        _relayCreate(_defaultIntent());
        bytes memory data = abi.encodeCall(AgentVault.revokeTask, (TASK));
        uint64 dl = uint64(block.timestamp + 1 hours);
        bytes memory sig = Sigs.ownerOpSig(vault, ownerPk, data, 99, dl);
        vm.prank(relayer);
        vault.executeOwnerOp(data, 99, dl, sig);
        assertTrue(vault.getTask(TASK).closed);

        AgentVault.SessionAuth memory a =
            _auth(TASK, _openHash(payee, 1e6, keccak256("a")), sessionPk);
        vm.prank(relayer);
        vm.expectRevert(AgentVault.TaskIsClosed.selector);
        vault.openChannel(a, payee, 1e6, keccak256("a"));

        AgentVault.SessionAuth memory h = _hotAuth(TASK, 1e6);
        vm.prank(relayer);
        vm.expectRevert(AgentVault.TaskIsClosed.selector);
        vault.fundHot(h, 1e6);
    }

    function test_revokeTask_unknownReverts() public {
        vm.prank(owner);
        vm.expectRevert(AgentVault.TaskNotFound.selector);
        vault.revokeTask(TASK);
    }

    function test_revokeTask_strangerReverts() public {
        _relayCreate(_defaultIntent());
        vm.prank(stranger);
        vm.expectRevert(AgentVault.NotOwner.selector);
        vault.revokeTask(TASK);
    }

    // ------------------------------------------------------------- fundHot

    function test_fundHot_capped() public {
        _relayCreate(_defaultIntent()); // hotAllowance 5e6
        AgentVault.SessionAuth memory a = _hotAuth(TASK, 3e6);
        vm.prank(relayer);
        vault.fundHot(a, 3e6);
        assertEq(token.balanceOf(sessionKey), 3e6);
        AgentVault.Task memory t = vault.getTask(TASK);
        assertEq(t.hotUsed, 3e6);
        assertEq(t.spent, 3e6);
        assertEq(vault.windowSpent(), 3e6);

        AgentVault.SessionAuth memory b = _hotAuth(TASK, 3e6);
        vm.prank(relayer);
        vm.expectRevert(AgentVault.HotAllowanceExceeded.selector);
        vault.fundHot(b, 3e6);
    }

    // ------------------------------------------------------------- topUp

    function test_topUpChannel_bySessionKey() public {
        _relayCreate(_defaultIntent());
        bytes32 id = _open(TASK, 5e6, keccak256("a"));
        AgentVault.SessionAuth memory a = _auth(
            TASK,
            keccak256(abi.encode(AgentVault.topUpChannel.selector, id, uint128(2e6))),
            sessionPk
        );
        vm.prank(relayer);
        vault.topUpChannel(a, id, 2e6);
        assertEq(channel.getChannel(id).deposit, 7e6);
        assertEq(vault.getTask(TASK).spent, 7e6);
        assertEq(vault.windowSpent(), 7e6);
        assertEq(token.balanceOf(address(vault)), FUNDED - 7e6);
    }

    function test_topUpChannel_payeeRemovedReverts() public {
        _relayCreate(_defaultIntent());
        bytes32 id = _open(TASK, 5e6, keccak256("a"));
        vm.prank(owner);
        vault.setPayee(payee, false);
        AgentVault.SessionAuth memory a = _auth(
            TASK,
            keccak256(abi.encode(AgentVault.topUpChannel.selector, id, uint128(2e6))),
            sessionPk
        );
        vm.prank(relayer);
        vm.expectRevert(AgentVault.NotAllowedPayee.selector);
        vault.topUpChannel(a, id, 2e6);
    }

    function test_topUpChannel_wrongTaskReverts() public {
        bytes32 task2 = keccak256("task-2");
        _relayCreate(_defaultIntent());
        _relayCreate(_intent(task2, 50e6, 0, uint64(block.timestamp + 1 days)));
        bytes32 id = _open(TASK, 5e6, keccak256("a"));
        AgentVault.SessionAuth memory a = _auth(
            task2,
            keccak256(abi.encode(AgentVault.topUpChannel.selector, id, uint128(2e6))),
            sessionPk
        );
        vm.prank(relayer);
        vm.expectRevert(AgentVault.ChannelNotInTask.selector);
        vault.topUpChannel(a, id, 2e6);
    }

    function test_topUpChannel_afterRequestCloseReverts() public {
        _relayCreate(_defaultIntent());
        bytes32 id = _open(TASK, 5e6, keccak256("a"));
        vm.prank(owner);
        vault.requestCloseChannel(id);
        uint64 requestedAt = channel.getChannel(id).closeRequestedAt;
        assertTrue(requestedAt != 0);

        AgentVault.SessionAuth memory a = _auth(
            TASK,
            keccak256(abi.encode(AgentVault.topUpChannel.selector, id, uint128(2e6))),
            sessionPk
        );
        vm.prank(relayer);
        vm.expectRevert(AgentVault.ChannelClosing.selector);
        vault.topUpChannel(a, id, 2e6);
        assertEq(channel.getChannel(id).closeRequestedAt, requestedAt);
        assertEq(vault.getTask(TASK).spent, 5e6);
    }

    function test_topUpChannel_afterCloseTaskReverts() public {
        bytes32 task2 = keccak256("task-2");
        _relayCreate(_defaultIntent());
        _relayCreate(_intent(task2, 50e6, 0, uint64(block.timestamp + 1 days)));
        bytes32 id = _open(TASK, 5e6, keccak256("a"));
        // closeTask also marks the task closed; the channel check is the one that matters for
        // a channel the owner asked to close while its task stays live.
        vm.prank(owner);
        vault.requestCloseChannel(id);
        vm.prank(owner);
        vault.closeTask(TASK);
        AgentVault.SessionAuth memory a = _auth(
            TASK,
            keccak256(abi.encode(AgentVault.topUpChannel.selector, id, uint128(1e6))),
            sessionPk
        );
        vm.prank(relayer);
        vm.expectRevert(AgentVault.TaskIsClosed.selector);
        vault.topUpChannel(a, id, 1e6);
    }

    // ------------------------------------------------------ cross-chain replay

    function test_crossChainReplay_ownerAndSessionOpsRevert() public {
        _relayCreate(_defaultIntent());
        uint256 chainBefore = vm.getChainId();

        // Sign both ops under the real chain id (the Sigs helpers read block.chainid).
        bytes memory data = abi.encodeCall(AgentVault.setPayee, (stranger, true));
        uint256 n = ++ownerNonce;
        uint64 dl = uint64(block.timestamp + 1 hours);
        bytes memory ownerSig = Sigs.ownerOpSig(vault, ownerPk, data, n, dl);
        AgentVault.SessionAuth memory a = _hotAuth(TASK, 1e6);

        vm.chainId(1);
        vm.prank(relayer);
        vm.expectRevert(AgentVault.InvalidSignature.selector);
        vault.executeOwnerOp(data, n, dl, ownerSig);
        vm.prank(relayer);
        vm.expectRevert(AgentVault.InvalidSignature.selector);
        vault.fundHot(a, 1e6);

        // Back on the signing chain the very same signatures are accepted.
        vm.chainId(chainBefore);
        vm.prank(relayer);
        vault.executeOwnerOp(data, n, dl, ownerSig);
        assertTrue(vault.isPayee(stranger));
        vm.prank(relayer);
        vault.fundHot(a, 1e6);
        assertEq(token.balanceOf(sessionKey), 1e6);
    }

    // ------------------------------------------------- close / withdraw / e2e

    function test_closeTask_requestsCloseOnChannels_thenWithdrawRefundsVault() public {
        _relayCreate(_defaultIntent());
        bytes32 id = _open(TASK, 10e6, keccak256("a"));
        bytes memory v = Sigs.voucherSig(channel, sessionPk, id, 3e6);
        vm.prank(payee);
        channel.settle(id, 3e6, v);

        vm.prank(owner);
        vault.closeTask(TASK);
        assertTrue(vault.getTask(TASK).closed);
        assertEq(channel.getChannel(id).closeRequestedAt, block.timestamp);

        vm.expectRevert(PaymentChannel.GraceNotElapsed.selector);
        vault.withdrawChannel(id);

        vm.warp(block.timestamp + 900);
        vm.prank(stranger);
        vault.withdrawChannel(id);
        assertTrue(channel.getChannel(id).finalized);
        assertEq(token.balanceOf(address(vault)), FUNDED - 3e6);
        assertEq(token.balanceOf(payee), 3e6);
    }

    function test_closeTask_afterRevoke_unwindsChannels() public {
        _relayCreate(_defaultIntent());
        bytes32 id = _open(TASK, 10e6, keccak256("a"));
        vm.prank(owner);
        vault.revokeTask(TASK);
        vm.prank(owner);
        vault.closeTask(TASK);
        assertEq(channel.getChannel(id).closeRequestedAt, vm.getBlockTimestamp());
        vm.warp(vm.getBlockTimestamp() + 900);
        vault.withdrawChannel(id);
        assertEq(token.balanceOf(address(vault)), FUNDED);
    }

    function test_requestCloseChannel_ownerOnly_thenWithdraw() public {
        _relayCreate(_defaultIntent());
        bytes32 id = _open(TASK, 10e6, keccak256("a"));

        vm.prank(stranger);
        vm.expectRevert(AgentVault.NotOwner.selector);
        vault.requestCloseChannel(id);

        vm.prank(owner);
        vm.expectRevert(AgentVault.ChannelNotInTask.selector);
        vault.requestCloseChannel(keccak256("nope"));

        // Relayed owner op works too; task stays open.
        bytes memory data = abi.encodeCall(AgentVault.requestCloseChannel, (id));
        uint64 dl = uint64(vm.getBlockTimestamp() + 1 hours);
        bytes memory sig = Sigs.ownerOpSig(vault, ownerPk, data, 55, dl);
        vm.prank(relayer);
        vault.executeOwnerOp(data, 55, dl, sig);
        uint256 t0 = vm.getBlockTimestamp();
        assertEq(channel.getChannel(id).closeRequestedAt, t0);
        assertFalse(vault.getTask(TASK).closed);

        // Second request is a no-op (timestamp unchanged).
        vm.warp(t0 + 10);
        vm.prank(owner);
        vault.requestCloseChannel(id);
        assertEq(channel.getChannel(id).closeRequestedAt, t0);

        vm.warp(t0 + 900);
        vault.withdrawChannel(id);
        assertEq(token.balanceOf(address(vault)), FUNDED);

        vm.prank(owner);
        vm.expectRevert(PaymentChannel.ChannelFinalized.selector);
        vault.requestCloseChannel(id);
    }

    function test_closeTask_skipsFinalizedAndRequestedChannels() public {
        _relayCreate(_defaultIntent());
        bytes32 finalizedId = _open(TASK, 2e6, keccak256("a"));
        bytes32 requestedId = _open(TASK, 2e6, keccak256("b"));
        bytes32 liveId = _open(TASK, 2e6, keccak256("c"));

        vm.prank(payee);
        channel.close(finalizedId, 0, "");
        uint256 t0 = vm.getBlockTimestamp();
        vm.prank(address(vault));
        channel.requestClose(requestedId);

        vm.warp(t0 + 100);
        vm.prank(owner);
        vault.closeTask(TASK);

        assertTrue(channel.getChannel(finalizedId).finalized);
        assertEq(channel.getChannel(finalizedId).closeRequestedAt, 0);
        assertEq(channel.getChannel(requestedId).closeRequestedAt, t0);
        assertEq(channel.getChannel(liveId).closeRequestedAt, t0 + 100);
    }

    function test_closeTask_relayedByOwnerSignature() public {
        _relayCreate(_defaultIntent());
        bytes32 id = _open(TASK, 2e6, keccak256("a"));
        bytes memory data = abi.encodeCall(AgentVault.closeTask, (TASK));
        uint64 dl = uint64(block.timestamp + 1 hours);
        bytes memory sig = Sigs.ownerOpSig(vault, ownerPk, data, 77, dl);
        vm.prank(relayer);
        vault.executeOwnerOp(data, 77, dl, sig);
        assertTrue(vault.getTask(TASK).closed);
        assertEq(channel.getChannel(id).closeRequestedAt, block.timestamp);
    }

    function test_closeTask_strangerReverts() public {
        _relayCreate(_defaultIntent());
        vm.prank(stranger);
        vm.expectRevert(AgentVault.NotOwner.selector);
        vault.closeTask(TASK);
    }

    function test_withdrawChannel_unknownReverts() public {
        vm.expectRevert(AgentVault.ChannelNotInTask.selector);
        vault.withdrawChannel(keccak256("nope"));
    }

    function test_voucherFromSessionKey_settlesOnChannel() public {
        _relayCreate(_defaultIntent());
        bytes32 id = _open(TASK, 10e6, keccak256("a"));
        bytes memory v1 = Sigs.voucherSig(channel, sessionPk, id, 4e6);
        vm.prank(payee);
        channel.settle(id, 4e6, v1);
        bytes memory v2 = Sigs.voucherSig(channel, sessionPk, id, 6e6);
        vm.prank(payee);
        channel.close(id, 6e6, v2);
        assertEq(token.balanceOf(payee), 6e6);
        assertEq(token.balanceOf(address(vault)), FUNDED - 6e6);

        // A voucher signed by the owner (not the session key) is rejected.
        bytes32 id2 = _open(TASK, 1e6, keccak256("b"));
        bytes memory bad = Sigs.voucherSig(channel, ownerPk, id2, 1e6);
        vm.prank(payee);
        vm.expectRevert(PaymentChannel.InvalidSignature.selector);
        channel.settle(id2, 1e6, bad);
    }
}
