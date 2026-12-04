# Errand HTTP API

JSON over HTTP. Amounts are **decimal strings** (token units, 6 decimals; at most 40 characters, `0..2^128-1`; nonces up to `2^256-1`). Addresses are 0x hex and checksummed in responses. `bytes32` values are `0x` + 64 hex. Byte strings (`data`, signatures) are `0x` hex.

Configuration: see the `ERRAND_*` list in the README. The ones that shape this API: `ERRAND_MAX_VAULTS_PER_DAY` (default 200) and `ERRAND_MAX_RELAYS_PER_DAY` (default 5000) cap sponsored transactions, `ERRAND_PUBLIC_ORIGIN` (SIWE domain/URI, CORS and CSRF origin), `ERRAND_SESSION_SECRET` (cookie HMAC), `ERRAND_TRUST_PROXY` (default `false`: the client IP is the connection's remote address; when `true` the rightmost `X-Forwarded-For` entry is used, only set it behind a reverse proxy that is the sole ingress and appends it; the dashboard's Next `/api` rewrite does not, see `docs/demo-runbook.md` §1.1a).

## Conventions

**Errors** are RFC 9457 `application/problem+json`:

```json
{"type":"urn:errand:problem:contract-revert","title":"PayeeNotAllowed","status":422,
 "detail":"the contract rejected the operation: PayeeNotAllowed","errorName":"PayeeNotAllowed",
 "txId":"6f1c...","requestId":"9f2a4c1e5b7d8a03"}
```

`type` is a stable URI per error kind, `title` is the Go error name for known service errors (`ErrBadSigner`, ...) or the decoded revert name.

**Revert reasons:** a `contract-revert` problem has `errorName` set to the decoded error. For a standard `Error(string)` revert (`errorName` `"Error"`, e.g. an ERC-20 `require` message) and for `Panic(uint256)` (`errorName` `"Panic"`) it also carries `reason`, and `detail` reads `the contract rejected the operation: <reason>`:

```json
{"type":"urn:errand:problem:contract-revert","title":"Error","status":422,
 "detail":"the contract rejected the operation: ERC20: transfer amount exceeds balance","errorName":"Error",
 "reason":"ERC20: transfer amount exceeds balance","txId":"6f1c...","requestId":"9f2a4c1e5b7d8a03"}
```

`reason` is the revert string for `Error(string)` and `panic 0x<code>` (hex) for `Panic(uint256)`; it is absent for custom errors (the name says it all) and whenever the cause is not a decoded revert. It is text chosen by the contract: invalid UTF-8, control and format characters are removed and it is capped at 200 characters; display it as plain text, never interpret it. Failed relay txs returned by `GET /v1/txs/{id}` and `GET /v1/session/txs/{id}` carry the same `reason` field. Internal failures return 500 `urn:errand:problem:internal` with only the `requestId` (the cause is in the server log under that id).

| Status | Meaning |
|---|---|
| 400 | malformed input, unknown op, missing `Idempotency-Key`, bad amount, `vault`/`owner` in an owner body, `ErrDeadline*`, `ErrUnknownVault`, `ErrTaskMismatch`, `ErrTooManyMerchants` (`createTask` with more than 64 merchants), bad signature encoding |
| 401 | no or invalid session cookie (including `POST /v1/auth/logout` without one); rejected SIWE message |
| 403 | `ErrBadSigner`, `ErrSelectorNotAllowed`, `ErrNestedRelay`, foreign `Origin` on a POST |
| 404 | unknown resource, **another owner's tx**, owner has no indexed vault (single-resource reads), `ErrTaskNotFound` (session op for a task the vault does not have) |
| 409 | `ErrVaultNotDeployed`, `ErrIdempotencyConflict` (same key, different payload) |
| 413 | body over 64 KiB |
| 422 | the contract simulation reverted (`errorName` set; `reason` for `Error(string)` / `Panic(uint256)`) |
| 429 | rate limited (`Retry-After` seconds); `type` says which limit: `rate-limited-ip`, `rate-limited-owner`, `rate-limited-task`, `daily-vault-cap`, `daily-relay-cap` |
| 503 | `urn:errand:problem:unavailable`: the chain RPC is unreachable (`GET /healthz`) or the request was interrupted (server shutting down, client gone); retry |

