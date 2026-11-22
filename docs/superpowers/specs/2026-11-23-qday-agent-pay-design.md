# QDay Agent Pay — design

Status: APPROVED (rev 2) · 2026-11-23 · owner: Morris Lin

## 1. Intent

Build a complete, working **agent payment platform on QDay Aevum testnet (chainId 44005)** for the Aevum Builder Challenge #1 (build window 11-16 → 12-11 16:00 HKT; demo video, public repo, docs and live demo required).

Why: showcase the owner's engineering ability (prize money is not the goal). The bar is "clearly more complete and more practical than existing entries", e.g. *Leash* (leash-aevum.vercel.app: one owner-controlled `LeashVault` with payee allowlist, daily limit, approval threshold, pause; LLM only parses chat into a pay intent; assistant key in localStorage; pays people only, one on-chain tx per payment).

What makes this different:

- **On-chain guardrails** (AgentVault) — a leaked agent key or a tricked prompt cannot exceed what the contract allows.
- **Task-scoped budgets** — each task gets its own budget, expiry and throwaway session key; leftovers return to the vault.
- **Machine-to-machine payments using real standards** — MPP (`draft-httpauth-payment`) `evm` charge + **session (payment channel, streaming micro-payments)** and **x402 v2 `exact`**, implemented clean-room in Go. No SDK anywhere implements the MPP `evm` session; this is a differentiator.
- **Agentic commerce** — the agent buys things (flight tickets via Duffel sandbox, goods from a fictional store) using signed mandates (AP2-style) checked **on chain**, escrow, and human approval on the phone for large amounts.
- **Two-sided** — a merchant SDK so any API or shop can accept agent payments in one line.

## 2. Demo story (drives priorities)

1. Owner connects wallet on the dashboard, creates/funds an AgentVault, sets rules: payee/merchant allowlist, daily limit, auto-approve threshold, pause switch.
2. Owner types a task: "Book an economy flight TPE→NRT on 12/20, budget 300 tUSD8".
3. Dashboard shows the task live: vault issues a task budget + session key → agent (Claude) searches flights through *Aevum Air* (paid per query via MPP, cost counter ticking) → picks an offer → amount exceeds the auto-approve threshold → Telegram push → owner approves on phone → payment into escrow → Aevum Air books on Duffel sandbox → booking reference shown → escrow releases → task closes, leftover budget refunded.
4. Show a blocked attempt (payee not allowed / over budget) reverting on chain.
5. Close: "merchants integrate in one line" — show the merchant SDK snippet and the merchant dashboard; mention Claude Desktop/Code can use the same wallet via MCP.

Secondary flows to have working (not necessarily in the video): research task paying a streaming LLM per token over an MPP session; x402 `exact` purchase; fictional store purchase with shipping confirmation.

## 3. Goals / non-goals / anti-goals

Goals

- Everything in §2 runs end-to-end on 44005 against the public live demo, repeatably.
- Contracts tested (unit + fork against 44005), deployed and verified on explorer-test.qday.info.
- Interop proof: official x402 client and `mppx` can pay our server (where the specs allow; see §9).
- Docs: README, architecture, merchant SDK guide, security notes, demo video.

Non-goals

- Mainnet, real money, real airline tickets (Duffel test mode only; its prices/schedules are not real).
- Open merchant registration/marketplace listing by third parties (SDK yes, onboarding portal no).
- x402 batch-settlement (needs Cancun; QDay is Shanghai).
- Fiat, card payments, KYC.

Anti-goals (failure even if it "works")

- Rules enforced only off-chain or only in the prompt.
- A demo that only works on the owner's laptop or needs manual DB pokes.
- Reading/copying qday-io payment repos (facilitator, wallet-api, agent-cli…). **Clean-room**: only public specs and public SDKs.
- Imitating a real brand (no Amazon/airline branding; fictional names only).

## 4. Constraints and verified facts

- Chain 44005, RPC `https://rpc-test.qday.info`, explorer `https://explorer-test.qday.info`, EVM **shanghai** (no TSTORE/MCOPY → compile with `evm_version = "shanghai"`, use storage-based ReentrancyGuard).
- tUSD8 `0x456569838f1d43009A91ebA4263147Afd7233483`, 6 decimals, EIP-712 domain name `tUSD8`, version `2`. Implementation `0xd6be708f…7597` has EIP-3009 `transfer/receiveWithAuthorization` in both `(v,r,s)` and `bytes signature` forms, **but no ERC-1271 call** (verified 2026-11-23: no `0x1626ba7e` in bytecode). ⇒ only EOAs can sign 3009 authorizations; a contract vault must pay with on-chain calls.
- Test funds: tUSD8 faucet gives 1/day per address (mainnet-balance gate); the owner can obtain larger testnet amounts internally — needs ~1000 tUSD8 for demos (open item).
- x402 Go SDK requires Go 1.26 and ships no signer. MPP core draft `draft-httpauth-payment-01`; `evm` method drafts are `-00` editor's copies → pin spec commits. Full notes: `docs/research/mpp-x402-spec-brief.md`.
- Duffel: test tokens `duffel_test_…`; Duffel Airways is the reliable sandbox airline; test prices are not real. Order payment flow in test mode ("balance") is **unverified** — verify first.
- Claude API key (owner provides) for the agent; Duffel test key; Telegram bot token.

