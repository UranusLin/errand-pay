# Errand HTTP API

JSON over HTTP. Amounts are **decimal strings** (token units, 6 decimals; at most 40 characters, `0..2^128-1`; nonces up to `2^256-1`). Addresses are 0x hex and checksummed in responses. `bytes32` values are `0x` + 64 hex. Byte strings (`data`, signatures) are `0x` hex.

Configuration: see the `ERRAND_*` list in the README. The ones that shape this API: `ERRAND_MAX_VAULTS_PER_DAY` (default 200) and `ERRAND_MAX_RELAYS_PER_DAY` (default 5000) cap sponsored transactions, `ERRAND_PUBLIC_ORIGIN` (SIWE domain/URI, CORS and CSRF origin), `ERRAND_SESSION_SECRET` (cookie HMAC), `ERRAND_TRUST_PROXY` (default `false`: the client IP is the connection's remote address; when `true` the rightmost `X-Forwarded-For` entry is used, only set it behind a proxy that appends it).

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
200 {"items":[{"id":1,"taskId":"0x..","orderId":"0x..","merchant":"0x..","amount":"50","status":"pending"}]}
```

### GET /v1/orders
```
200 {"items":[{"orderKey":"0x..","orderId":"0x..","taskId":"0x..","merchant":"0x..","amount":"9","fulfillBy":1893456000,"status":"created","proofHash":null}]}
```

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
