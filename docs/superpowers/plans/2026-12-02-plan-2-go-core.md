# Plan 2 — Go core, relayer, indexer and API Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A Go service that lets an owner create a vault and run every owner/session action without holding gas: signature builders that match the contracts byte for byte, a relayer, a Postgres-backed chain indexer, and a REST + SSE API for the dashboard and the agent.

**Architecture:** One Go module at the repo root (`github.com/UranusLin/errand-pay`). `core/` holds chain access, EIP-712 hashing, the relayer and the store; `api/` is a thin HTTP layer over `core/`. The relayer is the only component that sends transactions; it simulates first, then sends EIP-1559 transactions from one hot key with a DB-backed nonce. The indexer polls logs from `startBlock`, discovers vaults through the factory, and writes rows the API reads. Nothing in this plan talks to an LLM or a merchant; Plan 3 builds on the API defined here.

**Tech Stack:** Go (`go 1.26` in go.mod, toolchain 1.27), go-ethereum (client, abi, crypto, abigen bindings), pgx v5 + goose migrations, chi router, `spruceid/siwe-go`, Postgres 17 (docker compose), anvil (fork of Aevum) for integration tests, golangci-lint v2, gofumpt.

**Spec:** `docs/superpowers/specs/2026-11-23-qday-agent-pay-design.md` §6.2 (core, API), §6.5, §6.6. Contract facts: `docs/superpowers/plans/2026-11-23-plan-1-followups.md` ("Interop facts for Go").

**Series:** Plan 1 (done) → **Plan 2 (this)** → Plan 3 Aevum Air + agent runner + dashboard (main demo) → Plan 4 MPP/x402/merchant SDK → Plan 5 Telegram, MCP, store, interop, deploy, video. Priority if time runs short before 12-11 16:00 HKT: Plans 2 and 3 plus deploy/docs/video come first.

## Global Constraints

- Chain 44005, RPC `https://rpc-test.qday.info`, EIP-1559 supported (base fee observed 7 wei on 12-02). EVM shanghai.
- tUSD8 `0x456569838f1d43009A91ebA4263147Afd7233483`, 6 decimals, EIP-712 name `tUSD8` version `2`. No ERC-1271: only EOAs sign.
- Vault EIP-712 domain: name `AgentVault`, version `1`, chainId, verifyingContract = the vault. Channel domain: name `EVM Payment Channel`, version `1`, verifyingContract = PaymentChannel.
- Typehash strings are copied verbatim from `contracts/src/libraries/VaultTypes.sol`. `address[] merchants` hashes as `keccak256` of the concatenated 32-byte padded elements.
- Signatures are 65-byte `r||s||v` with `v ∈ {27,28}`, low-s. No EIP-2098.
- All token amounts are `uint128` base units; in Go use `*big.Int` at the edges and reject negatives and values above `2^128-1`. JSON carries amounts as decimal strings.
- Owner nonces and session nonces are arbitrary unused `uint256` values (the vault keeps `usedNonce[signer][nonce]`). The API generates them as 16 random bytes.
- `VaultExists` / `isDeployed(owner) == true` counts as success when creating a vault.
- Error name is `TaskIsClosed` (the event is `TaskClosed`). Escrow orders are keyed by `orderKey = keccak256(abi.encode(buyerVault, orderId))`.
- `setRules` emits `Paused` only when the flag changes; `setPaused` always emits it. The indexer handles both.
- Deployments file: `contracts/script/deployments/44005.json` with keys `chainId, token, paymentChannel, escrow, factory, startBlock, disputeWindow, arbiter, deployer`.
- Secrets come only from environment variables; never log a private key, a signature's preimage secret, or a full `Authorization` header.
- Clean room: do not read any qday-io payment repository.
- Commits: conventional style, no Claude/AI attribution lines.

## Review Focus

