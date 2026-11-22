# Security notes: Plan 1 contracts

Scope: `AgentVault`, `AgentVaultFactory`, `PaymentChannel` and `Escrow` in `contracts/src`, deployed on QDAY Aevum testnet (chain 44005) with tUSD8. This file describes what the code enforces and what it doesn't.

## Actors and threat model

| Actor | Trusted for | Not trusted for |
|---|---|---|
| Owner (EOA) | Everything in its own vault | n/a |
| Session key (one per task, held by the agent) | Only the actions its task allows | Assumed to leak: the bounds below cap the loss |
| Relayer | Liveness only: it submits signed ops and pays gas | Content. It cannot change a signed op, since `keccak256(data)` / `actionHash` is covered by the signature |
| Merchant | Signing its own carts and fulfilling orders | Honest fulfilment. The escrow dispute path covers that |
| Payee (channel counterparty) | Redeeming vouchers it receives | Any amount above the latest voucher the session key signed |
| Arbiter (set at Escrow deploy; defaults to the deployer) | Resolving disputed orders | n/a. Only disputed orders depend on it |

### Leaked session key

A leaked key can only use its own task, and only until it expires or the owner revokes or closes it. Within that, it can:

- open channels to allowlisted payees, top them up, and sign vouchers up to each channel's deposit;
- move hot allowance to its own address with `fundHot`. Those funds belong to whoever holds the key;
- submit merchant-signed carts that match the task's intent.

It cannot confirm or dispute escrow orders, approve its own over-threshold carts, change rules or payees, withdraw, or act for another task. Every session op is EIP-712 signed with a per-key nonce and a deadline, and the domain includes the chain id and the vault address. A cross-chain replay test checks that ops signed under one chain id revert with `InvalidSignature` on another.

Owner responses: `revokeTask` stops the key at once, `closeTask` also starts the payer exit on every live channel of the task, `requestCloseChannel` closes a single channel, and `setPaused` / `setRules(paused)` blocks all session ops on the vault.

### Malicious merchant

A merchant can only be paid through a cart it signed that names a `taskId` and `intentHash`. The cart must also pass the vault's checks below. Payment goes into Escrow, never straight to the merchant. A merchant can mark an order fulfilled without delivering, so the owner must watch for that and dispute within the window (see Escrow below).

### Relayer

A relayer can delay, reorder or drop ops; deadlines bound how long a signed op stays usable. It can't forge or alter ops. Session-key ops and owner ops use the same nonce mapping (see Known limitations).

## On-chain bounds (AgentVault)

- **Task budget.** Every charge (channel open, top-up, `fundHot`, cart) adds to `task.spent`, and the call reverts if `spent` would exceed `budget`. Over-threshold carts count when they are queued, not when they are approved.
- **Hot allowance.** `fundHot` is capped at `hotAllowance` per task, and the funds go to the session key's address. Which payees the agent then pays from that address (x402 / MPP charge) is restricted client-side only. On chain, the loss bound is the hot allowance.
- **Payee allowlist (`isPayee`).** Channels (open and top-up) and carts both require it. Removing a payee blocks new top-ups to its channels.
- **Intent merchants** apply to carts only: `payCart` requires the merchant in the task's intent and on the allowlist. Channels check only the allowlist, not the intent merchant list.
- **`maxPerPurchase`** caps each cart's amount. It does not apply to channels or hot funding.
- **Daily limit.** The window is fixed: it lasts 24h from the first spend after the previous window expired. It is vault-wide, shared by all tasks. It is not a rolling window: up to about 2× `dailyLimit` can be spent across a window boundary, `dailyLimit` just before the window expires and `dailyLimit` again just after.
- **Channels per task:** at most 16 (`MAX_CHANNELS_PER_TASK`). This bounds `closeTask`'s loop.
- **Pending close.** `topUpChannel` reverts with `ChannelClosing` while a channel has a close request, so a session key cannot undo `requestCloseChannel` / `closeTask` (a channel top-up clears the request).
- **Auto-approve threshold.** Carts at or under it are funded into Escrow at once. Above it, the amount is reserved and an approval is queued for the owner. Approvals expire after `APPROVAL_TTL` (1 day). After that anyone can call `expireApproval` to release the reservation. `approve` works while the vault is paused and after the task closed, because it is an explicit owner act.
- **Carts are single-use** (`usedCart`) and expire at `cart.expiry`.

## Escrow

- Orders are keyed by `(buyer, orderId)`. A vault's orders are created by the vault itself (as buyer) and hold the exact amount pulled.
- The merchant calls `markFulfilled` before `fulfillBy`, which starts `disputeWindow` (600s by default in `Deploy.s.sol`). Funds go to the merchant either when the owner calls `confirmOrder`, or when anyone calls `release` after the dispute window. The merchant can mark an order fulfilled as early as it likes, so the owner must dispute (`disputeOrder`) within `disputeWindow` of that, or the funds can be released.
- If an order is still unfulfilled after `fulfillBy`, anyone can call `refund` to send its funds back to the vault. The merchant can `cancel` a funded or disputed order, which also refunds the vault.
- A disputed order stays locked until the arbiter calls `resolve` (or the merchant cancels). Disputed funds therefore depend on the arbiter being live.

## Known limitations

- **Refunds don't restore spend counters.** Escrow refunds and channel refunds (`withdrawChannel`) return tokens to the vault, but `task.spent` and `windowSpent` are not reduced. Rejected or expired approvals do release their reservation. The window share comes back only if the approval was created in the current window.
- **Reservations are not balance-backed.** A queued approval reserves budget and window, not tokens. If the owner withdraws in the meantime, `approve` can revert for lack of balance.
- **Shared nonce mapping.** `usedNonce[signer][nonce]` serves both owner ops and session ops. If the owner's address were also used as a session key, the two would draw from one nonce space. Off-chain signers should pick nonces with that in mind.
- **Session-key loss = hot allowance + channel deposits.** Vouchers signed by a leaked key are valid up to each channel's deposit, for allowlisted payees.
