# Errand

Send your AI on errands — not with your wallet.

Errand is an agent-payment platform on QDay Aevum testnet (chainId 44005): agents pay for work with scoped, signed authorizations instead of holding a wallet. Solidity contracts live in `contracts/` (Foundry, Solidity 0.8.28, EVM `shanghai`).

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
| `ERRAND_TRUST_PROXY` | `false` | take the client IP from the rightmost `X-Forwarded-For` (only behind a proxy that appends it) |
| `ERRAND_MAX_VAULTS_PER_DAY` | `200` | sponsored vault deployments per 24 h |
| `ERRAND_MAX_RELAYS_PER_DAY` | `5000` | all sponsored relay transactions per 24 h |
| `ERRAND_MAX_GAS` | `6000000` | gas ceiling per sponsored transaction (100000-30000000), applied to the gas limit actually sent (estimate x 1.2); a call above it fails with `GasLimitTooHigh` and uses no nonce |
| `ERRAND_AGENT_ENABLED` | `true` | enable the agent feature |
| `ERRAND_AGENT_KEY_SECRET` | optional (needed to run the agent) | base64 of 32 random bytes (`openssl rand -base64 32`); encrypts session keys at rest, never logged; losing it orphans stored keys of running tasks |
| `ANTHROPIC_API_KEY` | optional (needed to run the agent) | Anthropic API key for the agent; never logged |
| `ERRAND_AGENT_MODEL` | `claude-sonnet-5-5` | model the agent uses |
| `ERRAND_AGENT_MAX_RUNS_PER_DAY` | `200` | agent runs per 24 h across all owners (1-100000) |
| `ERRAND_AIR_URLS` | `http://localhost:8090` | comma-separated merchant (air) base URLs, http(s), at most 8 |

Agent live check (opt-in): `task agent:live` runs `agent/live_test.go`, which sends a handful of real prompts through intent drafting to the Anthropic API. It costs a few cents, needs `ANTHROPIC_API_KEY` in the environment (and `task db:up`), and is skipped unless `ERRAND_LIVE_LLM=1`; the normal test run never calls the API.

PostgreSQL 15 or newer is required (the schema uses `NULLS NOT DISTINCT`); `task db:up` runs 17.

Local dev database: `task db:up`, then `ERRAND_DATABASE_URL=postgres://errand:errand@localhost:55432/errand?sslmode=disable`. `core/store/migrations/0001_init.sql` was edited in place before the first deployment; a dev database created from an older version must be recreated (`task db:down && task db:up`).

### Merchant service

`cmd/aevumair` (`merchants/aevumair`) is a fictional flight merchant. `task air:serve` runs **Aevum Air** on `:8090`; `task air:shady` runs **ShadyFly** from the same binary (`:8091`, 15% markdown, key from `SHADY_MERCHANT_PK`). It searches the Duffel sandbox (test mode only), signs carts for a buyer's vault, watches the Escrow for paid carts, books the flight, calls `markFulfilled(orderKey, keccak256(bookingReference))`, and releases the funds after the dispute window. A booking failure cancels the escrow order (the buyer is refunded). Both merchants share the Errand database (all `air_*` rows are keyed by merchant address; one process per merchant key). Flight times in carts are the local time at the airport, labelled `Z`. Only USD offers are sold; price = Duffel total x (1 - markdown), in tUSD8 at `DEMO_USD_RATE`.

| Variable | Default | Meaning |
|---|---|---|
| `AIR_MERCHANT_PK` | required | merchant key (hex); signs carts and escrow transactions, needs gas; never logged |
| `DUFFEL_TEST_TOKEN` | required unless fake | Duffel token; must start with `duffel_test_` (live tokens refused); never logged |
| `AIR_FAKE_DUFFEL` | `0` | `1` = built-in fake catalogue (TPE->NRT, JFK->EWR, next 366 days), logged as FAKE at startup |
| `AIR_NAME` | `Aevum Air` | brand shown by `GET /air/info` |
| `AIR_HTTP_ADDR` | `:8090` | listen address |
| `AIR_DATABASE_URL` | `ERRAND_DATABASE_URL` | Postgres URL (shared migrations) |
| `AIR_RPC_URL` | `ERRAND_RPC_URL` or `https://rpc-test.qday.info` | chain RPC |
| `AIR_DEPLOYMENTS` | `ERRAND_DEPLOYMENTS` or `contracts/script/deployments/44005.json` | contract addresses, start block |
| `ERRAND_CHAIN_ID` | `44005` | expected chain id |
| `DEMO_USD_RATE` | `0.01` | tUSD8 per USD |
| `AIR_PRICE_MARKDOWN` | `0` | fraction taken off the Duffel price, 0 <= m < 1 |
| `AIR_QUOTE_TTL` | `10m` | cart expiry (chain time) |
| `AIR_FULFIL_WINDOW` | `30m` | cart `fulfillBy` (chain time) |
| `AIR_CONFIRMATIONS` | `2` | blocks the log poller stays behind the head |
| `AIR_POLL_INTERVAL` | `2s` | fulfilment worker interval (release worker: 5x) |
| `AIR_RECONCILE_GIVE_UP` | `20m` | stop reconciling an unknown Duffel outcome (always before `fulfillBy` - 2m); the row ends `stuck` and the buyer is refunded |
| `AIR_RECONCILE_DELAY` | `150s` | wait after a Duffel create call with an unknown outcome before looking the order up (listing may lag) |
| `AIR_TX_TIMEOUT` | `90s` | escrow transaction receipt wait |
| `AIR_DEMO_PASSENGER_{TITLE,GENDER,GIVEN_NAME,FAMILY_NAME,BORN_ON,EMAIL,PHONE}` | fictional (`ms`, `f`, `Ada`, `Aevum`, `1990-01-01`, `ada.aevum@example.com`, `+15555550123`) | the only passenger data ever sent to Duffel |

API: `GET /air/info`, `POST /air/search`, `POST /air/quote`, `GET /air/orders/{orderKey}`, `GET /healthz`; errors are `application/problem+json` with `type` `urn:aevumair:problem:*`. A Go client is `aevumair.NewClient`.

### End-to-end test

`task go:e2e` runs `e2e/` (build tag `e2e`, not part of `task go:test` or CI). It forks QDay Aevum testnet with `anvil --fork-url https://rpc-test.qday.info --chain-id 44005`, deploys PaymentChannel, Escrow and AgentVaultFactory against the real tUSD8 token, then drives the real relayer, indexer and HTTP API in process (SIWE login, vault creation, owner and session operations, approvals, SSE). It only reads from the public RPC; all transactions go to the local fork. Requirements: `anvil` on PATH (Foundry), `task db:up` (Postgres on port 55432) and network access to the RPC. The test skips with a message naming whichever is missing. Run it with:

```sh
task db:up
task go:e2e                 # go test -tags e2e -count=1 -timeout 10m ./e2e/...
E2E_FORK_BLOCK=<n> task go:e2e   # optional: fork at a fixed block
```