**Owner auth** is a cookie `errand_session` (HttpOnly, SameSite=Lax, Path=`/`, Secure for https origins, 12 h): `base64url(owner|expiry) "." base64url(HMAC-SHA256)`. It is stateless: `POST /v1/auth/logout` clears it in the browser but a copied cookie stays valid until it expires. State-changing owner `POST`s also require the `Origin` header, when present, to equal `ERRAND_PUBLIC_ORIGIN`. CORS allows only that origin, with credentials (`GET, POST, OPTIONS`; headers `Content-Type, Idempotency-Key, Last-Event-ID`).

**The vault is always derived from the session's owner.** A body or `params` that contains `vault` or `owner` on an owner endpoint is rejected with 400.

**Owner without an indexed vault:** single-resource reads (`GET /v1/vault`, `GET /v1/tasks/{taskId}`, `GET /v1/stream`) return 404 `urn:errand:problem:vault-not-found` with a hint to `POST /v1/vault`; list endpoints (`/v1/tasks`, `/v1/approvals`, `/v1/orders`, `/v1/payees`, `/v1/events`) return `200 {"items":[]}`.

**Idempotency:** `POST /v1/vault/ops` requires `Idempotency-Key` (1-128 visible ASCII). Keys are namespaced server-side (by owner; by vault+task for session ops), so different callers never collide. Replaying the same key and payload returns the original relay tx; the same key with a different payload is a 409. Independently of keys, a payload identical to one that is still `queued` or `sent` returns that in-flight relay tx instead of a new one (a second broadcast could only revert and burn gas); once it is terminal, the same payload is relayed again as a new tx (and normally fails its simulation, e.g. `NonceUsed`, as a 422).

**Relay results** are `{"id","status","txHash"}` with `status` one of `queued|sent|mined|failed|dropped` (`failed` is returned as a 422 problem). A queued tx can still end `failed` before it is sent: with the contract's error when the call reverts at gas estimation, or with `errorName` `GasLimitTooHigh` when its gas limit (estimate x 1.2) exceeds `ERRAND_MAX_GAS` (default 6,000,000); neither uses a nonce or gas. A `sent` tx stays `sent` until one of its own transactions has a receipt; if the relayer's nonce is used on chain but no receipt is visible yet (receipt indexing lag on the node), it keeps waiting. It ends `failed` with `errorName` `NonceConsumed` only when none of its transactions is known to the node on 5 consecutive checks spanning at least 30 s (another transaction from the relayer account used the nonce). Owners poll `GET /v1/txs/{id}` (cookie); agents poll `GET /v1/session/txs/{id}` (no cookie, session ops only).

**Read lag:** a relay tx reports `mined` as soon as its receipt exists. The read endpoints (`/v1/vault`, `/v1/tasks`, `/v1/approvals`, `/v1/orders`, `/v1/payees`, `/v1/events`, `/v1/stream`) come from the indexer's projection, which trails the head by `ERRAND_CONFIRMATIONS` blocks (default 2) plus up to one `ERRAND_POLL_INTERVAL` (default 2 s). Right after `mined`, poll the read endpoint (or wait for the SSE event) instead of assuming it is already updated.