1. **Digest mismatch with the contracts** (wrong field order, `address[]` hashing, `v` as 0/1) → every Go digest must equal the vault's own view (`getOwnerOpDigest`, `cartHashOf`, `intentHashOf`, `getVoucherDigest`) on a fork. Task 2 and Task 8.
2. **Relayer nonce gaps and double sends** (two requests at once, a send that errors after the node accepted it, process restart with a pending tx) → one transaction per nonce, no gap, restart resumes from the DB. Task 4.
3. **Reverts presented as success** (receipt status 0, simulate passes but the tx reverts) → status 0 is terminal `failed` with the decoded custom error name. Task 4.
4. **Indexer gaps and duplicates** (restart mid-range, same block processed twice, RPC returning a partial range) → idempotent upserts keyed by `(txHash, logIndex)`; cursor moves only after the batch commits. Task 6.
5. **API accepting ops for the wrong vault or owner** (owner A relays an op signed for vault B, replayed SIWE message, session op for a task the caller does not own) → the vault address is derived from the authenticated owner, never taken from the body. Task 7.

---

## File Structure

```
go.mod, go.sum
cmd/errand/main.go            # one binary: `errand serve`, `errand migrate`
core/config/config.go         # env → Config
core/chain/                   # client, deployments, bindings, errors
  bindings/                   # abigen output (generated, committed)
core/eip712/                  # typed-data hashing + signing helpers
core/store/                   # pgx pool, queries
  migrations/*.sql            # goose
core/relayer/                 # send pipeline
core/indexer/                 # log polling → store
api/                          # router, auth (SIWE), handlers, SSE hub
testdata/vectors.json         # written by contracts/test/Vectors.t.sol
docker-compose.yml            # postgres for dev/test
.github/workflows/go.yml
```

---

### Task 0: Land Plan 1 and deploy (owner action required)

- [ ] **Step 1:** Merge `feat/plan-1-contracts` into `main` (fast-forward), create the public repo `github.com/UranusLin/errand-pay`, push `main`. *Needs the owner's go-ahead.*
- [ ] **Step 2:** Owner puts `DEPLOYER_PK` (holding ≥ 1 tQDAY) in `contracts/.env`; run `task contracts:deploy`. Expected: `contracts/script/deployments/44005.json` written and three contracts verified on explorer-test.qday.info.
- [ ] **Step 3:** Commit the deployments file.

Tasks 1–7 do not depend on Task 0; Task 8's live smoke test does.

### Task 1: Go module, config and tooling

**Files:** Create `go.mod`, `cmd/errand/main.go`, `core/config/config.go`, `core/config/config_test.go`, `docker-compose.yml`, `.golangci.yml`, `.github/workflows/go.yml`; modify `Taskfile.yml`, `lefthook.yml`, `.gitignore`, `README.md`.

**Interfaces — Produces:**

```go
// core/config
type Config struct {
    RPCURL          string        // ERRAND_RPC_URL, default https://rpc-test.qday.info
    ChainID         uint64        // ERRAND_CHAIN_ID, default 44005
    DeploymentsPath string        // ERRAND_DEPLOYMENTS, default contracts/script/deployments/44005.json
    DatabaseURL     string        // ERRAND_DATABASE_URL (required)
    RelayerKey      string        // ERRAND_RELAYER_PK (required for serve; hex, 0x optional)
    HTTPAddr        string        // ERRAND_HTTP_ADDR, default :8080
    PublicOrigin    string        // ERRAND_PUBLIC_ORIGIN (SIWE domain/URI check), default http://localhost:3000
    SessionSecret   string        // ERRAND_SESSION_SECRET (required, ≥ 32 bytes)
    PollInterval    time.Duration // ERRAND_POLL_INTERVAL, default 2s
    Confirmations   uint64        // ERRAND_CONFIRMATIONS, default 2
}
func Load() (Config, error) // error lists every missing/invalid variable at once
```

- [ ] **Step 1:** Write `config_test.go`: `TestLoad_defaults` (only required vars set → defaults above), `TestLoad_reportsAllMissing` (no env → error text contains `ERRAND_DATABASE_URL` and `ERRAND_SESSION_SECRET`), `TestLoad_rejectsShortSecret`.
- [ ] **Step 2:** `go test ./core/config/` → FAIL (package missing).
- [ ] **Step 3:** Implement `Load`. `cmd/errand` parses the subcommand and prints usage for unknown ones.
- [ ] **Step 4:** Taskfile targets: `go:build`, `go:test` (`go test ./...`), `go:lint` (`golangci-lint run` + `gofumpt -l .` must print nothing), `db:up` / `db:down` (compose), `go:bindings` (Task 3). lefthook: run `gofumpt -l` on staged `*.go`. CI job `go.yml`: Postgres service container, lint, `go test ./...`.
- [ ] **Step 5:** `task go:test && task go:lint` → PASS. Commit `chore(go): module skeleton, config and tooling`.

