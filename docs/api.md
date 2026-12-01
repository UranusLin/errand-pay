# Errand HTTP API

JSON over HTTP. Amounts are **decimal strings** (token units, 6 decimals; at most 40 characters, `0..2^128-1`; nonces up to `2^256-1`). Addresses are 0x hex and checksummed in responses. `bytes32` values are `0x` + 64 hex. Byte strings (`data`, signatures) are `0x` hex.

Configuration: `ERRAND_PUBLIC_ORIGIN` (SIWE domain/URI, CORS and CSRF origin), `ERRAND_SESSION_SECRET` (cookie HMAC), `ERRAND_RELAYER_PK` (required by `errand serve`), `ERRAND_TRUST_PROXY` (default `false`: the client IP is the connection's remote address; when `true` the rightmost `X-Forwarded-For` entry is used, only set it behind a proxy that appends it).

## Conventions

**Errors** are RFC 9457 `application/problem+json`:

```json
{"type":"urn:errand:problem:contract-revert","title":"PayeeNotAllowed","status":422,
 "detail":"the contract rejected the operation: PayeeNotAllowed","errorName":"PayeeNotAllowed",
 "txId":"6f1c...","requestId":"9f2a4c1e5b7d8a03"}
```

`type` is a stable URI per error kind, `title` is the Go error name for known service errors (`ErrBadSigner`, ...) or the decoded revert name. Internal failures return 500 `urn:errand:problem:internal` with only the `requestId` (the cause is in the server log under that id).

| Status | Meaning |
|---|---|
| 400 | malformed input, unknown op, missing `Idempotency-Key`, bad amount, `vault`/`owner` in an owner body, `ErrDeadline*`, `ErrUnknownVault`, `ErrTaskMismatch`, bad signature encoding |
| 401 | no or invalid session cookie; rejected SIWE message |
| 403 | `ErrBadSigner`, `ErrSelectorNotAllowed`, `ErrNestedRelay`, foreign `Origin` on a POST |
| 404 | unknown resource, **another owner's tx**, owner has no indexed vault (single-resource reads) |
| 409 | `ErrVaultNotDeployed`, `ErrIdempotencyConflict` (same key, different payload) |
| 413 | body over 64 KiB |
| 422 | the contract simulation reverted (`errorName` set) |
| 429 | rate limited (`Retry-After` seconds) |

**Owner auth** is a cookie `errand_session` (HttpOnly, SameSite=Lax, Path=`/`, Secure for https origins, 12 h): `base64url(owner|expiry) "." base64url(HMAC-SHA256)`. It is stateless: `POST /v1/auth/logout` clears it in the browser but a copied cookie stays valid until it expires. State-changing owner `POST`s also require the `Origin` header, when present, to equal `ERRAND_PUBLIC_ORIGIN`. CORS allows only that origin, with credentials (`GET, POST, OPTIONS`; headers `Content-Type, Idempotency-Key, Last-Event-ID`).

**The vault is always derived from the session's owner.** A body or `params` that contains `vault` or `owner` on an owner endpoint is rejected with 400.

**Owner without an indexed vault:** single-resource reads (`GET /v1/vault`, `GET /v1/tasks/{taskId}`, `GET /v1/stream`) return 404 `urn:errand:problem:vault-not-found` with a hint to `POST /v1/vault`; list endpoints (`/v1/tasks`, `/v1/approvals`, `/v1/orders`, `/v1/payees`, `/v1/events`) return `200 {"items":[]}`.

**Idempotency:** `POST /v1/vault/ops` requires `Idempotency-Key` (1-128 visible ASCII). Keys are namespaced server-side (by owner; by vault+task for session ops), so different callers never collide. Replaying the same key and payload returns the original relay tx; the same key with a different payload is a 409.

**Relay results** are `{"id","status","txHash"}` with `status` one of `queued|sent|mined|failed|dropped` (`failed` is returned as a 422 problem). Poll `GET /v1/txs/{id}`.

**Rate limits** (in memory, per process): 120 requests/min per client IP across `GET /v1/auth/nonce`, `POST /v1/auth/verify`, `POST /v1/session/ops`; 30 session ops/min per `(vault, taskId)`, checked before any chain call.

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
`204`, clears the cookie.

### POST /v1/vault
Deploys the caller's vault if needed (no body; `{}` is accepted).
```
200 {"vault":"0x...","tx":{"id":"6f1c...","status":"queued","txHash":null}}
200 {"vault":"0x...","tx":null}        // already deployed
```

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
422 problem+json with errorName   // simulation revert
```

### GET /v1/txs/{id}
Only transactions of the caller's vault; anything else (including a malformed id) is the same 404.
```
200 {"id":"6f1c...","status":"mined","txHash":"0x...","kind":"ownerOp:withdraw"}
200 {"id":"6f1c...","status":"failed","txHash":null,"kind":"...","errorName":"PayeeNotAllowed"}
```

### GET /v1/tasks, GET /v1/tasks/{taskId}
```
200 {"items":[{"taskId":"0x..","sessionKey":"0x..","budget":"100","spent":"5","expiry":1893456000,"intentHash":"0x..","status":"active"}]}
```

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

### GET /v1/stream (Server-Sent Events)
Owner auth. Each event:
```
id: 12:1
event: CartPaid
data: {"id":"12:1","block":12,"logIndex":1,"txHash":"0x..","blockTime":"...","address":"0x..","vault":"0x..","name":"CartPaid","payload":{...}}
```
Without `Last-Event-ID` the stream starts live (fetch history from `/v1/events` first). With `Last-Event-ID: <block>:<logIndex>` the server replays stored events after that position, then continues live without gaps or duplicates; if the indexer drops a slow stream it resyncs from the database transparently. A `: keepalive` comment is sent every 15 s.