**Rate limits** (in memory, per process; all decided before any relayer call, and before any chain call except the vault lookup `POST /v1/vault` does before its daily caps; 429 with `Retry-After`; each limit has its own stable problem `type`, so clients can tell them apart without parsing `detail`):
- `urn:errand:problem:rate-limited-ip`: 120 requests/min per client IP (IPv6 clients are keyed by /64) across `GET /v1/auth/nonce`, `POST /v1/auth/verify`, `POST /v1/session/ops`, `GET /v1/session/txs/{id}` and the owner POSTs that reach the relayer (`/v1/vault`, `/v1/vault/ops/prepare`, `/v1/vault/ops`). When the limiter map is full, the least recently touched entry of a sample of 16 (not a true LRU) is evicted, so new clients are never locked out.
- `urn:errand:problem:rate-limited-owner`: per owner, 20/min on `POST /v1/vault` and `POST /v1/vault/ops` (shared), 60/min on `POST /v1/vault/ops/prepare`.
- `urn:errand:problem:rate-limited-task`: 30 session ops/min per `(vault, taskId, signer)`. The signer is recovered locally from the signature (no chain call), so third parties cannot drain a task's budget with junk signed by other keys; an unrecoverable signature is a 400 and charges nothing, and so is an op whose `deadline` has passed (400 `deadline-expired`), so replaying an agent's old signed ops cannot drain its bucket.
- Global daily caps from the database (`relay_txs` created in the last 24 h that spend sponsored gas: every row that got a nonce, including on-chain reverts, plus every row not yet failed; simulation failures are free and not counted): `type: urn:errand:problem:daily-vault-cap` when `createVault` rows reach `ERRAND_MAX_VAULTS_PER_DAY` (checked on `POST /v1/vault` unless the owner's vault already exists), and `urn:errand:problem:daily-relay-cap` when all rows reach `ERRAND_MAX_RELAYS_PER_DAY` (checked on `POST /v1/vault` for an owner without a vault, `POST /v1/vault/ops`, `POST /v1/session/ops`). The caps are soft: concurrent requests can overshoot by the number in flight. `Retry-After` is 3600.

## Endpoints

### GET /healthz
```
200 {"chainId":44005,"head":1234,"indexed":1200,"relayer":"0x00000000000000000000000000000000000000AA"}
```
`indexed` is the indexer cursor (`null` before the first batch); `relayer` is the relayer address, never a key.

### GET /v1/auth/nonce
```
200 {"nonce":"3f9c0a8e5d7b4c21a6e8f0d3b5c7a9e1","expiresAt":"2026-12-02T10:05:00Z"}
```
Single use, valid 5 minutes.

### POST /v1/auth/verify
Sign an EIP-4361 message (personal_sign) whose `domain` is the host of `ERRAND_PUBLIC_ORIGIN`, `uri` is that origin, `chainId` is `ERRAND_CHAIN_ID`, `nonce` is the issued nonce, and that has not expired.
```
POST {"message":"app.example.com wants you to sign in with your Ethereum account:\n0x...\n\nSign in to Errand\n\nURI: https://app.example.com\nVersion: 1\nChain ID: 44005\nNonce: 3f9c...\nIssued At: 2026-12-02T10:00:00Z","signature":"0x..."}
200 {"address":"0xAbC..."}   Set-Cookie: errand_session=...
```
Any rejection (wrong domain/origin/chain, expired or reused nonce, bad signature) is 401.

### POST /v1/auth/logout
`204`, clears the cookie. Requires the session cookie: without one (or with an invalid one) it is 401.

### POST /v1/vault
Deploys the caller's vault if needed (no body; `{}` is accepted).
```
200 {"vault":"0x...","tx":{"id":"6f1c...","status":"queued","txHash":null}}
200 {"vault":"0x...","tx":null}        // already deployed
```
An already deployed vault returns at once and is not subject to the daily caps. If a previous deployment attempt for this owner was `dropped` or `failed`, the call submits a new one; while one is in flight (or mined) it is returned as is.

### GET /v1/vault
```
200 {"vault":"0x...","owner":"0x...","paused":false,"dailyLimit":"100000000","autoApproveThreshold":"10000000",
     "createdBlock":3,"balance":"5000000","remainingToday":"2000000"}
```

### POST /v1/vault/ops/prepare
Builds the owner operation and the EIP-712 typed data to sign (`eth_signTypedData_v4`).
```
POST {"op":"withdraw","params":{"to":"0x...","amount":"42"}}
200 {"typedData":{...},"nonce":"1234...","deadline":"1893456000","data":"0x..."}
```
`params` per op (all required, unknown fields rejected):

| op | params |
|---|---|
| `setRules` | `dailyLimit` (amount), `autoApproveThreshold` (amount), `paused` (bool) |
| `setPayee` | `payee` (address), `allowed` (bool) |
| `setPaused` | `paused` (bool) |
| `withdraw` | `to` (address), `amount` (amount) |
| `createTask` | `taskId` (bytes32), `sessionKey` (address), `budget`, `hotAllowance`, `maxPerPurchase` (amounts), `expiry` (unix seconds, decimal string), `merchants` (array of addresses, up to 64, `[]` for none), `constraintsHash` (bytes32) |
| `revokeTask` | `taskId` (bytes32) |
| `closeTask` | `taskId` (bytes32) |
| `requestCloseChannel` | `channelId` (bytes32) |
| `approve` | `id` (approval id, decimal string) |
| `reject` | `id` (approval id, decimal string) |
| `confirmOrder` | `orderKey` (bytes32) |
| `disputeOrder` | `orderKey` (bytes32) |

An unknown `op` is 400.

### POST /v1/vault/ops
Header `Idempotency-Key` required. Relays the owner-signed operation (`signature` over the typed data returned by prepare; `deadline` may be a decimal string or integer).
```
POST {"data":"0x...","nonce":"1234...","deadline":"1893456000","signature":"0x<65 bytes>"}
200 {"id":"6f1c...","status":"queued","txHash":null}
422 problem+json with errorName (and reason for Error(string)/Panic)   // simulation revert
```

### GET /v1/txs/{id}
Only transactions of the caller's vault; anything else (including a malformed id) is the same 404.
```
200 {"id":"6f1c...","status":"mined","txHash":"0x...","kind":"ownerOp:withdraw"}
200 {"id":"6f1c...","status":"failed","txHash":null,"kind":"...","errorName":"PayeeNotAllowed"}
200 {"id":"6f1c...","status":"failed","txHash":"0x...","kind":"sessionOp:payCart","errorName":"Error","reason":"ERC20: transfer amount exceeds balance"}
```

### GET /v1/tasks, GET /v1/tasks/{taskId}
```
200 {"items":[{"taskId":"0x..","sessionKey":"0x..","budget":"100","spent":"5","expiry":1893456000,"intentHash":"0x..","status":"open"}]}
```
`status` is `open`, `revoked` or `closed`, as recorded on chain: a task past its `expiry` still reports `open` until it is closed or revoked (compare `expiry` with the current time). `spent` is the gross amount committed by the task (paid carts including ones awaiting approval, channel deposits and top-ups, hot funding). It only falls when a pending approval is rejected or expires; it does not fall when an escrow refund or a channel settlement returns money to the vault.

### GET /v1/approvals?status=pending|approved|rejected|expired
```
200 {"items":[{"id":1,"taskId":"0x..","orderId":"0x..","merchant":"0x..","amount":"50","status":"pending","createdAt":1796000000,"expiresAt":1796086400}]}
```
`createdAt` (unix seconds) is the block time of the vault's `ApprovalRequested` event, which is the contract's `createdAt`; `expiresAt` is `createdAt` + the vault's 24 h `APPROVAL_TTL` (after it the approval can no longer be approved and anyone may expire it). Both are left out when the event is not indexed.

### GET /v1/orders
```
200 {"items":[{"orderKey":"0x..","orderId":"0x..","taskId":"0x..","merchant":"0x..","amount":"9","fulfillBy":1893456000,"status":"fulfilled","proofHash":"0x..",
     "fulfilledAt":1893450000,"disputeWindowEndsAt":1893450600}]}
```
`fulfilledAt` (unix seconds) is the block time of the escrow's `OrderFulfilled` event (the escrow's `fulfilledAt`); `disputeWindowEndsAt` is `fulfilledAt` + the escrow's dispute window from the deployments file. Both are left out until the order is fulfilled; they stay on released, disputed or refunded orders that were fulfilled first.