### Task 2: EIP-712 hashing and signing (`core/eip712`)

**Files:** Create `core/eip712/{domain.go,vault.go,channel.go,eip3009.go,sign.go}` + tests; create `contracts/test/Vectors.t.sol`; create `testdata/vectors.json` (generated, committed).

**Interfaces — Produces:**

```go
type Domain struct{ Name, Version string; ChainID uint64; VerifyingContract common.Address }
func (d Domain) Separator() common.Hash
func VaultDomain(chainID uint64, vault common.Address) Domain          // AgentVault / 1
func ChannelDomain(chainID uint64, channel common.Address) Domain      // EVM Payment Channel / 1
func TokenDomain(chainID uint64, token common.Address) Domain          // tUSD8 / 2

type Intent struct {
    TaskID common.Hash; SessionKey common.Address; Budget, HotAllowance *big.Int
    Expiry uint64; Merchants []common.Address; MaxPerPurchase *big.Int; ConstraintsHash common.Hash
}
type Cart struct {
    TaskID, IntentHash, OrderID common.Hash; Merchant common.Address; Amount *big.Int
    ItemsHash common.Hash; FulfillBy, Expiry uint64
}
func IntentStructHash(i Intent) common.Hash                    // == vault.intentHashOf(intent)
func CartDigest(d Domain, c Cart) common.Hash                  // == vault.cartHashOf(cart)
func OwnerOpDigest(d Domain, data []byte, nonce *big.Int, deadline uint64) common.Hash
func SessionOpDigest(d Domain, taskID, actionHash common.Hash, nonce *big.Int, deadline uint64) common.Hash
func VoucherDigest(d Domain, channelID common.Hash, cumulative *big.Int) common.Hash
func TransferAuthDigest(d Domain, from, to common.Address, value *big.Int, validAfter, validBefore uint64, nonce common.Hash) common.Hash
func ReceiveAuthDigest(...same args...) common.Hash

// Action hashes, mirroring the NatSpec in AgentVault.sol
func ActionOpenChannel(payee common.Address, deposit *big.Int, salt common.Hash) common.Hash
func ActionTopUpChannel(channelID common.Hash, amount *big.Int) common.Hash
func ActionFundHot(amount *big.Int) common.Hash
func ActionPayCart(cartDigest common.Hash) common.Hash

func Sign(digest common.Hash, key *ecdsa.PrivateKey) ([]byte, error) // 65 bytes, v=27/28, low-s
func Recover(digest common.Hash, sig []byte) (common.Address, error)  // rejects len≠65, v∉{27,28}, high-s
```

- [ ] **Step 1: Vectors from Solidity.** Add `contracts/test/Vectors.t.sol` with one test `test_writeVectors` that, for fixed inputs (chainId 44005 via `vm.chainId`, vault deployed at a fixed address with `vm.etch`/`deployCodeTo` `0x000000000000000000000000000000000000fA17`, a PaymentChannel at `0x…C4A7`, fixed keys `0xA11CE`, `0xB0B`), computes with the contracts' own views and writes `../testdata/vectors.json`: `ownerOp{data,nonce,deadline,digest}`, `intent{...,structHash}`, `cart{...,digest}`, `sessionOp{taskId,actionHash,nonce,deadline,digest}`, `actions{openChannel,topUpChannel,fundHot,payCart}`, `voucher{channelId,cumulative,digest}`, `transferAuth{...,digest}`, `sig{digest,pk,signature}`. Include the known vector: `setPaused(true)`, nonce 1, deadline 2000000000 → `0x210d62467f87eb218baad6a4c70d96cc938395588f4da28d7cf8a17af2ef746b`. Read each action-hash formula from the function body in `AgentVault.sol` (not from memory); for `fundHot` the NatSpec above the function is the source.
- [ ] **Step 2:** `cd contracts && forge test --match-test test_writeVectors` → PASS, file written (needs `fs_permissions` write on `../testdata` in `foundry.toml`).
- [ ] **Step 3:** Write `vectors_test.go`: one subtest per vector asserting the Go function equals the JSON value; `TestOwnerOpDigest_knownAnswer` hard-codes the `0x210d…746b` vector; `TestSign_roundTrip`; `TestRecover_rejects` (64-byte sig, `v=0`, high-s, v=29).
- [ ] **Step 4:** `go test ./core/eip712/` → FAIL. Implement with `crypto.Keccak256` and manual ABI word encoding (no `apitypes`, so field order is explicit). → PASS.
- [ ] **Step 5:** Commit `feat(core): EIP-712 digests and signing with Solidity-generated vectors`.

