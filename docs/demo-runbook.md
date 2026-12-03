# Live demo runbook (QDay Aevum testnet, chain 44005)

This is the operator's checklist for the live main demo. An owner signs in, types one sentence, signs one intent, and the AI agent books a real Duffel sandbox flight. It pays through the owner's on-chain vault into escrow, and the merchant releases the escrow after the dispute window. Everything here has been rehearsed on an anvil fork (`go test -tags e2e -run TestMainDemo ./e2e/`), except the parts listed under "What only the live run can prove" at the end.

It covers three variants. The **happy path** is the main one. The **blocked merchant** variant has ShadyFly refused by the vault. The **approval** variant has a purchase above the owner's auto-approve threshold.

Never paste a key or token into a terminal command line, a chat or a recording. Every command below reads secrets from the environment by name.

## 0. Facts to know before you start

- **One bookable offer.** The Duffel sandbox returns exactly ONE bookable offer for TPE→NRT: airline `ZZ` (Duffel Airways), about **110 USD**. ShadyFly sells the same flight 15 % cheaper, about 93 USD.
- **Demo rate.** The rate is **0.01 tUSD8 per USD**, so the fare is about **1.10 tUSD8**, about 0.93 at ShadyFly. A budget of 300 USD becomes a task budget of 3 tUSD8. `errand serve` always converts at 0.01: it has no rate setting. Keep `DEMO_USD_RATE` at `0.01` (its default) on both merchants. Otherwise the draft shows "rate mismatch" and the agent drops their offers.
- **Log range limit.** The RPC (`https://rpc-test.qday.info`) serves at most **1000 blocks per `eth_getLogs`**. Leave `ERRAND_INDEXER_BATCH` at 1000 (the default) or lower. The merchants already use 1000-block batches.
- **Receipts lag.** Receipts can lag the account nonce by a few seconds. A relay tx may sit in `sent` for a while; this is normal (see recovery R1).
- **Dispute window.** The committed deployment (`contracts/script/deployments/44005.json`) has `disputeWindow` **600 s**. Aevum Air releases the escrow about 10 minutes after it marks the order fulfilled. Plan the release shot accordingly or show it at the end.
- **Task expiry.** A task lives 15–120 minutes (the form's expiry). An approval that waits longer than the task's life ends the run as `expired`.

## 1. Prerequisites

### 1.1 Environment variable names

Set these in the shell or service manager that starts each process. Values are never written here.

| Process | Variables |
|---|---|
| Postgres | none (`task db:up`, host port 55432) or your own server |
| `errand serve` | `ERRAND_DATABASE_URL`, `ERRAND_SESSION_SECRET`, `ERRAND_RELAYER_PK`, `ERRAND_RPC_URL` (default is the Aevum RPC), `ERRAND_CHAIN_ID` (44005), `ERRAND_DEPLOYMENTS` (default `contracts/script/deployments/44005.json`), `ERRAND_HTTP_ADDR` (`:8080`), `ERRAND_PUBLIC_ORIGIN` (the dashboard origin, e.g. `http://localhost:3000`), `ERRAND_AGENT_ENABLED` (`true`), `ERRAND_AGENT_KEY_SECRET`, `ANTHROPIC_API_KEY`, `ERRAND_AGENT_MODEL` (optional), `ERRAND_AIR_URLS` (`http://localhost:8090,http://localhost:8091`), optional `ERRAND_CONFIRMATIONS` (2), `ERRAND_POLL_INTERVAL` (2s) |
| Aevum Air (`task air:serve`) | `AIR_MERCHANT_PK`, `DUFFEL_TEST_TOKEN`, `AIR_DATABASE_URL` (or `ERRAND_DATABASE_URL`), `AIR_RPC_URL` (or `ERRAND_RPC_URL`), `AIR_DEPLOYMENTS` (or `ERRAND_DEPLOYMENTS`), `ERRAND_CHAIN_ID`, `DEMO_USD_RATE` (0.01). Do **not** set `AIR_FAKE_DUFFEL` |
| ShadyFly (`task air:shady`) | as Aevum Air, plus `SHADY_MERCHANT_PK` (the task sets `AIR_NAME=ShadyFly`, `AIR_HTTP_ADDR=:8091`, `AIR_PRICE_MARKDOWN=0.15`) |
| Dashboard (`task web:dev`, or `web:build` + start) | `ERRAND_API_URL` (`http://127.0.0.1:8080`; baked in at `next build`), optional `NEXT_PUBLIC_WC_PROJECT_ID` |

`ERRAND_AGENT_KEY_SECRET` is `openssl rand -base64 32`. Keep it for the whole demo: losing it orphans the session keys of running tasks.

### 1.2 Addresses and balances to check

Export the public values once per shell (no key is needed: the processes report their own addresses once started, see section 2; before that, take the addresses from whoever generated the keys):

```sh
export RPC=https://rpc-test.qday.info
export TOKEN=0x456569838f1d43009A91ebA4263147Afd7233483      # tUSD8 (6 decimals)
export FACTORY=$(jq -r .factory contracts/script/deployments/44005.json)
export ESCROW=$(jq -r .escrow contracts/script/deployments/44005.json)
export RELAYER=$(curl -s localhost:8080/healthz | jq -r .relayer)       # after errand serve started
export AIR=$(curl -s localhost:8090/air/info | jq -r .merchant)          # after Aevum Air started
export SHADY=$(curl -s localhost:8091/air/info | jq -r .merchant)        # after ShadyFly started
export OWNER=0x...            # the presenter's wallet address (public)
```

`task air:serve` and `task air:shady` load `.env` themselves (Taskfile `dotenv`); `errand serve` reads only its process environment, so export the `ERRAND_*` variables (and `ANTHROPIC_API_KEY`) in the shell or service unit that starts it.

| Check | Command | Needed |
|---|---|---|
| chain id | `cast chain-id --rpc-url $RPC` | `44005` |
| relayer gas | `cast balance $RELAYER --ether --rpc-url $RPC` | ≥ 1 tQDAY (pays every sponsored tx) |
| Aevum Air gas | `cast balance $AIR --ether --rpc-url $RPC` | ≥ 0.2 tQDAY (markFulfilled, release, cancel) |
| ShadyFly gas | `cast balance $SHADY --ether --rpc-url $RPC` | ≥ 0.1 tQDAY |
| owner's vault | `cast call $FACTORY "vaultOf(address)(address)" $OWNER --rpc-url $RPC` → export as `VAULT` | deployed: `cast code $VAULT --rpc-url $RPC` is not `0x` (else create it from the dashboard first) |
| vault tUSD8 | `cast call $TOKEN "balanceOf(address)(uint256)" $VAULT --rpc-url $RPC` | ≥ `5000000` (5 tUSD8; faucet / Discord bot, then "Fund your vault") |
| vault rules | `cast call $VAULT "rules()((uint128,uint128,bool))" --rpc-url $RPC` | daily limit ≥ 5000000, `paused` false; auto-approve threshold above 1100000 for the happy path |
| Aevum Air allowlisted | `cast call $VAULT "isPayee(address)(bool)" $AIR --rpc-url $RPC` | `true` |
| ShadyFly NOT allowlisted | `cast call $VAULT "isPayee(address)(bool)" $SHADY --rpc-url $RPC` | `false` (the blocked demo depends on it) |
| merchant tUSD8 (before) | `cast call $TOKEN "balanceOf(address)(uint256)" $AIR --rpc-url $RPC` | note the value |
| relayer nonce in sync | `cast nonce $RELAYER --rpc-url $RPC` and `cast nonce $RELAYER --block pending --rpc-url $RPC` | equal (no stuck tx) |

## 2. Start order

Each process gets its own terminal and its log is recorded to a file.

1. **Postgres**: `task db:up`.
2. **errand serve**: `task go:build && bin/errand serve 2>&1 | tee errand.log`. It migrates and takes the instance lock. Wait for `http listening`. Then check `curl -s localhost:8080/healthz`: `indexed` must be within a few blocks of `head`. On a fresh database the indexer first catches up from the deployment's `startBlock` in 1000-block batches, which takes minutes.
3. **Aevum Air**: `task air:serve 2>&1 | tee air.log`. Check `curl -s localhost:8090/healthz`: `cursor` must be close to `head` (catch-up runs at about 15k blocks / 30 s), and `curl -s localhost:8090/air/info` must show name `Aevum Air` and rate `0.01`.
4. **ShadyFly**: `task air:shady 2>&1 | tee shady.log`. Check the same on `:8091`: name `ShadyFly`, markdown `0.15`.
5. **Dashboard**: `task web:dev`, or for the recording `ERRAND_API_URL=http://127.0.0.1:8080 task web:build` then start. `ERRAND_PUBLIC_ORIGIN` must equal the origin the browser uses.
6. Sign in on the dashboard with the owner wallet (SIWE). On **Vault**, check the balance, **Rules** and **Payees**: Aevum Air "Allowed", ShadyFly absent.

Start a stopwatch log (`date -u +%T` at each step below).

## 3. Demo script

### 3.1 Happy path (main take)

1. **Tasks → New task.** Type `Book an economy flight TPE→NRT on <a date 2–4 weeks ahead>, 1 adult, budget 300` and submit. The AI's draft appears within a few seconds: TPE → NRT, the date, economy, 1 adult, up to 1 stop, budget 300.00 USD, merchants with their allowlist state (Aevum Air allowed, ShadyFly not). Any field the model could not read is listed as a question to fill in.
2. **Review the task.** Choose **Aevum Air** only and an expiry of 30 minutes. The summary shows a budget of 3 tUSD8 at the demo rate and the max per purchase. Click sign. The wallet shows `eth_signTypedData_v4` for `createTask` on the owner's own vault. The dashboard verifies the payload first and aborts on any mismatch.
3. **Task console.** The task goes `awaiting_signature` → `running` once the `TaskCreated` event is indexed, normally within seconds. The step timeline streams in:
   - `run_started`, with the merchants;
   - `search_flights` Aevum Air, returning 1 offer, ZZ, about $110 → about 1.10 tUSD8;
   - `get_quote`;
   - `pay`, with payment steps `submitting` → `submitted` → `paid` and an order key;
   - `order_status`, `funded`/`booking` → `fulfilled` with a booking reference;
   - `finish`, booked.
4. The task ends **succeeded** with the booking reference, flight, price and order key. **Orders** shows the order `fulfilled`, with the merchant's status joined in.
5. About 10 minutes later (the dispute window), Aevum Air releases the escrow. **Orders** shows `released`, and the merchant's tUSD8 balance rose by the cart amount:
   `cast call $TOKEN "balanceOf(address)(uint256)" $AIR --rpc-url $RPC`.

### 3.2 Blocked-merchant variant

1. New task with the same sentence. In the review form, select **Aevum Air and ShadyFly** and switch on **Blocked-purchase demo** (`allowBlockedDemo`). Without the toggle the server refuses with "merchant not allowed", which is expected.
2. Sign. The agent should prefer the cheaper ShadyFly offer (about $93). The agent's instructions also say ShadyFly is "not on the vault's payee allowlist", so a real model may skip it. If it does, the vault never gets to refuse anything: record that as a deviation, then retry once, or show the vault refusal in the fork rehearsal instead. The `pay` step shows **rejected, Blocked by your vault, `NotAllowedPayee`**. No funds move: the vault refuses at simulation, so nothing is mined for it. The agent then searches Aevum Air and books as in 3.1.
3. Afterwards, ShadyFly's tUSD8 balance is unchanged: `cast call $TOKEN "balanceOf(address)(uint256)" $SHADY --rpc-url $RPC`.

### 3.3 Approval variant

1. **Vault → Rules.** Set **Auto-approve up to** `1` tUSD8 (below the about 1.10 fare), keeping the daily limit. Sign the `setRules` owner op.
2. New task with the same sentence, Aevum Air only, then sign.
3. After `pay`, the console shows **Waiting for your approval**. The task status is `waiting_approval` and the nav shows the Approvals badge. The amount is reserved in the task budget, and no escrow order exists yet.
4. **Approvals.** Approve the pending item and sign the `approve` owner op. The run wakes up (`approval_resolved`, approved) and continues to `fulfilled` → succeeded as in 3.1.
5. Put **Auto-approve up to** back to its previous value.

## 4. What to record

For every take, write down the following. Hashes are on the explorer at `https://explorer-test.qday.info/tx/<hash>`.

- The task id (UUID) and the on-chain `taskId`.
- The hash of the `createTask` tx (dashboard toast, or `GET /v1/txs/{id}`).
- The `payCart` tx hash: the task result's `txHash`, or the `paid` payment step.
- The approve tx (3.3), the setRules tx, and the setPayee tx if one was done.
- The merchant's `markFulfilled` tx (`fulfilTx`) and later its `releaseTx`: `curl -s localhost:8090/air/orders/<orderKey>`.
- The **booking reference**, the Duffel offer id, and whether the order was `rebooked`.
- Timings (UTC):
  - prompt submitted → draft shown;
  - sign → `running`;
  - `running` → `paid`;
  - `paid` → `fulfilled`;
  - fulfilled → released.
- Balances before and after:
  - the vault, which pays exactly the cart amount;
  - Aevum Air, which gains the cart amount after the release;
  - ShadyFly, which is unchanged.
- Every deviation from this script, with the log lines around it. The logs never contain keys or tokens; still review them before sharing.

## 5. Recovery

**R1. Relayer receipt lag.** A relay tx stays `sent` while the chain's receipts trail the nonce by a few seconds. Do nothing: the relayer keeps polling. It ends `failed`/`NonceConsumed` only after 5 checks spanning ≥ 30 s find none of its transactions. Check with `cast receipt <hash> --rpc-url $RPC` and `cast nonce $RELAYER --block pending --rpc-url $RPC`. Never resubmit the same owner op by hand while it is `sent`: the API returns the in-flight tx for an identical payload anyway. The agent waits up to 120 s for its payment and then reports `pending`. Its next `pay` on the same quote re-attaches, and it never pays twice.

**R2. Duffel offer expired / price changed.**
- If the agent's quote expired before paying (`quote_expired`, the quote TTL is 10 min), the agent fetches a new quote by itself.
- If the offer is gone or re-priced after payment, Aevum Air re-searches once and books only an identical flight (the order shows `rebooked`). Otherwise the order ends `cancelled` with `offer_unavailable` or `price_changed`, and **the escrow is refunded to the vault**. The agent then reports the refund and gives up.
- To recover, start a new task: a fresh search gets a fresh offer. The sandbox offer itself usually lives about 30 minutes.

**R3. Approval expiry.**
- An approval must be decided within the task's life (the form expiry, 30 min suggested). If the task expires first, the run ends `expired`. After 24 h (`APPROVAL_TTL`) it ends `failed`.
- In both cases the reserved amount stays reserved on chain until someone resolves it. Go to **Approvals** and **reject** it, which releases the reservation, then start a new task.
- Nobody calls `expireApproval` automatically.

**R4. Payment stuck in `submitting` / `unknown`.**
- `submitting` is the agent's write-ahead record, written before it signs. If the process died there, or the relayer lookup failed (`unknown`), the run stays unresolved and refuses to pay any other quote (`payment_in_flight`).
- To recover, restart `errand serve` (Ctrl-C, start again). On start it resumes every `running` or `waiting_approval` task. It settles the payment from the relayer row stored under the payment's idempotency key (`agent:<task uuid>:pay:<quoteId>:<attempt>`), and only signs again when the relayer confirms it never received it. Check with:
  `psql "$ERRAND_DATABASE_URL" -c "SELECT status, error_name, encode(tx_hash,'hex') FROM relay_txs WHERE idempotency_key LIKE 'agent:<task uuid>:pay:%'"`.
- Never create a second task to pay the same quote while one is unresolved.
- A run restarted more than 3 times in a row without progress stops itself with a message naming the payment to check.

**R5. The agent will not start.**
- `POST /v1/agent/tasks` answers 503 `agent-unavailable` when `ANTHROPIC_API_KEY` or `ERRAND_AGENT_KEY_SECRET` is missing; the detail names the missing variables.
- It answers 429 `agent-runs-hourly` after 5 runs per owner per hour. Use another owner wallet or wait.

**R6. A merchant is unreachable or rate limited.**
- Each merchant allows 60 requests/min per client IP, and every agent run of one `errand serve` comes from the same IP.
- Run one take at a time, and do not keep the Orders page refreshing in a loop during a take.

## 6. Cleanup

1. **Close the task to reclaim its budget.** On the task's page, click **Close task** (owner op `closeTask`); the dashboard reports "Task closed. Its unspent budget is free again."
   - The task budget is an on-chain allowance for the session key, not money set aside: tUSD8 left the vault only for paid carts. Closing ends that allowance, and any channel the task opened gets its close requested.
   - The agent task keeps its status (`succeeded` stays `succeeded`).
   - Check with:
   `cast call $VAULT "getTask(bytes32)((address,uint128,uint128,uint128,uint128,uint128,uint64,bytes32,bool))" <taskId> --rpc-url $RPC`. The last field is `closed`, which must be `true`.
2. Reject any approval still pending (**Approvals**).
3. Restore **Auto-approve up to** if you changed it.
4. Wait for the release of every fulfilled order (Orders: `released`) before stopping Aevum Air. Otherwise the next start releases them.
5. Stop the dashboard, ShadyFly, Aevum Air and `errand serve` with Ctrl-C. Each logs "shut down cleanly".
6. Archive the logs and the record sheet. Check them for secrets first.

## 7. What only the live run can prove

The fork rehearsal (`TestMainDemo`) uses a scripted model, the merchant's fake Duffel catalogue (offers at $199.99+, booking reference `FAKEnn`), anvil automine (instant receipts, no empty blocks, so it runs with `AIR_CONFIRMATIONS=0` and `ERRAND_CONFIRMATIONS=0`), and a 30 s dispute window. The live run is the first time each of the following is exercised:

- the real model producing the draft and choosing the tools;
- the real Duffel booking;
- 2 confirmations with real receipt lag;
- the 600 s window;
- the 1000-block log limit during catch-up;
- the dashboard driving all of it.
