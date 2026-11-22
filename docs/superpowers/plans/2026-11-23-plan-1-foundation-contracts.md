# Plan 1 — Foundation + Contracts Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Monorepo skeleton with tooling/CI, plus the three on-chain contracts (PaymentChannel, Escrow, AgentVault + factory), fully tested and deployed/verified on QDay Aevum testnet 44005.

**Architecture:** Foundry project in `contracts/`. `PaymentChannel` implements the MPP `evm` session escrow (draft-evm-session §7.3 core + relayed EIP-3009 open/topUp). `Escrow` holds purchase funds until fulfilment. `AgentVault` (one per owner, deployed by `AgentVaultFactory` via CREATE2) holds tUSD8, enforces rules, issues task budgets to session keys, verifies owner-signed intents and merchant-signed carts, and pays into channels/escrow with on-chain calls (tUSD8 has no ERC-1271). Owner and session-key actions can be relayed (EIP-712 signatures), so users and agents need no gas.

**Tech Stack:** Solidity 0.8.28, Foundry (≥ 1.4, `forge lint` required), OpenZeppelin Contracts v5.1.0, Taskfile (go-task), lefthook, GitHub Actions.

**Spec:** `docs/superpowers/specs/2026-11-23-qday-agent-pay-design.md` (approved rev 2). Protocol details: `docs/research/mpp-x402-spec-brief.md` §2.1.

**Series:** Plan 1 (this) → Plan 2 Go core/relayer/indexer/API → Plan 3 Aevum Air + agent runner + dashboard task console (main demo) → Plan 4 MPP/x402/merchant SDK → Plan 5 Telegram, MCP, receipts, store, interop, deploy, video.

## Global Constraints

- Chain 44005, RPC `https://rpc-test.qday.info`, explorer `https://explorer-test.qday.info` (Blockscout).
- `evm_version = "shanghai"`; never use `ReentrancyGuardTransient`, `tstore`, `mcopy`. Build must fail loudly if a dependency needs Cancun.
- tUSD8 `0x456569838f1d43009A91ebA4263147Afd7233483`, 6 decimals, EIP-712 name `tUSD8` version `2`; EIP-3009 with `(v,r,s)` and `bytes` overloads; **no ERC-1271**.
- All amounts `uint128` base units (6 decimals). Reject values > `type(uint128).max`.
- Signatures: 65-byte `r||s||v`, low-s (OZ `ECDSA`/`SignatureChecker`). No EIP-2098.
- Channel EIP-712 domain: name `EVM Payment Channel`, version `1`. Voucher type `Voucher(bytes32 channelId,uint128 cumulativeAmount)`. `CLOSE_GRACE_PERIOD = 900`.
- Vault EIP-712 domain: name `AgentVault`, version `1`.
- Clean room: do not read any qday-io payment repository.
- Commits: conventional style, no Claude/AI attribution lines.

## Review Focus

1. **Replay of relayed signatures** (owner op, session op, intent, cart reused, or replayed on another vault/chain) → must revert. Tests in Tasks 5–7.
2. **Daily-limit window edge** (spend exactly at `windowStart + 1 days`, and reservations from a rejected approval made in a previous window) → reset happens at `>=`, rejected reservation only released if made in the current window. Task 5/7.
3. **Paused vault / revoked or expired task** → every session action reverts; owner approve still works. Task 6/7.
4. **Escrow timing boundaries** (fulfil exactly at deadline, release exactly at `fulfilledAt + disputeWindow`, refund after deadline when unfulfilled) → inclusive deadline for fulfil, inclusive window end for release. Task 3.
5. **Channel voucher misuse** (cumulative ≤ settled, > deposit, wrong signer, after finalize, high-s) → revert. Task 2.

---

## File Structure

```
.
├── Taskfile.yml                 # all commands (task <area>:<verb>)
├── lefthook.yml                 # pre-commit: per-area fmt/lint on staged files
├── .github/workflows/contracts.yml
├── .editorconfig  .gitignore  README.md
└── contracts/
    ├── foundry.toml
    ├── remappings.txt
    ├── src/
    │   ├── PaymentChannel.sol
    │   ├── Escrow.sol
    │   ├── AgentVault.sol
    │   ├── AgentVaultFactory.sol
    │   ├── interfaces/IEIP3009.sol         # bytes + vrs overloads used by channel
    │   └── libraries/VaultTypes.sol        # structs + EIP-712 typehashes shared by vault/tests/Go
    ├── test/
    │   ├── mocks/MockTUSD8.sol             # ERC20 6dec + EIP-3009 (EOA-only), name tUSD8 v2
    │   ├── utils/Sigs.sol                  # helpers to build EIP-712 digests/signatures
    │   ├── PaymentChannel.t.sol
    │   ├── Escrow.t.sol
    │   ├── AgentVault.Rules.t.sol
    │   ├── AgentVault.Tasks.t.sol
    │   ├── AgentVault.Commerce.t.sol
    │   ├── AgentVaultFactory.t.sol
    │   └── fork/Aevum.fork.t.sol           # against real tUSD8 on 44005
    └── script/
        ├── Deploy.s.sol
        └── deployments/44005.json          # written by deploy task
```

