# Errand

Send your AI on errands — not with your wallet.

**No wallet needed:** https://errand-pay.vercel.app/demo is a replay of a real testnet run with explorer links.

**Live demo:** https://errand-pay.vercel.app (QDay Aevum testnet, test tokens only). You need a browser wallet on chain 44005 with a little tQDAY and tUSD8 from the [QDay faucet](https://faucet.qday.info). The demo runs with small daily caps; if it says the agent is busy, try again later or run it yourself with Docker (below).

Errand is an agent-payment platform on QDay Aevum testnet (chainId 44005): agents pay for work with scoped, signed authorizations instead of holding a wallet. Solidity contracts live in `contracts/` (Foundry, Solidity 0.8.28, EVM `shanghai`).

## How it works

![Errand architecture](docs/architecture.png)

The owner keeps tUSD8 in an `AgentVault` they own and sets three rules on chain: a daily limit, an amount above which every purchase needs the owner's signature, and a merchant allowlist. A task gives the agent a session key that is valid for that task only, until it expires, up to the task budget. The agent asks the vault to pay a merchant-signed cart; the vault refuses a merchant that is not allowlisted (`NotAllowedPayee`) and holds a purchase above the threshold until the owner approves it. Payments go into `Escrow`; the merchant marks the order fulfilled and the escrow releases after the dispute window, or refunds the vault if the order is cancelled. The owner only signs typed data: the relayer submits every operation and pays the gas.

Demo video (3 min 20 s, one real run on the testnet): https://youtu.be/fGC-SB47QeI

### Contracts on QDay Aevum testnet (44005)