## 5. Approaches considered

System architecture

- **A. Go-first backend (chosen).** Go for core, protocol servers, facilitator, merchant SDK, agent runner, MCP; Next.js dashboard; Foundry contracts. Matches the "clean-room Go protocol implementation" showcase; one backend language; the SDK is native Go middleware. Cost: write MPP session from scratch (that is the point).
- B. TypeScript-first, Go only for the protocol core. Easier interop via x402 TS SDK/mppx; dilutes the Go showcase and adds a language boundary. Rejected.
- C. No backend agent, Claude Desktop via MCP only. Cannot dispatch tasks from the dashboard. Rejected (MCP kept as an extra entry point).

Wallet

- **Custom AgentVault (chosen).** Rules, mandates, escrow and task keys designed together; the contract itself is showcase material.
- Kernel v3.1 (ERC-4337) with session-key permission plugins via bundler.qday.info. Depends on bundler/paymaster; permission plugin unverified on 44005; mandates/escrow still custom. Rejected.

## 6. Design (decided parts)

### 6.1 Contracts (Foundry, Solidity 0.8.x, shanghai)

**AgentVault** (one per owner; factory for deployment)

- Holds tUSD8. Owner = user EOA.
- Rules: merchant/payee allowlist, daily limit (fixed 24h window from first spend; see docs/security.md), auto-approve threshold, global pause, per-task budget.
- **Tasks**: owner (or owner-signed EIP-712 message relayed) creates a task `{taskId, sessionKey, budget, expiry, hotAllowance, intentHash}`. Session key can only act within the task; owner can revoke; on close/expiry, unspent returns to the vault balance.
- Session-key actions are EIP-712 signed by the session key and **submitted by the relayer** (agent holds no gas):
  - `openChannel(task, payee, deposit)` → funds a PaymentChannel with `authorizedSigner = sessionKey`.
  - `payEscrow(task, cartMandate)` → pays an order into Escrow if mandate checks pass; above threshold → creates a pending approval instead.
  - `fundHot(task, amount)` → transfers up to `hotAllowance` to the session key EOA so it can sign EIP-3009 for x402 `exact` / MPP `charge` (loss bound = that allowance; see §6.5).
- Owner approves/rejects pending approvals (direct tx or signed message relayed).
- Mandates (AP2-style, EIP-712): *IntentMandate* signed by owner (category/merchant set, max price, expiry, constraints); *CartMandate* signed by merchant (items, price, merchant, order id, expiry). Vault verifies both on chain and that cart ⊆ intent.
- Events for every state change (dashboard and receipts read them).

**PaymentChannel** — MPP `evm` session escrow per draft-evm-session §7.3 (from the brief): channels keyed by id, cumulative EIP-712 vouchers `Voucher(bytes32 channelId,uint128 cumulativeAmount)`, settle/close, `CLOSE_GRACE_PERIOD = 900`, sticky finalized, views `getChannel/computeChannelId/getVoucherDigest`. Opening is also allowed via the vault (on-chain transfer) in addition to `openWithAuthorization` (EIP-3009) for EOA payers.

**Escrow** — orders `{buyerVault, merchant, amount, orderId, deadline}`; merchant `markFulfilled(orderId, proofHash)`; release on buyer/vault confirm or after a dispute window; refund if not fulfilled by deadline or merchant cancels.

### 6.2 Go backend (single module, `go 1.26`)

- `core/` — EIP-712/3009 builders+verifiers (domains read on chain at startup and asserted), relayer wallet (nonce manager, EIP-1559, simulate-before-send, receipt timeout, status 0 terminal), Postgres replay store, chain event indexer.
- `protocol/mpp` — Payment auth scheme: challenges, credentials, receipts, HMAC challenge ids, RFC 9457 errors; `evm` charge + session (voucher accept, SSE need-voucher, settlement scheduler, close supervision within grace period).
- `protocol/x402` — v2 headers, `exact` scheme; facilitator `/verify` `/settle` `/supported` for `eip155:44005` (x402 SDK + our signer).
- `sdk/merchant` — `net/http` middleware: one line to price a route; emits MPP + x402 challenges together; dispatches whichever credential arrives. Also a commerce helper: catalog/quote → signed CartMandate → escrow order → fulfill.
- `agent/` — task runner: Claude API tool-use loop with tools (search/quote, pay-per-call fetch, buy with mandate, check budget); payment client = `http.RoundTripper` that parses both challenge styles, applies client-side policy (defence in depth on top of the vault), signs vouchers/3009 with the task session key, persists channels per origin. Streams step events to the dashboard (SSE/WebSocket).
- `mcp/` — MCP server exposing the same tools so Claude Desktop/Code can use a task budget.
- `merchants/aevum-air` — wraps Duffel test API (search offers, price in USD → tUSD8 1:1, book after escrow funded, cancel→refund on failure). Paid search via MPP.
- `merchants/store` — fictional shop (catalog, shipping simulation). `merchants/llm` — streaming LLM endpoint billed per token over MPP session.
- `notify/` — Telegram bot: approval request with approve/reject deep-link to dashboard (approval itself signed by owner wallet).
- API for the dashboard (REST + SSE), auth = SIWE for owners.