---

### Task 1: Repo skeleton, toolchain, Foundry project, MockTUSD8

**Files:** Create everything at repo root listed above except `contracts/src/*` (empty dirs not needed), plus `contracts/test/mocks/MockTUSD8.sol`, `contracts/src/interfaces/IEIP3009.sol`, `contracts/test/MockTUSD8.t.sol`.

**Interfaces:**
- Produces: `MockTUSD8(address minter)` — `name()="tUSD8"`, `version()="2"`, `decimals()=6`, `mint(address,uint256)` (minter only), `DOMAIN_SEPARATOR()`, `transferWithAuthorization` and `receiveWithAuthorization` in both `(…,uint8 v,bytes32 r,bytes32 s)` and `(…,bytes signature)` forms, `authorizationState(address,bytes32) returns (bool)`. EOA signatures only (ECDSA recover; never calls `isValidSignature`). `receiveWithAuthorization` requires `msg.sender == to`.
- Produces: `IEIP3009` with `receiveWithAuthorization(address from,address to,uint256 value,uint256 validAfter,uint256 validBefore,bytes32 nonce,bytes signature)`.
- Produces Task commands: `task contracts:build`, `contracts:test`, `contracts:fmt`, `contracts:lint`, `contracts:fork-test`, `contracts:deploy`.

- [ ] **Step 1: Install/upgrade toolchain**

Run: `foundryup && brew install go-task lefthook`
Expected: `forge --version` ≥ 1.4.0 and `forge lint --help` works; `task --version`, `lefthook version` print.

- [ ] **Step 2: Init Foundry project**

Run: `cd contracts && forge init --no-git --no-commit . --force && rm -f src/Counter.sol test/Counter.t.sol script/Counter.s.sol && forge install OpenZeppelin/openzeppelin-contracts@v5.1.0 --no-git`
`foundry.toml` `[profile.default]`: `solc_version = "0.8.28"`, `evm_version = "shanghai"`, `optimizer = true`, `optimizer_runs = 200`, `via_ir = false`, `fs_permissions = [{ access = "read-write", path = "./script/deployments" }]`; `[rpc_endpoints] aevum = "https://rpc-test.qday.info"`; `[etherscan] aevum = { key = "blockscout", url = "https://explorer-test.qday.info/api", chain = 44005 }`; `[fmt] line_length = 100`. `remappings.txt`: `@openzeppelin/=lib/openzeppelin-contracts/`.

- [ ] **Step 3: Write failing MockTUSD8 tests** in `test/MockTUSD8.t.sol`

```solidity
function test_metadata() public { assertEq(t.name(),"tUSD8"); assertEq(t.version(),"2"); assertEq(t.decimals(),6); }
function test_receiveWithAuthorization_bytes() public {
  // alice signs ReceiveWithAuthorization(from=alice,to=bob,value=5e6,validAfter=0,validBefore=now+1h,nonce=n)
  vm.prank(bob); t.receiveWithAuthorization(alice,bob,5e6,0,block.timestamp+1 hours,n,sig);
  assertEq(t.balanceOf(bob),5e6); assertTrue(t.authorizationState(alice,n));
}
function test_receive_revertsWhenCallerNotPayee() public { vm.prank(carol); vm.expectRevert(); t.receiveWithAuthorization(alice,bob,5e6,0,type(uint256).max,n,sig); }
function test_authorization_replayReverts() public { /* use same nonce twice → second reverts */ }
function test_contractSigner_notSupported() public { /* from = address with code → reverts (no ERC-1271) */ }
```
Typehashes (exact, from EIP-3009): `TransferWithAuthorization(address from,address to,uint256 value,uint256 validAfter,uint256 validBefore,bytes32 nonce)` and `ReceiveWithAuthorization(address from,address to,uint256 value,uint256 validAfter,uint256 validBefore,bytes32 nonce)`.

- [ ] **Step 4: Run** `task contracts:test` → FAIL (MockTUSD8 missing).

- [ ] **Step 5: Implement `MockTUSD8`** on OZ `ERC20` + `EIP712("tUSD8","2")`; signature check = `ECDSA.recover(digest, sig) == from` (reverts for contract `from` because recovered ≠ contract); `validAfter < now < validBefore` like FiatToken.

- [ ] **Step 6: Run** `task contracts:test` → PASS.

