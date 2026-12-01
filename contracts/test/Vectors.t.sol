// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {Test} from "forge-std/Test.sol";
import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {AgentVault} from "../src/AgentVault.sol";
import {PaymentChannel} from "../src/PaymentChannel.sol";
import {Escrow} from "../src/Escrow.sol";
import {VaultTypes} from "../src/libraries/VaultTypes.sol";
import {MockTUSD8} from "./mocks/MockTUSD8.sol";

/// @notice Writes ../testdata/vectors.json, the cross-language digest vectors the Go core
/// (core/eip712) must reproduce byte for byte. Every digest comes from the deployed contracts'
/// own views; the action hashes are the formulas in AgentVault's openChannel/topUpChannel/
/// fundHot/payCart bodies (they have no view).
contract VectorsTest is Test {
    address internal constant VAULT = 0x000000000000000000000000000000000000fA17;
    address internal constant CHANNEL = 0x000000000000000000000000000000000000c4a7;
    address internal constant TOKEN = 0x000000000000000000000000000000000000dEaD;
    uint256 internal constant OWNER_PK = 0xA11CE;
    uint256 internal constant BOB_PK = 0xB0B;

    AgentVault internal vault;
    PaymentChannel internal channel;
    MockTUSD8 internal token;

    function _s(uint256 v) internal pure returns (string memory) {
        return vm.toString(v);
    }

    function _s(address v) internal pure returns (string memory) {
        return vm.toString(v);
    }

    function _s(bytes32 v) internal pure returns (string memory) {
        return vm.toString(v);
    }

    function _q(string memory v) internal pure returns (string memory) {
        return string.concat('"', v, '"');
    }

    function _kv(string memory k, string memory v, bool last)
        internal
        pure
        returns (string memory)
    {
        return string.concat('"', k, '": ', _q(v), last ? "" : ",");
    }

    function test_writeVectors() public {
        vm.chainId(44005);
        deployCodeTo("PaymentChannel.sol:PaymentChannel", "", CHANNEL);
        channel = PaymentChannel(CHANNEL);
        deployCodeTo("MockTUSD8.sol:MockTUSD8", abi.encode(address(this)), TOKEN);
        token = MockTUSD8(TOKEN);
        deployCodeTo(
            "AgentVault.sol:AgentVault",
            abi.encode(
                vm.addr(OWNER_PK),
                IERC20(TOKEN),
                channel,
                Escrow(address(0)),
                VaultTypes.Rules(100e6, 10e6, false)
            ),
            VAULT
        );
        vault = AgentVault(VAULT);

        string memory json = string.concat(
            "{\n",
            '"chainId": 44005,\n',
            _kv("vault", _s(VAULT), false),
            "\n",
            _kv("channel", _s(CHANNEL), false),
            "\n",
            _kv("token", _s(TOKEN), false),
            "\n",
            _ownerOp(),
            _intentAndCart(),
            _sessionAndActions(),
            _voucher(),
            _transferAuth(),
            _sig(),
            "}\n"
        );
        vm.writeFile("../testdata/vectors.json", json);
    }

    function _ownerOp() internal view returns (string memory) {
        bytes memory data = abi.encodeCall(AgentVault.setPaused, (true));
        uint64 deadline = 2_000_000_000;
        bytes32 digest = vault.getOwnerOpDigest(keccak256(data), 1, deadline);
        assertEq(
            digest,
            0x210d62467f87eb218baad6a4c70d96cc938395588f4da28d7cf8a17af2ef746b,
            "known-answer ownerOp digest"
        );
        return string.concat(
            '"ownerOp": {',
            _kv("data", vm.toString(data), false),
            _kv("nonce", "1", false),
            _kv("deadline", _s(deadline), false),
            _kv("digest", _s(digest), true),
            "},\n"
        );
    }

    function _intent() internal pure returns (VaultTypes.Intent memory i) {
        address[] memory merchants = new address[](2);
        merchants[0] = 0x1111111111111111111111111111111111111111;
        merchants[1] = 0x2222222222222222222222222222222222222222;
        i = VaultTypes.Intent({
            taskId: keccak256("task-1"),
            sessionKey: 0x3333333333333333333333333333333333333333,
            budget: 50e6,
            hotAllowance: 5e6,
            expiry: 1_900_000_000,
            merchants: merchants,
            maxPerPurchase: 20e6,
            constraintsHash: keccak256("constraints")
        });
    }

    function _cart(bytes32 intentHash) internal pure returns (VaultTypes.Cart memory) {
        return VaultTypes.Cart({
            taskId: keccak256("task-1"),
            intentHash: intentHash,
            orderId: keccak256("order-1"),
            merchant: 0x1111111111111111111111111111111111111111,
            amount: 12_345_678,
            itemsHash: keccak256("items"),
            fulfillBy: 1_800_000_000,
            expiry: 1_750_000_000
        });
    }

    function _intentAndCart() internal view returns (string memory) {
        VaultTypes.Intent memory i = _intent();
        bytes32 intentHash = vault.intentHashOf(i);
        return string.concat(_intentJson(i, intentHash), _cartJson(_cart(intentHash)));
    }

    function _intentJson(VaultTypes.Intent memory i, bytes32 intentHash)
        internal
        pure
        returns (string memory)
    {
        string memory merchants =
            string.concat("[", _q(_s(i.merchants[0])), ", ", _q(_s(i.merchants[1])), "]");
        string memory head = string.concat(
            '"intent": {',
            _kv("taskId", _s(i.taskId), false),
            _kv("sessionKey", _s(i.sessionKey), false),
            _kv("budget", _s(i.budget), false),
            _kv("hotAllowance", _s(i.hotAllowance), false),
            _kv("expiry", _s(i.expiry), false)
        );
        return string.concat(
            head,
            '"merchants": ',
            merchants,
            ",",
            _kv("maxPerPurchase", _s(i.maxPerPurchase), false),
            _kv("constraintsHash", _s(i.constraintsHash), false),
            _kv("structHash", _s(intentHash), true),
            "},\n"
        );
    }

    function _cartJson(VaultTypes.Cart memory c) internal view returns (string memory) {
        bytes32 digest = vault.cartHashOf(c);
        string memory head = string.concat(
            '"cart": {',
            _kv("taskId", _s(c.taskId), false),
            _kv("intentHash", _s(c.intentHash), false),
            _kv("orderId", _s(c.orderId), false),
            _kv("merchant", _s(c.merchant), false),
            _kv("amount", _s(c.amount), false)
        );
        return string.concat(
            head,
            _kv("itemsHash", _s(c.itemsHash), false),
            _kv("fulfillBy", _s(c.fulfillBy), false),
            _kv("expiry", _s(c.expiry), false),
            _kv("digest", _s(digest), true),
            "},\n"
        );
    }

    function _sessionAndActions() internal view returns (string memory) {
        VaultTypes.Intent memory i = _intent();
        bytes32 cartDigest = vault.cartHashOf(_cart(vault.intentHashOf(i)));
        bytes32 hotH = keccak256(abi.encode(AgentVault.fundHot.selector, HOT));

        // SessionOp digest: the vault exposes no view, so derive it from the vault's own domain
        // (eip712Domain) and the library's struct hash.
        uint64 deadline = 1_800_000_001;
        bytes32 sessionDigest = _sessionDigest(i.taskId, hotH, 9, deadline);
        string memory sessionJson = string.concat(
            '"sessionOp": {',
            _kv("taskId", _s(i.taskId), false),
            _kv("actionHash", _s(hotH), false),
            _kv("nonce", "9", false),
            _kv("deadline", _s(deadline), false),
            _kv("digest", _s(sessionDigest), true),
            "},\n"
        );
        return string.concat(sessionJson, _actionsJson(cartDigest));
    }

    address internal constant PAYEE = 0x4444444444444444444444444444444444444444;
    uint128 internal constant DEPOSIT = 7e6;
    uint128 internal constant TOP_UP = 3e6;
    uint128 internal constant HOT = 2e6;

    function _actionsJson(bytes32 cartDigest) internal pure returns (string memory) {
        bytes32 salt = keccak256("salt");
        bytes32 channelId = keccak256("channel-1");
        string memory inputs = string.concat(
            '"actions": {',
            _kv("payee", _s(PAYEE), false),
            _kv("deposit", _s(DEPOSIT), false),
            _kv("salt", _s(salt), false),
            _kv("channelId", _s(channelId), false)
        );
        inputs = string.concat(
            inputs,
            _kv("topUpAmount", _s(TOP_UP), false),
            _kv("fundHotAmount", _s(HOT), false),
            _kv("cartDigest", _s(cartDigest), false)
        );
        bytes32 openH = keccak256(abi.encode(AgentVault.openChannel.selector, PAYEE, DEPOSIT, salt));
        bytes32 topH = keccak256(abi.encode(AgentVault.topUpChannel.selector, channelId, TOP_UP));
        string memory hashes = string.concat(
            _kv("openChannel", _s(openH), false), _kv("topUpChannel", _s(topH), false)
        );
        bytes32 hotH = keccak256(abi.encode(AgentVault.fundHot.selector, HOT));
        bytes32 payH = keccak256(abi.encode(AgentVault.payCart.selector, cartDigest));
        return string.concat(
            inputs, hashes, _kv("fundHot", _s(hotH), false), _kv("payCart", _s(payH), true), "},\n"
        );
    }

    function _sessionDigest(bytes32 taskId, bytes32 actionHash, uint256 nonce, uint64 deadline)
        internal
        view
        returns (bytes32)
    {
        bytes32 structHash =
            VaultTypes.hashSessionOp(VaultTypes.SessionOp(taskId, actionHash, nonce, deadline));
        (, string memory n, string memory v,, address vc,,) = vault.eip712Domain();
        bytes32 sep = keccak256(
            abi.encode(
                keccak256(
                    "EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)"
                ),
                keccak256(bytes(n)),
                keccak256(bytes(v)),
                block.chainid,
                vc
            )
        );
        return keccak256(abi.encodePacked("\x19\x01", sep, structHash));
    }

    function _voucher() internal view returns (string memory) {
        bytes32 id = keccak256("channel-1");
        uint128 cum = 4_200_000;
        return string.concat(
            '"voucher": {',
            _kv("channelId", _s(id), false),
            _kv("cumulative", _s(cum), false),
            _kv("digest", _s(channel.getVoucherDigest(id, cum)), true),
            "},\n"
        );
    }

    function _transferAuth() internal returns (string memory) {
        address from = vm.addr(OWNER_PK);
        address to = vm.addr(BOB_PK);
        uint256 value = 1_500_000;
        uint256 va = 1_700_000_000;
        uint256 vb = 2_000_000_000;
        bytes32 nonce = keccak256("auth-nonce");
        bytes32 sep = token.DOMAIN_SEPARATOR();
        bytes32 tDigest = keccak256(
            abi.encodePacked(
                "\x19\x01",
                sep,
                keccak256(
                    abi.encode(
                        token.TRANSFER_WITH_AUTHORIZATION_TYPEHASH(), from, to, value, va, vb, nonce
                    )
                )
            )
        );
        bytes32 rDigest = keccak256(
            abi.encodePacked(
                "\x19\x01",
                sep,
                keccak256(
                    abi.encode(
                        token.RECEIVE_WITH_AUTHORIZATION_TYPEHASH(), from, to, value, va, vb, nonce
                    )
                )
            )
        );
        // Prove the transfer digest is the one the token accepts.
        vm.warp(1_800_000_000);
        token.mint(from, value);
        (uint8 v, bytes32 r, bytes32 s) = vm.sign(OWNER_PK, tDigest);
        token.transferWithAuthorization(from, to, value, va, vb, nonce, abi.encodePacked(r, s, v));
        assertEq(token.balanceOf(to), value, "token accepted transfer digest");
        return string.concat(
            '"transferAuth": {',
            _kv("from", _s(from), false),
            _kv("to", _s(to), false),
            _kv("value", _s(value), false),
            _kv("validAfter", _s(va), false),
            _kv("validBefore", _s(vb), false),
            _kv("nonce", _s(nonce), false),
            _kv("domainSeparator", _s(sep), false),
            _kv("transferDigest", _s(tDigest), false),
            _kv("receiveDigest", _s(rDigest), true),
            "},\n"
        );
    }

    function _sig() internal pure returns (string memory) {
        bytes32 digest = 0x210d62467f87eb218baad6a4c70d96cc938395588f4da28d7cf8a17af2ef746b;
        (uint8 v, bytes32 r, bytes32 s) = vm.sign(OWNER_PK, digest);
        return string.concat(
            '"sig": {',
            _kv("digest", _s(digest), false),
            _kv("pk", _s(OWNER_PK), false),
            _kv("signer", _s(vm.addr(OWNER_PK)), false),
            _kv("signature", vm.toString(abi.encodePacked(r, s, v)), true),
            "}\n"
        );
    }
}
