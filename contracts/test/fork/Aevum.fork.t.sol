// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {Test} from "forge-std/Test.sol";
import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {AgentVault} from "../../src/AgentVault.sol";
import {AgentVaultFactory} from "../../src/AgentVaultFactory.sol";
import {PaymentChannel} from "../../src/PaymentChannel.sol";
import {Escrow} from "../../src/Escrow.sol";
import {VaultTypes} from "../../src/libraries/VaultTypes.sol";
import {Sigs} from "../utils/Sigs.sol";

/// @notice Runs against a fork of QDay Aevum testnet (44005) and the real tUSD8. Run with
/// `task contracts:fork-test`; skips itself when no fork of that chain is active.
contract AevumForkTest is Test {
    address internal constant TUSD8 = 0x456569838f1d43009A91ebA4263147Afd7233483;
    address internal constant FAUCET = 0x4551B2a3dE4F43e6613E23edf798Ab4FB0211564;
    bytes32 internal constant RECEIVE_TYPEHASH = keccak256(
        "ReceiveWithAuthorization(address from,address to,uint256 value,uint256 validAfter,uint256 validBefore,bytes32 nonce)"
    );

    IERC20 internal token = IERC20(TUSD8);
    PaymentChannel internal channel;
    Escrow internal escrow;
    AgentVaultFactory internal factory;

    uint256 internal ownerPk = 0xA11CE;
    uint256 internal sessionPk = 0x5E55;
    uint256 internal merchantPk = 0x3E3C;
    address internal owner;
    address internal sessionKey;
    address internal merchant;

    function setUp() public {
        if (block.chainid != 44005 || TUSD8.code.length == 0) {
            vm.skip(true, "not forking QDay Aevum (44005)");
            return;
        }
        owner = vm.addr(ownerPk);
        sessionKey = vm.addr(sessionPk);
        merchant = vm.addr(merchantPk);
        channel = new PaymentChannel();
        escrow = new Escrow(token, 600, address(0xA2B));
        factory = new AgentVaultFactory(token, channel, escrow, VaultTypes.Rules(5e6, 2e6, false));
        vm.prank(FAUCET);
        token.transfer(owner, 10e6);
    }

    function _domain() internal view returns (bytes32) {
        return keccak256(
            abi.encode(
                keccak256(
                    "EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)"
                ),
                keccak256("tUSD8"),
                keccak256("2"),
                uint256(44005),
                TUSD8
            )
        );
    }

    function _token() internal view returns (bytes32 ds) {
        (bool ok, bytes memory ret) =
            TUSD8.staticcall(abi.encodeWithSignature("DOMAIN_SEPARATOR()"));
        require(ok, "no DOMAIN_SEPARATOR");
        ds = abi.decode(ret, (bytes32));
    }

    function test_realTokenDomainSeparatorMatches() public view {
        assertEq(_token(), _domain());
        assertEq(IERC20Metadata6(TUSD8).decimals(), 6);
    }

    function test_openWithAuthorization_realToken() public {
        bytes32 salt = keccak256("salt");
        uint128 deposit = 3e6;
        bytes32 nonce = keccak256(abi.encode(owner, merchant, TUSD8, salt, owner));
        bytes memory sig = Sigs.eip3009SigFor(
            _token(),
            ownerPk,
            RECEIVE_TYPEHASH,
            owner,
            address(channel),
            deposit,
            0,
            block.timestamp + 1 hours,
            nonce
        );
        bytes32 id = channel.openWithAuthorization(
            owner, merchant, TUSD8, deposit, salt, address(0), 0, block.timestamp + 1 hours, sig
        );
        assertEq(channel.getChannel(id).deposit, deposit);
        assertEq(token.balanceOf(address(channel)), deposit);
        assertEq(token.balanceOf(owner), 7e6);
    }

    function _newTask(AgentVault vault, bytes32 taskId)
        internal
        returns (VaultTypes.Intent memory i)
    {
        address[] memory m = new address[](1);
        m[0] = merchant;
        i = VaultTypes.Intent(
            taskId,
            sessionKey,
            4e6,
            0,
            uint64(block.timestamp + 1 days),
            m,
            3e6,
            keccak256("constraints")
        );
        vm.startPrank(owner);
        vault.setPayee(merchant, true);
        vault.createTask(i);
        vm.stopPrank();
    }

    function _session(AgentVault vault, bytes32 taskId, bytes32 actionHash, uint256 nonce)
        internal
        view
        returns (AgentVault.SessionAuth memory)
    {
        uint64 dl = uint64(block.timestamp + 1 hours);
        (uint8 v, bytes32 r, bytes32 s) =
            vm.sign(sessionPk, Sigs.sessionOpDigest(address(vault), taskId, actionHash, nonce, dl));
        return AgentVault.SessionAuth(taskId, nonce, dl, abi.encodePacked(r, s, v));
    }

    function test_vaultChannelAndVoucherSettle_realToken() public {
        AgentVault vault = factory.createVault(owner);
        vm.prank(owner);
        token.transfer(address(vault), 8e6);
        bytes32 taskId = keccak256("task-ch");
        _newTask(vault, taskId);

        bytes32 salt = keccak256("ch-salt");
        AgentVault.SessionAuth memory a = _session(
            vault,
            taskId,
            keccak256(abi.encode(AgentVault.openChannel.selector, merchant, uint128(2e6), salt)),
            1
        );
        bytes32 id = vault.openChannel(a, merchant, 2e6, salt);
        assertEq(channel.getChannel(id).deposit, 2e6);

        bytes memory voucher = Sigs.voucherSig(channel, sessionPk, id, 1.5e6);
        uint256 before = token.balanceOf(merchant);
        vm.prank(merchant);
        channel.settle(id, 1.5e6, voucher);
        assertEq(token.balanceOf(merchant) - before, 1.5e6);
    }

    function test_payCartUnderThreshold_fundsEscrow_realToken() public {
        AgentVault vault = factory.createVault(owner);
        vm.prank(owner);
        token.transfer(address(vault), 8e6);
        bytes32 taskId = keccak256("task-cart");
        VaultTypes.Intent memory i = _newTask(vault, taskId);

        VaultTypes.Cart memory c = VaultTypes.Cart({
            taskId: taskId,
            intentHash: vault.intentHashOf(i),
            orderId: keccak256("order-1"),
            merchant: merchant,
            amount: 1.5e6,
            itemsHash: keccak256("items"),
            fulfillBy: uint64(block.timestamp + 3 days),
            expiry: uint64(block.timestamp + 1 hours)
        });
        bytes memory merchantSig;
        {
            (uint8 v, bytes32 r, bytes32 s) = vm.sign(merchantPk, vault.cartHashOf(c));
            merchantSig = abi.encodePacked(r, s, v);
        }
        AgentVault.SessionAuth memory a = _session(
            vault,
            taskId,
            keccak256(abi.encode(AgentVault.payCart.selector, vault.cartHashOf(c))),
            1
        );
        uint256 approvalId = vault.payCart(a, c, merchantSig);
        assertEq(approvalId, 0);

        Escrow.Order memory o = escrow.getOrder(escrow.orderKeyOf(address(vault), c.orderId));
        assertEq(uint8(o.status), uint8(Escrow.Status.Funded));
        assertEq(o.amount, 1.5e6);
        assertEq(token.balanceOf(address(escrow)), 1.5e6);
    }
}

interface IERC20Metadata6 {
    function decimals() external view returns (uint8);
}