- [ ] **Step 7: Root tooling.** `Taskfile.yml` (version 3) with the `contracts:*` tasks (`fork-test` = `forge test --match-path 'test/fork/*' --fork-url aevum -vvv`; plain `test` uses `--no-match-path 'test/fork/*'`; `lint` = `forge lint && forge fmt --check`). `lefthook.yml` pre-commit: `contracts-fmt` glob `contracts/**/*.sol` run `cd contracts && forge fmt --check`. `.github/workflows/contracts.yml`: on push/PR touching `contracts/**`, foundry-toolchain action (version `stable`), run `forge fmt --check`, `forge lint`, `forge build --sizes`, `forge test --no-match-path 'test/fork/*'`. `.gitignore`: `contracts/out`, `contracts/cache`, `contracts/broadcast`, `.env*`. README: one paragraph + `task` commands. Run `lefthook install`.

- [ ] **Step 8: Verify** `task contracts:lint && task contracts:build` → no errors; `git commit` triggers lefthook.

- [ ] **Step 9: Commit** `chore: repo skeleton, Foundry project and MockTUSD8`

---

### Task 2: PaymentChannel (MPP evm session escrow)

**Files:** Create `contracts/src/PaymentChannel.sol`, `contracts/test/PaymentChannel.t.sol`, `contracts/test/utils/Sigs.sol`.

**Interfaces:**
- Consumes: `IEIP3009`, `MockTUSD8`.
- Produces (`PaymentChannel`, inherits `EIP712("EVM Payment Channel","1")`, `ReentrancyGuard`):
  - `struct Channel { address payer; address payee; address token; address authorizedSigner; uint128 deposit; uint128 settled; uint64 closeRequestedAt; bool finalized; }`
  - `uint64 public constant CLOSE_GRACE_PERIOD = 900;` `bytes32 public constant VOUCHER_TYPEHASH = keccak256("Voucher(bytes32 channelId,uint128 cumulativeAmount)");`
  - `computeChannelId(address payer,address payee,address token,bytes32 salt,address authorizedSigner) view returns (bytes32)` = `keccak256(abi.encode(payer,payee,token,salt,authorizedSigner,address(this),block.chainid))`
  - `open(address payee,address token,uint128 deposit,bytes32 salt,address authorizedSigner) returns (bytes32 channelId)` — payer = `msg.sender`, `safeTransferFrom`. `authorizedSigner == address(0)` ⇒ payer.
  - `openWithAuthorization(address payer,address payee,address token,uint128 deposit,bytes32 salt,address authorizedSigner,uint256 validAfter,uint256 validBefore,bytes signature) returns (bytes32)` — calls `IEIP3009(token).receiveWithAuthorization(payer,address(this),deposit,validAfter,validBefore,nonce,signature)` with `nonce = keccak256(abi.encode(payer,payee,token,salt,authorizedSigner))`.
  - `topUp(bytes32 channelId,uint128 additionalDeposit)` (payer only; resets `closeRequestedAt` to 0).
  - `topUpWithAuthorization(bytes32 channelId,uint128 additionalDeposit,bytes32 topUpSalt,uint256 validAfter,uint256 validBefore,bytes signature)` with nonce `keccak256(abi.encode(channelId,additionalDeposit,payer,topUpSalt))`.
  - `settle(bytes32 channelId,uint128 cumulativeAmount,bytes signature)` (payee only; `settled < cum <= deposit`; pays delta to payee).
  - `close(bytes32 channelId,uint128 cumulativeAmount,bytes signature)` (payee only; `cum >= settled`, `cum <= deposit`; pays delta, refunds `deposit - cum` to payer, `finalized = true`). `cum == settled` with no signature check allowed when `signature.length == 0`.
  - `requestClose(bytes32 channelId)` (payer only; sets `closeRequestedAt = now` if 0).
  - `withdraw(bytes32 channelId)` (payer only; requires `closeRequestedAt != 0 && now >= closeRequestedAt + CLOSE_GRACE_PERIOD`; refunds `deposit - settled`; finalizes).
  - `getChannel(bytes32) view returns (Channel)`, `getVoucherDigest(bytes32 channelId,uint128 cumulativeAmount) view returns (bytes32)`.
  - Events: `Opened(bytes32 indexed channelId,address indexed payer,address indexed payee,address token,address authorizedSigner,uint128 deposit,bytes32 salt)`, `ToppedUp(bytes32 indexed channelId,uint128 additionalDeposit,uint128 newDeposit)`, `Settled(bytes32 indexed channelId,uint128 cumulativeAmount,uint128 delta)`, `CloseRequested(bytes32 indexed channelId,uint64 at)`, `Closed(bytes32 indexed channelId,uint128 settled,uint128 refunded)`.
  - Custom errors: `ChannelExists, ChannelNotFound, ChannelFinalized, NotPayer, NotPayee, InvalidSignature, AmountNotIncreasing, AmountExceedsDeposit, GraceNotElapsed, CloseNotRequested, ZeroDeposit`.
  - Voucher signature check: `SignatureChecker.isValidSignatureNow(ch.authorizedSigner, getVoucherDigest(id,cum), sig)`.
