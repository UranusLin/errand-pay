# Plan 1 follow-ups and controller rulings

Carried forward from the Plan 1 execution ledger (workspace deleted after merge-ready review).

## Rulings
- R1: T1 creates only root tooling files, contracts/foundry.toml, remappings, MockTUSD8 + its test, IEIP3009, empty script/deployments dir. Other test/src files belong to their tasks — matches task deliverables — cost if wrong: none.
- R2: Implementer adapts forge init flags to forge 1.10 for the same outcome (no nested git, no sample files) — tooling drift — trivial.
- R3: If shanghai build fails due to OZ mcopy, pin highest OZ v5 tag that compiles on shanghai and note it — Global Constraint wins over version pin — minor.
- R4: "lint clean" = `forge lint` reports no high/medium findings and `forge fmt --check` passes; informational/gas notes may be suppressed with inline disable comments only when justified — avoids churn — minor.
- R5: T1 .gitignore adds `.superpowers/` — workspace is scratch — none.
- Ruling (T1 ⚠️): OZ/forge-std as git submodules is acceptable (fresh clone builds with --recurse-submodules; CI uses submodules) — cost if wrong: switch to vendored copy later.
- Ruling (T2 ⚠️): EIP-3009 open nonce + channelId use the RESOLVED authorizedSigner (0 → payer). Go client (Plan 2/4) must resolve before hashing — cost if wrong: client nonce mismatch, caught by interop tests.
- Ruling (T2 ⚠️ lint): reentrancy-no-eth warnings on nonReentrant fns are false positives; allowed per R4 (low).
- Ruling (T3 Important#1, plan-mandated orderId griefing): Escrow namespaces orders by buyer. `orderKey = keccak256(abi.encode(buyer, orderId))`; `createOrder(orderId, merchant, amount, fulfillBy) returns (bytes32 orderKey)`; all other functions + getOrder take `bytes32 orderKey`; add `orderKeyOf(address buyer, bytes32 orderId) pure`; Order struct gains `bytes32 orderId`; events keyed by orderKey, OrderCreated(bytes32 indexed orderKey, address indexed buyer, address indexed merchant, bytes32 orderId, uint128 amount, uint64 fulfillBy). Task 6 vault uses orderKey (confirmOrder/disputeOrder take orderKey; CartPaid emits orderKey too). — Spec requires escrow purchase flow to be reliable; global ids let anyone DoS a signed cart — cost if wrong: interface churn only.
- Ruling (T4 ⚠️a): Tasks 5/6 MUST NOT route session-key-controlled bytes through address(this).call; only executeOwnerOp self-calls. Carry into T5/T6 dispatch.
- Ruling (T4 ⚠️b): no nonReentrant vault function self-calls withdraw; session/commerce fns may be nonReentrant; owner fns reached via executeOwnerOp must not be blocked — carry into T5/T6.
- Ruling (T7): implementer completes factory, fork tests, Deploy.s.sol and a fork dry-run (no --broadcast). Real broadcast needs owner's DEPLOYER_PK → security-sensitive stop: controller asks owner after T7 review.
- Ruling (Final I1): keep the fixed 24h window (starts at first spend after expiry) instead of a true rolling window; fix NatSpec and update spec §6.1 to say so, and document the up-to-2×dailyLimit burst at a window boundary in docs/security notes — "rolling 24h" was my wording in the spec, not an owner decision; a bucketed rolling window adds ~25-50k gas per op and new release-accounting edge cases a week before Plans 2-3 — cost if wrong: weaker headline claim; can be upgraded to hourly buckets later.

## Interop facts for Go (Plan 2/4)
- OwnerOp known-answer vector: chainId 44005, vault 0x000000000000000000000000000000000000fA17, domain AgentVault/1, data = setPaused(true), nonce 1, deadline 2000000000 → digest 0x210d62467f87eb218baad6a4c70d96cc938395588f4da28d7cf8a17af2ef746b (confirmed independently with cast).
- Error name is TaskIsClosed (event TaskClosed). Escrow orders keyed by orderKey = keccak256(abi.encode(buyer, orderId)).
- Relayer must treat VaultExists / isDeployed(owner) as success. Deployments JSON has startBlock (no per-contract blocks map).
- Indexer: setRules now emits Paused when the flag changes; setPaused always emits Paused.

## Deferred minors (per-task reviews)
- Task 1: minor (deferred): test_contractSigner_notSupported should use ERC-1271 stub returning magic value
- Task 1: minor (deferred): negative tests use bare vm.expectRevert() — use specific selectors
- Task 1: minor (deferred): timeWindow test misses validAfter boundary; prank before warp
- Task 1: minor (deferred): .gitignore .env* should allow !.env.example
- Task 2: minor (deferred): authorizedSigner defaulted twice — comment/return resolved signer from _create
- Task 2: minor (deferred): no payer != 0 guard
- Task 2: minor (deferred): third-party topUpWithAuthorization resets closeRequestedAt (doc note)
- Task 2: minor (deferred): test gaps — double withdraw, topUpWithAuthorization wrong nonce/finalized, expectEmit events, requestClose twice
- Task 2: minor (deferred): suppress false-positive reentrancy lint with justified disable comments
- Task 2: minor (deferred): fee-on-transfer case only tested on open; plain topUp no dedicated delta test
- Task 3: minor (deferred): disputeWindow may be 0 — add constructor guard
- Task 3: minor (deferred): Disputed exits rely on immutable arbiter (document liveness)
- Task 3: minor (deferred): tests for release/confirm on Disputed, confirm after window, constructor ZeroAddress
- Task 3: minor (deferred): low lint warnings in tests; final test counts after constructor change
- Task 4: minor (deferred): hashCart/hashSessionOp untested beyond typehash string (T5/T6 independent-digest tests cover)
- Task 4: minor (deferred): no cross-chain replay test
- Task 4: minor (deferred): _spend comment says rolling; actually fixed window from first spend after expiry
- Task 4: minor (deferred): setRules changing paused emits only RulesUpdated (indexer must watch both)
- Task 4: minor (deferred): no invalidateNonce for failed signed ops
- Task 4: minor (deferred): setPayee(0)/constructor zero checks; relayed withdraw + Withdrawn event test; list/suppress lint warnings
- Task 4: minor (deferred): Sigs.sessionOpDigest/cartDigest unused until T5/T6 — T5/T6 must use them (independent-digest tests)
- Task 5: minor (deferred): topUp resets closeRequestedAt (comment); pause test lacks topUpChannel, expiry test only openChannel; fundHot exact-cap boundary; revoke/close re-emit events; shared usedNonce owner/session
- Task 5: minor (deferred): channel cap counts finalized channels (dust griefing bounded by budget)
- Task 6: minor (deferred): expireApproval before TTL reverts BadApprovalStatus (add ApprovalNotExpired)
- Task 6: minor (deferred): orderId collision on approval path holds reservation 24h — precheck escrow order None in payCart
- Task 6: minor (deferred): escrow refunds don't restore task.spent/windowSpent (needs orderKey→taskId) — Plan 3 note
- Task 6: minor (deferred): approve doesn't recheck merchant still allowlisted
- Task 7: minor (deferred): .env.example empty ARBITER= may fail envOr parse — comment it out
- Task 7: minor (deferred): relayer must treat VaultExists/isDeployed as success (Plan 2); NatSpec note
- Task 7: minor (deferred): Deploy.s.sol uint64 DISPUTE_WINDOW narrowing unchecked
- Task 7: minor (deferred): deployments JSON uses startBlock (not blocks map) — Plan 2 consumes startBlock
