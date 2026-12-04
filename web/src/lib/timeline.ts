import { hasCopy, lookupCopy } from "./copy";
/**
 * The task console's timeline: a reducer over stored steps (ordered and de-duplicated by seq,
 * whatever order the initial load and the stream deliver them in) and a pure projection into
 * what the UI renders:
 *
 *   status*        → one "status" group (consecutive lines, incl. the agent's finish call)
 *   thought        → a quiet text item
 *   tool_call + tool_result (same id) → ONE tool card (pay cards are hidden unless they failed:
 *                    the payment row tells that story)
 *   payment*       → ONE payment row per (quoteId, attempt), updated in place as its status moves
 *                    submitting → submitted → paid | needs_approval → paid | declined, or
 *                    → rejected (blocked by the vault / refused) | not_submitted | unknown
 *   error          → an error row with our constant copy
 *
 * Every string from a payload is shown as text only; the free text of the model and of
 * merchants is never shown except the agent's own `thought` text.
 */
import { isAddress } from "viem";
import { isBaseUnits, isBytes32, isUsd } from "./agent";
import { parseUnits } from "./amount";
import { safeErrorName } from "./revertCopy";
import { cleanLabel } from "./text";

export interface RawStep {
  seq: number;
  kind: string;
  payload: unknown;
  createdAt: string;
}

export interface TimelineState {
  steps: RawStep[];
  /** Seqs already held: checked without rebuilding; copied only when new steps arrive. */
  seen: ReadonlySet<number>;
  /** Highest seq seen (resume point for ?after=). */
  lastSeq: number;
  /** Status from `event: end`, when the stream said the run is over. */
  ended: string | null;
}

export type TimelineAction = { type: "steps"; items: RawStep[] } | { type: "end"; status: string } | { type: "reset" };

export const initialTimeline: TimelineState = { steps: [], seen: new Set(), lastSeq: 0, ended: null };

const MAX_SEQ = 2 ** 31 - 1;

/** A step from the API or the stream, or null if it is not shaped like one. */
export function parseStep(v: unknown): RawStep | null {
  if (!v || typeof v !== "object") return null;
  const o = v as Record<string, unknown>;
  if (typeof o.seq !== "number" || !Number.isSafeInteger(o.seq) || o.seq < 1 || o.seq > MAX_SEQ) return null;
  if (typeof o.kind !== "string" || o.kind.length > 32) return null;
  return { seq: o.seq, kind: o.kind, payload: o.payload ?? null, createdAt: typeof o.createdAt === "string" ? o.createdAt.slice(0, 40) : "" };
}

export function timelineReducer(s: TimelineState, a: TimelineAction): TimelineState {
  switch (a.type) {
    case "reset":
      return initialTimeline;
    case "end":
      return { ...s, ended: a.status };
    case "steps": {
      // The first copy of a seq wins (a later "duplicate" with other content is ignored).
      let seen: Set<number> | null = null;
      const fresh: RawStep[] = [];
      for (const x of a.items) {
        if (s.seen.has(x.seq) || seen?.has(x.seq)) continue;
        seen ??= new Set(s.seen); // reducers stay pure (StrictMode runs them twice): copy, never mutate
        seen.add(x.seq);
        fresh.push(x);
      }
      if (!seen) return s;
      const inOrder = fresh.every((x, i) => x.seq > (i ? fresh[i - 1]!.seq : s.lastSeq));
      const merged = [...s.steps, ...fresh];
      if (!inOrder) merged.sort((x, y) => x.seq - y.seq);
      return { ...s, steps: merged, seen, lastSeq: merged[merged.length - 1]!.seq };
    }
  }
}

/* ------------------------------------------------------------------ projection types */

export interface StatusLine {
  seq: number;
  event: string;
  text: string;
  tone: "neutral" | "pending" | "ok" | "fail" | "notice";
  /** Terminal status steps: the structured payment reference (ids validated). */
  payment?: PaymentRef;
}

export interface PaymentRef {
  state: "paid" | "in_flight" | "needs_approval";
  orderKey?: string;
  relayTxId?: string;
  approvalId?: string;
}