### GET /v1/payees
```
200 {"items":[{"payee":"0x..","allowed":true}]}
```

### GET /v1/events?after=<block>:<logIndex>&limit=100
Committed events of the caller's vault, ascending, strictly after the cursor (`limit` 1-500). `next` is the last returned id.
```
200 {"items":[{"id":"12:1","block":12,"logIndex":1,"txHash":"0x..","blockTime":"2026-12-02T10:00:00Z","address":"0x..","vault":"0x..","name":"CartPaid","payload":{...}}],"next":"12:1"}
```

### POST /v1/session/ops
No cookie: the session key's signature is the authentication (`vaultops` verifies it against the task's on-chain key). Optional idempotency key in the body (`idempotencyKey`) or the `Idempotency-Key` header.
```
POST {"vault":"0x..","taskId":"0x..","nonce":"9","deadline":"1893456000","signature":"0x<65 bytes>",
      "action":{"type":"fundHot","amount":"7"}}
200 {"id":"6f1c...","status":"queued","txHash":null}
429 Retry-After: 4
```
Actions (all fields required, unknown fields rejected):

| `action.type` | fields |
|---|---|
| `openChannel` | `payee` (address), `deposit` (amount), `salt` (bytes32) |
| `topUpChannel` | `channelId` (bytes32), `amount` (amount) |
| `fundHot` | `amount` (amount) |
| `payCart` | `cart` `{taskId, intentHash, orderId (bytes32), merchant (address), amount, itemsHash (bytes32), fulfillBy, expiry (unix seconds)}`, `merchantSig` (65-byte 0x hex) |