### Task 3: Chain client, bindings and error decoding (`core/chain`)

**Files:** Create `core/chain/{client.go,deployments.go,errors.go,bindings/*.go}` + tests; Taskfile `go:bindings`.

**Interfaces — Produces:**

```go
type Deployments struct {
    ChainID uint64; Token, PaymentChannel, Escrow, Factory common.Address; StartBlock, DisputeWindow uint64
}
func LoadDeployments(path string) (Deployments, error)

type Client struct { Eth *ethclient.Client; Dep Deployments; Vaults *bindings.AgentVaultFactory; Escrow *bindings.Escrow; Channel *bindings.PaymentChannel; Token *bindings.IERC20Metadata }
func Dial(ctx context.Context, cfg config.Config) (*Client, error)
// Dial fails unless: eth_chainId == cfg.ChainID == Dep.ChainID; code exists at all four addresses;
// token.decimals() == 6; token DOMAIN_SEPARATOR() == eip712.TokenDomain(...).Separator();
// factory.token/channel/escrow getters (if present) match Dep.
func (c *Client) Vault(addr common.Address) (*bindings.AgentVault, error)
func (c *Client) VaultOf(ctx context.Context, owner common.Address) (addr common.Address, deployed bool, err error)

type RevertError struct{ Name string; Args []any; Raw []byte } // Name "" when unknown
func DecodeRevert(data []byte) *RevertError // custom errors of all four contracts + Error(string) + Panic(uint256)
```

- [ ] **Step 1:** `task go:bindings`: `forge build`, then `abigen --abi` (extract `.abi` with `jq`) for AgentVault, AgentVaultFactory, Escrow, PaymentChannel, and a minimal ERC-20 metadata ABI, into `core/chain/bindings` (package `bindings`). Commit generated files; CI checks `git diff --exit-code` after regenerating.
- [ ] **Step 2:** Tests: `TestLoadDeployments` (fixture JSON, missing key → error naming the key); `TestDecodeRevert` table: selector of `NotAllowedPayee()` → Name `NotAllowedPayee`; `TaskIsClosed`; `Error("x")`; `Panic(0x11)`; 3 random bytes → Name "".
- [ ] **Step 3:** Implement; `DecodeRevert` builds its selector table from the bindings' parsed ABIs at init.
- [ ] **Step 4:** `go test ./core/chain/` → PASS. Commit `feat(core): chain client, bindings and revert decoding`.

### Task 4: Store and relayer (`core/store`, `core/relayer`)

**Files:** Create `core/store/{store.go,migrations/0001_init.sql,relay.go}`, `core/relayer/{relayer.go,relayer_test.go}`.

**Schema (0001):** `relay_txs(id uuid pk, kind text, vault bytea, to_addr bytea, data bytea, nonce bigint unique null, tx_hash bytea null, status text check in ('queued','sent','mined','failed','dropped'), error_name text, error_detail text, gas_used bigint, block_number bigint, idempotency_key text unique, created_at, updated_at)`, `relayer_state(id int pk check (id=1), next_nonce bigint)`. Later tasks add tables to the same migration set (0002, 0003).

**Interfaces — Produces:**

```go
type Request struct{ Kind string; Vault, To common.Address; Data []byte; IdempotencyKey string }
type Result  struct{ ID uuid.UUID; Status string; TxHash common.Hash; ErrorName, ErrorDetail string; BlockNumber uint64 }

func New(c *chain.Client, s *store.Store, key *ecdsa.PrivateKey, opts Options) *Relayer
func (r *Relayer) Submit(ctx context.Context, req Request) (Result, error) // simulate → enqueue; returns status queued|failed
func (r *Relayer) Wait(ctx context.Context, id uuid.UUID) (Result, error)   // blocks until mined|failed|dropped
func (r *Relayer) Run(ctx context.Context) error                            // single sender loop
func (r *Relayer) Address() common.Address
```