### 6.3 Web (`web/`, Next.js App Router, wagmi/viem)

Owner: connect wallet, create/fund vault, rules editor, task console (type a task, live step timeline, spend meter), approvals, receipts/export, pause. Merchant: orders, mark fulfilled. Public: landing + docs.

### 6.4 Tooling

- Monorepo at `~/Work/project/web3/qday-agent-pay`, Taskfile for all commands, lefthook pre-commit, GitHub Actions CI (lint, test, build per area).
- JS/TS: pnpm; **oxlint** (type-aware rules if Next.js works with TypeScript 7, else off); **oxfmt** (0.x; fall back to Prettier if it breaks).
- Go: golangci-lint v2, gofumpt. Solidity: `forge fmt`, `forge lint`.
- Deploy: backend + Postgres on a VPS/Fly.io (decided at plan time); web on Vercel; contracts via forge scripts + Blockscout verify.

### 6.5 Calls made after builder check (owner may override)

- **Hot allowance replaces `fundX402`.** Vault action `fundHot(task, amount)` moves up to the task's `hotAllowance` (small cap, default ≤ 5 tUSD8) to the session-key EOA. Used only where an EOA EIP-3009 signature is mandatory: x402 `exact` and MPP `charge`. Loss bound = hot allowance; payee restriction for this float is client-side only (documented honestly). Paid search and LLM streaming use **MPP session channels** opened by the vault (payee checked on chain).
- **Intent = task creation.** The LLM parses the task text into a structured IntentMandate (merchants, category, max total, expiry, route/item constraints as hashed fields); owner reviews the form and signs once; that signature creates the task and is the IntentMandate. On chain the vault checks: merchant ∈ intent, price ≤ intent max and ≤ task budget, not expired, `cartMandate.intentHash == task.intentHash`. Route/item details are checked by the merchant + agent off chain and recorded in the CartMandate hash for audit.
- **Phone approval** = dashboard page opened from Telegram on a mobile wallet (MetaMask mobile or WalletConnect) signing EIP-712; relayer submits.
- **Escrow release**: session key can never release. Release happens when (a) the owner confirms (signature) or (b) the dispute window passes after `markFulfilled` (configurable; demo 10 min). Refund on deadline or merchant cancel.

### 6.6 Owner decisions after builder check (2026-11-23)

- **Public demo = self-serve with limits.** Visitors connect a wallet and get a small sponsored trial (one vault via factory, trial budget funded by the project treasury, one task, relayer pays gas). Full demo runs on the owner's vault. Required: per-address/IP rate limits, global daily caps on sponsored funds, Claude API and Duffel spend caps, per-user Telegram linking (optional for trial users; dashboard approval works without it).
- **Duffel fallback = hold orders.** If test-mode paid booking is unavailable, Aevum Air creates a Duffel *hold* order (real Duffel booking reference, unpaid) after escrow is funded.
- **Entered in the challenge** → 12-11 16:00 HKT is a hard deadline; only real tUSD8 on 44005; no internally-sourced tUSD8.
- **Demo exchange rate.** All merchant prices are quoted in USD and converted with a configurable `DEMO_USD_RATE` (default **1 USD = 0.01 tUSD8**; 1:1 for production). UI always shows both, e.g. "$268 → 2.68 tUSD8 (demo rate 1:100)". tUSD8 has 6 decimals (min 0.000001), so per-token LLM billing is aggregated per chunk of N tokens so each voucher increment ≥ 1 base unit. Funding comes from the public faucet (1 tUSD8/day/address) and the Discord faucet bot; a custom token is rejected because entries must use tUSD8.

## 7. Delivery order (demo-able early)

1. Repo skeleton + tooling + CI.
2. Contracts: AgentVault (rules, tasks, approvals) + Escrow + PaymentChannel, tests, deploy.
3. Core + relayer + indexer; dashboard: vault + rules + approvals.
4. Aevum Air (Duffel) + mandates + escrow flow + agent runner + task console → **main demo path works**.
5. MPP charge/session + x402 exact + merchant SDK; paid search/LLM streaming.
6. Telegram, MCP, receipts, interop tests, fictional store.
7. Hardening, docs, deployment, demo video.

## 8. Left to the builder

Exact contract storage layout and function names; DB schema; dashboard visual design; agent prompt; fee/threshold defaults; hosting provider; test strategy details.

## 9. Open items / risks

- Duffel test-mode order payment ("balance") unverified.
- mppx acceptance of an `authorization`-only challenge (no Permit2) — interop for MPP `charge` may be partial; session has no third-party client at all.
- Demo funding: with the 1:100 demo rate, ~20 tUSD8 total (owner demo + visitor trials) + tQDAY for relayer gas, collected via public faucets before 12-11.
- Eligibility: owner entered and has disclosed staff status to organizers.
- Claude API cost per demo task (keep tool loop short; cache).