### GET /v1/session/txs/{id}
No cookie. The outcome of a session operation, for the agent that submitted it: the random `id` returned by `POST /v1/session/ops` is the capability. Only rows created by `POST /v1/session/ops` (kind `sessionOp:*`) are visible; any other id (an owner operation, unknown, malformed) is the same 404 as `GET /v1/txs/{id}`. Counts against the per-IP limit.
```
200 {"id":"6f1c...","status":"mined","txHash":"0x...","kind":"sessionOp:payCart"}
200 {"id":"6f1c...","status":"failed","txHash":"0x...","kind":"sessionOp:fundHot","errorName":"NonceUsed"}
```

### GET /v1/stream (Server-Sent Events)
Owner auth. Each event:
```
id: 12:1
event: CartPaid
data: {"id":"12:1","block":12,"logIndex":1,"txHash":"0x..","blockTime":"...","address":"0x..","vault":"0x..","name":"CartPaid","payload":{...}}
```
The resume point is the `Last-Event-ID` header or, for a browser `EventSource` (which cannot set it on its first connect), the query `?after=<block>:<logIndex>`; the header wins when both are present. Log indexes above 2^31-1 are rejected with 400 (also on `/v1/events?after=`). With a resume point the server replays stored events after it, then continues live without gaps or duplicates. With neither, the stream starts live: the server reads the index cursor, subscribes, and replays anything committed after the cursor, so history is not replayed. To bridge a snapshot gaplessly, fetch `/v1/events` and open the stream with `?after=<next>` (or with `Last-Event-ID`). If the indexer drops a slow stream it resyncs from the database transparently. A `: keepalive` comment is sent every 15 s. The stream ends when the session cookie expires; reconnect after signing in again.

## Agent

The agent turns a sentence into a task draft, the owner confirms and signs it, and an AI run then books a flight by paying through the owner's vault (the vault enforces the owner's limits on chain). Everything below needs the owner session cookie. POSTs also pass the origin check, the per-IP limit and a per-owner bucket: `POST /v1/agent/tasks` 6 requests/min (each is a paid model call), confirm and cancel 20/min; `owner` and `vault` in any body are rejected (400), the owner is always the session's. Unknown or foreign task ids are the same 404.

When the agent is disabled (`ERRAND_AGENT_ENABLED=false`) or lacks configuration, every `/v1/agent/*` route answers `503 urn:errand:problem:agent-unavailable` whose `detail` names the missing variables (names only, e.g. `ANTHROPIC_API_KEY, ERRAND_AGENT_KEY_SECRET`); the rest of the API is unaffected.

**Status vocabulary** (`status`): `draft`, `awaiting_signature`, `running`, `waiting_approval`, `succeeded`, `failed`, `cancelled`, `expired`. `succeeded`, `failed`, `cancelled` and `expired` are terminal. `displayStatus` equals `status`, except it is `expired` when the task is not terminal and its `expiresAt` has passed (the stored status is unchanged until the runner records it).

`constraints` is the model's unreviewed proposal while `status` is `draft`, and the owner-confirmed value (the one whose keccak256 is the intent's `constraintsHash`) from `awaiting_signature` on.

### POST /v1/agent/tasks
Draft a task. Checks, in order and before any model call: prompt validity, the run caps, then the draft caps. The draft caps count rows created in the last rolling 24 h (every draft is a row): at most `ERRAND_AGENT_DRAFTS_PER_OWNER_DAY` (default 30) per owner and `ERRAND_AGENT_DRAFTS_GLOBAL_DAY` (default 500) overall. The check is not atomic with the insert, so concurrent requests can overshoot by at most what the 6/min bucket lets through. Then asks the model to parse the prompt (1-500 characters). Merchant base URLs are never returned.
```
POST {"prompt":"Fly TPE to NRT on 12/20, budget 300"}
200 {"id":"5b0c...","draft":{"rate":"0.01","constraints":{"kind":"flight","origin":"TPE","destination":"NRT","date":"2026-12-20","cabin":"economy","adults":1,"maxStops":1,"note":""},
     "budgetUsd":"300.00","merchants":[{"name":"Aevum Air","merchant":"0x..","rate":"0.01","allowlisted":true,"rateMismatch":false}],
     "questions":["Assumed: up to 1 stop — change if needed"],"warnings":[]}}
400 validation-failed {"fields":[{"field":"prompt","message":"empty"}]}
429 agent-runs-hourly | agent-runs-daily | agent-drafts-daily | agent-drafts-global  (Retry-After)
```
An assumption the model made (e.g. "Assumed: up to 1 stop — change if needed") is listed in `questions`, for the owner to confirm or change; `warnings` is for problems with the draft. `draft.rate` is the server's demo rate (tUSD8 per USD, from `DEMO_USD_RATE`): the same value `confirm` and `GET /v1/agent/merchants` return as `rate` and the one budgets are converted with. Prefer it over a merchant's advertised `rate`. `draft.budgetUsd` is always in the canonical 2-decimal form (`"300.00"`), or `""` with a question when the sentence gave no usable budget.

