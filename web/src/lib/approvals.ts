/**
 * Approvals: parsing GET /v1/approvals, the subject block for id-only approve/reject, the 24 h
 * TTL, and the state machine of one approval card:
 *
 *   idle ─click→ running ─indexed / mined-not-indexed→ held ─(indexed read drops it)→ gone
 *     ↑              │                                   └─HOLD_MS→ idle (notice: still waiting)
 *     └─failed / rejected / error / aborted (message)────┘
 *
 * The card is disabled while running or held; it leaves the pending list only when the indexed
 * read no longer lists it (never optimistically).
 */
import { getAddress, isAddress } from "viem";
import { formatToken, parseUnits } from "./amount";
import { isBaseUnits, isBytes32 } from "./agent";
import { baseToUsd } from "./amount";
import type { SummaryLine } from "./describeOp";
import { HOLD_MS, NOTICE_COPY } from "./formSync";
import type { OwnerOpStateName } from "./ownerOp";
import { cleanLabel } from "./text";

export const APPROVAL_STATUSES = ["pending", "approved", "rejected", "expired"] as const;
export type ApprovalStatus = (typeof APPROVAL_STATUSES)[number];

export interface Approval {
  id: string;
  taskId: string;
  orderId: string;
  merchant: string;
  amount: string;
  status: ApprovalStatus;
  /** Unix seconds, when the API provides it (preferred over the agent-step fallback). */
  createdAt?: number;
  /** Unix seconds, when the API provides it (preferred over createdAt + 24 h). */
  expiresAt?: number;
}

/** Unix seconds from a number of seconds or an ISO-8601 string; undefined otherwise. */
export function unixSeconds(v: unknown): number | undefined {
  if (typeof v === "number" && Number.isSafeInteger(v) && v > 0 && v < 1e11) return v;
  if (typeof v === "string" && v.length <= 40) {
    const t = Date.parse(v);
    if (Number.isFinite(t)) return Math.floor(t / 1000);
  }
  return undefined;
}

export const APPROVAL_TTL_S = 24 * 3600;

export function parseApprovals(v: unknown): Approval[] {
  const items = v && typeof v === "object" ? (v as { items?: unknown }).items : null;
  if (!Array.isArray(items)) return [];
  const out: Approval[] = [];
  for (const x of items) {
    const o = x && typeof x === "object" ? (x as Record<string, unknown>) : null;
    if (!o) continue;
    const id = typeof o.id === "number" && Number.isSafeInteger(o.id) && o.id >= 0 ? String(o.id) : null;
    if (id === null || !isBytes32(o.taskId) || typeof o.merchant !== "string" || !isAddress(o.merchant, { strict: false })) continue;
    if (!isBaseUnits(o.amount) || !(APPROVAL_STATUSES as readonly unknown[]).includes(o.status)) continue;
    const a: Approval = {
      id,
      taskId: o.taskId,
      orderId: isBytes32(o.orderId) ? o.orderId : "",
      merchant: getAddress(o.merchant),
      amount: o.amount,
      status: o.status as ApprovalStatus,
    };
    const createdAt = unixSeconds(o.createdAt);
    const expiresAt = unixSeconds(o.expiresAt);
    if (createdAt !== undefined) a.createdAt = createdAt;
    if (expiresAt !== undefined) a.expiresAt = expiresAt;
    out.push(a);
  }
  return out;
}

/** "$268.00 → 2.68 tUSD8" style, but tUSD8 first: "2.68 tUSD8 ($268.00 at the demo rate)". */
export function amountLine(base: string, rate: string | null): string {
  const usd = rate ? baseToUsd(base, rate) : null;
  return usd ? `${formatToken(base)} ($${usd} at the demo rate)` : formatToken(base);
}

/** The approval's 24 h deadline (unix s) from its createdAt (chain time), if known. */
export const approvalDeadline = (createdAt: number | null | undefined): number | null => (createdAt ? createdAt + APPROVAL_TTL_S : null);

export function isPastTtl(createdAt: number | null | undefined, nowMs: number, expiresAt?: number | null): boolean {
  const d = expiresAt ?? approvalDeadline(createdAt);
  return d !== null && d !== undefined && nowMs / 1000 >= d;
}