| Contract | Address |
|---|---|
| AgentVaultFactory | [`0xF029475932E10982368bFc69e7b64c5FEbA3D605`](https://explorer-test.qday.info/address/0xF029475932E10982368bFc69e7b64c5FEbA3D605) |
| Escrow | [`0x13167C3557Bbf1bF2a2B3103a17d51512f520C2f`](https://explorer-test.qday.info/address/0x13167C3557Bbf1bF2a2B3103a17d51512f520C2f) |
| PaymentChannel | [`0xb94cf003c5079992496AB7d5D8274a0CC6cA76aE`](https://explorer-test.qday.info/address/0xb94cf003c5079992496AB7d5D8274a0CC6cA76aE) |
| tUSD8 (token) | [`0x456569838f1d43009A91ebA4263147Afd7233483`](https://explorer-test.qday.info/address/0x456569838f1d43009A91ebA4263147Afd7233483) |

One real order from payment to release: [paid into escrow](https://explorer-test.qday.info/tx/0xaf79880011441609835fe03dce16d7fd98df40cba5e40cf5ba59a85380bcc5ad), [marked fulfilled](https://explorer-test.qday.info/tx/0x50c294c803a1ae3e4b8b3b21b842d95f3a618c2a3130c219725301e967ef7d3d), [released](https://explorer-test.qday.info/tx/0xd9a1361a64e75add9400a60c0250eea9fd0f8000c72ec479fd7d83ecf46a2634). Security notes: `docs/security.md`. API: `docs/api.md`. Demo script: `docs/demo-runbook.md`.

## Commands

```sh
task contracts:build      # forge build --sizes
task contracts:test       # unit tests (no fork)
task contracts:fmt        # forge fmt
task contracts:lint       # forge lint + fmt --check
task contracts:fork-test  # fork tests against Aevum
task contracts:deploy     # deploy to Aevum
task go:build             # build bin/errand
task go:test              # go test ./...
task go:lint              # golangci-lint + gofumpt
task go:e2e               # end-to-end test on an anvil fork of Aevum (see below)
task db:up / db:down      # local Postgres 17 on host port 55432
```

After cloning: `git submodule update --init --recursive && lefthook install`.

## Run with Docker

Everything (Postgres, `errand serve`, the two merchants Aevum Air and ShadyFly, the dashboard) runs from `deploy/compose.yml`. You need Docker with Compose v2.24 or newer. No Go, Node or Foundry is needed; no submodules either.

1. `cp deploy/.env.example deploy/.env` (git-ignored). Fill in the secrets in `deploy/.env` (never on a command line):
   - `ERRAND_RELAYER_PK`, `AIR_MERCHANT_PK`, `SHADY_MERCHANT_PK`: three **different** fresh private keys (hex). The relayer pays the gas of every sponsored transaction, and the merchants pay for `markFulfilled`/release, so each address needs tQDAY.
   - `DUFFEL_TEST_TOKEN`: a Duffel **sandbox** token (`duffel_test_…`; live tokens are refused).
   - `ANTHROPIC_API_KEY`: the agent's model key.
   - `ERRAND_SESSION_SECRET`: `openssl rand -hex 32`.
   - `ERRAND_AGENT_KEY_SECRET`: `openssl rand -base64 32` (must be base64 of 32 bytes; hex is refused). Keep it stable across restarts.
   - `POSTGRES_PASSWORD`: `openssl rand -hex 24`. Set it before the first start (it is stored in the volume then).
2. `docker compose -f deploy/compose.yml --profile web up -d --build`. The first build takes a few minutes. `docker compose -f deploy/compose.yml ps` shows all five containers `healthy`.
3. Open **http://localhost:3000** (exactly this origin: `http://127.0.0.1:3000` is a different origin and sign-in fails; see `ERRAND_PUBLIC_ORIGIN` in `deploy/.env.example`).
4. Fund the addresses. `curl -s 127.0.0.1:8080/healthz` shows the relayer address (`relayer`) and `chainId` 44005; `docker compose -f deploy/compose.yml logs air shady | grep 'http listening'` shows the merchant addresses. Get tQDAY (gas) and tUSD8 (the vault's spending money) from the QDay faucet, https://faucet.qday.info (the vault page links it too). The owner's wallet needs a little tQDAY to send the one transaction it pays for: funding the vault with tUSD8.

Notes:
- Published ports bind to `127.0.0.1` only: the API on `ERRAND_HTTP_PORT` (8080), the dashboard on `WEB_PORT` (3000). Postgres and the merchants are not published; `errand` reaches the merchants as `http://air:8090` and `http://shady:8090` on the compose network, whose subnet (`ERRAND_SUBNET`) the merchants trust, so the agent is not held to their 60/min per-IP limit.
- Data lives in the `pgdata` volume (databases `errand` and `errand_air`, the merchants' shared database). Keep it: a fresh merchant database starts its escrow-log cursor at the chain head, and one merchant key must never run against two databases. `down` keeps the volume; `down -v` deletes it.
- The public-demo caps in `deploy/.env.example` are low on purpose (3 agent runs per owner per hour, 40 per day, 10 drafts per owner per day, 100 in total); every draft is a paid model call.
- The images: the repository root `Dockerfile` builds both Go binaries into one Alpine image (`errand serve` by default, `aevumair serve` for the merchants); `web/Dockerfile` builds the dashboard (build from the repository root: `docker build -f web/Dockerfile .`). Neither contains configuration or secrets.

## Deploy the backend on a VPS, the web on Vercel

**Backend (VPS).** Same `deploy/.env` as above, without the web profile:

```sh
docker compose -f deploy/compose.yml up -d --build      # postgres, errand, air, shady
```

The defaults fit a 2-core / 4 GB machine (memory limits: Postgres 768 MB, errand 512 MB, each merchant 256 MB; logs rotate at 3 x 10 MB per container). The API listens on `127.0.0.1:${ERRAND_HTTP_PORT}` only; point your existing reverse proxy (TLS) at it, e.g. nginx:

```nginx
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_http_version 1.1;
    proxy_buffering off;          # agent console and /v1/stream are SSE
    proxy_read_timeout 1h;
}
```

In `deploy/.env` on the VPS:
- `ERRAND_PUBLIC_ORIGIN=https://<your-dashboard-host>`: the dashboard's URL as the browser shows it (the Vercel production domain or your custom domain), no path. The dashboard calls the API through its own same-origin `/api` rewrite, which forwards the browser's `Origin` unchanged, and signs SIWE messages with `domain` = `location.host` and `uri` = `location.origin`. errand accepts a sign-in only when the domain equals this origin's host and the URI's origin equals this origin, and refuses state-changing requests whose `Origin` differs (403 `bad-origin`). With `https` the session cookie is `Secure`; it is set for the dashboard host through the rewrite. One origin only: Vercel preview URLs (`*-git-*.vercel.app`) cannot sign in.
- `ERRAND_TRUST_PROXY`: `false` (the default) keys errand's per-IP limits (120 requests/min on unauthenticated and sponsored routes) on the proxy's address, so all visitors share one bucket: ample for a demo. `true` is safe here only because the API is reachable solely through your reverse proxy (published on `127.0.0.1`) **and** the proxy appends the peer address to `X-Forwarded-For` (nginx as above, Caddy's default); errand then reads the last entry. Requests that come through Vercel are then keyed by Vercel's egress address, not the visitor's. Never set `true` when the Next server is the entry point (its rewrite passes a client's `X-Forwarded-For` through verbatim).
- The caps (`ERRAND_AGENT_*`, `ERRAND_MAX_*`): keep the conservative example values for a public demo.

**Dashboard (Vercel).** Import the repository with **Root Directory `web/`** (keep "Include files outside the root directory" enabled: `next.config.ts` reads `../contracts/script/deployments/44005.json`), framework Next.js, Node.js 24 or newer; pnpm is picked up from `packageManager`. Environment variables (all public, all read at **build** time, so redeploy after changing them):

| Variable | Example | Meaning |
|---|---|---|
| `ERRAND_API_URL` | `https://api.example.com` | the VPS reverse proxy's public URL; target of the `/api` rewrite, baked into the build |
| `NEXT_PUBLIC_WC_PROJECT_ID` | `<walletconnect-project-id>` | optional; enables WalletConnect |
| `ERRAND_WEB_RPC_URL` | `https://rpc-test.qday.info` | optional; public RPC for the vault check |
| `ERRAND_WEB_FACTORY` | unset | optional; defaults to the committed factory |

Then set `ERRAND_PUBLIC_ORIGIN` on the VPS to the Vercel domain and restart errand (`docker compose -f deploy/compose.yml up -d errand`). Not verified on Vercel itself: that its external rewrite streams the SSE endpoints without buffering (the console falls back to polling `/steps` when a stream stalls) and how it fills `X-Forwarded-For`.

## Go backend

The `errand` binary (`task go:build` → `bin/errand`) has two commands:

- `errand migrate` applies the embedded Postgres migrations (needs only `ERRAND_DATABASE_URL`). `serve` also migrates on start.
- `errand serve` runs the relayer, the chain indexer and the HTTP API (`docs/api.md`) until SIGINT/SIGTERM. Only one `serve` may use a database at a time: it holds a Postgres advisory lock for its lifetime and a second instance exits with "another errand serve instance is using this database". On start the relayer binds the database's nonce state to its account; changing `ERRAND_RELAYER_PK` is refused while relay transactions of the old key are still queued or sent, and otherwise restarts the nonce sequence at the new account's pending nonce.

Configuration is read from `ERRAND_*` environment variables (`core/config`):

| Variable | Default | Meaning |
|---|---|---|
| `ERRAND_DATABASE_URL` | required | Postgres URL |
| `ERRAND_SESSION_SECRET` | required (serve) | owner cookie HMAC key, at least 32 bytes |
| `ERRAND_RELAYER_PK` | required (serve) | relayer private key (hex, `0x` optional); pays all gas, never logged |
| `ERRAND_RPC_URL` | `https://rpc-test.qday.info` | chain JSON-RPC endpoint (needs historical `eth_call`) |
| `ERRAND_CHAIN_ID` | `44005` | expected chain id |
| `ERRAND_DEPLOYMENTS` | `contracts/script/deployments/44005.json` | contract addresses and start block |
| `ERRAND_HTTP_ADDR` | `:8080` | HTTP listen address |
| `ERRAND_PUBLIC_ORIGIN` | `http://localhost:3000` | dashboard origin: SIWE domain/URI, CORS and CSRF check |
| `ERRAND_POLL_INTERVAL` | `2s` | indexer idle poll interval |
| `ERRAND_CONFIRMATIONS` | `2` | blocks the indexer stays behind the head |
| `ERRAND_INDEXER_BATCH` | `1000` | max blocks per `eth_getLogs` (1-10000; Aevum allows 1000) |
| `ERRAND_TRUST_PROXY` | `false` | take the client IP from the rightmost `X-Forwarded-For`; only behind a reverse proxy that is the sole ingress and appends the peer address. Next's `/api` rewrite does **not** append it (a client's header passes verbatim), so keep `false` when Next is the public entry (`docs/demo-runbook.md` §1.1a) |
| `ERRAND_MAX_VAULTS_PER_DAY` | `200` | sponsored vault deployments per 24 h |
| `ERRAND_MAX_RELAYS_PER_DAY` | `5000` | all sponsored relay transactions per 24 h |
| `ERRAND_MAX_GAS` | `6000000` | gas ceiling per sponsored transaction (100000-30000000), applied to the gas limit actually sent (estimate x 1.2); a call above it fails with `GasLimitTooHigh` and uses no nonce |
| `ERRAND_AGENT_ENABLED` | `true` | enable the agent feature |
| `ERRAND_AGENT_KEY_SECRET` | optional (needed to run the agent) | a set but malformed value stops `serve` at start-up (a missing one only disables the agent); base64 of 32 random bytes (`openssl rand -base64 32`); encrypts session keys at rest, never logged; losing it orphans stored keys of running tasks |
| `ANTHROPIC_API_KEY` | optional (needed to run the agent) | Anthropic API key for the agent; never logged |
| `ERRAND_AGENT_MODEL` | `claude-sonnet-5-5` | model the agent uses |
| `ERRAND_AGENT_MAX_RUNS_PER_DAY` | `200` | agent runs per 24 h across all owners (1-100000) |
| `ERRAND_AGENT_RUNS_PER_HOUR` | `5` | agent runs one owner may start per hour (1-100000) |
| `DEMO_USD_RATE` | `0.01` | demo tUSD8 per USD the agent converts budgets with and the API reports as `rate` (the merchants read the same variable) |
| `ERRAND_AGENT_DRAFTS_PER_OWNER_DAY` | `30` | task drafts (one paid model call each) per owner per rolling 24 h (1-100000) |
| `ERRAND_AGENT_DRAFTS_GLOBAL_DAY` | `500` | task drafts per rolling 24 h across all owners (1-100000) |
| `ERRAND_AIR_URLS` | `http://127.0.0.1:8090` | comma-separated merchant (air) base URLs, http(s), at most 8; use `127.0.0.1` rather than `localhost` (which may resolve to `::1`) |

At start `serve` logs one line saying whether the agent runs: `agent enabled model=<model> merchants=<number of ERRAND_AIR_URLS>`, `agent disabled`, or a WARN naming missing variables. On shutdown it stops the HTTP server and the agent runs first, then the relayer and indexer; it stops with an ERROR if the instance-lock connection is lost.

Agent live check (opt-in): `task agent:live` runs `agent/live_test.go`, which sends a handful of real prompts through intent drafting to the Anthropic API. It costs a few cents, needs `ANTHROPIC_API_KEY` in the environment (and `task db:up`), and is skipped unless `ERRAND_LIVE_LLM=1`; the normal test run never calls the API.

PostgreSQL 15 or newer is required (the schema uses `NULLS NOT DISTINCT`); `task db:up` runs 17.

Local dev database: `task db:up`, then `ERRAND_DATABASE_URL=postgres://errand:errand@localhost:55432/errand?sslmode=disable`. Tests that need Postgres read `ERRAND_TEST_DATABASE_URL` (default: the compose database above); each test gets its own schema, and the tests skip when it is unreachable (CI sets it to its service container). `core/store/migrations/0001_init.sql` was edited in place before the first deployment; a dev database created from an older version must be recreated (`task db:down && task db:up`).

### Merchant service

`cmd/aevumair` (`merchants/aevumair`) is a fictional flight merchant. `task air:serve` runs **Aevum Air** on `127.0.0.1:8090`; `task air:shady` runs **ShadyFly** from the same binary (`127.0.0.1:8091`, 15% markdown, key from `SHADY_MERCHANT_PK`). Quote and search are unauthenticated, so the merchants listen on loopback by default; to reach them from another host set `AIR_HTTP_ADDR` (e.g. `0.0.0.0:8090`) deliberately, behind a firewall that admits only the `errand serve` host. It searches the Duffel sandbox (test mode only), signs carts for a buyer's vault, watches the Escrow for paid carts, books the flight, calls `markFulfilled(orderKey, keccak256(bookingReference))`, and releases the funds after the dispute window. A booking failure cancels the escrow order (the buyer is refunded). Both merchants share the Errand database (all `air_*` rows are keyed by merchant address; one process per merchant key). Flight times in carts are the local time at the airport, labelled `Z`. Only bookable-owner, USD offers are sold; each Duffel offer request books once, so a booking that hits `offer_request_already_booked` or a gone offer re-searches once and books only an identical offer (flight number, departure, price). Price = Duffel total x (1 - markdown), in tUSD8 at `DEMO_USD_RATE`.

| Variable | Default | Meaning |
|---|---|---|
| `AIR_MERCHANT_PK` | required | merchant key (hex); signs carts and escrow transactions, needs gas; never logged |
| `DUFFEL_TEST_TOKEN` | required unless fake | Duffel token; must start with `duffel_test_` (live tokens refused); never logged |
| `AIR_FAKE_DUFFEL` | `0` | `1` = built-in fake catalogue (TPE->NRT, JFK->EWR, next 366 days), logged as FAKE at startup |
| `AIR_BOOKABLE_OWNERS` | `ZZ` | owner IATA codes sold; in Duffel test mode only Duffel Airways (`ZZ`) can be booked, real airlines fail with `airline_internal`; set but empty = no filter |
| `AIR_NAME` | `Aevum Air` | brand shown by `GET /air/info` |
| `AIR_HTTP_ADDR` | `127.0.0.1:8090` | listen address (loopback by default; expose deliberately) |
| `AIR_DATABASE_URL` | `ERRAND_DATABASE_URL` | Postgres URL (shared migrations) |
| `AIR_RPC_URL` | `ERRAND_RPC_URL` or `https://rpc-test.qday.info` | chain RPC |
| `AIR_DEPLOYMENTS` | `ERRAND_DEPLOYMENTS` or `contracts/script/deployments/44005.json` | contract addresses, start block |
| `ERRAND_CHAIN_ID` | `44005` | expected chain id |
| `DEMO_USD_RATE` | `0.01` | tUSD8 per USD |
| `AIR_RATE_PER_MIN` | `60` | requests per minute per client IP (the socket peer address; `X-Forwarded-For` is never read) |
| `AIR_RATE_BURST` | `AIR_RATE_PER_MIN` | bucket size per client IP |
| `AIR_TRUSTED_CLIENTS` | empty | comma list of IPs/CIDRs exempt from the per-IP limit, e.g. the host running `errand serve`; on one host list both loopback families, `127.0.0.1/32,::1/128` (loopback is not trusted implicitly; IPv4-mapped peers and prefixes are compared as IPv4); the per-vault quote cap still applies |
| `AIR_PRICE_MARKDOWN` | `0` | fraction taken off the Duffel price, 0 <= m < 1 |
| `AIR_QUOTE_TTL` | `10m` | cart expiry (chain time); the agent refuses carts expiring more than 1 h ahead |
| `AIR_FULFIL_WINDOW` | `30m` | cart `fulfillBy` (chain time); the agent refuses carts with `fulfillBy` more than 24 h ahead (`bad_fulfil_window`) |
| `AIR_CONFIRMATIONS` | `2` | blocks the log poller stays behind the head |
| `AIR_POLL_INTERVAL` | `2s` | fulfilment worker interval (release worker: 5x) |
| `AIR_RECONCILE_GIVE_UP` | `1h` | wall-clock upper bound only (stalled chain); reconciling an unknown Duffel outcome normally stops at `fulfillBy` - (`AIR_TX_TIMEOUT` + 2m) chain time, the buyer is refunded, the row ends `stuck`, and a 5-minute sweep (24 h) cancels the order if it surfaces |
| `AIR_RECONCILE_DELAY` | `150s` | wait after a Duffel create call with an unknown outcome before looking the order up (listing may lag) |
| `AIR_TX_TIMEOUT` | `90s` | escrow transaction receipt wait |
| `AIR_DEMO_PASSENGER_{TITLE,GENDER,GIVEN_NAME,FAMILY_NAME,BORN_ON,EMAIL,PHONE}` | fictional (`ms`, `f`, `Ada`, `Aevum`, `1990-01-01`, `ada.aevum@example.com`, `+14155550123`) | the only passenger data ever sent to Duffel. The phone must be a valid E.164 number: the sandbox rejects `+1 555…` area codes (`invalid_phone_number`, every booking refunded); `+14155550123` was accepted live |

A merchant database with no cursor and no quotes starts its escrow-log cursor at the chain head (one INFO line), so reuse the same merchant database across runs, and never run one merchant key against two databases (each would refund the other's orders as unquoted). An escrow order without a matching quote that is already released or refunded when seen is recorded and ignored. After a dispute the arbiter refunds, the booking is cancelled at Duffel like any unpaid booking (`dispute_refunded`). One process per merchant key: `serve` holds a per-merchant Postgres advisory lock (a second instance with the same key exits; different merchants share the database freely); the booking guard itself also compares `create_calls` on every write. Creates stop at `fulfillBy` - (`AIR_RECONCILE_DELAY` + `AIR_TX_TIMEOUT` + 2m); config refuses `AIR_FULFIL_WINDOW` - `AIR_QUOTE_TTL` below twice that. A hold booking (when instant payment is unavailable) is marked fulfilled while unpaid at Duffel: a real deployment needs an operator to pay it before `payment_required_by` (informational in the sandbox). `failure` in `GET /air/orders` is a code from `merchants/aevumair/failures.go` with a fixed `failureText`.

A booking the merchant will not be paid for is cancelled at Duffel only after the escrow is refunded; a failed cancel is retried by the follow-up sweep (5 min, backoff to 1 h, ERROR per failure) for 24 h, then the row shows `failure: unpaid_booking_needs_manual_cancel`. Logs never contain the Duffel token, the merchant key or a database password of 8+ characters. Demo chains must produce blocks on their own (e.g. `anvil --block-time 1`): several decisions wait for the chain head or chain time to advance (confirmations, the two-height check of an unexpected escrow status, deadlines, the dispute window).

API: `GET /air/info`, `POST /air/search`, `POST /air/quote`, `GET /air/orders/{orderKey}`, `GET /healthz`. All are unauthenticated: `GET /air/orders/{orderKey}` shows an order's booking reference and status to anyone who knows the order key, which is acceptable for the Duffel sandbox only (keep the merchant on loopback or behind a firewall); errors are `application/problem+json` with `type` `urn:aevumair:problem:*`. A Go client is `aevumair.NewClient`.

### End-to-end test

`task go:e2e` runs `e2e/` (build tag `e2e`, not part of `task go:test` or CI: it needs a live fork RPC, so CI only builds and vets it with `go vet -tags e2e ./e2e/`; run `task go:e2e:require` locally before a demo). It forks QDay Aevum testnet with `anvil --fork-url https://rpc-test.qday.info --chain-id 44005`, deploys PaymentChannel, Escrow and AgentVaultFactory against the real tUSD8 token, then drives the real relayer, indexer and HTTP API in process (SIWE login, vault creation, owner and session operations, approvals, SSE). It only reads from the public RPC; all transactions go to the local fork. Requirements: `anvil` on PATH (Foundry), `task db:up` (Postgres on port 55432) and network access to the RPC. The test skips with a message naming whichever is missing. Run it with:

```sh
task db:up
task go:e2e                 # go test -tags e2e -count=1 -timeout 10m ./e2e/...
E2E_FORK_BLOCK=<n> task go:e2e   # optional: fork at a fixed block (TestE2E and TestMainDemo)
task go:e2e:require              # E2E_REQUIRE=1: an unreachable RPC, missing anvil or Postgres FAILS instead of skipping
```

Without `E2E_REQUIRE=1` a missing prerequisite skips the tests and `go test` still prints `ok`, so use `task go:e2e:require` (or check for `--- PASS` with `-v`) whenever a green run must mean the suite actually ran.

`TestMainDemo` (`e2e/maindemo_*_test.go`, part of `task go:e2e`) runs the whole main demo on the same kind of fork: the real `errand serve` graph (relayer, indexer, API, agent service with Resume/Watch) and two real merchant services (Aevum Air and ShadyFly, `AIR_FAKE_DUFFEL=1`), with a scripted model instead of the Anthropic API. Each scenario drives the public API like the dashboard does (SIWE, draft, confirm, sign the createTask typed data, relay) and checks the chain and the API against each other. The scenarios are happy path and release, approval, blocked merchant (demo-mode prompt), Duffel failure and refund, the agent refusing an over-budget quote, the vault refusing a payment (daily limit, paused), restart mid-payment, second pay while in flight, draft and run caps, cross-owner isolation (an existence oracle), canonical draft budget, merchant rate limit and trusted clients, an on-chain task created after cancel, a merchant whose quotes have a far fulfilment deadline (refused), and a cancel while the payment is in flight (the payment fact is kept). The agent is built with `agent/wire.Build`, the same function `serve` uses. After every scenario it scans for leaked session keys. One scenario: `go test -tags e2e -count=1 -run 'TestMainDemo/^g_' -v ./e2e/`. The live checklist is `docs/demo-runbook.md`.

## Web dashboard

`web/` is the owner dashboard: Next.js 16 (App Router), React 19, TypeScript strict, Tailwind CSS v4, wagmi 3 + viem, TanStack Query. Design direction and tokens: `web/DESIGN.md`. The owner's wallet only signs (`personal_sign` for Sign-In with Ethereum, `eth_signTypedData_v4` for owner operations); the relayer sends every transaction.

```sh
task web:install          # pnpm install --frozen-lockfile (pnpm 12, Node >= 24)
task web:dev              # next dev on :3000, API at ERRAND_API_URL (default http://127.0.0.1:8080)
task web:typecheck / web:lint / web:test / web:build
task e2e:stack            # anvil + contracts (mock tUSD8) + db errand_e2e_web + errand serve + web on :3100
task web:e2e              # Playwright smoke; starts e2e:stack itself when :3100 is free
```

- **Owner operations.** Before asking the wallet to sign, the dashboard verifies the prepared payload: chain 44005, the AgentVault v1 domain of your own vault, the OwnerOp type, `keccak256(data) = dataHash`, nonce and deadline (future, at most 1 h ahead), and that the calldata decodes (`web/src/lib/vaultAbi.ts`) to exactly the requested function and arguments. It also requires `AgentVaultFactory.vaultOf(owner)`, read over the public RPC (`ERRAND_WEB_RPC_URL` / `ERRAND_WEB_FACTORY` at build; defaults are Aevum and the committed factory), to match the backend's vault; if that RPC is unreachable it proceeds and says so. It then shows a summary built from the decoded calldata, with full checksummed addresses. The rules are in `web/DESIGN.md` → Signing. A mismatch aborts with nothing signed. It also refuses to ask the wallet when the connected account is not the signed-in owner.
- **No compression in `next start`.** `web/next.config.ts` sets `compress: false`: Next's gzip buffered the proxied `text/event-stream` responses (the live console froze on step 01). Deploy the dashboard behind a proxy/CDN that compresses pages and assets; the API marks its streams `Cache-Control: no-cache, no-store, no-transform` and `X-Accel-Buffering: no`. If the stream still goes quiet for 6 s on a live task, the console polls `/steps` every 2 s until it delivers again.
- **Same-origin API.** The browser calls relative `/api/v1/...`; `web/next.config.ts` rewrites `/api/:path*` to `${ERRAND_API_URL}/:path*`. The rewrite forwards the browser's `Origin` and the backend's `Set-Cookie` unchanged and streams `/api/v1/stream` (SSE) without buffering under `next start`. `ERRAND_API_URL` is read at `next build` and **baked into the build** (`routes-manifest.json`), so make one build per environment (setting it only at `next start` has no effect). The build also needs `contracts/script/deployments/44005.json` (the landing page's contract addresses), or `ERRAND_WEB_DEPLOYMENTS` pointing at another deployments file. Run the backend with `ERRAND_PUBLIC_ORIGIN` equal to the dashboard origin (`http://localhost:3000` for `web:dev`), since SIWE `domain`/`uri` and the CSRF `Origin` check use it.
- **Public env.** Every variable the dashboard reads is listed, with its default, in `web/.env.example` (no secrets; copy it to `web/.env.local` and uncomment what you need). `NEXT_PUBLIC_WC_PROJECT_ID` (optional) enables WalletConnect; without it only injected wallets are offered, and a phone is told to open the page in its wallet's in-app browser. Contract addresses on the landing page come from `contracts/script/deployments/44005.json` at build time (`ERRAND_WEB_DEPLOYMENTS` overrides the path). No secret reaches the client bundle; `localStorage` holds only the theme preference (wagmi's reconnect state is a non-auth cookie, the session cookie is HttpOnly).
- **Content-Security-Policy** (per request, `web/src/proxy.ts`, nonce-based, so every page renders dynamically): `default-src 'self'; script-src 'self' 'nonce-…' 'strict-dynamic'` (+ `'unsafe-eval'` in dev only); `style-src 'self' 'nonce-…'` (dev: `'self' 'unsafe-inline'` for the dev overlay); `style-src-attr 'unsafe-inline'` (React style attributes for meters); `img-src 'self' data: blob:`; `font-src 'self'` (fonts self-hosted by `next/font`); `connect-src 'self' https://rpc-test.qday.info` (+ WalletConnect relay/RPC hosts when the project id is set, + `ws:` in dev); `frame-src 'none'` (WalletConnect verify hosts when enabled); `object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'`. Injected wallets work because extensions inject their provider from content scripts, outside page CSP. Static headers from `next.config.ts`: `X-Content-Type-Options`, `Referrer-Policy`, `X-Frame-Options: DENY`, `Cross-Origin-Opener-Policy: same-origin-allow-popups`, `Permissions-Policy`, `Strict-Transport-Security`.
- **E2E stack** (`scripts/demo-stack.sh`): anvil `--chain-id 44005` on a free port; `forge create` of `MockTUSD8`, `PaymentChannel`, `Escrow` and `AgentVaultFactory` (same constructor args as `Deploy.s.sol`, no Solidity changes) with a temp deployments file; drops and recreates database `errand_e2e_web` in the compose Postgres; builds `errand` and runs `serve` with `ERRAND_PUBLIC_ORIGIN=http://localhost:3100`, `ERRAND_CONFIRMATIONS=0`, `ERRAND_POLL_INTERVAL=500ms`, `ERRAND_AGENT_ENABLED=false` and anvil's first dev key as relayer; then `next build` + `next start` on :3100 (`WEB_MODE=dev` for `next dev`). If the Go tree does not build, it stops unless `E2E_ALLOW_FALLBACK=1`, in which case it builds from a worktree of `c7d8099` and prints a loud warning. The web build gets explicit env only (`ERRAND_API_URL`, `ERRAND_WEB_DEPLOYMENTS`, an empty `NEXT_PUBLIC_WC_PROJECT_ID`), which overrides anything in `web/.env*`. Everything stops on exit. The Playwright spec injects an EIP-1193 test wallet that refuses `eth_sendTransaction` and asserts it was never asked; with `E2E_SCREENSHOTS=1` it rewrites the committed screenshots in `web/e2e/screenshots/` (off by default so runs don't dirty the tree). A second test runs with the wallet on chain 1: the network badge is informational, sign-in and owner ops still work, and the dashboard never asks to switch chains.
- **Pages.**
  - `/vault`: funds, rules, payees, pause.
  - `/tasks`: the owner's agent tasks with their status.
  - `/tasks/new`: one sentence → the AI's draft as an editable form → sign once.
    - Budget first; every USD figure has its tUSD8 equivalent at the demo rate.
    - Merchants show their state from the vault's indexed payee list.
    - An optional "blocked-purchase demo" lets the agent try a non-allowlisted merchant.
  - `/tasks/[id]`: the live console.
    - The steps come from `/steps`, then the `/stream` SSE; the client backs off and resumes from the last seq.
    - Search and quote cards; payment rows: paid, needs approval (inline Approve/Reject), blocked by your vault.
    - The task's budget meter (committed vs remaining); the booking result; cancel and close task.
  - `/approvals`: one-handed approve/reject cards and a decided history.
  - `/orders`: escrow orders joined with the merchant's status; confirm receipt or dispute while the dispute window is open (the pill reads "Delivered" once it has closed).
- **Gas.** Signing in and every owner operation only take a signature (the relayer pays). Funding the vault is the one transaction the owner sends: a normal tUSD8 transfer that needs a little tQDAY for gas (both from the QDay faucet linked on the vault page).
- **Creating a task is verified like any owner op.** The confirm response (`POST /v1/agent/tasks/{id}/confirm`) is injected into `runOwnerOp` and checked against what the owner confirmed:
  - USD → tUSD8 at the shown rate, which must be at most 1 tUSD8 per USD;
  - merchants sorted bytewise; `hotAllowance` 0; the expiry window;
  - the constraints hash recomputed from the confirmed constraints (`core/commerce` canonical JSON);
  - the intent struct hash recomputed from the verified fields.
  It is then verified with `verifyPrepared`, including the USD cross-check.
  Approvals, orders and close task are id-only ops. Their summaries show the dashboard's indexed record under "From the dashboard (not part of the signature)".
- **Agent off.** With `ERRAND_AGENT_ENABLED=false` (the e2e stack), `/tasks` and drafting show "The agent is not configured on this server." without technical detail; approvals and orders work.
- **Fixture mode** (`web/e2e/agent.spec.ts`, `web/e2e/fixtures/`): a real sign-in and a real vault on the stack.
  - Playwright `page.route` serves recorded agent JSON shaped like `docs/api.md` and a scripted step stream: search → blocked at ShadyFly → quote at Aevum Air → needs approval → approved inline by the test wallet → paid → booked.
  - This lets the console be exercised and screenshotted without an LLM or a merchant.
  - Run `task web:e2e` (or `cd web && E2E_SCREENSHOTS=1 pnpm e2e e2e/agent.spec.ts` to rewrite the screenshots).