### POST /v1/agent/tasks/{id}/confirm
Body is the owner-reviewed form. Returns the intent and the owner operation to sign; sign `prepared.typedData` and post `prepared.data`, `nonce`, `deadline` and the signature to `POST /v1/vault/ops` (same shape as `POST /v1/vault/ops/prepare`). `merchants` is the canonical (sorted) list actually in the intent; `budget` and `maxPerPurchase` are base-unit decimal strings, `expiry` is unix seconds. Confirming again with identical input reuses the same task id and session key (fresh nonce/deadline); different input starts a new intent with a rotated session key.
```
POST {"constraints":{...},"budgetUsd":"300.00","maxPerPurchaseUsd":"200.00","merchants":["0x.."],"expiryMinutes":30,"allowBlockedDemo":false}
200 {"taskId":"0x..","sessionKey":"0x..","intentHash":"0x..","budget":"3000000","maxPerPurchase":"2000000","expiry":1796000000,
     "merchants":["0x.."],"rate":"0.01","prepared":{"typedData":{...},"nonce":"4","deadline":"1796000000","data":"0x.."}}
```
Errors: 400 `validation-failed` (with `fields`); 400 `agent-merchant-not-allowed` (a merchant that is not on the vault allowlist, skippable with `allowBlockedDemo`, or that the directory does not offer; the detail names the addresses); 404 unknown/foreign task; 409 `vault-not-deployed`; 409 `agent-task-status` (only `draft`/`awaiting_signature` can be confirmed, or a concurrent cancel/expiry moved the task while it was confirmed); 409 `agent-intent-expired` (an identical re-confirm after the prepared intent expired); 409 `agent-conflict` (concurrent confirm; retry).

### GET /v1/agent/tasks?limit=20, GET /v1/agent/tasks/{id}
`limit` 1-100. Newest first.
```
200 {"id":"5b0c...","taskId":"0x..","status":"running","displayStatus":"running","prompt":"Fly TPE to NRT...",
     "constraints":{...},"budgetUsd":"300.00","sessionAddress":"0x..","expiresAt":"2026-12-02T13:00:00Z","createdAt":"2026-12-02T12:00:00Z",
     "result":{"bookingReference":"P2CFLI","merchant":"Aevum Air","flight":"ZZ0166 TPE→NRT 2026-12-24 17:48","priceUsd":"104.58","amount":"1045800","orderKey":"0x..","txHash":"0x..","summary":"..."},
     "failure":"...","chainTaskOpen":false,"chainTaskNote":false}
200 {"items":[ ...task views... ]}   (the list)
```
`taskId` and `sessionAddress` are `null` for a draft; `result` only on success, `failure` only on failure/cancel/expiry. The session key itself is never exposed.

`result`: `amount` is the cart amount in tUSD8 **base units** (6 decimals) as a decimal-digit string (`"1045800"` = 1.0458 tUSD8); rows written before 2026-12-04 may hold a decimal (`"1.0458"`). `flight` is the merchant's flight number (which already starts with the carrier code), route and local departure time. `txHash` is the payCart transaction that moved the money; it is **omitted** on the approval path (the money moved in the owner's `approve` transaction, which the agent does not know).

`failure` of a task cancelled by the owner (`cancelled by the owner`) or closed on chain (`the owner closed the task on chain`) while a payment exists is that text plus the payment note: `; a payment is in flight (relay tx <uuid>): check it before paying again`, `; a payment is waiting for approval (approval <n>, relay tx <uuid>). Reject it from the Approvals page to release the reserved budget.` or `; a payment was made (order 0x<64 hex>): check the order`; its last step is then a `cancelled` status step with the structured `payment`. The same note follows `the session key could not be opened; create a new task` (the run could not decrypt its key, e.g. `ERRAND_AGENT_KEY_SECRET` changed).