/** Created / expiry times: the API's fields when present, else the agent step's createdAt. */
export function approvalTimes(a: Pick<Approval, "createdAt" | "expiresAt">, fromSteps: number | null): { created: number | null; deadline: number | null } {
  const created = a.createdAt ?? fromSteps;
  return { created, deadline: a.expiresAt ?? approvalDeadline(created) };
}

/** "3 min ago", "2 h ago". */
export function age(sinceS: number, nowMs: number): string {
  const s = Math.max(0, Math.floor(nowMs / 1000 - sinceS));
  if (s < 60) return "just now";
  if (s < 3600) return `${Math.floor(s / 60)} min ago`;
  if (s < 86_400) return `${Math.floor(s / 3600)} h ago`;
  return `${Math.floor(s / 86_400)} d ago`;
}

/** The dashboard's record for approve/reject (not signed; describeOp cleans and caps it). */
export function approvalSubject(a: Approval, ctx: { merchantName?: string; rate: string | null; prompt?: string }): { lines: SummaryLine[] } {
  const lines: SummaryLine[] = [
    { label: "Merchant", value: a.merchant, kind: "address", ...(ctx.merchantName ? { note: `labelled "${cleanLabel(ctx.merchantName)}" by the directory` } : {}) },
    { label: "Amount", value: amountLine(a.amount, ctx.rate), kind: "amount" },
  ];
  if (ctx.prompt) lines.push({ label: "Task", value: ctx.prompt, kind: "text" });
  return { lines };
}

/* ------------------------------------------------------------------ card state machine */

export type CardOp = "approve" | "reject";

export type CardState =
  | { phase: "idle"; error: string | null; notice: string | null }
  | { phase: "running"; op: CardOp }
  | { phase: "held"; op: CardOp; since: number }
  | { phase: "gone"; op: CardOp };

export type CardAction =
  | { type: "click"; op: CardOp }
  | { type: "settled"; outcome: OwnerOpStateName; message?: string; now: number }
  /** The indexed pending list was read: is this approval still in it? */
  | { type: "server"; stillPending: boolean }
  | { type: "tick"; now: number };

export const initialCard: CardState = { phase: "idle", error: null, notice: null };

export function cardReducer(s: CardState, a: CardAction): CardState {
  switch (a.type) {
    case "click":
      return s.phase === "idle" ? { phase: "running", op: a.op } : s;
    case "settled":
      if (s.phase !== "running") return s;
      if (a.outcome === "indexed" || a.outcome === "mined-not-indexed") return { phase: "held", op: s.op, since: a.now };
      if (a.outcome === "idle") return initialCard; // aborted
      return { phase: "idle", error: a.message ?? "That did not go through.", notice: null };
    case "server":
      if (s.phase === "held" && !a.stillPending) return { phase: "gone", op: s.op };
      return s;
    case "tick":
      if (s.phase === "held" && a.now - s.since >= HOLD_MS) return { phase: "idle", error: null, notice: NOTICE_COPY.timeout };
      return s;
  }
}

export const cardDisabled = (s: CardState) => s.phase === "running" || s.phase === "held" || s.phase === "gone";

/** The tUSD8 amount inside our backend's dual display ("$268.00 → 2.68 tUSD8 (…)"), in base units. */
export function amountFromDisplay(display: string): string | null {
  const m = /(?:→|->)\s*(\d{1,30}(?:\.\d{1,6})?)\s*tUSD8/.exec(display);
  if (!m) return null;
  try {
    return parseUnits(m[1]!).toString();
  } catch {
    return null;
  }
}

/**
 * An indexed approval may be decided from a payment row only when it is this task's: same
 * on-chain task id, and (when the step tells) the same merchant address and the same amount.
 */
export function approvalMatchesPayment(
  a: Pick<Approval, "taskId" | "merchant" | "amount">,
  p: { chainTaskId: string | null; merchantAddress: string | null; display: string; amountBaseUnits?: string | null },
): boolean {
  if (!p.chainTaskId || a.taskId.toLowerCase() !== p.chainTaskId.toLowerCase()) return false;
  if (p.merchantAddress && a.merchant.toLowerCase() !== p.merchantAddress.toLowerCase()) return false;
  // The step's own base-unit amount (from the signed cart) when present, else the dual display.
  const amount = p.amountBaseUnits ?? (p.display ? amountFromDisplay(p.display) : null);
  if (amount !== null && amount !== a.amount) return false;
  return true;
}