Behaviour that the signature does not decide:
- `Submit` runs `eth_call` from the relayer address first; a revert returns `Result{Status:"failed", ErrorName: decoded}` and stores no nonce. A repeated `IdempotencyKey` returns the existing row.
- One goroutine sends: takes the oldest `queued` row, assigns `next_nonce` in the same DB transaction, estimates gas ×1.2, fee = `2×baseFee + tip` with tip from `eth_maxPriorityFeePerGas` (floor 1 gwei), signs type-2, sends. "already known"/"nonce too low" after a send error → look the hash up before deciding.
- Receipt status 0 → `failed` with the revert re-derived by `eth_call` at that block. No receipt after `opts.ReceiptTimeout` (default 90 s) → resend the same nonce with fees ×1.25, at most 3 times, then `dropped` and alert in logs.
- On start: `next_nonce = max(db, pending nonce from node)`; rows in `sent` are re-watched.

- [ ] **Step 1:** Tests against anvil (`anvil --chain-id 44005`, started by the test via `exec`, skipped with a clear message if `anvil` is absent) and the compose Postgres: `TestSubmit_simulationRevert_noNonceUsed`, `TestSubmit_idempotent`, `TestRun_concurrentSubmitsUseConsecutiveNonces` (20 parallel submits → 20 mined, nonces contiguous), `TestRun_revertedTxIsFailedWithName` (call a tiny test contract deployed in the test that reverts only when a storage flag flips after simulation), `TestRun_restartResumesSentRow`.
- [ ] **Step 2:** → FAIL. Implement. → PASS.
- [ ] **Step 3:** Commit `feat(core): Postgres store and transaction relayer`.

### Task 5: Vault operations service (`core/vaultops`)

**Files:** Create `core/vaultops/{ops.go,ops_test.go}`.

**Interfaces — Consumes:** `eip712`, `chain`, `relayer`. **Produces:**

```go
type OwnerOpRequest   struct{ Owner common.Address; Data []byte; Nonce *big.Int; Deadline uint64; Signature []byte }
type SessionOpRequest struct{ Vault common.Address; TaskID common.Hash; Nonce *big.Int; Deadline uint64; Signature []byte; Action Action }
type Action interface{ Hash() common.Hash; Calldata(auth bindings.AgentVaultSessionAuth) ([]byte, error) }
// concrete: OpenChannel{Payee,Deposit,Salt}, TopUpChannel{ChannelID,Amount}, FundHot{Amount}, PayCart{Cart,MerchantSig}

func (s *Service) EnsureVault(ctx, owner) (vault common.Address, res relayer.Result, err error)
func (s *Service) PrepareOwnerOp(ctx, owner, data []byte) (typedData json.RawMessage, nonce *big.Int, deadline uint64, err error) // EIP-712 JSON for eth_signTypedData_v4
func (s *Service) RelayOwnerOp(ctx, req OwnerOpRequest) (relayer.Result, error)
func (s *Service) RelaySessionOp(ctx, req SessionOpRequest) (relayer.Result, error)
// calldata builders for the dashboard: SetRules, SetPayee, SetPaused, Withdraw, CreateTask(Intent), RevokeTask, CloseTask, Approve, Reject, ConfirmOrder, DisputeOrder
```

Rules: `RelayOwnerOp` recovers the signer locally and rejects unless it equals `Owner` before spending a simulation; rejects `Data` whose selector is not in the allow-list above (so the relayer cannot be used as a generic gas sponsor) or is `executeOwnerOp`; deadline must be ≤ now + 1 h. `RelaySessionOp` reads the task's session key from the vault and checks the signature locally the same way. `EnsureVault` returns success when `isDeployed` is already true.

- [ ] **Step 1:** Unit tests with a fake relayer: `TestRelayOwnerOp_wrongSigner`, `_selectorNotAllowed`, `_nestedRelayRejected`, `_deadlineTooFar`; `TestPrepareOwnerOp_typedDataDigestMatches` (hash the returned JSON with `apitypes` in the test only and compare to `OwnerOpDigest`); `TestActionHashes_matchVectors`.
- [ ] **Step 2:** → FAIL. Implement. → PASS. Commit `feat(core): vault operation service`.