export interface Offer {
  offerId: string;
  carrier: string;
  flightNumber: string;
  departLocal: string;
  arriveLocal: string;
  stops: number;
  priceUsd: string;
  amountBaseUnits: string;
}

export type ToolView =
  | { tool: "search_flights"; merchant: string; offers: Offer[]; more: number }
  | { tool: "get_quote"; merchant: string; quoteId: string; priceUsd: string; amount: string; expiresAt: string; needsApproval: boolean }
  | { tool: "check_budget"; budget: string; committed: string; remaining: string; maxPerPurchase: string }
  | { tool: "order_status"; orderKey: string; status: string; bookingReference: string; failure: string; rebooked: boolean }
  | { tool: "other" };

export interface ToolItem {
  type: "tool";
  key: string;
  seq: number;
  name: string;
  /** Validated, display-safe argument summary (merchant name / ids only). */
  merchantArg: string;
  pending: boolean;
  ok: boolean;
  code: string | null;
  view: ToolView;
}

export type PaymentLook = "submitting" | "submitted" | "checking" | "paid" | "needs-approval" | "blocked" | "rejected" | "declined" | "not-submitted" | "pending";

export interface PaymentItem {
  type: "payment";
  key: string;
  seq: number;
  /** seq of the latest update (for "new activity"). */
  updatedSeq: number;
  quoteId: string;
  attempt: number;
  status: string;
  look: PaymentLook;
  merchant: string;
  merchantAddress: string | null;
  /** tUSD8 base units of the signed cart, when the step carries it. */
  amountBaseUnits: string | null;
  display: string;
  relayTxId: string | null;
  orderKey: string | null;
  txHash: string | null;
  approvalId: string | null;
  approvalCreatedAt: number | null;
  errorName: string | null;
  /** Statuses this row went through, oldest first. */
  history: string[];
}

export type TimelineItem =
  | { type: "status"; key: string; lines: StatusLine[] }
  | { type: "thought"; key: string; seq: number; text: string }
  | ToolItem
  | PaymentItem
  | { type: "error"; key: string; seq: number; code: string };

/* ------------------------------------------------------------------ helpers */

type Obj = Record<string, unknown>;
const obj = (v: unknown): Obj => (v && typeof v === "object" && !Array.isArray(v) ? (v as Obj) : {});
const s = (v: unknown, max = 120): string => (typeof v === "string" ? cleanLabel(v, max) : "");
const TOKEN = /^[a-z][a-z0-9_]{0,40}$/;
const token = (v: unknown): string => (typeof v === "string" && TOKEN.test(v) ? v : "");
const RELAY_ID = /^[0-9A-Za-z-]{1,64}$/;
const NIL_UUID = "00000000-0000-0000-0000-000000000000";
/** A relay tx id, validated; the nil UUID (placeholder for "submitting"/"unknown") is absent. */
const relayId = (v: unknown): string | null => (typeof v === "string" && RELAY_ID.test(v) && v !== NIL_UUID ? v : null);
const ID_NUM = /^\d{1,20}$/;
const idNum = (v: unknown): string | null => (typeof v === "number" && Number.isSafeInteger(v) && v >= 0 ? String(v) : typeof v === "string" && ID_NUM.test(v) ? v : null);
/** agent/tools.go writes "2026-12-27 08:30" (the airport's local time); the ISO form is accepted too. */
const LOCAL_TIME = /^(\d{4}-\d{2}-\d{2})[T ](\d{2}:\d{2})(:\d{2})?([+-]\d{2}:\d{2}|Z)?$/;
/** Normalised "YYYY-MM-DDTHH:MM" (local to the airport), or "" when unusable. */
const localTime = (v: unknown): string => {
  const m = typeof v === "string" ? LOCAL_TIME.exec(v) : null;
  return m ? `${m[1]}T${m[2]}` : "";
};