- Produces `Sigs` test helpers: `voucherSig(PaymentChannel,uint256 pk,bytes32 id,uint128 cum) returns (bytes)`, `eip3009Sig(MockTUSD8,uint256 pk,bytes32 typehash,address from,address to,uint256 value,uint256 va,uint256 vb,bytes32 nonce) returns (bytes)`.

- [ ] **Step 1: Write failing tests** (deposit 10e6, signer = fresh key `sk`):
  `test_open_storesChannelAndPullsFunds` (balances, `getChannel` fields, id == `computeChannelId`), `test_open_duplicateReverts` (same salt → `ChannelExists`), `test_openWithAuthorization_usesDerivedNonce` (relayer calls; `authorizationState(payer, derivedNonce)` true; wrong nonce in sig → revert), `test_settle_paysDelta` (cum 3e6 then 5e6 → payee got 5e6, settled 5e6), `test_settle_nonIncreasingReverts` (5e6 then 5e6 → `AmountNotIncreasing`), `test_settle_exceedsDepositReverts`, `test_settle_wrongSignerReverts`, `test_settle_highSReverts` (flip s to n−s, v^=1 → revert), `test_settle_onlyPayee`, `test_close_refundsRemainderAndFinalizes` (cum 4e6 → payee 4e6, payer +6e6; further `settle`/`topUp` → `ChannelFinalized`; reopen same id → `ChannelExists`), `test_topUp_resetsCloseRequest`, `test_withdraw_beforeGraceReverts` (at `t0+899`), `test_withdraw_atGraceSucceeds` (at `t0+900`, refunds `deposit - settled`), `test_settleDuringGrace_allowed`, `test_erc1271AuthorizedSigner` (signer = small mock wallet contract returning magic value → settle OK).

- [ ] **Step 2: Run** `forge test --match-contract PaymentChannelTest` → FAIL.
- [ ] **Step 3: Implement `PaymentChannel`** as specified (checks-effects-interactions + `nonReentrant` on all value-moving functions; `SafeERC20`).
- [ ] **Step 4: Run** → PASS; `task contracts:lint` clean.
- [ ] **Step 5: Commit** `feat(contracts): PaymentChannel for MPP evm session`

---

### Task 3: Escrow

**Files:** Create `contracts/src/Escrow.sol`, `contracts/test/Escrow.t.sol`.

**Interfaces:**
- Produces (`Escrow(IERC20 token, uint64 disputeWindow, address arbiter)`, `ReentrancyGuard`):
  - `enum Status { None, Funded, Fulfilled, Disputed, Released, Refunded }`
  - `struct Order { address buyer; address merchant; uint128 amount; uint64 fulfillBy; uint64 fulfilledAt; Status status; bytes32 proofHash; }`
  - `createOrder(bytes32 orderId,address merchant,uint128 amount,uint64 fulfillBy)` — buyer = `msg.sender`, pulls `amount`; orderId must be unused; `fulfillBy > now`.
  - `markFulfilled(bytes32 orderId,bytes32 proofHash)` — merchant only, status Funded, `now <= fulfillBy`.
  - `confirm(bytes32 orderId)` — buyer only, status Fulfilled → pay merchant, Released.
  - `release(bytes32 orderId)` — anyone, status Fulfilled and `now >= fulfilledAt + disputeWindow` → Released.
  - `dispute(bytes32 orderId)` — buyer only, status Fulfilled and `now < fulfilledAt + disputeWindow` → Disputed.
  - `resolve(bytes32 orderId,bool refundBuyer)` — arbiter only, status Disputed.
  - `cancel(bytes32 orderId)` — merchant only, status Funded or Disputed → refund buyer.
  - `refund(bytes32 orderId)` — anyone, status Funded and `now > fulfillBy` → refund buyer.
  - `getOrder(bytes32) view returns (Order)`; `disputeWindow`, `arbiter`, `token` public immutables.
  - Events: `OrderCreated(bytes32 indexed orderId,address indexed buyer,address indexed merchant,uint128 amount,uint64 fulfillBy)`, `OrderFulfilled(bytes32 indexed orderId,bytes32 proofHash)`, `OrderReleased(bytes32 indexed orderId)`, `OrderDisputed(bytes32 indexed orderId)`, `OrderRefunded(bytes32 indexed orderId)`.
  - Errors: `OrderExists, BadStatus, NotBuyer, NotMerchant, NotArbiter, DeadlinePassed, DeadlineNotPassed, WindowOpen, WindowClosed, BadDeadline`.