### Task 6: Indexer (`core/indexer`)

**Files:** Create `core/store/migrations/0002_index.sql`, `core/store/index.go`, `core/indexer/{indexer.go,decode.go,indexer_test.go}`.

**Schema (0002):** `cursor(id int pk check(id=1), block bigint)`; `events(tx_hash bytea, log_index int, block bigint, block_time timestamptz, address bytea, vault bytea null, name text, payload jsonb, primary key(tx_hash, log_index))`; projections updated in the same transaction: `vaults(address pk, owner unique, daily_limit numeric, auto_approve_threshold numeric, paused bool, created_block)`, `payees(vault, payee, allowed, pk(vault,payee))`, `tasks(vault, task_id, session_key, budget, spent, expiry, intent_hash, status text in ('open','revoked','closed'), pk(vault,task_id))`, `approvals(vault, id, task_id, order_id, merchant, amount, status smallint, pk(vault,id))`, `orders(order_key pk, buyer, merchant, order_id, amount, fulfill_by, status text in ('created','fulfilled','released','disputed','refunded'), proof_hash)`, `channels(channel_id pk, vault null, task_id null, payer, payee, deposit, settled, close_requested_at, finalized bool)`.

**Interfaces — Produces:**

```go
func New(c *chain.Client, s *store.Store, opts Options) *Indexer // Options{Confirmations, PollInterval, BatchSize=2000}
func (i *Indexer) Run(ctx context.Context) error
func (i *Indexer) Subscribe() (<-chan store.Event, func()) // fan-out of committed events, used by SSE
```

