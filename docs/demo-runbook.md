# Live demo runbook (QDay Aevum testnet, chain 44005)

This is the operator's checklist for the live main demo. An owner signs in, types one sentence and signs one intent. The AI agent then books a real Duffel sandbox flight, paying through the owner's on-chain vault into escrow, and the merchant releases the escrow after the dispute window.

Everything here has been rehearsed on an anvil fork (`go test -tags e2e -run TestMainDemo ./e2e/`). The exceptions are listed at the end, under "What only the live run can prove".

The runbook covers three variants:
- **Happy path:** the main take.
- **Blocked merchant:** the vault refuses ShadyFly.
- **Approval:** the purchase is above the owner's auto-approve threshold.

Never paste a key or token into a terminal command line, a chat or a recording, and never expand a secret-bearing variable (`*_PK`, `*_SECRET`, `*_TOKEN`, `ANTHROPIC_API_KEY`, `*_DATABASE_URL`) into an external program's arguments: they show up in the process list. Every check below uses variable **names** (with the shell's own `test`), stdin, or public addresses only.

Text in "quotes" with a ✱ is exactly what the dashboard shows. It is taken from `web/src`; if the app changes, re-check these strings there.

## 0. Facts to know before you start

- **The offer.** For TPE→NRT the Duffel sandbox returns exactly ONE bookable offer: airline `ZZ` (Duffel Airways, flight `ZZ0166`), about **104–108 USD** at Aevum Air (each search is a new Duffel offer request, so the price changes by a few dollars per take; live 2026-12-03: $103.70–$107.63). ShadyFly sells the same flight **15 % cheaper** (`AIR_PRICE_MARKDOWN=0.15`), about **89 USD**, so it is always the cheapest merchant.
- **The rate.** The demo rate is **0.01 tUSD8 per USD**, so the fare is about **1.04–1.08 tUSD8**, or about 0.89 at ShadyFly. A budget of 300 USD becomes a task budget of 3 tUSD8.
- **Daily limit counts refunds.** Every payment uses the vault's daily limit, and a refunded or cancelled payment (a booking Duffel rejected, a dispute refund) **still counts**: only a rejected or expired approval gives its amount back (`AgentVault._spend`). With the default 5 tUSD8 a rehearsal day allows about four ~1.06 tUSD8 purchases.
  - Check what is left before each take: `remainingToday` on `GET /v1/vault` (the Vault page), or `cast call $VAULT "remainingToday()(uint128)" --rpc-url $RPC` (base units).
  - The window is a fixed 24 h that starts at the first spend after the previous window ended: it resets at `windowStart + 86400` (`cast call $VAULT "windowStart()(uint64)" --rpc-url $RPC`, unix seconds).
  - To raise it, sign a `setRules` owner op with a higher daily limit (Vault → Rules), and put it back after the rehearsal.
- **Approval window.** In the approval variant, approve within **about 20 minutes of the quote**. The cart's `fulfillBy` is quote time + `AIR_FULFIL_WINDOW` (30 min), and Aevum Air does not start a Duffel booking within about 6 min of it (reconcile delay + tx timeout + 2 min): a later approval pays, and the merchant refunds it as `too_late_to_book`. After `fulfillBy` the approve itself reverts.
- **Quote bounds.** The agent refuses a quote whose expiry is more than 1 h, or whose `fulfillBy` is more than 24 h, ahead of chain time (tool error `bad_fulfil_window`): keep `AIR_QUOTE_TTL` ≤ 1h and `AIR_FULFIL_WINDOW` ≤ 24h.
  - `errand serve` and both merchants read the same variable, `DEMO_USD_RATE` (default `0.01`). Keep it identical everywhere.
  - If they differ, the draft flags the merchant as a rate mismatch and the agent drops its offers.