function statusText(event: string, p: Obj, merchantsCount: number): Pick<StatusLine, "text" | "tone"> {
  const approval = idNum(p.approvalId);
  switch (event) {
    case "run_started":
      return { text: merchantsCount ? `Agent started with ${merchantsCount} merchant${merchantsCount === 1 ? "" : "s"}` : "Agent started", tone: "neutral" };
    case "resumed":
      return { text: "Resumed after a restart", tone: "neutral" };
    case "no_finish":
      return { text: "The agent paused without finishing; nudged to continue", tone: "neutral" };
    case "waiting_approval":
      return { text: approval ? `Waiting for your approval (request #${approval})` : "Waiting for your approval", tone: "pending" };
    case "approval_resolved":
      return p.approved === true
        ? { text: approval ? `You approved request #${approval}` : "You approved the purchase", tone: "ok" }
        : { text: approval ? `Request #${approval} was rejected or expired` : "The purchase was rejected or expired", tone: "neutral" };
    case "cap":
      return { text: "A run limit was reached", tone: "notice" };
    case "grace":
      return { text: "Wrapping up after the payment", tone: "notice" };
    case "chain_task_open":
      return { text: "The vault task was created on chain after this task ended here; close it to reclaim its budget", tone: "notice" };
    case "succeeded":
      return { text: "Run finished: booked", tone: "ok" };
    case "failed":
      return { text: "Run failed", tone: "fail" };
    case "expired":
      return { text: "Run ended: the task expired", tone: "neutral" };
    case "cancelled":
      return { text: "Run cancelled", tone: "neutral" };
    default:
      return { text: "Agent update", tone: "neutral" };
  }
}

function paymentRef(v: unknown): PaymentRef | undefined {
  const p = obj(v);
  if (p.state !== "paid" && p.state !== "in_flight" && p.state !== "needs_approval") return undefined;
  const r: PaymentRef = { state: p.state };
  if (isBytes32(p.orderKey)) r.orderKey = p.orderKey;
  const relay = relayId(p.relayTxId);
  if (relay) r.relayTxId = relay;
  const a = idNum(p.approvalId);
  if (a) r.approvalId = a;
  return r;
}

export function lookOf(status: string, blocked: boolean): PaymentLook {
  switch (status) {
    case "submitting":
      return "submitting";
    case "submitted":
      return "submitted";
    case "unknown":
      return "checking";
    case "paid":
      return "paid";
    case "needs_approval":
      return "needs-approval";
    case "rejected":
      return blocked ? "blocked" : "rejected";
    case "declined":
      return "declined";
    case "not_submitted":
      return "not-submitted";
    default:
      return "pending";
  }
}

function parseOffer(v: unknown): Offer | null {
  const o = obj(v);
  const offerId = s(o.offerId, 64);
  if (!offerId) return null;
  return {
    offerId,
    carrier: s(o.carrier, 40),
    flightNumber: s(o.flightNumber, 16),
    departLocal: localTime(o.departLocal),
    arriveLocal: localTime(o.arriveLocal),
    stops: typeof o.stops === "number" && Number.isSafeInteger(o.stops) && o.stops >= 0 && o.stops < 10 ? o.stops : 0,
    priceUsd: isUsd(o.priceUsd) ? o.priceUsd : "",
    amountBaseUnits: isBaseUnits(o.amountBaseUnits) ? o.amountBaseUnits : "",
  };
}

function tokenDecimalToBase(v: unknown): string {
  if (typeof v !== "string" || !/^\d{1,30}(\.\d{1,6})?$/.test(v)) return "";
  try {
    return parseUnits(v).toString();
  } catch {
    return "";
  }
}

const amountBase = (v: unknown): string => {
  const b = obj(v).baseUnits;
  return isBaseUnits(b) ? b : "";
};

function toolView(name: string, data: unknown): ToolView {
  const d = obj(data);
  switch (name) {
    case "search_flights": {
      const offers = Array.isArray(d.offers) ? d.offers.map(parseOffer).filter((x): x is Offer => x !== null) : [];
      return { tool: "search_flights", merchant: s(d.merchant), offers: offers.slice(0, 10), more: Math.max(0, offers.length - 10) };
    }
    case "get_quote":
      return {
        tool: "get_quote",
        merchant: s(d.merchant),
        quoteId: s(d.quoteId, 64),
        priceUsd: isUsd(d.priceUsd) ? d.priceUsd : "",
        // get_quote's `amount` is a tUSD8 decimal ("1.05"), not base units.
        amount: tokenDecimalToBase(d.amount),
        expiresAt: typeof d.expiresAt === "string" && !Number.isNaN(Date.parse(d.expiresAt)) ? d.expiresAt : "",
        needsApproval: d.needsApproval === true,
      };
    case "check_budget":
      return {
        tool: "check_budget",
        budget: amountBase(d.budget),
        committed: amountBase(d.committed),
        remaining: amountBase(d.remaining),
        maxPerPurchase: amountBase(d.maxPerPurchase),
      };
    case "order_status":
      return {
        tool: "order_status",
        orderKey: isBytes32(d.orderKey) ? d.orderKey : "",
        status: token(d.status),
        bookingReference: typeof d.bookingReference === "string" && /^[A-Z0-9]{1,16}$/i.test(d.bookingReference) ? d.bookingReference : "",
        failure: token(d.failure),
        rebooked: d.rebooked === true,
      };
    default:
      return { tool: "other" };
  }
}