Behaviour: range = `(cursor, head − Confirmations]` in batches; one `eth_getLogs` with addresses = factory, escrow, channel + all known vaults (re-query the same range once when a `VaultCreated` appears in it, so the new vault's own first logs are not missed); decode by topic0 from the bindings' ABIs; unknown topics are stored with `name='unknown'`; batch + projections + cursor commit in one DB transaction; a batch that errors is retried with half the size. `tasks.spent` and vault rules are refreshed by calling `getTask` / `rules()` at the batch's last block rather than re-deriving them from events.

- [ ] **Step 1:** Tests on anvil fork-less with the contracts deployed by the test using the bindings' `Deploy*` functions and the repo's `MockTUSD8` artifact: `TestIndexer_vaultLifecycle` (create vault → setRules → createTask → payCart over threshold → approve → markFulfilled → release; assert each projection row), `TestIndexer_idempotentReplay` (reset cursor to 0, rerun, row counts unchanged), `TestIndexer_discoversVaultInSameBatch`, `TestIndexer_pausedViaSetRules`.
- [ ] **Step 2:** → FAIL. Implement. → PASS. Commit `feat(core): chain indexer with projections`.

### Task 7: HTTP API (`api/`)

**Files:** Create `api/{router.go,auth.go,handlers_vault.go,handlers_ops.go,handlers_read.go,sse.go,errors.go}` + tests; `core/store/migrations/0003_auth.sql` (`siwe_nonces(nonce pk, expires_at, used_at)`).

**Endpoints (JSON; amounts as decimal strings; addresses checksummed; errors as RFC 9457 `application/problem+json` with `type`, `title`, `status`, `detail`, and `errorName` for contract reverts):**

| Method + path | Auth | Purpose |
|---|---|---|
| `GET /healthz` | – | `{chainId, head, indexed, relayer}` |
| `GET /v1/auth/nonce` | – | SIWE nonce (5 min TTL, single use) |
| `POST /v1/auth/verify` `{message, signature}` | – | checks domain/URI = `PublicOrigin`, chainId, nonce; sets `errand_session` cookie (HMAC-signed, HttpOnly, SameSite=Lax, 12 h) |
| `POST /v1/auth/logout` | owner | |
| `POST /v1/vault` | owner | `EnsureVault` → `{vault, tx}` |
| `GET /v1/vault` | owner | vault row + token balance + `remainingToday` |
| `POST /v1/vault/ops/prepare` `{op, params}` | owner | → `{typedData, nonce, deadline, data}`; `op` ∈ the allow-list names of Task 5 |
| `POST /v1/vault/ops` `{data, nonce, deadline, signature}` + `Idempotency-Key` | owner | `RelayOwnerOp` → `{id, status, txHash}` |
| `GET /v1/txs/{id}` | owner | relay tx status (only the caller's vault) |
| `GET /v1/tasks`, `/v1/tasks/{taskId}`, `/v1/approvals?status=`, `/v1/orders`, `/v1/payees`, `/v1/events?after=` | owner | projections for the caller's vault |
| `POST /v1/session/ops` `{vault, taskId, nonce, deadline, signature, action}` | signature | `RelaySessionOp`; rate-limited per session key (token bucket 30/min) |
| `GET /v1/stream` | owner | SSE of committed events for the caller's vault; `Last-Event-ID` = `block:logIndex` resumes from `events` |

- [ ] **Step 1:** Handler tests with `httptest` and fakes for `vaultops`/store: `TestAuth_fullFlow`, `TestAuth_nonceSingleUse`, `TestAuth_wrongDomainRejected`, `TestOps_requireSession`, `TestOps_vaultDerivedFromSession` (body tries another vault → ignored/400), `TestTxs_otherOwners404`, `TestSessionOps_rateLimited`, `TestProblemJSON_revertCarriesErrorName`, `TestStream_resumesFromLastEventID`, `TestAmounts_rejectNegativeAndOverflow`.
- [ ] **Step 2:** → FAIL. Implement (`chi`, CORS limited to `PublicOrigin` with credentials, request body cap 64 KiB, server timeouts set, graceful shutdown wired in `errand serve` together with `relayer.Run` and `indexer.Run` under one errgroup). → PASS.
- [ ] **Step 3:** Write `docs/api.md` from the table with one request/response example per endpoint.
- [ ] **Step 4:** Commit `feat(api): owner and session endpoints with SIWE and SSE`.

### Task 8: End-to-end test on an Aevum fork, and live smoke test

**Files:** Create `e2e/e2e_test.go` (build tag `e2e`), `Taskfile.yml` target `go:e2e`.

- [ ] **Step 1:** Test starts `anvil --fork-url https://rpc-test.qday.info --chain-id 44005`, deploys the three contracts with the bindings against the real tUSD8, funds a fresh owner's vault by setting the token balance with `anvil_setStorageAt` (find the balance slot by probing slots 0–20 and asserting `balanceOf` afterwards), then drives the real `api` router in-process:
  1. SIWE login as owner → `POST /v1/vault` → vault deployed.
  2. prepare+sign+relay `setRules(dailyLimit=100e6, threshold=5e6)` and `setPayee(merchant,true)`.
  3. `createTask` with a generated session key, budget 20e6, one merchant.
  4. session op `payCart` for 3e6 (merchant-signed cart) → auto-funded; order row `created`.
  5. `payCart` for 8e6 → approval row pending; owner relays `approve` → order `created`.
  6. `payCart` to a non-allowlisted merchant → problem+json with `errorName":"NotAllowedPayee"`.
  7. For every digest used above, assert Go == `getOwnerOpDigest` / `cartHashOf` / `intentHashOf` on the fork.
  8. SSE client received `TaskCreated`, `CartPaid`, `ApprovalRequested`, `ApprovalResolved` in order.
- [ ] **Step 2:** `task go:e2e` → PASS.
- [ ] **Step 3 (after Task 0):** Run `errand serve` against live 44005 with a funded relayer key; repeat steps 1–3 by `curl` + `cast wallet sign` with a throwaway owner; record tx hashes in `docs/smoke-2026-12.md`. Needs: relayer key with tQDAY, a few tUSD8.
- [ ] **Step 4:** Commit `test(e2e): fork end-to-end flow and live smoke notes`.

---

## Owner inputs needed

| Item | Needed by |
|---|---|
| Go-ahead to merge Plan 1, create the public repo and push | Task 0 |
| `DEPLOYER_PK` with ≥ 1 tQDAY (in `contracts/.env`, never pasted in chat) | Task 0 |
| Relayer key with tQDAY (can be the deployer) and ≥ 5 tUSD8 for the smoke test | Task 8 step 3 |
| For Plan 3: Claude API key, Duffel test token, hosting choice | Plan 3 |
