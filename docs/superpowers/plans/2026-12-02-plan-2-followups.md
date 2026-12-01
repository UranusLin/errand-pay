# Plan 2 follow-ups and controller rulings

Carried forward from the Plan 2 execution ledger. Final whole-branch review: ready to merge after fixes; fix wave re-reviewed and approved (1a82986..a136bcb). CI green on PR #1.

## Rulings
- R1: compose Postgres publishes host port 55432 (db errand, user errand, password errand); tests read ERRAND_TEST_DATABASE_URL defaulting to it and skip with a clear message when unreachable — avoids clobbering the owner's other DBs — cost if wrong: port change.
- R2: no global tool installs. abigen via `go run github.com/ethereum/go-ethereum/cmd/abigen@<pinned go-ethereum version in go.mod>`; migrations embedded (`embed.FS`) and applied with goose as a library through `errand migrate` and a test helper — reproducible CI — cost: none.
- R3: T3 generates bindings with `--bin` for AgentVault, AgentVaultFactory, Escrow, PaymentChannel, plus test-only bindings (package `core/chain/bindings/testbind`) for MockTUSD8 and R4's contract — T4/T6/T8 need Deploy* — cost: larger generated files.
- R4: T4's revert-after-simulation contract is `contracts/test/mocks/FlipRevert.sol` (owner flips a flag; `poke()` reverts with custom error `Flipped()` when set), bound into testbind. Since T3 precedes T4, T3 creates it.
- R5: Dial's token-domain assertion compares against the on-chain DOMAIN_SEPARATOR of the configured token; tests deploy MockTUSD8 (verify it uses name tUSD8 version 2; if not, the implementer reports instead of weakening the check).
- R6: go.mod `go 1.26` + `toolchain go1.27.4` (spec §6.2 says go 1.26; installed 1.27.4).
- Ruling (T2 NEEDS_CONTEXT): eip712 digest/action functions that take amounts return (common.Hash, error) and reject nil/negative/overflow with sentinel errors; ActionPayCart, Domain.Separator, domain constructors unchanged — plan signatures could not reject bad amounts without panicking; Global Constraints require rejection — cost if wrong: callers in T5/T7 handle one more error. Carry into T5/T7/T8 dispatches.
- Ruling (T4 Critical, vs plan text "then dropped"): a row is terminal only once its nonce is consumed; after MaxResends send a same-nonce cancel (0-value self-transfer) and keep watching all hashes; `dropped` = cancel mined; no new nonces while cancelling; "insufficient funds" is not counted, logs ERROR, row stays sent and recovers when funded — Review Focus #2 "no gap" is the binding requirement — cost if wrong: extra complexity in the sender loop.
- Ruling (T4 Important, plan-mandated idempotency): same key + different payload hash → ErrIdempotencyConflict; same payload → existing row — a payment relay must not report call A's outcome for call B — cost if wrong: clients must generate distinct keys (they should anyway). Carry into T7 (map to HTTP 409).
- Ruling (T7 #1 SSE): cursor read before subscribe; MaxInt32 baseline; index > 2^31-1 → 400; `?after=` on /v1/stream; fake mirrors int32; fix inside api/ only; e2e subtest 11 must pass unchanged.
- Ruling (T7 #2, replaces my (vault,taskId) dispatch instruction): session bucket keyed (vault, taskId, recovered signer), signer recovered locally before charging — a public key must not let third parties throttle a victim's task — cost if wrong: an attacker with many keys gets many buckets, bounded by the per-IP limiter and the global relay cap.
- Ruling (T7 #3): IPv6 keyed by /64; evict instead of deny when the limiter map is full.
- Ruling (T7 #4): recover middleware → 500 problem+json.
- Ruling (T7 #5, spec §6.6 requires rate limits + daily caps on sponsored funds): per-owner buckets on owner POSTs (20/min relay, 60/min prepare) + per-IP; ERRAND_MAX_VAULTS_PER_DAY=200 and ERRAND_MAX_RELAYS_PER_DAY=5000 enforced from DB → 429 — cost if wrong: defaults need tuning for the public demo (Plan 5).
- Ruling (final review, revisit of T7 #5): daily cap counts rows that got a nonce OR are not failed — on-chain reverts spend gas — cost if wrong: caps hit slightly earlier.
- Ruling (F1, correcting my own brief): MaxGas default 6,000,000 applied after the multiplier, ERRAND_MAX_GAS (100k..30M), zero = default (never uncapped) — must admit createVault and a 64-merchant createTask while still bounding abuse — cost if wrong: a legitimate large op is rejected with GasLimitTooHigh until the env var is raised. Fixer resumed to finish (same wave).

## Parked
- Task 7: parked — logout cannot revoke a stateless cookie (plan-mandated) — Ruling: real, deferred (testnet demo; server-side epochs later); stream must still end at cookie expiry (in fix round).

## Before public demo
- Task 7: minor (deferred, PRE-LAUNCH): POST /v1/vault and same-key /v1/vault/ops retries are cap-checked even for existing owners/txs → skip caps when a vault exists / same key
- Task 7: minor (deferred, PRE-LAUNCH): session bucket charged before deadline check → anyone replaying a victim's observed signed op bytes can drain the victim's 30/min bucket; reject expired deadline locally before charging; consider seen-(signer,nonce) skip
- Final-review triage → FIX BEFORE MERGE: CI pins unverified on GitHub (needs push); indexer batch 2000 > Aevum getLogs 1000; docs LRU wording; distinct 429 types. FIX BEFORE PUBLIC DEMO: estimate-error stall; false NonceConsumed; cancel fee ceiling; freeze 0001; SSE stream cap; /healthz limits; caps for existing owners; session bucket before deadline; CountRelayTxs scan; in-flight replays; + new: per-owner/per-IP daily caps, limits on owner GETs, trusted-hops client IP, same-site cookie deployment, live smoke test. Rest BACKLOG/DROP (see review).
- Backlog (fix-wave re-review): separate larger per-IP limit for GET /v1/session/txs/{id} (polling can starve session-op POSTs: ~4 tasks at 2 s poll per IP) — before public demo; second caller's idempotency key not recorded after in-flight dedupe; POST /v1/vault with createVault in flight still cap-checked; BindRelayer counts queued rows as outstanding; indexer treats RPC DeadlineExceeded as cancellation (never halves); sender not asserted equal to signing key; RaiseNextNonce unused; goose migrate not locked vs serve; e2e no longer checks owner visibility of session-op rows on /v1/txs.

## Facts for later plans
- tUSD8 `balanceOf` mapping slot on Aevum = 11 (fork tests fund vaults with `anvil_setStorageAt`).
- Gas (anvil): createVault 3,747,015 (×1.2 = 4,496,418); 64-merchant createTask via executeOwnerOp 1,664,070. `ERRAND_MAX_GAS` default 6,000,000.
- Aevum `eth_getLogs` allows at most 1000 blocks per call; the public RPC answered historical `eth_call` ~3M blocks back on 2026-12-02.
- `tasks.spent` is a gross commitment (never falls on refunds); a task past expiry still reports `open`.
- `relay_txs` rows record `sender`; nonces unique per (sender, nonce); PostgreSQL ≥ 15 required. `0001_init.sql` is frozen.
- Session cookie is `SameSite=Lax`: the dashboard must call the API same-origin (rewrite/proxy).
- Not yet verified on the live node (only on anvil): revert-data format, estimateGas error text, pending-nonce semantics, getLogs address-filter size. Plan 2 Task 8 step 3 (live smoke) is still open.

## Deferred minors (backlog)
- Task 1: minor (deferred): ERRAND_CHAIN_ID=0 accepted silently
- Task 1: minor (deferred): RelayerKey not validated in Load — `serve` (Task 7) must enforce it
- Task 1: minor (deferred): go.yml paths-ignore could leave a required check pending under branch protection
- Task 1: minor (deferred): ERRAND_TEST_DATABASE_URL set in CI but unused until Task 4 — keep the name
- Task 1: minor (deferred): CI pins not yet exercised on GitHub Actions (first push of this branch will show)
- Task 2: minor (deferred): ReceiveWithAuthorization digest in Vectors.t.sol hand-built, not proven against the token (call receiveWithAuthorization with vm.prank(to))
- Task 2: minor (deferred): SessionOp digest + action hashes built by test-local formulas — T8 e2e must execute real session ops on the fork (carry into T8 dispatch)
- Task 2: minor (deferred): no vector for empty Merchants list or high-bit nonce
- Task 2: minor (deferred): eip712.Sign panics on nil key — return an error
- Task 2: minor (deferred): halfN declared after use in vectors_test.go
- Task 3: minor (deferred): TestDial_BadDecimals hits only the call-failed path; dec != 6 and DOMAIN_SEPARATOR mismatch branches untested
- Task 3: minor (deferred): chaintest.StartAnvil port pick race; readiness doesn't assert chain id 44005 or child exit
- Task 3: minor (deferred): chaintest output bytes.Buffer read while exec copier writes (race on failure path under -race)
- Task 3: minor (deferred): deployments missing-key test edits JSON textually (fragile to fixture reorder)
- Task 3: minor (deferred): lefthook bindings exclusion unnecessary (gofumpt already clean on generated files)
- Task 4: minor (deferred): unrecognised estimate error leaves head row queued forever and stalls the queue (cap transient retries per row)
- Task 4: minor (deferred): RPC failure during revert re-derivation recorded permanently as 'reason unavailable' (should retry)
- Task 4: minor (deferred): possible false NonceConsumed on a load-balanced RPC (require two consecutive passes)
- Task 4: minor (deferred): restart test waits on DB status instead of TransactionByHash (theoretical race; 40/40 passes)
- Task 4: minor (deferred): no test calling SignAndMarkSent concurrently
- Task 4: minor (deferred): chain.RegisterErrors is an exported test-only global mutator; could override a production selector
- Task 4: minor (deferred): ChainID RPC per send; NonceAt per sent row per step; resends bump old fees instead of recomputing from base fee
- Task 5: minor (deferred): Action is an open interface — seal it with an unexported method
- Task 5: minor (deferred): OwnerOpNames exported mutable slice — return a copy
- Task 5: minor (deferred): ECDSA-only local recovery rejects contract-wallet owners — HTTP layer (T7) must return a clear error
- Task 5: minor (deferred): badNonce / nilAction tests lack relayer-not-called assertion; no direct test for vault-from-owner binding (sig for B's vault with Owner=A)
- Task 5: minor (deferred): real chainReader adapter untested — T8 e2e must cover (carry into T8 dispatch)
- Task 4: minor (deferred): no fee ceiling on cancel bumps (1.25x per ReceiptTimeout, unbounded)
- Task 4: minor (deferred): a replacement that first hits insufficient funds already counted toward resends
- Task 4: minor (deferred): slow recovery after funding for non-head sent rows (up to one ReceiptTimeout each)
- Task 4: minor (deferred): 0001_init.sql edited in place — fine only while nothing is deployed; freeze before first deploy
- Task 4: minor (deferred): insufficient-funds test uses a 450ms negative-assertion sleep
- Task 6: minor (deferred): batch size resets to full on every success (ramp gradually); ctx-cancel/network errors also halve the batch
- Task 6: minor (deferred): historical eth_call required for refresh (document archive requirement); serial getTask inside open tx on large replays
- Task 6: minor (deferred): Confirmations defaults 0 → reorged tx keeps stale block; `errand serve` uses cfg.Confirmations default 2 (verify in T7 wiring)
- Task 6: minor (deferred): address filter grows with vault count; Run never returns an error (permanent wedge only WARN)
- Task 6: minor (deferred): store.ErrNotFound message says "relay tx" for vault lookups; ListEvents doesn't validate limit; test message prints evs[0] while checking evs[1]; runFollowsHead test uses real timers
- Task 6: minor (deferred): refresh clears curVault so its rules/spent UPDATEs never WARN on 0 rows
- Task 6: minor (deferred): touchTask / rules[v] in-memory marks not undone on savepoint rollback → getTask on a garbage key, silent
- Task 6: minor (deferred): ApprovalResolved uses len(task)/32 as row count (hacky); demoted VaultCreated adds zero address to fresh; snapshot doesn't cover vault-NULL channel rows field by field
- Task 7: minor (deferred): shutdown cancels in-flight requests immediately (no real drain); every SSE subscriber gets all vaults' events, no resync backoff, no per-owner stream cap; /healthz unauthenticated + unlimited (1 RPC + 1 query per hit); no Content-Type enforcement on POSTs; jsonMsg echoes decoder text; no Access-Control-Expose-Headers for Retry-After/X-Request-Id; nonce not bound to browser
- Task 7: minor (deferred): fake Subscribe preloads events (can't detect subscribe-after-replay regression); CSRF test doesn't cover /v1/vault/ops, logout, verify; fake List* skip the mutex
- Task 8: minor (deferred → include in round 1 since cheap): attacker Items asserted empty + case-insensitive leak check; SSE quiescence check missing; wrong-session-key asserts specific error; optional E2E_FORK_BLOCK; weak healthz key-leak grep
- Task 8: minor (deferred): SSE quiescence round-trip does not strictly order against stream delivery
- Task 7: minor (deferred, PRE-LAUNCH): POST /v1/vault and same-key /v1/vault/ops retries are cap-checked even for existing owners/txs → skip caps when a vault exists / same key
- Task 7: minor (deferred, PRE-LAUNCH): session bucket charged before deadline check → anyone replaying a victim's observed signed op bytes can drain the victim's 30/min bucket; reject expired deadline locally before charging; consider seen-(signer,nonce) skip
- Task 7: minor (deferred): bucket-keying test would pass with a wrong-but-deterministic digest (vary nonce or assert recoverSigner == session key)
- Task 7: minor (deferred): CountRelayTxs uses status <> 'failed' → full scan on unauthenticated path; rewrite as status IN (...) to use the index
- Task 7: minor (deferred): panicking request skips access log; panic after SSE headers appends problem JSON; misleading recoverSigner error text; docs say LRU eviction (it's oldest-of-16 sample); dead code in fix_test.go; app clock vs DB now() in dailyCap; session-op replays reach Submit (relayer behaviour untraced)
- Task 8: minor (deferred): hi-bound timer should start at first token spend; refill-race branch reuses Idempotency-Key with a different body; `count` uses outer t in nested subtest; optionally assert CountRelayTxs unchanged across 429
- Product observation (T8): owner-limit and IP-limit 429s share type `rate-limited`, distinguishable only by free-text detail → give them distinct types before the dashboard needs it
- Backlog (from fix wave): advisory-lock connection loss not re-checked; F3 gives up after 1000 dead attempts with an opaque 500.
- Backlog (fix-wave re-review): separate larger per-IP limit for GET /v1/session/txs/{id} (polling can starve session-op POSTs: ~4 tasks at 2 s poll per IP) — before public demo; second caller's idempotency key not recorded after in-flight dedupe; POST /v1/vault with createVault in flight still cap-checked; BindRelayer counts queued rows as outstanding; indexer treats RPC DeadlineExceeded as cancellation (never halves); sender not asserted equal to signing key; RaiseNextNonce unused; goose migrate not locked vs serve; e2e no longer checks owner visibility of session-op rows on /v1/txs.