/**
 * "TPE 08:30 → NRT 12:45" (+1 when it lands the next day): each time is local to its airport.
 * The airports are the task's (search results only include offers that match its route).
 */
export function offerTimes(o: Pick<Offer, "departLocal" | "arriveLocal">, route: { origin: string; destination: string } | null): string {
  if (!o.departLocal || !o.arriveLocal) return "—";
  const at = (code: string | undefined, t: string) => `${code ? `${code} ` : ""}${t.slice(11, 16)}`;
  const next = o.arriveLocal.slice(0, 10) > o.departLocal.slice(0, 10) ? " +1" : "";
  return `${at(route?.origin, o.departLocal)} → ${at(route?.destination, o.arriveLocal)}${next}`;
}

/** The departure date shared by the offers ("" when unknown or when they differ). */
export function offersDate(offers: readonly Pick<Offer, "departLocal">[]): string {
  const days = new Set(offers.map((o) => o.departLocal.slice(0, 10)));
  const [d] = days;
  return days.size === 1 && d ? d : "";
}

/* ------------------------------------------------------------------ projection */

/** Projects ordered steps into render items (see the file comment for the mapping). */
export function buildTimeline(steps: readonly RawStep[]): TimelineItem[] {
  const items: TimelineItem[] = [];
  const tools = new Map<string, ToolItem>();
  const payments = new Map<string, PaymentItem>();
  const merchantAddr = new Map<string, string>();
  let group: { type: "status"; key: string; lines: StatusLine[] } | null = null;

  const pushStatus = (line: StatusLine) => {
    if (!group) {
      group = { type: "status", key: `status-${line.seq}`, lines: [] };
      items.push(group);
    }
    group.lines.push(line);
  };

  for (const st of steps) {
    const p = obj(st.payload);
    const isFinish = (st.kind === "tool_call" || st.kind === "tool_result") && p.name === "finish";
    if (st.kind !== "status" && !isFinish) group = null;
    switch (st.kind) {
      case "status": {
        const event = token(p.event);
        let count = 0;
        if (event === "run_started" && Array.isArray(p.merchants)) {
          for (const m of p.merchants) {
            const mo = obj(m);
            const name = s(mo.name);
            if (name && typeof mo.address === "string" && isAddress(mo.address, { strict: false })) merchantAddr.set(name, mo.address);
            count++;
          }
        }
        const line: StatusLine = { seq: st.seq, event, ...statusText(event, p, count) };
        const ref = paymentRef(p.payment);
        if (ref) line.payment = ref;
        pushStatus(line);
        break;
      }
      case "thought": {
        const text = typeof p.text === "string" ? p.text.slice(0, 2000).trim() : "";
        if (text) items.push({ type: "thought", key: `t-${st.seq}`, seq: st.seq, text });
        break;
      }
      case "tool_call":
      case "tool_result": {
        const id = typeof p.id === "string" && p.id.length <= 128 ? p.id : `seq-${st.seq}`;
        const name = token(p.name) || "tool";
        if (st.kind === "tool_result" && name === "finish") break; // the call's status line says it
        if (st.kind === "tool_call" && name === "finish") {
          const args = obj(p.args);
          pushStatus({
            seq: st.seq,
            event: "finish",
            text: args.outcome === "booked" ? "Agent reports: booked" : args.outcome === "gave_up" ? "Agent reports: could not book" : "Agent is finishing",
            tone: "neutral",
          });
          break;
        }
        let t = tools.get(id);
        if (!t) {
          const args = obj(p.args);
          t = {
            type: "tool",
            key: `tool-${id}`,
            seq: st.seq,
            name,
            merchantArg: s(args.merchant),
            pending: true,
            ok: true,
            code: null,
            view: { tool: "other" },
          };
          tools.set(id, t);
          items.push(t);
        }
        if (st.kind === "tool_call") {
          const args = obj(p.args);
          t.name = name;
          t.merchantArg = s(args.merchant) || t.merchantArg;
          if (p.invalid === true) t.code = t.code ?? "invalid_input";
        } else {
          t.pending = false;
          t.ok = p.ok === true;
          t.code = t.ok ? null : token(p.code) || "unknown";
          if (t.ok) t.view = toolView(name, p.data);
          if (t.name === "tool") t.name = name;
        }
        break;
      }
      case "payment": {
        const quoteId = s(p.quoteId, 64) || "quote";
        const attempt = typeof p.attempt === "number" && Number.isSafeInteger(p.attempt) && p.attempt > 0 ? p.attempt : 1;
        const key = `${quoteId}#${attempt}`;
        const status = token(p.status) || "pending";
        let row = payments.get(key);
        const merchant = s(p.merchant);
        if (!row) {
          row = {
            type: "payment",
            key: `pay-${key}`,
            seq: st.seq,
            updatedSeq: st.seq,
            quoteId,
            attempt,
            status,
            look: "pending",
            merchant,
            merchantAddress: null,
            amountBaseUnits: null,
            display: "",
            relayTxId: null,
            orderKey: null,
            txHash: null,
            approvalId: null,
            approvalCreatedAt: null,
            errorName: null,
            history: [],
          };
          payments.set(key, row);
          items.push(row);
        }
        row.status = status;
        row.updatedSeq = st.seq;
        row.history.push(status);
        row.look = lookOf(status, p.blocked === true);
        if (merchant) row.merchant = merchant;
        // The step's own address (from the signed cart) wins over the run_started name lookup.
        if (typeof p.merchantAddress === "string" && isAddress(p.merchantAddress, { strict: false })) row.merchantAddress = p.merchantAddress;
        else row.merchantAddress = merchantAddr.get(row.merchant) ?? row.merchantAddress;
        if (isBaseUnits(p.amountBaseUnits)) row.amountBaseUnits = p.amountBaseUnits;
        if (typeof p.display === "string" && p.display) row.display = cleanLabel(p.display, 120);
        row.relayTxId = relayId(p.relayTxId) ?? row.relayTxId;
        if (isBytes32(p.orderKey)) row.orderKey = p.orderKey;
        if (isBytes32(p.txHash)) row.txHash = p.txHash;
        row.approvalId = idNum(p.approvalId) ?? row.approvalId;
        if (typeof p.approvalCreatedAt === "number" && Number.isSafeInteger(p.approvalCreatedAt)) row.approvalCreatedAt = p.approvalCreatedAt;
        const en = safeErrorName(p.errorName);
        if (en || status === "rejected") row.errorName = en;
        break;
      }
      case "error":
        items.push({ type: "error", key: `e-${st.seq}`, seq: st.seq, code: token(p.code) || "unknown" });
        break;
      default:
        break;
    }
  }
  // A successful pay call is told by its payment row; keep only failed pay calls.
  const visible = items.filter((it) => !(it.type === "tool" && it.name === "pay" && (it.ok || it.pending)));
  // Read top to bottom in the order things happened (stable: ties keep build order).
  return visible
    .map((it, i) => ({ it, i, k: orderSeq(it) }))
    .sort((a, b) => a.k - b.k || a.i - b.i)
    .map((x) => x.it);
}

