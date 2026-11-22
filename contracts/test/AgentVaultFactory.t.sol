// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {Test} from "forge-std/Test.sol";
import {AgentVault} from "../src/AgentVault.sol";
import {AgentVaultFactory} from "../src/AgentVaultFactory.sol";
import {PaymentChannel} from "../src/PaymentChannel.sol";
import {Escrow} from "../src/Escrow.sol";
import {VaultTypes} from "../src/libraries/VaultTypes.sol";
import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {MockTUSD8} from "./mocks/MockTUSD8.sol";

contract AgentVaultFactoryTest is Test {
    AgentVaultFactory internal factory;
    MockTUSD8 internal token;
    PaymentChannel internal channel;
    Escrow internal escrow;

    address internal owner = address(0xA11CE);
    address internal relayer = address(0xE1A7);

    event VaultCreated(address indexed owner, address vault);

    function setUp() public {
        token = new MockTUSD8(address(this));
        channel = new PaymentChannel();
        escrow = new Escrow(IERC20(address(token)), 600, address(0xA2B));
        factory = new AgentVaultFactory(
            IERC20(address(token)), channel, escrow, VaultTypes.Rules(5e6, 2e6, false)
        );
    }

    function test_createVault_predictable() public {
        address predicted = factory.vaultOf(owner);
        assertFalse(factory.isDeployed(owner));
        assertEq(predicted.code.length, 0);

        vm.expectEmit(true, false, false, true, address(factory));
        emit VaultCreated(owner, predicted);
        AgentVault v = factory.createVault(owner);

        assertEq(address(v), predicted);
        assertEq(factory.vaultOf(owner), predicted);
        assertTrue(factory.isDeployed(owner));
    }

    function test_createVault_twiceReverts() public {
        factory.createVault(owner);
        vm.expectRevert(AgentVaultFactory.VaultExists.selector);
        factory.createVault(owner);
    }

    function test_createVault_byRelayerForOwner() public {
        vm.prank(relayer);
        AgentVault v = factory.createVault(owner);
        assertEq(v.owner(), owner);
        assertTrue(v.owner() != relayer);
    }

    function test_createVault_defaultRulesAndWiring() public {
        AgentVault v = factory.createVault(owner);
        VaultTypes.Rules memory r = v.rules();
        assertEq(r.dailyLimit, 5e6);
        assertEq(r.autoApproveThreshold, 2e6);
        assertFalse(r.paused);
        assertEq(address(v.token()), address(token));
        assertEq(address(v.channel()), address(channel));
        assertEq(address(v.escrow()), address(escrow));
    }

    function test_createVault_distinctOwnersDistinctVaults() public {
        assertTrue(factory.vaultOf(owner) != factory.vaultOf(relayer));
    }

    function test_constructor_zeroTokenReverts() public {
        vm.expectRevert(AgentVaultFactory.ZeroAddress.selector);
        new AgentVaultFactory(
            IERC20(address(0)), channel, escrow, VaultTypes.Rules(5e6, 2e6, false)
        );
    }

    function test_constructor_zeroChannelReverts() public {
        vm.expectRevert(AgentVaultFactory.ZeroAddress.selector);
        new AgentVaultFactory(
            IERC20(address(token)),
            PaymentChannel(address(0)),
            escrow,
            VaultTypes.Rules(5e6, 2e6, false)
        );
    }

    function test_constructor_zeroEscrowReverts() public {
        vm.expectRevert(AgentVaultFactory.ZeroAddress.selector);
        new AgentVaultFactory(
            IERC20(address(token)), channel, Escrow(address(0)), VaultTypes.Rules(5e6, 2e6, false)
        );
    }

    function test_constructor_escrowTokenMismatchReverts() public {
        MockTUSD8 other = new MockTUSD8(address(this));
        Escrow otherEscrow = new Escrow(IERC20(address(other)), 600, address(0xA2B));
        vm.expectRevert(AgentVaultFactory.TokenMismatch.selector);
        new AgentVaultFactory(
            IERC20(address(token)), channel, otherEscrow, VaultTypes.Rules(5e6, 2e6, false)
        );
    }

    function test_createVault_zeroOwnerReverts() public {
        vm.expectRevert(AgentVault.ZeroAddress.selector);
        factory.createVault(address(0));
    }
}