- [ ] **Step 1: Write failing tests** (disputeWindow 600): `test_happyPath_confirm`, `test_release_atWindowEnd` (exactly `fulfilledAt+600` succeeds; `+599` reverts `WindowOpen`), `test_markFulfilled_atDeadlineOk_afterReverts`, `test_refund_afterDeadlineWhenUnfulfilled` (at `fulfillBy` reverts, `fulfillBy+1` ok), `test_dispute_thenArbiterRefunds`, `test_dispute_afterWindowReverts`, `test_cancel_byMerchantRefunds`, `test_duplicateOrderIdReverts`, `test_onlyRolesEnforced` (confirm by non-buyer, markFulfilled by non-merchant, resolve by non-arbiter).
- [ ] **Step 2: Run** → FAIL.  **Step 3: Implement.**  **Step 4: Run** → PASS, lint clean.
- [ ] **Step 5: Commit** `feat(contracts): Escrow with fulfilment, dispute window and refunds`

---

### Task 4: VaultTypes + AgentVault rules and relayed owner ops

**Files:** Create `contracts/src/libraries/VaultTypes.sol`, `contracts/src/AgentVault.sol` (rules part), `contracts/test/AgentVault.Rules.t.sol`; extend `test/utils/Sigs.sol`.

**Interfaces:**
- Produces `VaultTypes` (library with structs + typehash constants; Go will mirror these strings exactly):
  - `OwnerOp(bytes32 dataHash,uint256 nonce,uint64 deadline)` — `dataHash = keccak256(calldata of the vault function)`.
  - `Intent(bytes32 taskId,address sessionKey,uint128 budget,uint128 hotAllowance,uint64 expiry,address[] merchants,uint128 maxPerPurchase,bytes32 constraintsHash)`
  - `SessionOp(bytes32 taskId,bytes32 actionHash,uint256 nonce,uint64 deadline)`
  - `Cart(bytes32 taskId,bytes32 intentHash,bytes32 orderId,address merchant,uint128 amount,bytes32 itemsHash,uint64 fulfillBy,uint64 expiry)`
  - `struct Rules { uint128 dailyLimit; uint128 autoApproveThreshold; bool paused; }`
- Produces `AgentVault(address owner, IERC20 token, PaymentChannel channel, Escrow escrow, Rules initialRules)`, `EIP712("AgentVault","1")`, `ReentrancyGuard`:
  - `modifier onlyOwnerOrSelf` (`msg.sender == owner || msg.sender == address(this)`).
  - `executeOwnerOp(bytes calldata data,uint256 nonce,uint64 deadline,bytes calldata signature)` — verify owner sig over `OwnerOp(keccak256(data),nonce,deadline)`, mark `usedNonce[owner][nonce]`, require `now <= deadline`, then `address(this).call(data)`; bubble revert.
  - Owner functions (`onlyOwnerOrSelf`): `setRules(Rules)`, `setPayee(address payee,bool allowed)`, `setPaused(bool)`, `withdraw(address to,uint128 amount)`.
  - Views: `rules()`, `isPayee(address)`, `remainingToday() returns (uint128)`, `usedNonce(address,uint256) returns (bool)`, `owner()`, `token()`, `windowStart()`, `windowSpent()`.
  - Internal `_spend(uint128 amount)`: if `now >= windowStart + 1 days` → `windowStart = now; windowSpent = 0`; require `windowSpent + amount <= rules.dailyLimit` else `DailyLimitExceeded`; `windowSpent += amount`.
  - Events: `RulesUpdated(Rules)`, `PayeeSet(address indexed payee,bool allowed)`, `Paused(bool)`, `Withdrawn(address indexed to,uint128 amount)`.
  - Errors: `NotOwner, NonceUsed, Expired, InvalidSignature, DailyLimitExceeded, VaultPaused, NotAllowedPayee, ThresholdAboveLimit`.
  - `setRules` reverts `ThresholdAboveLimit` if `autoApproveThreshold > dailyLimit`.

- [ ] **Step 1: Write failing tests:** `test_ownerSetsRules`, `test_setRules_thresholdAboveLimitReverts`, `test_nonOwnerCannotSetRules`, `test_executeOwnerOp_relayed` (relayer submits owner-signed `setPayee`), `test_executeOwnerOp_replayReverts` (same nonce → `NonceUsed`), `test_executeOwnerOp_otherVaultReverts` (sig for vault A sent to vault B → `InvalidSignature`), `test_executeOwnerOp_expiredReverts`, `test_withdraw_ownerOnly`, `test_spendWindow_resetsAtExactly24h` (via an internal-exposing harness `AgentVaultHarness.spend(uint128)` in the test file).
- [ ] **Step 2: Run** → FAIL.  **Step 3: Implement.**  **Step 4: Run** → PASS, lint clean.
- [ ] **Step 5: Commit** `feat(contracts): AgentVault rules, daily window and relayed owner ops`