/**
 * Ordering rule: every row sits at the seq of the event that produced what it SHOWS. A status
 * group, thought, tool card or error shows its first step; a merged payment row shows its
 * LATEST state, so it sits at that state's seq. The blocked → approval → paid story then reads
 * top to bottom: "Waiting for your approval" (24) and "You approved" (25) come before the Paid
 * card (26), whose row was created at "submitting" (21). The rail prints this same number.
 */
export function orderSeq(it: TimelineItem): number {
  switch (it.type) {
    case "status":
      return it.lines[0]!.seq;
    case "payment":
      return it.updatedSeq;
    default:
      return it.seq;
  }
}

/** The payment rows that wait for the owner (newest first). */
export function pendingApprovals(items: readonly TimelineItem[]): PaymentItem[] {
  const out: PaymentItem[] = [];
  for (const i of items) if (i.type === "payment" && i.look === "needs-approval") out.unshift(i);
  return out;
}

/** The latest structured payment reference from a terminal status step. */
export function finalPaymentRef(items: readonly TimelineItem[]): PaymentRef | null {
  for (let i = items.length - 1; i >= 0; i--) {
    const it = items[i]!;
    if (it.type !== "status") continue;
    for (let j = it.lines.length - 1; j >= 0; j--) if (it.lines[j]!.payment) return it.lines[j]!.payment!;
  }
  return null;
}