The detail (not the list) also has `chainTaskOpen` (bool): the indexed on-chain task exists and is still open (not closed or revoked), and `chainTaskNote` (bool): true only when the task has the `chain_task_open` status step described next (it was created on chain after it ended here); a task that ran or failed with an open on-chain task has `chainTaskOpen` true and `chainTaskNote` false. A task cancelled or expired here before its `createTask` landed can still have an open on-chain task: the watcher then appends one `status` step `{"event":"chain_task_open","chainTaskOpen":true,"message":"This task was created on chain after it was cancelled here. Close the task to reclaim its budget."}` (`...after it expired here...` for an expired task) and takes no on-chain action; close the task from the dashboard.

### GET /v1/agent/tasks/{id}/steps?after=<seq>&limit=100
Stored steps after `after` (a non-negative integer below 2^31; default 0), `limit` 1-200. `next` is the last returned `seq` (or `after` when none): pass it as the next `after`.
```
200 {"items":[{"seq":1,"kind":"status","payload":{...},"createdAt":"2026-12-02T12:00:01Z"}],"next":1}
```

### GET /v1/agent/tasks/{id}/stream (Server-Sent Events)
Steps as they are stored. Each event:
```
id: 3
event: tool_call
data: {"seq":3,"kind":"tool_call","payload":{...},"createdAt":"2026-12-02T12:00:03Z"}
```
Resume from the `Last-Event-ID` header or `?after=<seq>` (the header wins): everything newer is sent in order, without gaps or duplicates. The server polls the store once a second, sends a `: keepalive` comment every 15 s and, when the task reaches a terminal status, flushes the remaining steps and sends `event: end` with `data: {"status":"succeeded"}`, then closes. The stream also ends when the session cookie expires. At most 4 open streams per owner (429 `agent-too-many-streams`).

### POST /v1/agent/tasks/{id}/cancel
Stops the run and wipes the session key; it does not touch the chain (close or revoke the on-chain task from the dashboard). A payment already relayed, waiting for approval or paid is not undone: the task's `failure` and last step say so (see the task detail). Idempotent: an already finished task returns its status.
```
200 {"status":"cancelled"}
```

### GET /v1/agent/merchants
The merchants the agent can use, with the caller's allowlist state (60 requests/min per owner). Base URLs are not returned. The directory is read at most every 30 s per process; a merchant whose info call fails is left out of the list.
```
200 {"rate":"0.01","items":[{"name":"Aevum Air","merchant":"0x..","rate":"0.01","allowlisted":true,"rateMismatch":false}]}
```
The top-level `rate` is the server's demo rate (same as `draft.rate` and the confirm response's `rate`); each item's `rate` is what that merchant advertises (`rateMismatch` compares the two).

