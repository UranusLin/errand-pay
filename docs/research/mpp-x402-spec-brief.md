# MPP and x402: implementation brief for QDay Aevum (chainId 44005)

Research date: 2026-11-11. Sources are primary only: IETF datatracker, paymentauth.org (the MPP editor's copies), mpp.dev, docs.stripe.com, developers.cloudflare.com, tips.sh, and the `x402-foundation/x402` repo. Every factual claim has a bracketed source tag (for example **[CORE §5.2]**), and those tags resolve in the [Sources](#sources) list at the end. I also read QDay testnet state directly over RPC; those results are marked **[ONCHAIN]**. Clean room: I did not open any `qday-io` repository.

Pinned revisions:

- **MPP specs:** `tempoxyz/mpp-specs` @ `1fdc30e` (2026-11-09). paymentauth.org renders these drafts, all dated "9 November 2026".
- **x402:** `x402-foundation/x402` @ `d3eb19d` (2026-11-10). `coinbase/x402` is now a development fork that points to the foundation repo **[X402-README]**.
- **mpp-go:** `tempoxyz/mpp-go` @ `279edb6` (2026-11-09), v0.9.0.

---

## 0. TL;DR

- **MPP is chain-agnostic at the core and at the generic `evm` method level. Tempo-specific mechanics live only in the `tempo` method.** The core scheme (`Payment` auth scheme, draft-httpauth-payment) never names a chain **[CORE §1, §6]**. A generic `evm` payment method exists for both `charge` **[EVM-CHARGE]** and `session` **[EVM-SESSION]**, so it covers any EIP-155 chain, including 44005. The Tempo-only pieces are confined to the `tempo` method: the 0x76 tx type, TIP-20, fee tokens, and the TIP-1034 channel precompile at `0x4d5050…` **[TEMPO-CHARGE §3]**, **[TIP-1034]**.
- **In practice, the tooling lags the specs.**
  - The Go SDK `mpp-go` implements only the `tempo` method (charge only, no session) **[MPP-SDK-FEATURES]**, **[MPP-GO-REPO]**.
  - `evm` charge is implemented only in TypeScript (`mppx`) **[MPP-PM-TABLE]**.
  - No SDK in any language implements `evm` session yet, and no reference escrow contract is published for it.
- **Sessions work as on-chain escrow plus off-chain cumulative EIP-712 vouchers** **[EVM-SESSION §7, §11]**.
  - Voucher type: `Voucher(bytes32 channelId,uint128 cumulativeAmount)`.
  - Voucher domain: `{name:"EVM Payment Channel", version:"1", chainId, verifyingContract: escrow}`.
  - The payee settles whenever it wants. The payee closes cooperatively with the final voucher, which refunds the rest to the payer.
  - The payer has a forced-close path: `requestClose`, then a grace period of at least 10 minutes (reference value 15), then `withdraw`.
- **x402 has two versions.**
  - v2 is current: CAIP-2 networks and the `PAYMENT-REQUIRED` / `PAYMENT-SIGNATURE` / `PAYMENT-RESPONSE` headers **[X402-V2]**, **[X402-HTTP]**.
  - v1 is legacy: `X-PAYMENT` / `X-PAYMENT-RESPONSE` and network names like `base-sepolia` **[X402-V1]**.
  - The EVM `exact` scheme uses EIP-3009 by default **[X402-EXACT-EVM]**. Its Go SDK lives at `github.com/x402-foundation/x402/go/v2` (Apache-2.0) **[X402-GO]**.
  - x402's own session scheme, `batch-settlement`, has a canonical contract that requires **Cancun (EIP-1153 transient storage)**. It cannot be deployed on a Shanghai chain without modification **[X402-BATCH-EVM, Reference Implementation]**, **[X402-CONTRACTS-README]**.
- **tUSD8 qualifies on chain.** At `0x4565…3483` it is a FiatToken v2.2-style token. It exposes both the `(v,r,s)` and the `bytes`-signature overloads of `transferWithAuthorization` and `receiveWithAuthorization`, plus `permit` and `authorizationState`. Its EIP-712 domain is `{name:"tUSD8", version:"2", chainId:44005, verifyingContract:0x4565…3483}`, and I checked that against `DOMAIN_SEPARATOR()` **[ONCHAIN]**.
  - It therefore meets both the x402 `exact`/EIP-3009 requirement and the `evm` session `openWithAuthorization` requirement for the bytes overload of `receiveWithAuthorization` **[EVM-SESSION §7.3.2]**.
- **Cleanest path:** build one Go settlement core (an EIP-3009 verifier and relayer plus a session escrow) and expose it through two thin wire adapters:
  - MPP `method="evm"` `charge`/`session`;
  - x402 v2 `exact` on `eip155:44005` (facilitator `/verify`, `/settle`, `/supported`).
  - Write your own Shanghai-compiled escrow that follows draft-evm-session §7. Don't try to port x402 `batch-settlement`.

---

## 1. MPP wire format (core: "Payment" HTTP authentication scheme)

### 1.1 Document status

- **Datatracker:** `draft-httpauth-payment-01` is an active individual Internet-Draft, last updated 2026-09-09 and expiring 2027-03-13. It has no WG stream. Authors: Ryan, Moxey, Meagher (Tempo Labs) and Weinstein, Kaliski (Stripe) **[DT-CORE]**. Its predecessor was `draft-ryan-httpauth-payment` **[DT-RYAN]**.
- **paymentauth.org editor's copy:** it uses the same name (`-01`) but is dated 2026-11-09 and expires 2027-05-13 **[CORE]**. It may differ from the datatracker `-01`. Treat it as the latest text and diff the two before freezing the implementation.
- **The other MPP drafts are not on datatracker.** All the intent, method, transport and discovery drafts (`draft-evm-charge`, `draft-evm-session`, `draft-payment-intent-charge`, `draft-payment-transport-mcp`, `draft-payment-discovery`, `draft-tempo-*`) return HTTP 404 on datatracker. They exist only as editor's copies on paymentauth.org / mpp-specs (checked 2026-11-11).
- **Licensing:** specs in `mpp-specs/specs/` are CC0. Once submitted to the IETF, BCP 78/79 applies. Tooling is MIT or Apache-2.0 **[MPP-SPECS-LICENSE]**.

### 1.2 Challenge (server to client)

The server sends HTTP `402` with one or more `WWW-Authenticate: Payment …` headers **[CORE §5.1]**. ABNF: `challenge = "Payment" [ 1*SP auth-params ]`.

| Param | Req | Semantics |
|---|---|---|
| `id` | REQUIRED | Non-empty. The server must bind it to the challenge params. The client echoes it unchanged **[CORE §5.1.1]** |
| `realm` | REQUIRED | Protection space. ASCII is recommended |
| `method` | REQUIRED | Payment method id, lowercase **[CORE §5.1.1, §6.1]** |
| `intent` | REQUIRED | Registered intent (`charge`, `session`, `subscription`, …) |
| `request` | REQUIRED | base64url (no padding) of **JCS (RFC 8785)**-serialized JSON. The method spec defines the schema **[CORE §5.1.1]** |
| `expires` | OPTIONAL (SHOULD) | RFC 3339 timestamp. Clients MUST NOT submit after it **[CORE §5.1.2]** |
| `digest` | OPTIONAL (SHOULD for bodies) | RFC 9530 Content-Digest of the request body, e.g. `sha-256=:…:`. Binds the challenge to the body **[CORE §5.1.3]** |
| `description` | OPTIONAL | Display only. MUST NOT be used for verification **[CORE §5.1.2, §11.6]** |
| `header` | OPTIONAL | If present it MUST be `Payment-Authorization`. The credential then goes in that header instead of `Authorization` **[CORE §5.1.2, §5.2]** |
| `opaque` | OPTIONAL | base64url JCS JSON, a flat string-to-string map. The client echoes it unchanged **[CORE §5.1.2]** |

- Unknown params MUST be ignored **[CORE §5.1.2]**.
- Multiple challenges mean alternatives. The client picks one **[CORE §7.3]**.
- Size: servers SHOULD keep challenges under 8 KB. Clients MUST accept at least 4 KB. Servers MUST accept credentials of at least 4 KB **[CORE §9.4]**.
- **Challenge binding:** the server MUST bind `id` to realm, method, intent and request, and also to expires, digest, opaque and header when present **[CORE §5.1.2.1]**.
- **Recommended stateless HMAC binding [CORE §5.1.2.1.1]:**
  - `id = base64url(HMAC-SHA256(secret, realm|method|intent|request_b64|expires|digest|opaque_b64))`
  - When `header` is present, its value is inserted before `opaque`.
  - Absent optional slots are empty strings. Absent `header` is omitted entirely.
  - The spec includes test vectors, e.g. secret `test-vector-secret`, input `api.example.com|tempo|charge|eyJhbW91bnQiOiIxMDAwMDAwIn0|||`, giving `X6v1eo7fJ76gAxqY0xN9Jd__4lUyDDYmriryOM-5FO4`. Use these for Go unit tests.
- Secret rotation: keep verifying with the old secret until its challenges expire **[CORE §11.2.2]**.
- **Client preferences:** the optional request header `Accept-Payment: evm/charge, evm/session;q=0.5, */*;q=0.1` uses q-weights. The server SHOULD filter and order its challenges by it **[CORE §7.4]**.

### 1.3 Credential (client to server)

`Authorization: Payment <base64url-nopad(JSON)>`, or `Payment-Authorization: …` when the challenge carried `header` **[CORE §5.2]**. Servers MUST accept the credential only from the field the challenge selected.

```json
{
  "challenge": { "id": "...", "realm": "...", "method": "evm", "intent": "charge",
                 "request": "<same base64url string as on the wire>", "expires": "...",
                 "digest": "...", "opaque": "...", "header": "Payment-Authorization" },
  "source": "did:pkh:eip155:44005:0x...",     // optional; DID recommended
  "payload": { /* method-specific proof */ }
}
```

- `challenge.request` and `challenge.opaque` keep their **original base64url wire strings** **[CORE §5.2]**, **[MPP-CREDENTIALS]**.
- `header` is echoed only if the challenge had it **[CORE §5.2]**.

### 1.4 Receipt

On 2xx, the server SHOULD send `Payment-Receipt: <base64url-nopad(JSON)>` **[CORE §5.3]**.

- Fields: `status` (always `"success"`), `method`, `timestamp` (RFC 3339), `reference` (tx hash, invoice id, …). Methods may add fields.
- Never send a receipt on an error response **[CORE §5.3.1]**.
- The `evm` charge receipt adds `challengeId`, `chainId`, and optionally `externalId` **[EVM-CHARGE §7.6]**.

### 1.5 Status and error codes

- `402` means a payment barrier, including a retryable credential failure. Each 402 carries a fresh challenge. `401` means a non-payment auth failure. `403` means the payment was fine but policy denies access, or (in mppx/Tempo) a consumed credential, with no new challenge **[CORE §4.2–4.4]**, **[MPP-PROTOCOL]**.
- Error bodies use RFC 9457 Problem Details with type `https://paymentauth.org/problems/{code}` **[CORE §8.1–8.2]**:

| Code | HTTP |
|---|---|
| `payment-required` | 402 |
| `payment-insufficient` | 402 |
| `payment-expired` | 402 |
| `verification-failed` | 402 |
| `method-unsupported` | 400 |
| `malformed-credential` | 402 |
| `invalid-challenge` | 402 |
| `bad-request` | 400 |
| `invalid-payload` | 402 |
| `internal-payment-error` | 500 |
| `payment-action-required` | 402 |

- `Retry-After` is allowed **[CORE §8.3]**.
- Caching: 402 responses MUST carry `Cache-Control: no-store`. Responses with `Payment-Receipt` MUST carry `private`. If the credential came in `Payment-Authorization`, every response MUST be `private` or `no-store` **[CORE §11.10]**.
- TLS is REQUIRED. Servers MUST NOT log credentials **[CORE §11.2]**.

### 1.6 Replay, idempotency, concurrency and expiry

- Methods MUST give single-use proof semantics **[CORE §11.3]**. Challenge binding prevents modification, not reuse, so a replay store is needed **[MPP-PROTOCOL, Replay protection]**.
- No side effects on unpaid requests. Servers SHOULD accept `Idempotency-Key` on POST/PUT/DELETE and replay the original response **[CORE §11.4]**.
- Concurrent use of the same credential MUST result in at most one settlement and one delivery. Use atomic operations or locks **[CORE §11.5]**.
- Challenge expiry is set by the `expires` param **[CORE §5.1.2]**. The `charge` intent forbids duplicating it inside `request` **[INTENT-CHARGE §5.1.2]**.
- `charge` is atomic: no partial delivery on failure. That includes no streamed first token and no tool invocation **[INTENT-CHARGE §4.4]**.

---

## 2. Intents: `charge`, `session`, `subscription`

The intents registry uses "Specification Required" **[CORE §12.4]**.

| Intent | Spec status | Notes |
|---|---|---|
| `charge` | Generic intent spec `draft-payment-intent-charge-00` **[INTENT-CHARGE]** | Shared fields: `amount` (base units, string), `currency` (required), `recipient`, `description`, `externalId`, `methodDetails` **[INTENT-CHARGE §5.1]** |
| `session` | **No published generic intent spec.** `draft-evm-session` cites `[I-D.payment-intent-session]`, but `https://paymentauth.org/draft-payment-intent-session-00.txt` returns 404 and `specs/intents/` contains only charge and subscription. Per mpp-specs CONTRIBUTING, an intent stays "experimental", defined inside method specs, until 2+ methods adopt it **[MPP-SPECS-CONTRIB]** | Semantics come from the method specs: `draft-tempo-session-00` **[TEMPO-SESSION]** and `draft-evm-session-00` **[EVM-SESSION]** |
| `subscription` | `draft-payment-intent-subscription-00` | Recurring fixed payment. Methods: tempo, stripe, solana **[MPP-INTENTS]** |

### 2.1 `evm` session in detail (draft-evm-session-00, Informational, by OKG authors)

**Model.** The payer deposits ERC-20 into an escrow contract that the payee identifies **[EVM-SESSION §1, §7]**.

- Channel state: `payer`, `payee`, `token`, `authorizedSigner`, `deposit` (uint128), `settled` (uint128), `closeRequestedAt` (uint64), and a sticky `finalized` flag **[§7.1]**.
- Channel id: `keccak256(abi.encode(payer, payee, token, salt, authorizedSigner, address(this), block.chainid))` **[§7.1]**.
- Channels never expire **[§7.2]**.
- Finalized records MUST never be deleted, so the same channel id can never be re-opened and old vouchers can't be replayed **[§7.3.1, §15.2]**.

**Mandatory contract core [§7.3]:**

```
open(payee, token, uint128 deposit, bytes32 salt, authorizedSigner) -> channelId   // payer = msg.sender, needs approve
settle(channelId, uint128 cumulativeAmount, bytes sig)    // payee only; requires settled < cum <= deposit
topUp(channelId, uint128 additionalDeposit)                // payer only; resets closeRequestedAt
close(channelId, uint128 cumulativeAmount, bytes sig)      // payee only; settles delta, refunds rest, finalizes
requestClose(channelId)                                    // payer only; starts grace period
withdraw(channelId)                                        // payer only; after grace; pays deposit-settled
```

**Optional "Relayed/Gasless" profile [§7.3.2–7.3.7, §9.4].** These let the server pay gas.

- `openWithAuthorization` and `topUpWithAuthorization` use EIP-3009, but **MUST call `receiveWithAuthorization` (not `transfer…`)**. The spec targets the **USDC v2.2 `bytes` signature overload**. Tokens that expose only `(v,r,s)` are "NOT supported" **[§7.3.2]**.
- The EIP-3009 nonce is not random. It MUST be derived and re-checked on chain **[§7.3.2, §15.13]**:
  - open: `keccak256(abi.encode(from, payee, token, salt, authorizedSigner))`
  - topUp: `keccak256(abi.encode(channelId, additionalDeposit, from, topUpSalt))`
- `openWithPermit2` and `topUpWithPermit2` take a witness. `settleWithAuthorization` and `closeWithAuthorization` are payee-signed and relayed. Their types are `SettleAuthorization(bytes32 channelId,uint128 cumulativeAmount,uint256 nonce,uint256 deadline)` and the analogous `CloseAuthorization`. They share an unordered-nonce used-set **[§9.4.2]**.

**Voucher [§11]:**

```
EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)
  name="EVM Payment Channel", version="1", chainId=<44005>, verifyingContract=<escrow>
Voucher(bytes32 channelId,uint128 cumulativeAmount)
signature = 65 bytes r||s||v (v ∈ {27,28}); MUST NOT produce EIP-2098 compact; low-s enforced on-chain
```

- Amounts are cumulative. There is no voucher nonce and no expiry: monotonic `cumulativeAmount` is the replay guard **[§11.4, §15.1, §15.11]**.
- The domain name is "the only semantic difference" from Tempo's `"Tempo Stream Channel"` **[§11.2]**.
- ERC-1271 signers are allowed. The spec recommends delegating to an ephemeral EOA `authorizedSigner` **[§15.15]**. That fits agents well: the agent holds a session key and the treasury holds the funds.

**Challenge `request` [§8]:**

- Top-level fields: `amount` (price per unit, not the total), `unitType`, `suggestedDeposit`, `currency`, `recipient` (the payee), `description`, `externalId`.
- `methodDetails`: `chainId` (REQUIRED), `escrowContract` (REQUIRED), and optionally `channelId` (to resume), `minVoucherDelta`, `feePayer`, `credentialTypes` (subset of `permit2`, `authorization`, `hash`; defaults to `["hash"]`), `permit2Contract`.

**Credential `payload.action` [§10.2]:**

| Action | Fields |
|---|---|
| `open` with `type:"hash"` (client broadcast) | `channelId`, `hash`, `salt`, `cumulativeAmount` (usually "0"), `signature` (the initial voucher), optional `authorizedSigner`. `source` is REQUIRED |
| `open` with `type:"authorization"` / `"permit2"` (server pays gas) | `authorization{from,to=escrow,value,validAfter,validBefore,nonce}`, `signature`, `voucherSignature`, `salt`, … |
| `topUp` | Same pattern as `open` |
| `voucher` | `channelId`, `cumulativeAmount`, `signature`, and an optional `deposit{…}` that merges a deposit with the voucher in one round trip |
| `close` | `channelId`, `cumulativeAmount`, `signature`. The server calls `close()` |

**Transport and accounting:**

- Vouchers go to the **same resource URI**. `HEAD` works for voucher-only updates **[§4, §14.5]**.
- The server keeps `acceptedCumulative`, `spent` and `settledOnChain`, and persists `spent` before delivering **[§13]**.
- For SSE, when the balance runs out the server emits `event: payment-need-voucher` with `{channelId, requiredCumulative, acceptedCumulative, deposit}` **[§13.3]**. A final `event: payment-receipt` closes the stream **[§14.6]**.
- Voucher verification order: signature and signer recovery first, then the idempotent `<= highest → 200` check, then the `minVoucherDelta` check, then `cum <= deposit`. Persist before serving **[§12.5–12.6]**.
- Errors use `https://paymentauth.org/problems/session/{invalid-signature|signer-mismatch|amount-exceeds-deposit|delta-too-small|channel-not-found|channel-finalized|challenge-not-found|insufficient-balance|transaction-reverted}` with statuses 402, 410 or 409 **[§12.7]**.
- Receipt (method `evm`, intent `session`): `reference = channelId`, plus `challengeId`, `channelId`, `chainId`, `acceptedCumulative`, `spent`, and optionally `units`, `txHash` and `confirmations` **[§14.6]**.

**Who settles, and when:**

- The payee settles at any time: periodically, past a threshold, or on close **[§14.1]**.
- Cooperative close: the server checks `cum >= spent`, calls `close` and checks `receipt.status`. A `0x0` status is a definitive failure, not a pending state **[§12.2, §14.2]**.
- Forced close: `requestClose`, then the grace period. `CLOSE_GRACE_PERIOD` has a reference value of 15 min and MUST be at least 10 min, and servers MUST check this. The server can still settle during the grace period, and then the payer calls `withdraw` **[§14.3]**.
- Unused deposit is refunded to the payer on `close` or `withdraw` **[§7.3.8, §7.3.10]**.

**Reference contract:** none is published for `evm` session. The draft gives the interface but no address or source.

- Tempo's **legacy v1** `ITempoStreamChannel` Solidity interface, MIT-licensed and informative, is in `draft-tempo-session-00` Appendix B **[TEMPO-SESSION App. B]**. The `evm` design says its channel id computation is "identical to the Tempo escrow specification" **[EVM-SESSION §7.1]**.
- Tempo's v2 backend is the TIP-1034 precompile at `0x4d50500000000000000000000000000000000000`. It is Tempo-only: it requires the TIP-1020 signature precompile and payment-lane classification **[TIP-1034]**, **[MPP-TEMPO-SESSION]**.

### 2.2 `evm` charge in detail (draft-evm-charge-00, by Coinbase and Monad Foundation authors)

**Request [§4]:**

```json
{"amount":"10000","currency":"0x4565…3483","recipient":"0xPayee",
 "methodDetails":{"chainId":44005,"credentialTypes":["authorization","transaction","hash"],"decimals":6}}
```

- `permit2Address` is listed as "REQUIRED (default: canonical address)" **[§4.2]**. That wording contradicts itself. When Permit2 isn't offered, it's unclear whether a server must still include it. I couldn't resolve this from the spec, so test it against mppx.
- If `credentialTypes` is omitted, the server MUST accept `transaction` and SHOULD accept `hash`. Servers may advertise `authorization` only for tokens known to implement EIP-3009 **[§4.2.2]**.

**Payload types:**

| `type` | Shape and binding | Gas paid by |
|---|---|---|
| `permit2` | Witness `PaymentWitness(bytes32 challengeHash,string externalId)` | Server |
| `authorization` (EIP-3009) | `{type,from,to,value,validAfter,validBefore,nonce,signature}`. **`nonce` MUST equal `challengeHash = keccak256(abi.encodePacked(challenge.id, challenge.realm))`**, which binds the signature to the challenge **[§5.3, §5.3.1]**. The server calls `transferWithAuthorization` **[§6.2]** | Server |
| `transaction` | RLP-signed **EIP-1559 (type-2)** `transfer()` that the server broadcasts **[§5.4, §6.3]** | Client |
| `hash` | Client-broadcast tx hash. Weaker binding **[§5.5, §6.4, §10.4]** | Client |

Splits are Permit2-only **[§4.2.3]**. See also §5.6 for the gas table.

- **Confirmation:** the server waits for at least one block receipt before returning `Payment-Receipt`. Deeper confirmation depth is server policy **[§7.5]**.
- **Replay tokens:** `(signer, nonce)` for `authorization` and `permit2`, and the tx hash for `transaction` and `hash` **[§8]**.
- **Registration:** method id `evm`, contact at megaeth.com **[§11.1]**.

---

## 3. Payment-method extensibility: what defining a QDay method would take

- **Identifier grammar:** `payment-method-id = 1*LOWERALPHA`, lowercase letters only **[CORE §6.1]**. `eip155:44005` and anything containing digits or colons is **not a legal method id**. The chain is selected inside `request.methodDetails.chainId`, not by the method name **[EVM-CHARGE §4.2.1]**.
- **Registry:** "HTTP Payment Methods" uses IANA "Specification Required". A registration needs the identifier, a description, a spec pointer and a contact **[CORE §12.3]**.
- **What a method spec MUST define:** identifier, request schema, payload schema, verification procedure, settlement procedure, and security considerations **[CORE §9.1]**.
- **Versioning:** use `methodDetails.version` starting at 2 for breaking changes, or a new identifier **[CORE §9.2.2]**.
- **Governance is permissionless.** Rails define their own methods, and mppx supports custom methods via `Method.from` / `toClient` / `toServer` **[MPP-GOVERNANCE]**, **[MPP-CUSTOM]**.
  - The mpp-specs process: open a PR with the method template under `specs/methods/` as `draft-{network}-{intent}-00` **[MPP-SPECS-CONTRIB]**.
- **Generic EVM method: yes.** `evm` explicitly replaces "separate payment methods for individual EVM chains". The chain-specific difference is only `chainId` plus optional RPC extensions **[EVM-CHARGE §1.1]**. It "is not limited to any particular set of chains" **[§4.2.1]**.
  - Counter-example: Monad shipped its own `monad` method (`@monad-crypto/mpp`) **[MPP-MONAD]**, so per-chain methods still happen in practice.
- **Recommendation: do NOT define a `qday` method.** Use `method="evm"` with `chainId: 44005` for both charge and session. You only need a QDay deployment of the escrow contract, advertised via `methodDetails.escrowContract`.
  - Define a separate method only if you need QDay-specific semantics, such as post-quantum signatures. A name like `qday` would satisfy the grammar.
- **Tempo-specific items:** none are in the core or the `evm` drafts. They appear only in `tempo` method drafts and docs:
  - the 0x76 Tempo tx type, TIP-20 tokens, `feePayer` co-signing with `fee_token` **[TEMPO-CHARGE §3, §4]**;
  - TIP-1034 / TIP-1020 precompiles and payment lanes **[TIP-1034]**;
  - `sessionProtocol: v1|v2` **[TEMPO-SESSION §4]**.

---

## 4. MCP / JSON-RPC transport binding (draft-payment-transport-mcp-00)

- **Capability advertisement:** `InitializeResult.capabilities.experimental.payment = {"methods":{"evm":{"intents":["charge","session"]}}}`. Clients may advertise the same in `InitializeRequest` **[MCP §5.1]**.
- **Payment required:** a JSON-RPC **error** with `code: -32042`, `message: "Payment Required"`, and `data: {httpStatus:402, challenges:[{id,realm,method,intent,request:<native JSON object, NOT base64url>,expires,description}], problem?}` **[MCP §6.1–6.2]**.
  - Binding uses the JCS-canonicalized `request` **[MCP §6.2]**.
- **Credential:** placed in `params._meta["org.paymentauth/credential"] = {challenge, payload, source?}` (nested, MCP style), or in root `_meta` for generic JSON-RPC. Servers MUST check both locations **[MCP §7.1–7.3]**.
- **Receipt:** `result._meta["org.paymentauth/receipt"] = {status, method, timestamp, challengeId, reference?}`, on every paid success **[MCP §8]**.
- **Error codes:** -32042 payment required; -32043 verification failed (with a fresh challenge plus `failure{reason,detail}`); -32602 malformed credential; -32603 internal **[MCP §10.1–10.2]**.
- **Covered calls:** `tools/call`, `resources/read`, `prompts/get` **[MCP §9]**.
- **Compared with x402 MCP:** x402 signals payment required as a **tool result** with `isError:true`, carrying `PaymentRequired` in `structuredContent` and in `content[0].text`. The payment goes in `_meta["x402/payment"]` and the response in `_meta["x402/payment-response"]` **[X402-MCP]**. The two bindings are not wire-compatible, so a server that serves both needs two code paths.

## 5. Discovery

- **MPP:** OpenAPI 3.x at `GET /openapi.json` (HTTPS, application/json) **[DISCOVERY §4.1]**.
  - Top level: `x-service-info{categories, docs{apiReference, homepage, llms}}`.
  - Per operation: `x-payment-info`, either single-offer or `{offers:[{intent, method, amount|null, currency, description}]}` **[DISCOVERY §4.3–4.4]**.
  - Each paid operation must declare a `402` response **[§4.5]**. Recommended caching is `max-age=300` **[§4.8]**.
  - There is no `.well-known` path. The draft notes that x402scan uses `/.well-known/x402` as a fallback **[DISCOVERY App. C.5]**.
  - Discovery is optional, and the 402 challenge is authoritative **[DISCOVERY §1]**.
- **x402:** the facilitator-hosted Bazaar has `GET /discovery/resources?type=&payTo=&scheme=&network=&limit=&offset=` and `GET /discovery/search` **[X402-V2 §8]**, **[X402-BAZAAR]**.

## 6. MPP and x402 compatibility

- An `mppx` (TypeScript) `evm.charge` client signs native MPP EVM challenges and **standard x402 v2 EIP-3009 `exact` challenges**, "including Challenges from official Coinbase x402 resource servers" **[MPP-EVM]**.
- An `mppx` server with `x402.facilitator` returns MPP and x402 challenges side by side, accepts either credential, and returns the matching receipt header **[MPP-EVM]**, **[MPP-X402-GUIDE]**.
- Cloudflare states that "MPP clients can consume existing x402 services without modification" **[CF-AGENTIC]**. Read this as **mppx** clients, not the protocol in the abstract: `mpp-go` has no x402 support (see §7).
- **Mapping x402 `exact` (eip3009) to MPP `evm` `charge` with `type:"authorization"`:**

| x402 v2 | MPP evm charge |
|---|---|
| `accepts[].amount` | `request.amount` |
| `asset` | `request.currency` |
| `payTo` | `request.recipient` |
| `network: eip155:N` | `methodDetails.chainId: N` |
| `extra.name` / `extra.version` | No equivalent field. The client must know the token's domain (mppx needs `authorization{name,version}` for custom assets) **[MPP-EVM]** |
| `maxTimeoutSeconds` | `expires` |
| `payload.authorization{from,to,value,validAfter,validBefore,nonce}` + `signature` | Same fields, flattened into `payload` with `type:"authorization"` |

- **Key difference, the nonce:** x402 uses a random 32-byte nonce **[X402-V2 §5.2.2]**. MPP requires `nonce = keccak256(abi.encodePacked(id, realm))` **[EVM-CHARGE §5.3.1]**. So one signature cannot serve both protocols.
- **Settlement order also differs.** x402's default is verify, then serve, then settle **[X402-V2 §6.1]**. MPP charge settles, waits for the receipt, then serves **[EVM-CHARGE §7.5]**.
- mppx adds an optional route-binding extension (`routeBinding: 'required' | 'resource'`) for x402 credentials **[MPP-X402-GUIDE]**. It isn't in the x402 spec.
- **Usage-based billing:** x402 `upto` (Permit2-only on EVM) **[X402-UPTO-EVM]**, x402 `batch-settlement` **[X402-BATCH]**, MPP `session` **[MPP-VS-X402]**.

## 7. MPP reference SDKs

| SDK | Repo | License | Notes |
|---|---|---|---|
| TypeScript `mppx` (the reference) | github.com/wevm/mppx | MIT | Methods: tempo, stripe, **evm (charge only)**, custom. x402 inline. MCP **[MPP-SDK-FEATURES]**, **[MPP-PM-TABLE]** |
| Go `mpp-go` | github.com/tempoxyz/mpp-go | MIT | v0.9.0. Packages: `pkg/mpp` (Challenge/Credential/Receipt parse and serialize), `pkg/client` (RoundTripper with automatic 402 handling), `pkg/server` (net/http, plus echo, fiber, gin), `pkg/tempo` (charge only), `pkg/mcp` (present in the repo at HEAD, although the docs feature table still shows Go MCP as "—") **[MPP-GO]**, **[MPP-GO-REPO]**. **No `evm` method, no session, no x402 bridge.** The method interfaces are pluggable: client `Method{Name, Intent, CreateCredential}`, server `Method{Name, Intents}` **[MPP-GO-REPO pkg/client/client.go, pkg/server/server.go]** |
| Rust `mpp-rs` | github.com/tempoxyz/mpp-rs | Apache-2.0 | Has tempo session |
| Python `pympp` | github.com/tempoxyz/pympp | Apache-2.0 | |
| Ruby `mpp-rb` | github.com/stripe/mpp-rb | — (not checked) | |
| Go community `mppx` port | github.com/cp0x-org/mppx | MIT | Community-maintained **[MPP-SDK]** |

- External contributions: the SDKs do not accept PRs from outside contributors **[MPP-SPECS-CONTRIB]**.
- **For QDay in Go:** use `mpp-go/pkg/mpp` for wire types and `pkg/server` / `pkg/client` for the 402 loop, and implement `evm` charge and session as custom methods. Alternatively, write the wire layer yourself; the core is small and the HMAC test vectors exist.

---

## 8. x402

### 8.1 Versions and headers

| | v1 (legacy) | v2 (current) |
|---|---|---|
| 402 signal | JSON body, `x402Version:1` | `PAYMENT-REQUIRED: base64(PaymentRequired)` **[X402-HTTP]** |
| Payment | `X-PAYMENT: base64(PaymentPayload)` | `PAYMENT-SIGNATURE: base64(PaymentPayload)` |
| Result | `X-PAYMENT-RESPONSE` | `PAYMENT-RESPONSE: base64(SettlementResponse)` (also sent on a failed 402) |
| Network ids | Names such as `base-sepolia` | **CAIP-2** `eip155:44005` **[X402-V2 §11.1]** |
| Amount field | `maxAmountRequired` | `amount` |

Sources for the v1 column: **[X402-V1]** and the CORS notes in **[X402-HTTP]**.

- Encoding: the v2 example header is standard base64 with `=` padding (see the `PAYMENT-SIGNATURE` example in **[X402-HTTP]**). MPP uses base64url without padding. Don't share a codec.
- HTTP errors: 402 payment required or failed, 400 invalid, 500 server error **[X402-HTTP]**.
- CORS: browser clients need `PAYMENT-REQUIRED` and `PAYMENT-RESPONSE` in `Access-Control-Expose-Headers`, and `PAYMENT-SIGNATURE` allowed in the preflight **[X402-HTTP, Browser clients]**.

### 8.2 Schemas (v2)

```jsonc
// PaymentRequired  [X402-V2 §5.1]
{ "x402Version": 2, "error": "...", "resource": {"url","description","mimeType","serviceName","tags","iconUrl"},
  "accepts": [ PaymentRequirements... ], "extensions": { "<id>": {"info":{}, "schema":{}} } }
// PaymentRequirements
{ "scheme":"exact", "network":"eip155:44005", "amount":"10000", "asset":"0x4565…3483",
  "payTo":"0x...", "maxTimeoutSeconds":60,
  "extra": {"name":"tUSD8","version":"2", "assetTransferMethod":"eip3009" /*optional*/, "paymentFlow": "...reserved"} }
// PaymentPayload  [X402-V2 §5.2]
{ "x402Version":2, "resource":{...}, "accepted": PaymentRequirements, "payload": {...scheme-specific}, "extensions":{} }
// SettlementResponse [§5.3]: {success, errorReason?, errorMessage?, payer?, transaction, network, amount?, extensions?}
// VerifyResponse     [§5.4]: {isValid, invalidReason?, invalidMessage?, payer?, extensions?, extra?}
```

- **Payment flows [X402-V2 §6.1]:**
  - `authorization` (default): verify, then resource, then settle.
  - `upfront`: settle, then resource.
  - `escrow`: settle, then resource, then settle.
- **Error codes [X402-V2 §9]:** `insufficient_funds`, `invalid_exact_evm_payload_*` (`authorization_valid_after`, `authorization_valid_before`, `authorization_value_mismatch`, `signature`, `recipient_mismatch`), `invalid_network`, `invalid_payload`, `invalid_payment_requirements`, `invalid_scheme`, `unsupported_scheme`, `invalid_x402_version`, `invalid_transaction_state`, `unexpected_verify_error`, `unexpected_settle_error`, `settlement_pending` (non-terminal; requires a tx hash).

### 8.3 Schemes

- **`exact`** **[X402-EXACT-EVM]**:
  - Asset transfer methods: `eip3009` (default, recommended), `permit2` (universal fallback via `x402ExactPermit2Proxy` at canonical `0x402085c2…0001`), `erc7710` (smart-account delegation).
- **`upto`**: authorize a maximum and settle the actual amount. **Permit2 only on EVM**, via `x402UptoPermit2Proxy` `0x4020A4f3…0002`, with a facilitator address bound into the witness **[X402-UPTO-EVM]**.
- **`batch-settlement`**: an EVM payment channel with cumulative `maxClaimableAmount` vouchers, `claimWithSignature` batching, settle sweeps, cooperative refund, and timed withdraw. Deposit is via `eip3009` (`receiveWithAuthorization`) or `permit2` **[X402-BATCH-EVM]**.
  - Canonical contracts: `x402BatchSettlement` `0x4020074e…0003`, `ERC3009DepositCollector` `…0004`, `Permit2DepositCollector` `…0005`. They **use `ReentrancyGuardTransient` (EIP-1153), "must only be deployed on chains where that opcode is supported"** **[X402-BATCH-EVM, Reference Implementation]**.
  - The contracts README requires "Cancun-compatible chain (transient storage)" **[X402-CONTRACTS-README]**.
- **`auth-capture`**: also present in `specs/schemes/auth-capture/`. I didn't analyze it.

### 8.4 EVM `exact` / EIP-3009 payload

- `payload = {signature: 0x(65 bytes), authorization: {from, to, value, validAfter, validBefore, nonce: bytes32 random}}`. Integers are decimal strings **[X402-EXACT-EVM §1]**, **[X402-V2 §5.2.2]**.
- The signature is EIP-712 over EIP-3009's `TransferWithAuthorization(address from,address to,uint256 value,uint256 validAfter,uint256 validBefore,bytes32 nonce)` **[EIP-3009]**, under the token's domain `{name: extra.name, version: extra.version, chainId, verifyingContract: asset}` **[X402-EXACT-EVM]**.
- **Verification [X402-EXACT-EVM, Phase 2]:** the signature recovers `from`; balance is sufficient; amount and validity window are acceptable; token and network match; simulate `transferWithAuthorization`.
- **Settlement:** the facilitator calls `transferWithAuthorization`. The Go facilitator uses the `(v,r,s)` ABI by default and the `bytes` ABI for smart wallets **[X402-GO mechanisms/evm/constants.go]**.

### 8.5 Facilitator API [X402-V2 §7]

- `POST /verify` and `POST /settle`. Body: `{x402Version:2, paymentPayload, paymentRequirements}`. Responses are `VerifyResponse` / `SettlementResponse`. `/verify` MUST be read-only.
- `GET /supported` returns `{kinds:[{x402Version, scheme, network, extra?}], extensions:[...], signers:{"eip155:*":[addr]}}`.
- Optional sidechannel: the `EXTENSION-RESPONSES` header **[§7.2.1]**.

### 8.6 Custom EVM network and token

- The Go SDK says "All EVM networks are supported by default". Specify prices as a `TokenAsset` (address, amount) for 44005, or register a money parser for `"$0.01"` strings **[X402-GO-EVM-README]**.
- Default USD assets per CAIP-2 are hardcoded in `default_assets.go`; 44005 is not among them **[X402-GO]**.
- The **Go SDK ships no concrete `FacilitatorEvmSigner`**. You supply `ReadContract`, `VerifyTypedData`, `WriteContract`, `SendTransaction` and `WaitForTransactionReceipt`, and you must bound waits yourself **[X402-GO mechanisms/evm/types.go]**.
- Canonical proxy and batch addresses are Go constants (`X402ExactPermit2ProxyAddress`, `BatchSettlementAddress`, `PERMIT2Address`). A non-canonical deployment on QDay needs a patched or forked SDK.

### 8.7 Go SDK and license

- `github.com/x402-foundation/x402/go/v2`, Apache-2.0 **[X402-LICENSE]**.
- Contains `http` (nethttp, gin, echo), `mcp`, `mechanisms/evm/{exact,upto,batch-settlement,auth-capture}`, and extensions.
- **`go.mod` declares `go 1.26.10`.** Check your toolchain (memory notes a go1.25 quirk elsewhere).

### 8.8 Session and batching in x402

- There is no "session" concept in core x402. The spec lists "Session handling mechanisms" as out of scope **[X402-V2, Document Scope]**.
- Batching uses the `batch-settlement` scheme, which is a capital-backed channel (§8.3). As noted there, its canonical contract can't run on a Shanghai chain.

---

## 9. QDay facts verified on chain (2026-11-11, `https://rpc-test.qday.info`) [ONCHAIN]

| Check | Result |
|---|---|
| `eth_chainId` | 44005 |
| Latest block header | Has `baseFeePerGas` (0x7) and `withdrawalsRoot`. **No** `blobGasUsed` or `parentBeaconBlockRoot`, which is consistent with Shanghai, not Cancun |
| tUSD8 `0x456569838f1d43009A91ebA4263147Afd7233483` | Zeppelinos-slot proxy, implementation `0xd6be708f…7597`. `name()="tUSD8"`, `version()="2"`, `decimals()=6`. `eip712Domain()` reverts (no ERC-5267) |
| `DOMAIN_SEPARATOR()` | `0x7838e6c4…8022`. **Matches** `keccak256(abi.encode(TYPEHASH, keccak("tUSD8"), keccak("2"), 44005, token))` |
| Selectors in the implementation bytecode | `transferWithAuthorization` (vrs `0xe3ee160e` and bytes `0xcf092995`), `receiveWithAuthorization` (vrs `0xef55bec6` and bytes `0x88b7ab63`), `cancelAuthorization`, `authorizationState`, `permit` (vrs and bytes), `nonces`, `isBlacklisted`, `configureMinter`. This is FiatToken v2.2-like, so blacklist and pause can make transfers revert |
| Permit2 canonical `0x000000000022D473…8BA3` | **Not deployed** |
| x402 proxies `0x4020…0001` / `…0002` / batch `…0003` | **Not deployed** |
| Arachnid CREATE2 deployer `0x4e59b448…956C` | Deployed |
| Multicall3 `0xcA11bde0…cA11` | Deployed |

Note: my auto-memory from 2026-10-15 called tUSD8 a "plain ERC-20". The bytecode check above contradicts that; the token does implement EIP-3009 and EIP-2612.

---

## 10. Synthesis: a concrete QDay plan

### 10.1 Components

1. **Contracts** (Foundry, `solc` with `evm_version = "shanghai"`; compilation fails loudly if any dependency uses `tstore` or `mcopy` in assembly).
   - `QDayPaymentChannel`: implements draft-evm-session §7.3.
     - Mandatory core.
     - `openWithAuthorization` / `topUpWithAuthorization` calling tUSD8 `receiveWithAuthorization(…, bytes)`, with derived-nonce checks **[§7.3.2, §15.13]**.
     - Optionally `settleWithAuthorization` / `closeWithAuthorization`.
     - EIP-712 domain `"EVM Payment Channel"`/`"1"`; low-s enforcement; ERC-1271 via OZ `SignatureChecker`.
     - `CLOSE_GRACE_PERIOD = 900`; sticky `finalized`.
     - Use OZ `ReentrancyGuard` (storage-based), **not** `ReentrancyGuardTransient`.
     - Add views mirroring Tempo's `getChannel`, `computeChannelId` and `getVoucherDigest` **[TEMPO-SESSION App. B]**.
   - Skip Permit2 and the x402 proxies for the MVP; tUSD8's EIP-3009 support makes them unnecessary.
2. **Settlement core** (Go library plus service; shared by both protocols):
   - EIP-712 builder and verifier for the tUSD8 domain (read `name()`/`version()`/`DOMAIN_SEPARATOR()` at startup and assert they match) and for the channel domain.
   - Relayer wallet: nonce manager, EIP-1559 tx building, receipt wait with timeout, and handling `status=0x0` as terminal **[EVM-SESSION §12.2]**.
   - `eth_call` simulation before every submit **[EVM-CHARGE §6.2]**, **[X402-EXACT-EVM]**.
   - Atomic replay store (Postgres): `(from, nonce)` for EIP-3009, tx hashes, challenge ids, and per-channel `acceptedCumulative`/`spent`/`settled` with row locks **[CORE §11.5]**, **[EVM-SESSION §5, §13]**.
   - Settlement scheduler (amount, time or unit threshold) and **close supervision**, which polls `closeRequestedAt` and settles within the grace period **[MPP-TEMPO-SESSION, Close supervision]**.
3. **x402 facilitator** (Go, using the x402 SDK `exact/facilitator` with your own `FacilitatorEvmSigner` wrapping the relayer).
   - Serve `/verify`, `/settle` and `/supported` for `{x402Version:2, scheme:"exact", network:"eip155:44005"}`.
4. **Server middleware** (Go `net/http`), in one handler chain:
   - On a request without a credential, emit both `WWW-Authenticate: Payment …` challenges (`evm`/`charge` and `evm`/`session`, `Cache-Control: no-store`) **and** a `PAYMENT-REQUIRED` header for x402 `exact`.
   - Dispatch on whichever credential comes in: `Authorization: Payment`, `Payment-Authorization`, or `PAYMENT-SIGNATURE`.
   - MPP side: HMAC challenge ids **[CORE §5.1.2.1.1]**, `digest` for POST **[§5.1.3]**, RFC 9457 errors, `Payment-Receipt`.
   - x402 side: `PAYMENT-RESPONSE`.
   - Serve `/openapi.json` with `x-payment-info` **[DISCOVERY]**.
   - MCP tool server: implement both bindings, MPP `-32042` with `_meta["org.paymentauth/credential"]` **[MCP]** and x402 `isError` + `_meta["x402/payment"]` **[X402-MCP]**.
5. **Agent client** (Go):
   - A `http.RoundTripper` that parses both challenge styles and applies a **spend policy** (max per call, per session and per day; allowed chain 44005; allowed tokens and recipients) **[CORE §11.6]**, **[MPP-GO, PaymentPolicy]**.
   - Signs EIP-3009 (random nonce for x402, `keccak(id‖realm)` for MPP) and channel vouchers with an ephemeral `authorizedSigner` session key **[EVM-SESSION §15.15]**.
   - Persists channels per origin.
   - Sends `Accept-Payment` **[CORE §7.4]**.

### 10.2 Shared vs protocol-specific

| Shared | MPP-only | x402-only |
|---|---|---|
| tUSD8 EIP-712/3009 signing and verification, relayer and gas wallet, replay DB, chain reader, spend policy, escrow contract and channel accounting (if you also implement x402 batch-style sessions, which isn't recommended), discovery data | `WWW-Authenticate` parser/serializer, HMAC binding, JCS, RFC 9457 errors, `Payment-Receipt`, challenge-bound nonce, session actions over the same URI, SSE `payment-need-voucher`, MCP `-32042` | `PAYMENT-*` base64 headers, `PaymentRequirements` selection, facilitator HTTP API, verify-then-settle ordering, MCP `x402/payment` |

### 10.3 Top implementation risks and gotchas

1. **Shanghai EVM.**
   - No `TSTORE`/`TLOAD`/`MCOPY`, so the canonical `x402BatchSettlement` cannot be deployed **[X402-BATCH-EVM]**.
   - Any OZ `ReentrancyGuardTransient` or Cancun-compiled bytecode also fails. The x402 contracts set `evm_version = "cancun"` in their foundry.toml **[X402-CONTRACTS-FOUNDRY]**, and I did not check whether the canonical proxies' bytecode actually contains `MCOPY`.
   - Recompiling for Shanghai changes the CREATE2 init code, so you lose the canonical addresses, and the x402 Go SDK hardcodes them.
   - Compile everything with `evm_version=shanghai`. The header check (§9) suggests Shanghai, but confirm the fork config with the chain team.
2. **The EIP-712 domain must be read on chain, not assumed.**
   - tUSD8 uses `name="tUSD8"`, `version="2"` and has no `eip712Domain()`, so clients must get the domain from config, x402 `extra`, or `name()`/`version()` calls.
   - MPP `evm` charge has no field for it (mppx asks for `authorization{name,version}` on custom assets) **[MPP-EVM]**.
   - The channel voucher domain is a different domain (the escrow's).
3. **Amounts and decimals.** All wire amounts are base-unit integer strings. tUSD8 has 6 decimals, so 0.01 tUSD8 is `"10000"`.
   - MPP `session.amount` is a **per-unit price** **[EVM-SESSION §8.1]**.
   - Channel math is `uint128`; reject anything above 2^128−1 **[§11.4]**.
   - mppx and x402 SDKs take display strings (`"0.01"`, `"$0.01"`), so convert explicitly **[MPP-X402-GUIDE note]**.
4. **Spec churn and missing pieces.**
   - The generic `session` intent spec is unpublished.
   - All method drafts are `-00` editor's copies that aren't on datatracker.
   - No reference `evm` escrow exists, and no SDK in any language implements `evm` session, so there's **no third-party client to test interop against**.
   - `permit2Address` is marked "REQUIRED (default …)" **[EVM-CHARGE §4.2]**.
   - Pin spec commits and plan to re-diff.
5. **Settlement safety and economics.**
   - The server pays gas for `authorization`, `permit2` and relayed opens, which invites griefing. Simulate first, set minimum deposits and rate limits **[EVM-CHARGE §10.6]**, **[EVM-SESSION §15.8]**.
   - Treat `status 0x0` as terminal. Handle `settlement_pending` reconciliation **[X402-V2 §9]**.
   - FiatToken blacklist and pause can revert any transfer.
   - Persist vouchers and `spent` before serving.
   - Run close supervision inside the 15-minute grace period, or a payer can `withdraw` value you've already served **[MPP-TEMPO-SESSION]**, **[EVM-SESSION §14.3]**.
   - Use the derived EIP-3009 nonce on relayed opens to prevent payee front-running **[EVM-SESSION §15.13]**.

Smaller gotchas:

- Different base64 flavors (MPP uses url-safe without padding; x402 uses standard base64).
- `Payment-Authorization` responses must be `private` **[CORE §11.10]**.
- Receipts must never appear on 4xx **[CORE §5.3.1]**.
- The MPP nonce is `abi.encodePacked` of two strings, which is ambiguous at the boundary. That's acceptable because `id` is server-generated, but implement it byte-exactly.
- The x402 Go module requires Go 1.26.x.

### 10.4 Blocking or open unknowns

- Whether mppx (the only `evm` implementation) accepts a challenge that omits `permit2Address` or advertises only `authorization`. Test against `mppx` to find out.
- A confirmed QDay hardfork list and finality model (for the confirmation depth before accepting an open or top-up **[EVM-SESSION §15.12]**).
- Whether canonical Permit2 can be recreated on 44005 at its canonical address via `0x4e59…` (unverified); only matters if Permit2 or `upto` is wanted.
- The content differences between datatracker `draft-httpauth-payment-01` (2026-09-09) and the paymentauth.org editor's copy (2026-11-09).
- The Ruby SDK license and the `auth-capture` x402 scheme. I did not check either.

---

## Sources

**MPP and IETF**

- [DT-CORE] https://datatracker.ietf.org/doc/draft-httpauth-payment/ (rev -01, 2026-09-09)
- [DT-RYAN] https://datatracker.ietf.org/doc/draft-ryan-httpauth-payment/
- [CORE] https://paymentauth.org/draft-httpauth-payment-01.txt (editor's copy dated 2026-11-09; source `tempoxyz/mpp-specs/specs/core/draft-httpauth-payment-01.md` @1fdc30e)
- [INTENT-CHARGE] https://paymentauth.org/draft-payment-intent-charge-00.txt
- [EVM-CHARGE] https://paymentauth.org/draft-evm-charge-00.txt
- [EVM-SESSION] https://paymentauth.org/draft-evm-session-00.txt
- [TEMPO-SESSION] https://paymentauth.org/draft-tempo-session-00.txt
- [TEMPO-CHARGE] https://paymentauth.org/draft-tempo-charge-00.txt
- [MCP] https://paymentauth.org/draft-payment-transport-mcp-00.txt
- [DISCOVERY] https://paymentauth.org/draft-payment-discovery-01.txt
- Index: https://paymentauth.org
- [MPP-SPECS-CONTRIB] https://github.com/tempoxyz/mpp-specs/blob/main/CONTRIBUTING.md
- [MPP-SPECS-LICENSE] https://github.com/tempoxyz/mpp-specs/blob/main/LICENSE.md

**mpp.dev docs**

- [MPP-PROTOCOL] https://mpp.dev/protocol
- [MPP-CREDENTIALS] https://mpp.dev/protocol/credentials
- https://mpp.dev/protocol/challenges
- https://mpp.dev/protocol/receipts
- https://mpp.dev/protocol/transports
- [MPP-INTENTS] https://mpp.dev/intents
- https://mpp.dev/intents/session
- [MPP-PM-TABLE] https://mpp.dev/payment-methods
- [MPP-EVM] https://mpp.dev/payment-methods/evm
- [MPP-TEMPO-SESSION] https://mpp.dev/payment-methods/tempo/session
- [MPP-MONAD] https://mpp.dev/payment-methods/monad
- [MPP-CUSTOM] https://mpp.dev/payment-methods/custom
- [MPP-GOVERNANCE] https://mpp.dev/governance
- [MPP-SDK] https://mpp.dev/sdk
- [MPP-SDK-FEATURES] https://mpp.dev/sdk/features
- [MPP-GO] https://mpp.dev/sdk/go
- [MPP-X402-GUIDE] https://mpp.dev/guides/use-mpp-with-x402
- [MPP-VS-X402] https://mpp.dev/mpp-vs-x402
- https://mpp.dev/extensions/discovery
- [MPP-GO-REPO] https://github.com/tempoxyz/mpp-go @279edb6 (MIT)
- https://github.com/wevm/mppx (MIT)
- https://github.com/tempoxyz/mpp-rs (Apache-2.0)
- https://github.com/tempoxyz/pympp (Apache-2.0)

**Stripe, Cloudflare, Tempo**

- [STRIPE-MPP] https://docs.stripe.com/payments/machine/mpp. Stripe's MPP uses SPT cards and stablecoins via Tempo deposit addresses, settles into the Stripe balance, uses API version `2026-07-29.preview`, and has a 0.01 USDC stablecoin minimum. It does not cover arbitrary EVM chains.
- [CF-AGENTIC] https://developers.cloudflare.com/agents/agentic-payments/
- [TIP-1034] https://tips.sh/1034

**x402** (repo @ d3eb19d, Apache-2.0)

- [X402-README] https://github.com/coinbase/x402 (now a dev fork of the foundation repo)
- [X402-V2] https://github.com/x402-foundation/x402/blob/main/specs/x402-specification-v2.md
- [X402-V1] https://github.com/x402-foundation/x402/blob/main/specs/x402-specification-v1.md
- [X402-HTTP] https://github.com/x402-foundation/x402/blob/main/specs/transports-v2/http.md
- [X402-MCP] https://github.com/x402-foundation/x402/blob/main/specs/transports-v2/mcp.md
- [X402-EXACT-EVM] https://github.com/x402-foundation/x402/blob/main/specs/schemes/exact/scheme_exact_evm.md
- [X402-UPTO-EVM] https://github.com/x402-foundation/x402/blob/main/specs/schemes/upto/scheme_upto_evm.md
- [X402-BATCH] https://github.com/x402-foundation/x402/blob/main/specs/schemes/batch-settlement/scheme_batch_settlement.md
- [X402-BATCH-EVM] https://github.com/x402-foundation/x402/blob/main/specs/schemes/batch-settlement/scheme_batch_settlement_evm.md
- [X402-BAZAAR] https://github.com/x402-foundation/x402/blob/main/specs/extensions/bazaar.md
- [X402-CONTRACTS-README] https://github.com/x402-foundation/x402/blob/main/contracts/evm/README.md
- [X402-CONTRACTS-FOUNDRY] https://github.com/x402-foundation/x402/blob/main/contracts/evm/foundry.toml
- [X402-GO] https://github.com/x402-foundation/x402/tree/main/go (module `github.com/x402-foundation/x402/go/v2`)
- [X402-GO-EVM-README] https://github.com/x402-foundation/x402/blob/main/go/mechanisms/evm/README.md
- [X402-LICENSE] https://github.com/x402-foundation/x402/blob/main/LICENSE
- Homepage: https://x402.org

**EIPs**

- [EIP-3009] https://eips.ethereum.org/EIPS/eip-3009
- EIP-712: https://eips.ethereum.org/EIPS/eip-712

**Chain reads**

- [ONCHAIN] JSON-RPC reads against https://rpc-test.qday.info: `eth_chainId`, `eth_getBlockByNumber`, `eth_getStorageAt`, `eth_getCode`, `eth_call`, done with Foundry `cast` on 2026-11-11.

**Not used (secondary only):** vendor blogs such as QuickNode and Alchemy. `draft-king-yew-choo-agentic-payments-00` appeared in search results but was not used.