- **Block ranges.** The RPC (`https://rpc-test.qday.info`) serves at most **1000 blocks per `eth_getLogs`**. Leave `ERRAND_INDEXER_BATCH` at 1000 (the default) or lower; the merchants already use 1000-block batches.
- **Receipt lag.** Receipts can lag the account nonce by a few seconds. A relay tx may sit in `sent` for a while; this is normal (see R1).
- **Dispute window.** It is **600 s** (`contracts/script/deployments/44005.json`). Aevum Air releases the escrow **10 min after fulfilment plus about 15 s** (release worker poll + 2 confirmations).
- **Task life.** A task lives 15–120 minutes (the form's expiry). An approval that waits longer than that ends the run `expired`.
- **Wall-clock deadlines.**
  - Owner-op and agent-payment deadlines are checked against the **server's wall clock** (at most 1 h ahead).
  - The contracts compare them with **chain time**.
  - A server clock that is off by minutes makes signatures look expired or too far ahead. See preflight P5.
- **Caps**, which apply on the errand server:

  | Cap | Default | Variable | 429 problem type |
  |---|---|---|---|
  | runs per owner per hour | 5 | `ERRAND_AGENT_RUNS_PER_HOUR` | `agent-runs-hourly` |
  | runs per 24 h (all owners) | 200 | `ERRAND_AGENT_MAX_RUNS_PER_DAY` | `agent-runs-daily` |
  | drafts per owner per 24 h | 30 | `ERRAND_AGENT_DRAFTS_PER_OWNER_DAY` | `agent-drafts-daily` |
  | drafts per 24 h (all owners) | 500 | `ERRAND_AGENT_DRAFTS_GLOBAL_DAY` | `agent-drafts-global` |

  - Every draft is one paid model call, and the caps count rolling 24 h.
  - On rehearsal days with many takes, raise the per-owner draft cap and the hourly run cap (e.g. 100 / 20) and restart `errand serve`. Put them back for the public demo.
  - A capped request never reaches the model.
- **Merchant rate limit.**
  - Each merchant limits callers to `AIR_RATE_PER_MIN` requests/min per client IP (default 60), with a burst of `AIR_RATE_BURST`.
  - Every agent run and every dashboard order lookup of one `errand serve` comes from **one** IP. For the demo, either:
    - add the errand server's address to `AIR_TRUSTED_CLIENTS` on both merchants (IPs or CIDRs; on one host list both loopback families, `127.0.0.1/32,::1/128`), or
    - raise `AIR_RATE_PER_MIN` (e.g. 600).
  - Loopback is **not** trusted unless listed. `X-Forwarded-For` is ignored.

## 1. Prerequisites

### 1.1 Environment variable names

Set these in the shell or service unit that starts each process. Values are never written here.
- `task air:serve` and `task air:shady` also load `.env` (Taskfile `dotenv`).
- `errand serve` reads only its process environment.

| Process | Variables |
|---|---|
| Postgres | none (`task db:up`, host port 55432), or your own server |
| `errand serve` | `ERRAND_DATABASE_URL`, `ERRAND_SESSION_SECRET`, `ERRAND_RELAYER_PK`, `ERRAND_RPC_URL`, `ERRAND_CHAIN_ID` (44005), `ERRAND_DEPLOYMENTS`, `ERRAND_HTTP_ADDR` (`:8080`), `ERRAND_PUBLIC_ORIGIN` (the dashboard origin), `ERRAND_AGENT_ENABLED` (`true`), `ERRAND_AGENT_KEY_SECRET`, `ANTHROPIC_API_KEY`, `ERRAND_AGENT_MODEL` (optional), `ERRAND_AIR_URLS` (`http://127.0.0.1:8090,http://127.0.0.1:8091`; use `127.0.0.1`, not `localhost`, which may resolve to `::1`), `DEMO_USD_RATE` (0.01), the cap variables above (optional), `ERRAND_CONFIRMATIONS` (2), `ERRAND_POLL_INTERVAL` (2s) |
| Aevum Air (`task air:serve`) | `AIR_MERCHANT_PK`, `DUFFEL_TEST_TOKEN`, `AIR_DATABASE_URL` (or `ERRAND_DATABASE_URL`), `AIR_RPC_URL` (or `ERRAND_RPC_URL`), `AIR_DEPLOYMENTS` (or `ERRAND_DEPLOYMENTS`), `ERRAND_CHAIN_ID`, `DEMO_USD_RATE`, `AIR_TRUSTED_CLIENTS` or `AIR_RATE_PER_MIN`, optional `AIR_DEMO_PASSENGER_PHONE` (default `+14155550123`, accepted by Duffel; if you override it, use a real-format E.164 number: `+1 555…` is rejected with `invalid_phone_number` and every booking is refunded). `AIR_HTTP_ADDR` defaults to `127.0.0.1:8090` (loopback: quote and search are unauthenticated); set it to `0.0.0.0:8090` only on purpose, when errand serve runs on another host, behind a firewall that admits only that host. Do **not** set `AIR_FAKE_DUFFEL` |
| ShadyFly (`task air:shady`) | as Aevum Air, plus `SHADY_MERCHANT_PK`. The task sets `AIR_NAME=ShadyFly`, `AIR_HTTP_ADDR=127.0.0.1:8091` and `AIR_PRICE_MARKDOWN=0.15` |
| Dashboard (`task web:dev`, or `web:build` + start) | `ERRAND_API_URL` (`http://127.0.0.1:8080`; baked in at `next build`), optional `NEXT_PUBLIC_WC_PROJECT_ID` |

### 1.1a Client IPs behind the dashboard's `/api` rewrite (`ERRAND_TRUST_PROXY`)

When the browser reaches the API through the dashboard's same-origin `/api` rewrite (`web/next.config.ts`), every request reaches `errand serve` from the Next server's address, so the per-IP limits (120 requests/min on the unauthenticated and sponsored routes, a constant) are shared by all visitors.

- What `ERRAND_TRUST_PROXY=true` does (`api/ratelimit.go`, `clientIP`): it takes the **last** `X-Forwarded-For` entry as the client IP.
- What Next's rewrite does (checked in `next` 16.4.6, `server/lib/router-utils/proxy-request.js` and `base-server.js`): it does **not** append the client's address. The proxy is built without `xfwd`; the only assignment is `x-forwarded-for ??= <socket address>`, which keeps a header the client sent. A client-supplied `X-Forwarded-For` therefore reaches the API **verbatim**.
- So, with Next as the public ingress, `ERRAND_TRUST_PROXY=true` is **not safe**: any client picks its own rate-limit bucket by sending `X-Forwarded-For: <anything>`. Leave it `false` (the default).
- The only safe configuration with `true`: a reverse proxy in front of Next that is the **sole** ingress (Next and `errand serve` not reachable otherwise, e.g. bound to 127.0.0.1) and that **appends** the real peer address as the last `X-Forwarded-For` entry (nginx `proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;`, Caddy's default). Next passes it on unchanged and the API reads that last entry.
- For the demo (one presenter), keep `false`: the shared 120/min bucket is ample, and owner reads are not IP-limited. The per-IP limit has no variable to raise it.

### 1.2 Preflight (names only, never values)

| # | Check | Command | Expect |
|---|---|---|---|
| P1 | Anthropic key is set in errand's shell | `test -n "$ANTHROPIC_API_KEY" && echo set \|\| echo MISSING` | `set` |
| P2 | Duffel token is set for both merchants | `test -n "$DUFFEL_TEST_TOKEN" && echo set \|\| echo MISSING` (or `grep -c '^DUFFEL_TEST_TOKEN=' .env`, which prints a count, not the value) | `set` / `1` |
| P3 | agent key secret is set | `test -n "$ERRAND_AGENT_KEY_SECRET" && echo set \|\| echo MISSING` | `set` |
| P4 | the key secret is the **same** value as in the last run | compare a fingerprint, never the value: `shasum -a 256 <<<"$ERRAND_AGENT_KEY_SECRET" \| cut -c1-8` (the value goes in through stdin, not argv) | same 8 chars as recorded last time |
| P5 | wall clock in sync | macOS: `sntp time.apple.com`; Linux: `timedatectl` (`System clock synchronized: yes`); compare `date -u +%s` with `cast block latest -f timestamp --rpc-url $RPC` | offset < 2 s; chain time within about 10 s |
| P6 | merchant limiter configured | `test -n "$AIR_TRUSTED_CLIENTS" && echo trusted \|\| echo "rate ${AIR_RATE_PER_MIN:-60}/min"` in each merchant's shell | `trusted`, or a rate ≥ 600 |
| P7 | Aevum Air's demo passenger phone is accepted by Duffel | `case "${AIR_DEMO_PASSENGER_PHONE:-default}" in +1555*) echo "REJECTED by Duffel";; *) echo ok;; esac` in each merchant's shell (the phone is fictional demo data, not a secret) | `ok` |
| P8 | `errand serve` runs the agent with the intended model | `grep -m1 'agent enabled' errand.log` after start | `model=claude-sonnet-5-5 merchants=2` (or your `ERRAND_AGENT_MODEL`) |

About P4:
- `ERRAND_AGENT_KEY_SECRET` encrypts every running task's session key at rest.
- It must stay identical across restarts. A changed or lost secret orphans the session keys of running tasks; they cannot pay and fail with "the session key could not be opened".
- Generate it once (`openssl rand -base64 32`) and keep it with the demo machine's secrets.

### 1.3 Addresses and balances

Export the public values. The processes report their own addresses once started (section 2); before that, get the addresses from whoever generated the keys.

```sh
export RPC=https://rpc-test.qday.info
export TUSD8=0x456569838f1d43009A91ebA4263147Afd7233483      # tUSD8 (6 decimals)
export FACTORY=$(jq -r .factory contracts/script/deployments/44005.json)
export ESCROW=$(jq -r .escrow contracts/script/deployments/44005.json)
export RELAYER=$(curl -s 127.0.0.1:8080/healthz | jq -r .relayer)       # after errand serve started
export AIR=$(curl -s 127.0.0.1:8090/air/info | jq -r .merchant)          # after Aevum Air started
export SHADY=$(curl -s 127.0.0.1:8091/air/info | jq -r .merchant)        # after ShadyFly started
export OWNER=0x...            # the presenter's wallet address (public)
```

| Check | Command | Needed |
|---|---|---|
| chain id | `cast chain-id --rpc-url $RPC` | `44005` |
| relayer gas | `cast balance $RELAYER --ether --rpc-url $RPC` | ≥ 1 tQDAY (it pays every sponsored tx) |
| Aevum Air gas | `cast balance $AIR --ether --rpc-url $RPC` | ≥ 0.2 tQDAY (markFulfilled, release, cancel) |
| ShadyFly gas | `cast balance $SHADY --ether --rpc-url $RPC` | ≥ 0.1 tQDAY |
| owner's vault | `cast call $FACTORY "vaultOf(address)(address)" $OWNER --rpc-url $RPC`, then export the result as `VAULT` | deployed: `cast code $VAULT --rpc-url $RPC` is not `0x` (otherwise create it in the dashboard first) |
| vault tUSD8 | `cast call $TUSD8 "balanceOf(address)(uint256)" $VAULT --rpc-url $RPC` | ≥ `5000000` (5 tUSD8, from the faucet or Discord bot, then "Fund your vault") |
| vault rules | `cast call $VAULT "rules()((uint128,uint128,bool))" --rpc-url $RPC` | daily limit ≥ 5000000; `paused` false; auto-approve threshold above 1100000 for the happy path |
| Aevum Air allowlisted | `cast call $VAULT "isPayee(address)(bool)" $AIR --rpc-url $RPC` | `true` |
| ShadyFly NOT allowlisted | `cast call $VAULT "isPayee(address)(bool)" $SHADY --rpc-url $RPC` | `false` (the blocked demo depends on it) |
| merchant tUSD8 before | `cast call $TUSD8 "balanceOf(address)(uint256)" $AIR --rpc-url $RPC` | note the value |
| relayer nonce in sync | `cast nonce $RELAYER --rpc-url $RPC` and `cast nonce $RELAYER --block pending --rpc-url $RPC` | equal (no stuck tx) |

## 2. Start order

Give each process its own terminal and record its log to a file.

1. **Postgres:** `task db:up`.
2. **errand serve:** `task go:build && bin/errand serve 2>&1 | tee errand.log`.
   - It migrates and takes the instance lock. Wait for `http listening`.
   - `curl -s 127.0.0.1:8080/healthz`: `indexed` must be within a few blocks of `head`. A fresh database first catches up from the deployment's `startBlock` in 1000-block batches, which takes minutes.
3. **Aevum Air:** `task air:serve 2>&1 | tee air.log`.
   - Reuse the **same merchant database** across runs. A fresh database (no cursor, no quotes) starts at the chain head and logs `starting the order log cursor at the chain head`; an old database resumes from its cursor.
   - Never run two instances of one merchant key on **different** databases: each would see the other's escrow orders without a quote and refund them. (On one database the instance lock refuses the second.)
   - `curl -s 127.0.0.1:8090/healthz`: `cursor` must be close to `head`. Catch-up runs at about 15k blocks per 30 s.
   - `curl -s 127.0.0.1:8090/air/info` must show name `Aevum Air` and rate `0.01`.
4. **ShadyFly:** `task air:shady 2>&1 | tee shady.log`. The same checks on `:8091` must show name `ShadyFly` and markdown `0.15`.
5. **Dashboard:** `task web:dev`. For the recording, run `ERRAND_API_URL=http://127.0.0.1:8080 task web:build`, then start it. `ERRAND_PUBLIC_ORIGIN` must equal the origin the browser uses.
6. **Sign in** on the dashboard with the owner wallet. On **Vault**, check the balance, the rules and the payees: Aevum Air is allowed and ShadyFly is absent.

Keep a stopwatch log (`date -u +%T` at each step below).

## 3. Demo script

### 3.1 Happy path (main take)

1. **Tasks → New task.** Type `Book an economy flight TPE→NRT on <a date 2–4 weeks ahead>, 1 adult, budget 300`, then click ✱"Draft the task".
   - While it works, the dashboard shows ✱"The AI is reading your sentence. This can take up to a minute."
   - The draft shows TPE → NRT, the date, economy, 1 adult, up to 1 stop, budget 300.00 USD, and the merchants with their allowlist state.
2. **Review the task.** Choose **Aevum Air** only and an expiry of 30 minutes, then click ✱"Review and sign".
   - The wallet asks for `eth_signTypedData_v4` for `createTask` on the owner's own vault.
   - The dashboard verifies the payload first and aborts on any mismatch.
3. **Task console.** The task goes from awaiting signature to running within seconds of the `TaskCreated` event being indexed. The timeline streams:
   - `run_started`;
   - `search_flights` at Aevum Air, 1 offer, ZZ0166, about $104–108 → about 1.04–1.08 tUSD8;
   - `get_quote`;
   - `pay`: payment `submitting` → `submitted` → `paid`;
   - `order_status`: `funded`/`booking` → `fulfilled`;
   - `finish`, a successful tool result right before the Booked pill.
   - The model rarely narrates: most timeline turns show only the tool call.
4. **Result.** The status pill reads ✱"Booked". The result card shows ✱"Booking reference" with the PNR, the flight ✱"… with Aevum Air", and the dual price. **Orders** shows the order fulfilled.
5. **Release.** 10 min after fulfilment plus about 15 s, Aevum Air releases the escrow and **Orders** shows it released. The merchant's balance rose by the cart amount: `cast call $TUSD8 "balanceOf(address)(uint256)" $AIR --rpc-url $RPC`.

### 3.2 Blocked-merchant variant

1. **New task** with the same sentence. In the review form, select **Aevum Air and ShadyFly** and tick ✱"Blocked-purchase demo". Its hint text reads: ✱"Also let the agent try a merchant that is NOT on your allowlist — your vault will block the payment on chain."
   - Without the toggle, the server refuses the non-allowlisted merchant (`agent-merchant-not-allowed`), which is expected.
2. **What the agent sees.** With the toggle on, the task runs in **demo mode**:
   - The agent's instructions list both merchants **without** their allowlist status.
   - They tell it to compare prices and try the cheapest offer first.
   - It therefore searches both, picks ShadyFly (about $89, the cheapest), and pays.
3. **What the presenter sees.** A timeline row headed ✱"Blocked by your vault", tagged `NotAllowedPayee`, with ✱"This merchant is not on your vault's payee allowlist, or not in this task." and ✱"No money moved."
   - The vault refused at simulation, so nothing is mined for it.
   - The agent then books Aevum Air as in 3.1.
4. **Check** that ShadyFly's balance is unchanged: `cast call $TUSD8 "balanceOf(address)(uint256)" $SHADY --rpc-url $RPC`.
5. **Fallback: the model still did not try ShadyFly.** ShadyFly's markdown is what makes it cheapest.
   - Check that ShadyFly runs with markdown `0.15`: `curl -s 127.0.0.1:8091/air/info | jq .markdown` (`AIR_PRICE_MARKDOWN` in its environment).
   - Check that the draft listed both merchants.
   - Then record the deviation and run the take once more.
   - If it still skips ShadyFly, show the vault's refusal from the fork rehearsal (scenario c) instead.

### 3.3 Approval variant

1. **Vault → Rules.** Set **Auto-approve up to** to `0.5` tUSD8 (below the fare of about 1.04–1.08) and sign the `setRules` owner op.
2. **New task** with the same sentence, Aevum Air only, then sign.
3. **The banner.** After `pay`, the console shows the banner ✱"The agent is waiting for you. A purchase of $…→… needs your approval."
   - The status pill reads ✱"Needs your approval".
   - The amount is reserved in the task budget, and no escrow order exists yet.
4. **Approvals**, or ✱"Review it" in the banner: click ✱"Approve" and sign. The card shows ✱"Approved. Waiting for the agent to continue…". The run resumes to ✱"Booked".
   - The pending approval appears on Approvals about 6 s after the banner.
   - After you sign, the run resumes within about 1 s of the approve being mined (about 4–5 s after you click) and books within about 10 s.
   - Approve within about 20 minutes of the quote (§0 "Approval window").
   - The money moves in the approve tx (Approvals / its toast). The result card has no payment tx link on this path: the agent only knows the payCart tx that requested the approval, and omits it.
5. **Restore** Auto-approve up to its previous value.

## 4. What to record

| Item | Where | Notes |
|---|---|---|
| task id (UUID), on-chain `taskId` | task page URL; `GET /v1/agent/tasks/{id}` | |
| `createTask` tx hash | dashboard toast or `GET /v1/txs/{id}` | |
| `setRules` / `setPayee` / `approve` tx hashes | dashboard toasts | 3.3 and setup |
| `payCart` tx hash | result `txHash` or the `paid` payment step (approval path: none; the `approve` tx moved the money) | blocked take: the payment step's `errorName` |
| `markFulfilled` / release tx | `curl -s 127.0.0.1:8090/air/orders/<orderKey>` (`fulfilTx`, `releaseTx`) | |
| booking reference, Duffel offer id, `rebooked` | result card, the same merchant call | |
| timings (UTC) | stopwatch log | prompt → draft; sign → running; running → paid; paid → fulfilled; fulfilled → released |
| balances before / after | §1.3 `cast` calls | vault −fare; Aevum Air +fare after release; ShadyFly unchanged |
| model, rate, caps in force | `errand.log` startup line `agent enabled model=… merchants=…` (or `agent disabled`), `GET /v1/agent/merchants` `.rate`; caps from the environment | |
| deviations | free text, with the log lines around them | review logs for secrets before sharing |

Explorer: `https://explorer-test.qday.info/tx/<hash>`.

## 5. Recovery

**R1. Relayer receipt lag.** A relay tx stays `sent` while receipts trail the nonce. Do nothing.
- The relayer ends a tx `failed`/`NonceConsumed` only after 5 checks over ≥ 30 s find none of its transactions.
- Check with `cast receipt <hash> --rpc-url $RPC` and `cast nonce $RELAYER --block pending --rpc-url $RPC`.
- Never resubmit an op by hand while it is `sent`.
- The agent waits up to 120 s for its payment and then reports `pending`. Its next `pay` on the same quote re-attaches; it never pays twice.

**R2. Duffel offer expired or price changed.**
- An expired quote (`quote_expired`, TTL 10 min) makes the agent fetch a new one by itself.
- After payment, Aevum Air re-searches once and books only an identical flight (the order shows `rebooked`). Otherwise the order ends cancelled with `offer_unavailable` or `price_changed`, and **the escrow is refunded to the vault**.
- To recover, start a new task.
- The same holds for a booking Duffel rejects (`booking_failed`): the escrow is refunded and the task ends `failed` (failure text "The agent gave up: …"). The run cannot pay again in the same task (`already_paid`); start a new task. The refunded amount still counts against today's daily limit (§0).

**R3. Approval expiry.**
- An approval must be decided within the task's life. If the task expires first, the run ends `expired`; after 24 h, `failed`.
- The reserved amount stays reserved until resolved: on **Approvals**, use ✱"Reject" (✱"Reject and release the budget" once expired), then start a new task.

**R4. A payment stuck in `submitting` / `unknown`.**
- The run refuses any other quote (`payment_in_flight`) until this one resolves.
- Restart `errand serve` **with the same `ERRAND_AGENT_KEY_SECRET`** (P4). It resumes `running` and `waiting_approval` tasks and settles the payment from the relay row under `agent:<task uuid>:pay:<quoteId>:<attempt>`. It signs again only when the relayer confirms it never received the op.
- Inspect it without putting the database URL (it carries the password) on a command line. The query is `SELECT status, error_name, encode(tx_hash,'hex') FROM relay_txs WHERE idempotency_key LIKE 'agent:<task uuid>:pay:%'`.
  - Compose Postgres (`task db:up`): `docker compose exec postgres psql -U errand <db> -c "<the query>"`. This runs inside the container; no password is needed.
  - Your own server: put the password in `~/.pgpass` (`host:port:db:user:password`, `chmod 600`), then `psql -h <host> -p <port> -U <user> <db> -c "<the query>"`.
  - `<db>` is the database named in `ERRAND_DATABASE_URL`.
- Never start a second task to pay the same quote.

**R5. The agent will not start.**
- A 503 `agent-unavailable` means variables are missing; the detail names them, and P1/P3 should catch this beforehand.
- A 429 is one of the caps in §0, and its `Retry-After` says when. On a rehearsal day, raise the cap variable and restart `errand serve`.

**R6. A merchant is rate limited.**
- The agent backs off on a 429, waits for `Retry-After` and retries once. If it is still limited, it shows ✱"The merchant is busy. The agent will try again." (tool error `merchant_busy`).
- Fix: add the errand server's IP to `AIR_TRUSTED_CLIENTS` (or raise `AIR_RATE_PER_MIN`) and restart that merchant.

**R7. Aevum Air itself is down.**
- `curl -s 127.0.0.1:8090/healthz` fails. The draft lists only the merchants that answered `/air/info`. Confirming a task with Aevum Air is refused, because the directory no longer offers it.
- A running task's search or order check answers `merchant_unavailable`. The agent gives up or keeps polling; the money is safe in escrow.
- Restart Aevum Air (`task air:serve`). On start it reprocesses every paid order from its database and the chain: booking, fulfilment, or refund if the fulfilment deadline passes.
- Do **not** start a new task for an order that is already paid. Check **Orders** first.

**R8. ✱"This task exists on chain. Close it to reclaim its budget."**
- This banner appears on a task that was cancelled or expired here while its `createTask` was still signed and relayed (the API's `chainTaskNote` is true). No agent runs it, and the on-chain task keeps its allowance.
- Click ✱"Close task". The dashboard confirms ✱"Task closed. Its unspent budget is free again." and the banner disappears (`chainTaskOpen` false).
- A task that ran (or failed or expired after starting) and still has an open on-chain task shows the normal close card instead: ✱"Its vault task is still open on chain. Close it to reclaim the unspent budget." (`chainTaskOpen` true, `chainTaskNote` false).

**R9. A cancelled task with a payment.** Cancelling (or closing on chain) while a payment is in flight, waiting for approval or paid does not undo it. The task's failure text (API `failure`) and its last timeline entry (a `cancelled` step with `payment`) name it: "… a payment is in flight (relay tx …): check it before paying again", "… a payment is waiting for approval (approval n, relay tx …). Reject it from the Approvals page to release the reserved budget." or "… a payment was made (order 0x…): check the order"; the dashboard shows it as a payment banner. Follow it up on **Orders** / **Approvals**.

**R10. Disputes.** Do not dispute on camera. A disputed order waits for the arbiter, which is the deployer key (`arbiter` in `44005.json`; in the live run of 2026-12-03 it was also the relayer's account — compare it with `curl -s 127.0.0.1:8080/healthz | jq -r .relayer`). The arbiter calls `resolve(bytes32 orderKey, bool refundBuyer)` on the Escrow:
- Never put the key on a command line. Import it once into foundry's encrypted keystore with a prompt: `cast wallet import arbiter --interactive`. Then `cast send $ESCROW "resolve(bytes32,bool)" <orderKey> true --account arbiter --rpc-url $RPC` (`true` refunds the buyer, `false` releases to the merchant); cast prompts for the keystore password.
- If the arbiter is the relayer's account: stop `errand serve` first (no relay may be in flight), send `resolve`, wait for its receipt, then start `errand serve` again (it re-binds its nonce to the node's pending nonce).
- A refund after a dispute: Aevum Air cancels the Duffel booking (order `cancelled`, failure `dispute_refunded`); if that cancel fails it retries for 24 h (`unpaid_booking_cancel_pending`), then logs an ERROR and shows `unpaid_booking_needs_manual_cancel`. The refund still counts against the vault's daily limit.

**R11. A merchant database was lost while an order was still funded.** A merchant that starts on an empty database (no cursor, no quotes) begins at the chain head, so it never sees orders paid before the loss and will neither book nor cancel them. The money is not lost: once the order's `fulfillBy` has passed, anyone can return it to the buyer's vault with the Escrow's permissionless `refund(bytes32 orderKey)`.
- Find the order key on the dashboard's **Orders** page (or `GET /v1/orders`), with its status and `fulfillBy`; the raw on-chain record is `cast call $ESCROW "getOrder(bytes32)" <orderKey> --rpc-url $RPC`.
- After `fulfillBy`: `cast send $ESCROW "refund(bytes32)" <orderKey> --account <keystore name> --rpc-url $RPC` (any funded account works; import it with `cast wallet import <name> --interactive`, never a key on the command line). The agent only accepts quotes whose `fulfillBy` is at most 24 h ahead, so the wait is bounded.
- Avoid it: keep the same merchant database across restarts (see step 3 of section 2).

## 6. Cleanup

1. **Close each task to reclaim its budget.** On the task page click ✱"Close task" (owner op `closeTask`); the dashboard confirms ✱"Task closed. Its unspent budget is free again."
   - The budget is an on-chain allowance for the session key, not money set aside. Closing ends it; any channel the task opened is asked to close.
   - The agent task keeps its status.
   - Check with `cast call $VAULT "getTask(bytes32)((address,uint128,uint128,uint128,uint128,uint128,uint64,bytes32,bool))" <taskId> --rpc-url $RPC`: the last field (`closed`) must be `true`.
2. **Reject** any approval still pending.
3. **Restore** Auto-approve up to, and any cap variables raised for rehearsal.
4. **Wait for releases.** Every fulfilled order must show released before you stop Aevum Air; otherwise the next start releases it.
5. **Stop processes** with Ctrl-C: the dashboard, ShadyFly, Aevum Air, then `errand serve`. Each logs "shut down cleanly".
6. **Archive** the logs and the record sheet, after checking them for secrets.

## 7. What only the live run can prove

The fork rehearsal (`TestMainDemo`) uses:
- a scripted model;
- the merchant's fake Duffel catalogue (offers at $199.99+, booking references `FAKEnn`);
- anvil automine, with `AIR_CONFIRMATIONS=0` and `ERRAND_CONFIRMATIONS=0`;
- a 30 s dispute window.

The live run is the first time each of these is exercised:
- the real model drafting and choosing tools, including choosing ShadyFly in demo mode;
- the real Duffel booking;
- 2 confirmations with real receipt lag;
- the 600 s window;
- the 1000-block catch-up;
- the dashboard driving all of it.