/* ------------------------------------------------------------------ copy */

/** Our sentence per tool error code; unknown codes get a generic line. */
export const TOOL_ERROR_COPY: Record<string, string> = {
  invalid_input: "The agent's request was malformed; it was not run.",
  unknown_tool: "The agent asked for a tool that does not exist.",
  unknown_merchant: "The agent named a merchant that is not in this task.",
  unknown_offer: "The agent referred to an offer it had not seen.",
  unknown_quote: "The agent referred to a quote that does not exist.",
  unknown_order: "The agent referred to an order that does not exist.",
  merchant_unavailable: "The merchant could not be reached.",
  merchant_error: "The merchant refused the request.",
  chain_unavailable: "The chain could not be read just now.",
  quote_exists: "A quote for this offer already exists.",
  offer_mismatch: "The quote did not match the offer the agent picked.",
  bad_quote: "The merchant's quote failed our checks and was discarded.",
  price_changed: "The merchant quoted more than the price it showed; the quote was refused.",
  search_limit: "No more searches in this task; the agent must choose from what it has.",
  payment_in_flight: "Another payment is still in flight; only one at a time.",
  already_paid: "This task already paid once.",
  quote_blocked: "That quote was blocked by your vault; the agent may not retry it.",
  quote_declined: "You declined that purchase; the agent may not retry it.",
  retry_exhausted: "The payment could not be submitted after retries.",
  payment_unavailable: "The payment relay is unavailable.",
  payment_unconfirmed: "The payment's outcome is not confirmed yet.",
  nothing_booked: "The agent tried to finish as booked without a booking reference; refused.",
  one_call_per_turn: "Only one tool call per turn is allowed.",
  concluding_only: "The run is wrapping up after the payment; no more searching, quoting or paying.",
  internal_error: "A tool failed with an internal error.",
  merchant_busy: "The merchant is busy. The agent will try again.",
  bad_fulfil_window: "The merchant's quote had an unusable deadline. The agent skipped it.",
  over_max_per_purchase: "The quote is above the task's max per purchase.",
  over_budget: "The quote is above what is left of the budget.",
  quote_expired: "The quote had expired.",
  rate_mismatch: "The merchant used a different demo rate; the quote was refused.",
  amount_mismatch: "The quote's amount did not match its price; refused.",
  constraints_mismatch: "The quoted flight does not match your trip; refused.",
  merchant_mismatch: "The quote came from another merchant; refused.",
  bad_signature: "The merchant's signature on the quote did not verify; refused.",
};

const VERIFY_CODES = ["bad_quote_id", "task_mismatch", "intent_mismatch", "order_id_mismatch", "item_invalid", "items_hash_mismatch", "bad_cart"];

export function toolErrorCopy(code: string | null): string {
  if (!code) return "The tool call failed.";
  if (hasCopy(TOOL_ERROR_COPY, code)) return TOOL_ERROR_COPY[code]!;
  if (VERIFY_CODES.includes(code)) return "The merchant's quote failed our checks and was discarded.";
  return "The tool call failed.";
}

export const STEP_ERROR_COPY: Record<string, string> = {
  model_unavailable: "The AI model could not be reached.",
  internal_error: "Something failed inside the agent.",
};

export const stepErrorCopy = (code: string) => lookupCopy(STEP_ERROR_COPY, code, "The agent hit an error.");