### GET /v1/agent/orders/{orderKey}
Status of an order of the caller's vault, proxied from its merchant (60 requests/min per owner). The merchant is the one in the indexed order and its URL comes from the server's directory (30 s cache; a merchant whose info call failed keeps its last known URL), never from the request. An unknown, malformed or foreign `orderKey` is a 404; a merchant that is unreachable, slow (5 s) or returns something unusable is a `502 merchant-unavailable` without the upstream text; a merchant that does not know the order yet gives a 404. `failure` is one of the merchant's stable codes or `other`: `no_quote`, `quote_mismatch`, `too_late_to_book`, `booking_failed`, `offer_unavailable`, `price_changed`, `unknown_outcome_refunded`, `unknown_outcome_needs_manual_check`, `deadline_missed`, `unpaid_booking_cancelled`, `unpaid_booking_cancel_pending`, `unpaid_booking_needs_manual_cancel`, `escrow_refunded`, `dispute_refunded`, `escrow_unexpected`, `refund_failed` (final or stuck), and `reconciling`, `rate_limited`, `rebooking`, `checking_order`, `chain_lagging` (transient). The agent's `order_status` tool maps the same codes to its own sentences.
```
200 {"status":"booking","failure":"rebooking","bookingReference":"ABC123","quotedOfferId":"off_..","duffelOfferId":"off_..","rebooked":true}
```
A successful answer is cached for 5 s per order (agent runs and the dashboard share the merchant's per-IP limit); errors are not cached.
Merchant `status` values: `quoted`, `expired`, `funded`, `booking`, `fulfilled`, `disputed`, `released`, `cancelling`, `cancelled`, `refunded`, `stuck`.

### Steps
`kind` is one of the following; payloads are capped at 32 KiB and never contain the session key.

| kind | example payload |
|---|---|
| `status` | `{"event":"run_started","merchants":[{"name":"Aevum Air","address":"0x..","allowlisted":true}]}`; other events: `resumed`, `no_finish`, `chain_task_open` (`chainTaskOpen: true`, `message`; on a cancelled or expired task that never ran, see above), `waiting_approval` (`approvalId`, `message`), `approval_resolved` (`approvalId`, `approved`), `cap` (`message`), and the endings `succeeded`, `failed`, `expired`, `cancelled` (`message`; plus `payment` `{state, orderKey?, relayTxId?, approvalId?, idempotencyKey?}` when a payment exists; an in-flight payment with no relay row yet reads "relay tx pending" in the message) |
| `thought` | `{"turn":3,"text":"Calling pay.","thinkingBlocks":1,"inputTokens":1000,"outputTokens":100,"activeMs":4200,"stopReason":"tool_use"}` |
| `tool_call` | `{"turn":3,"id":"toolu_..","name":"pay","args":{"quoteId":"q_off_a1"}}` (`"invalid":true` when the arguments failed validation) |
| `tool_result` | `{"id":"toolu_..","name":"get_quote","ok":true,"summary":"quote q_off_a1: $105.00 -> 1.05 tUSD8 (demo rate 1:100)","data":{...},"activeMs":4300}`; on error `{"ok":false,"code":"unknown_quote","summary":"..."}`. A `finish` that books is `{"name":"finish","ok":true,"summary":"booked"}`; a call that ended the run otherwise has `code` `run_ended`. Quote verification codes include `bad_fulfil_window`: the cart's expiry is more than 1 h, or its `fulfillBy` more than 24 h, past chain time (or `fulfillBy` is not after the expiry) |
| `payment` | `{"quoteId":"q_off_x1","merchant":"Shady Air","merchantAddress":"0x..","amountBaseUnits":"990000","display":"$99.00 -> 0.99 tUSD8 (demo rate 1:100)","attempt":1,"relayTxId":"..","status":"rejected","blocked":true,"errorName":"NotAllowedPayee","reason":".."}`; `merchant` is the display name, `merchantAddress` and `amountBaseUnits` come from the signed cart (match an approval's `merchant` and `amount` against them); `status` is `submitting` (written before signing; `idempotencyKey`), `submitted`, `unknown` (outcome not known yet; `uncertainAt`, unix ms, when the error came from inside the relayer), `paid` (`orderKey`, `txHash`; no `txHash` after an approval), `needs_approval` (`approvalId`, `approvalCreatedAt`), `declined`, `rejected` or `not_submitted` |
| `error` | `{"code":"model_unavailable","message":"the model could not be reached"}` |

### Agent problem types
| type (`urn:errand:problem:`) | status | meaning |
|---|---|---|
| `agent-unavailable` | 503 | agent disabled or not configured; `detail` names the missing variables |
| `agent-runs-hourly` | 429 | the owner started the maximum number of runs in the last hour (`Retry-After`) |
| `agent-runs-daily` | 429 | the service-wide daily run limit was reached (`Retry-After`) |
| `agent-drafts-daily` | 429 | the owner created the maximum number of drafts in the last 24 h (`Retry-After: 3600`) |
| `agent-drafts-global` | 429 | the service-wide 24 h draft limit was reached (`Retry-After: 3600`) |
| `agent-too-many-streams` | 429 | more than 4 open streams for this owner |
| `validation-failed` | 400 | invalid input; `fields` lists `{field, message}` |
| `agent-merchant-not-allowed` | 400 | a chosen merchant is not on the vault's payee allowlist |
| `agent-task-status` | 409 | the task's status does not allow this (also: changed by a concurrent cancel/expiry during confirm) |
| `agent-intent-expired` | 409 | the prepared intent has expired |
| `agent-conflict` | 409 | the task was changed concurrently |
| `merchant-unavailable` | 502 | the merchant could not be reached or returned an unusable reply |

**Operator note.** A missing `ERRAND_AGENT_KEY_SECRET` or `ANTHROPIC_API_KEY` only disables the agent (one WARN naming the variables; routes answer 503). A secret that is set but malformed (`ERRAND_AGENT_KEY_SECRET` not base64 of 32 bytes) is an operator error and stops `errand serve` at start-up with a message naming the variable.