---

### Task 5: AgentVault tasks, session ops, channels and hot allowance

**Files:** Modify `contracts/src/AgentVault.sol`; create `contracts/test/AgentVault.Tasks.t.sol`.

**Interfaces:**
- Consumes: Task 2 `PaymentChannel.open/topUp/requestClose/withdraw/computeChannelId`, Task 4 `VaultTypes`, `_spend`.
- Produces:
  - `struct Task { address sessionKey; uint128 budget; uint128 spent; uint128 hotAllowance; uint128 hotUsed; uint128 maxPerPurchase; uint64 expiry; bytes32 intentHash; bool closed; }`
  - `struct SessionAuth { bytes32 taskId; uint256 nonce; uint64 deadline; bytes signature; }`
  - `createTask(VaultTypes.Intent calldata intent) onlyOwnerOrSelf` — the relayed form via `executeOwnerOp` *is* the owner-signed IntentMandate. Stores task, `intentHash = hashTypedData(Intent)`, `taskMerchant[taskId][m] = true` for each merchant; reverts `TaskExists`, `BadTask` (budget 0, expiry ≤ now, sessionKey 0, hotAllowance > budget).
  - `revokeTask(bytes32 taskId) onlyOwnerOrSelf` and `closeTask(bytes32 taskId) onlyOwnerOrSelf` — set `closed`; `closeTask` also calls `channel.requestClose` on every not-finalized channel in `taskChannels[taskId]`.
  - `openChannel(SessionAuth calldata a,address payee,uint128 deposit,bytes32 salt) returns (bytes32 channelId)` — actionHash = `keccak256(abi.encode(this.openChannel.selector,payee,deposit,salt))`; checks: session valid (below), `isPayee(payee)`, budget, `_spend`; `token.forceApprove(channel,deposit)`; `channel.open(payee,token,deposit,salt,task.sessionKey)`; record `channelTask[id] = taskId`, push to `taskChannels`.
  - `topUpChannel(SessionAuth calldata a,bytes32 channelId,uint128 amount)` — channel must belong to `a.taskId`.
  - `fundHot(SessionAuth calldata a,uint128 amount)` — `hotUsed + amount <= hotAllowance`, budget, `_spend`; transfers to `sessionKey`.
  - `withdrawChannel(bytes32 channelId)` — permissionless; calls `channel.withdraw` (funds return to vault).
  - Session validity `_useSession(SessionAuth a, bytes32 actionHash) returns (Task storage)`: not paused (`VaultPaused`), task exists, `!closed` (`TaskClosed`), `now <= expiry` (`TaskExpired`), `now <= a.deadline`, signature by `sessionKey` over `SessionOp(taskId,actionHash,nonce,deadline)` (`InvalidSignature`), `usedNonce[sessionKey][nonce]` unused then set. Budget check `spent + amount <= budget` (`BudgetExceeded`), then `spent += amount`.
  - Views: `getTask(bytes32) returns (Task)`, `taskChannels(bytes32) returns (bytes32[])`, `channelTask(bytes32) returns (bytes32)`, `intentHashOf(VaultTypes.Intent) returns (bytes32)`.
  - Events: `TaskCreated(bytes32 indexed taskId,address indexed sessionKey,uint128 budget,uint64 expiry,bytes32 intentHash)`, `TaskClosed(bytes32 indexed taskId,uint128 spent)`, `TaskRevoked(bytes32 indexed taskId)`, `ChannelOpened(bytes32 indexed taskId,bytes32 indexed channelId,address indexed payee,uint128 deposit)`, `HotFunded(bytes32 indexed taskId,uint128 amount)`.

- [ ] **Step 1: Write failing tests:** `test_createTask_viaOwnerSignature` (relayed; `intentHash` equals `intentHashOf`), `test_openChannel_bySessionKey` (relayer submits; channel payer = vault, authorizedSigner = sessionKey; task.spent & windowSpent updated), `test_openChannel_payeeNotAllowedReverts`, `test_openChannel_overBudgetReverts`, `test_openChannel_overDailyLimitReverts`, `test_sessionOp_replayReverts`, `test_sessionOp_actionTamperReverts` (sig for deposit 1e6 submitted with 2e6), `test_sessionOp_wrongKeyReverts`, `test_paused_blocksSessionOps`, `test_expiredTask_blocksSessionOps` (at `expiry+1`; at `expiry` ok), `test_revokedTask_blocks`, `test_fundHot_capped` (hotAllowance 5e6: 3e6 ok, +3e6 reverts), `test_closeTask_requestsCloseOnChannels_thenWithdrawRefundsVault` (warp 900 → `withdrawChannel` → vault balance restored minus settled), `test_voucherFromSessionKey_settlesOnChannel` (end-to-end: session key signs voucher, payee settles).
- [ ] **Step 2: Run** → FAIL.  **Step 3: Implement.**  **Step 4: Run** → PASS, lint clean, `forge build --sizes` AgentVault < 24 KiB (if over: move signature/struct hashing to `VaultTypes` internal library functions).
- [ ] **Step 5: Commit** `feat(contracts): task budgets, session keys, channel and hot allowance actions`

