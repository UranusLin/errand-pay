/**
 * What the task console shows once a run has ended: the price on the booking card, the payment
 * banner on a failed / cancelled / expired task, and which Close-task card (if any) to offer.
 * Pure functions over parsed API values; money only through lib/amount.
 */
import { failureRefs, type AgentStatus, type AgentTask, type TaskResult } from "./agent";
import { baseToUsd, formatDual, formatToken, formatUnits, formatUsd } from "./amount";
import type { PaymentRef, TimelineItem } from "./timeline";

/**
 * The price of a booking, dual when possible ("$104.58 → 1.0458 tUSD8 (demo rate 1:100)").
 * The amount is the result's (base units), else the paid payment's signed amount; the USD is the
 * result's, else derived from the amount at the demo rate. "" only when neither is known.
 */
export function resultPrice(r: TaskResult, rate: string | null, paidBaseUnits?: string | null): string {
  const base = r.amount || paidBaseUnits || "";
  const usd = r.priceUsd || (base && rate ? (baseToUsd(base, rate) ?? "") : "");
  if (usd && base) return rate ? formatDual(usd, base, rate) : `${formatUsd(usd)} → ${formatUnits(base, { group: true })} tUSD8`;
  if (base) return formatToken(base);
  return usd ? formatUsd(usd) : "";
}

export type FailurePayment = { kind: "paid"; orderKey: string | null } | { kind: "pending"; to: "approvals" | "orders" };

/**
 * The payment fact of an ended run, the same for failed, cancelled and expired tasks: the
 * terminal status step's structured `payment` first, else the documented failure texts.
 */
export function failurePayment(ref: PaymentRef | null, failure: string | undefined): FailurePayment | null {
  const refs = failureRefs(failure);
  if (ref) {
    if (ref.state === "paid") return { kind: "paid", orderKey: ref.orderKey ?? refs.orderKey ?? null };
    return { kind: "pending", to: ref.state === "needs_approval" ? "approvals" : "orders" };
  }
  if (refs.orderKey) return { kind: "paid", orderKey: refs.orderKey };
  if (refs.approvalId) return { kind: "pending", to: "approvals" };
  if (refs.relayTxId || refs.relayPending) return { kind: "pending", to: "orders" };
  return null;
}

/**
 * orphan          → cancelled / expired here, and the vault task was created on chain after that
 *                   (`chainTaskNote`; without the field, the `chain_task_open` status step);
 * close-ended     → any other failed / cancelled / expired task whose vault task is open;
 * close-succeeded → a booked task whose vault task is still open (unspent budget);
 * null            → nothing to close.
 * The chain read wins over the API's flag: closed or revoked (or not indexed) → null. While the
 * read is still loading (`undefined`), the API's `chainTaskOpen` decides.
 */
export type ChainTaskCard = "orphan" | "close-ended" | "close-succeeded" | null;

export function chainTaskCard(
  t: Pick<AgentTask, "taskId" | "chainTaskOpen" | "chainTaskNote">,
  status: AgentStatus,
  chain: { status: string } | null | undefined,
  items: readonly TimelineItem[],
): ChainTaskCard {
  if (!t.taskId) return null;
  if (status !== "succeeded" && status !== "failed" && status !== "cancelled" && status !== "expired") return null;
  const open = chain === undefined ? t.chainTaskOpen === true : chain !== null && chain.status === "open";
  if (!open) return null;
  if (status === "succeeded") return "close-succeeded";
  if (status === "failed") return "close-ended";
  const note = t.chainTaskNote ?? items.some((i) => i.type === "status" && i.lines.some((l) => l.event === "chain_task_open"));
  return note ? "orphan" : "close-ended";
}

/**
 * Scroll the booking card into view when the run reaches `succeeded` while the page was showing
 * it live and the user was following the tail of the timeline (never when they scrolled away,
 * and never for a task opened already finished).
 */
export function revealResult(p: { prev: AgentStatus | null; status: AgentStatus; followingTail: boolean }): boolean {
  return p.status === "succeeded" && p.prev !== null && p.prev !== "succeeded" && !["failed", "cancelled", "expired"].includes(p.prev) && p.followingTail;
}
