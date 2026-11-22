// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {Script, console} from "forge-std/Script.sol";
import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {SafeCast} from "@openzeppelin/contracts/utils/math/SafeCast.sol";
import {PaymentChannel} from "../src/PaymentChannel.sol";
import {Escrow} from "../src/Escrow.sol";
import {AgentVaultFactory} from "../src/AgentVaultFactory.sol";
import {VaultTypes} from "../src/libraries/VaultTypes.sol";

/// @notice Deploys PaymentChannel, Escrow and AgentVaultFactory and writes
/// `script/deployments/<chainid>.json`.
/// Env: DEPLOYER_PK (required), ARBITER (default: deployer), DISPUTE_WINDOW (default: 600).
contract Deploy is Script {
    address internal constant TUSD8 = 0x456569838f1d43009A91ebA4263147Afd7233483;

    function run() external {
        uint256 pk = vm.envUint("DEPLOYER_PK");
        address deployer = vm.addr(pk);
        address arbiter = vm.envOr("ARBITER", deployer);
        uint64 disputeWindow = SafeCast.toUint64(vm.envOr("DISPUTE_WINDOW", uint256(600)));

        vm.startBroadcast(pk);
        PaymentChannel channel = new PaymentChannel();
        Escrow escrow = new Escrow(IERC20(TUSD8), disputeWindow, arbiter);
        AgentVaultFactory factory = new AgentVaultFactory(
            IERC20(TUSD8), channel, escrow, VaultTypes.Rules(5e6, 2e6, false)
        );
        vm.stopBroadcast();

        console.log("PaymentChannel   ", address(channel));
        console.log("Escrow           ", address(escrow));
        console.log("AgentVaultFactory", address(factory));

        string memory k = "deployment";
        vm.serializeUint(k, "chainId", block.chainid);
        vm.serializeAddress(k, "token", TUSD8);
        vm.serializeAddress(k, "paymentChannel", address(channel));
        vm.serializeAddress(k, "escrow", address(escrow));
        vm.serializeAddress(k, "factory", address(factory));
        // Lower bound for indexers: the chain head when the script simulated, not the exact
        // inclusion block of each contract.
        vm.serializeUint(k, "startBlock", block.number);
        vm.serializeUint(k, "disputeWindow", disputeWindow);
        vm.serializeAddress(k, "arbiter", arbiter);
        string memory json = vm.serializeAddress(k, "deployer", deployer);
        vm.writeJson(
            json, string.concat("./script/deployments/", vm.toString(block.chainid), ".json")
        );
    }
}