---

### Task 6: AgentVault commerce — carts, approvals, escrow

**Files:** Modify `contracts/src/AgentVault.sol`; create `contracts/test/AgentVault.Commerce.t.sol`.

**Interfaces:**
- Consumes: Task 3 `Escrow.createOrder/confirm/dispute`, Task 5 `_useSession`, budget/`_spend`.
- Produces:
  - `payCart(SessionAuth calldata a,VaultTypes.Cart calldata cart,bytes calldata merchantSig) returns (uint256 approvalId)` — actionHash = `keccak256(abi.encode(this.payCart.selector, cartHash))` where `cartHash = hashTypedData(Cart)` *under the vault domain*. Checks: `_useSession`; `cart.taskId == a.taskId`; `cart.intentHash == task.intentHash` (`IntentMismatch`); `taskMerchant[taskId][merchant]` and `isPayee(merchant)` (`NotAllowedPayee`); `amount <= task.maxPerPurchase` (`OverIntentMax`); `now <= cart.expiry` (`CartExpired`); `ECDSA.recover(cartHash, merchantSig) == merchant` (`InvalidSignature`); `usedCart[cartHash]` unused then set (`CartUsed`); budget + `_spend` (reserves). If `amount <= rules.autoApproveThreshold` → `_fundEscrow` and return 0; else store `Approval{taskId, orderId, merchant, amount, fulfillBy, createdAt, status=Pending}` with id `++approvalCount`, emit `ApprovalRequested`, return id.
  - `approve(uint256 id) onlyOwnerOrSelf` — Pending, `now <= createdAt + 1 days` (`ApprovalExpired`) → `_fundEscrow`, status Approved. Works while paused.
  - `reject(uint256 id) onlyOwnerOrSelf` and `expireApproval(uint256 id)` (anyone, after `createdAt + 1 days`) → status Rejected/Expired; release reservation: `task.spent -= amount`; `if (createdAt >= windowStart) windowSpent -= amount`.
  - `confirmOrder(bytes32 orderId) onlyOwnerOrSelf` → `escrow.confirm`; `disputeOrder(bytes32 orderId) onlyOwnerOrSelf` → `escrow.dispute`. Session key cannot call either.
  - `_fundEscrow`: `token.forceApprove(escrow, amount)`; `escrow.createOrder(orderId, merchant, amount, fulfillBy)`; emit `CartPaid(taskId, orderId, merchant, amount)`.
  - `getApproval(uint256) returns (Approval)`; `cartHashOf(VaultTypes.Cart) returns (bytes32)`.
  - Events: `ApprovalRequested(uint256 indexed id,bytes32 indexed taskId,bytes32 orderId,address merchant,uint128 amount)`, `ApprovalResolved(uint256 indexed id,uint8 status)`, `CartPaid(bytes32 indexed taskId,bytes32 indexed orderId,address indexed merchant,uint128 amount)`.
  - Errors: `IntentMismatch, OverIntentMax, CartExpired, CartUsed, ApprovalExpired, BadApprovalStatus`.

- [ ] **Step 1: Write failing tests** (threshold 2e6, maxPerPurchase 3e6, budget 3e6): `test_payCart_underThreshold_fundsEscrow`, `test_payCart_overThreshold_createsApproval_thenApprove` (escrow funded only after approve; approve works while paused), `test_reject_releasesBudgetAndWindow`, `test_reject_fromPreviousWindow_doesNotUnderflow` (warp past window, spend, then reject old approval → windowSpent unchanged), `test_expireApproval_after24h`, `test_payCart_merchantNotInIntentReverts`, `test_payCart_wrongIntentHashReverts`, `test_payCart_overIntentMaxReverts`, `test_payCart_forgedMerchantSigReverts`, `test_payCart_replayReverts` (`CartUsed`), `test_payCart_expiredCartReverts`, `test_sessionKeyCannotConfirmOrder` (calling `confirmOrder` from session key EOA → `NotOwner`), `test_ownerConfirm_releasesToMerchant`, `test_refundFromEscrow_returnsToVault`.
- [ ] **Step 2: Run** → FAIL.  **Step 3: Implement.**  **Step 4: Run** → PASS; sizes < 24 KiB; lint clean.
- [ ] **Step 5: Commit** `feat(contracts): cart mandates, approval queue and escrow payments`

---

### Task 7: Factory, fork test on 44005, deploy + verify

**Files:** Create `contracts/src/AgentVaultFactory.sol`, `contracts/test/AgentVaultFactory.t.sol`, `contracts/test/fork/Aevum.fork.t.sol`, `contracts/script/Deploy.s.sol`, `contracts/script/deployments/44005.json`.

**Interfaces:**
- Produces `AgentVaultFactory(IERC20 token, PaymentChannel channel, Escrow escrow, VaultTypes.Rules defaultRules)`:
  - `createVault(address owner) returns (AgentVault)` — CREATE2 with `salt = bytes32(uint256(uint160(owner)))`; reverts `VaultExists` if already deployed; anyone may call (relayer deploys for visitors).
  - `vaultOf(address owner) view returns (address)` — predicted address (deployed or not); `isDeployed(address owner) view returns (bool)`.
  - Event `VaultCreated(address indexed owner,address vault)`.
  - Default rules for new vaults: `dailyLimit = 5e6`, `autoApproveThreshold = 2e6`, `paused = false` (≈ $500 / $200 at demo rate 1:100).
- Produces `deployments/44005.json`: `{ "chainId":44005, "token":"0x4565…3483", "paymentChannel":…, "escrow":…, "factory":…, "disputeWindow":600, "arbiter":…, "blocks":{…} }` consumed by Plan 2.

- [ ] **Step 1: Write failing tests:** `test_createVault_predictable` (`vaultOf` before == address after), `test_createVault_twiceReverts`, `test_createVault_byRelayerForOwner` (owner field = owner, not caller).
- [ ] **Step 2: Fork test** `Aevum.fork.t.sol` (runs only with `task contracts:fork-test`): deploy channel/escrow/factory on a fork of 44005 against real tUSD8; fund via `vm.prank(0x4551B2a3dE4F43e6613E23edf798Ab4FB0211564)` transfer of 10e6 tUSD8 (faucet, holds ~298k; fork only); assert: `DOMAIN_SEPARATOR` of real tUSD8 equals locally computed domain (`tUSD8`,`2`,44005); `openWithAuthorization` with a real-token EIP-3009 `bytes` signature works; vault `openChannel` + voucher `settle` works; `payCart` under threshold funds escrow.
- [ ] **Step 3: Run** `task contracts:test` and `task contracts:fork-test` → FAIL then implement factory → PASS.
- [ ] **Step 4: `Deploy.s.sol`**: reads `DEPLOYER_PK`, `ARBITER` (default = deployer), `DISPUTE_WINDOW` (default 600); deploys PaymentChannel, Escrow, AgentVaultFactory; writes `deployments/44005.json` via `vm.writeJson`. Task `contracts:deploy` = `forge script script/Deploy.s.sol --rpc-url aevum --broadcast --verify --verifier blockscout --verifier-url https://explorer-test.qday.info/api/`.
- [ ] **Step 5: Deploy (needs owner):** owner provides `DEPLOYER_PK` in `contracts/.env` (git-ignored) for an address holding ≥ 1 tQDAY. Run `task contracts:deploy`. Expected: three addresses printed, verified on explorer-test.qday.info (contract tab shows source). If `--verify` fails, run `forge verify-contract` per contract with `--verifier blockscout`.
- [ ] **Step 6: Smoke on chain:** `cast call <factory> "vaultOf(address)(address)" <owner>` returns an address; `cast call <channel> "CLOSE_GRACE_PERIOD()(uint64)"` → 900.
- [ ] **Step 7: Commit** `feat(contracts): vault factory, Aevum fork tests and testnet deployment` (include `deployments/44005.json`).

---

## Self-review notes

- Spec §6.1 AgentVault rules/tasks/session ops/mandates/events → Tasks 4–6; PaymentChannel → Task 2; Escrow (owner confirm or window release, refunds, session key can't release) → Tasks 3, 6; hot allowance (§6.5) → Task 5; intent = task creation signature (§6.5) → Task 5 `createTask` via `executeOwnerOp`; relayer pays gas for owners/agents (§6.6 trial) → `executeOwnerOp`, `SessionAuth`, permissionless factory. Tooling §6.4 (contracts part) → Task 1; Go/web tooling arrives with their plans.
- Not in this plan by design: indexer, relayer, Duffel, agent, dashboard, MPP/x402 servers, Telegram, MCP (Plans 2–5).
- Known simplifications (documented in contract NatSpec): escrow refunds and channel withdrawals return to the vault balance but do not reduce `task.spent`; the hot allowance float on the session-key EOA is swept back off-chain by the agent backend at task close (Plan 3).
