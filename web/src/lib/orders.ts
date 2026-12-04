import { hasCopy, lookupCopy } from "./copy";
/**
 * Orders: the indexed escrow orders (GET /v1/orders) joined with the merchant's status
 * (GET /v1/agent/orders/{orderKey}), mapped to our own words. Merchant text is never shown:
 * only its stable status token and failure code, each mapped through a table here.
 */
import { getAddress, isAddress } from "viem";
import { ApiError } from "./api";
import { isBaseUnits, isBytes32 } from "./agent";

export interface Order {
  orderKey: string;
  orderId: string;
  taskId: string;
  merchant: string;
  amount: string;
  fulfillBy: number | null;
  status: string;
  proofHash: string | null;
  /** Unix seconds when the merchant marked it fulfilled, when the API sends it. */
  fulfilledAt?: number;
  /** Unix seconds when the dispute window closes, when the API sends it. */
  disputeWindowEndsAt?: number;
}

const unix = (v: unknown): number | undefined => (typeof v === "number" && Number.isSafeInteger(v) && v > 0 ? v : undefined);

const TOKEN = /^[a-z][a-z0-9_]{0,40}$/;

export function parseOrders(v: unknown): Order[] {
  const items = v && typeof v === "object" ? (v as { items?: unknown }).items : null;
  if (!Array.isArray(items)) return [];
  const out: Order[] = [];
  for (const x of items) {
    const o = x && typeof x === "object" ? (x as Record<string, unknown>) : null;
    if (!o || !isBytes32(o.orderKey) || typeof o.merchant !== "string" || !isAddress(o.merchant, { strict: false }) || !isBaseUnits(o.amount)) continue;
    out.push({
      orderKey: o.orderKey,
      orderId: isBytes32(o.orderId) ? o.orderId : "",
      taskId: isBytes32(o.taskId) ? o.taskId : "",
      merchant: getAddress(o.merchant),
      amount: o.amount,
      fulfillBy: typeof o.fulfillBy === "number" && Number.isSafeInteger(o.fulfillBy) ? o.fulfillBy : null,
      status: typeof o.status === "string" && TOKEN.test(o.status) ? o.status : "unknown",
      proofHash: isBytes32(o.proofHash) ? o.proofHash : null,
      ...(unix(o.fulfilledAt) ? { fulfilledAt: unix(o.fulfilledAt) } : {}),
      ...(unix(o.disputeWindowEndsAt) ? { disputeWindowEndsAt: unix(o.disputeWindowEndsAt) } : {}),
    });
  }
  return out;
}

/**
 * Newest first. The API lists orders by order key (a hash), and an order carries no creation
 * time; `fulfillBy` is the merchant's quote time plus a fixed window, so it rises with each new
 * order. Orders without it go last; the order key breaks ties so the list never reshuffles.
 */
export function sortOrders(orders: readonly Order[]): Order[] {
  return orders.toSorted((a, b) => {
    if (a.fulfillBy !== b.fulfillBy) {
      if (a.fulfillBy === null) return 1;
      if (b.fulfillBy === null) return -1;
      return b.fulfillBy - a.fulfillBy;
    }
    const ka = a.orderKey.toLowerCase();
    const kb = b.orderKey.toLowerCase();
    return ka < kb ? -1 : ka > kb ? 1 : 0;
  });
}

/** Escrow (on-chain) status, in our words. */
export const ESCROW_LABEL: Record<string, { label: string; tone: "pending" | "mined" | "ok" | "fail" | "neutral" }> = {
  created: { label: "Paid into escrow", tone: "mined" },
  fulfilled: { label: "Delivered: confirm or dispute", tone: "pending" },
  released: { label: "Released to the merchant", tone: "ok" },
  disputed: { label: "Disputed", tone: "fail" },
  refunded: { label: "Refunded to your vault", tone: "neutral" },
};
export const escrowLabel = (s: string) => lookupCopy(ESCROW_LABEL, s, { label: "Unknown escrow state", tone: "neutral" as const });

/**
 * The pill for one order at `nowS`: a delivered order whose dispute window is known to have
 * closed reads "Delivered" (there is nothing left to confirm or dispute).
 */
export function orderEscrowLabel(o: Pick<Order, "status" | "disputeWindowEndsAt">, nowS: number) {
  if (o.status === "fulfilled" && o.disputeWindowEndsAt !== undefined && nowS >= o.disputeWindowEndsAt) {
    return { label: "Delivered", tone: "neutral" as const };
  }
  return escrowLabel(o.status);
}

/** How often to re-evaluate an order's window: every 5 s in its last 2 minutes, else 30 s. */
export function escrowTickMs(o: Pick<Order, "status" | "disputeWindowEndsAt">, nowS: number): number {
  if (o.status !== "fulfilled" || o.disputeWindowEndsAt === undefined) return 30_000;
  const left = o.disputeWindowEndsAt - nowS;
  return left > 0 && left <= 120 ? 5000 : 30_000;
}

/**
 * Confirm receipt / Dispute are offered while the escrow says `fulfilled` and, when the API sends
 * `disputeWindowEndsAt`, only before it. Without it the contract still enforces the window.
 */
export function canConfirmOrDispute(o: Pick<Order, "status" | "disputeWindowEndsAt">, nowS: number = Date.now() / 1000): boolean {
  if (o.status !== "fulfilled") return false;
  return o.disputeWindowEndsAt === undefined || nowS < o.disputeWindowEndsAt;
}

/** "Dispute window ends in 12 min" / "The dispute window has closed" / null when unknown. */
export function disputeWindowText(o: Pick<Order, "status" | "disputeWindowEndsAt">, nowS: number): string | null {
  if (o.status !== "fulfilled" || o.disputeWindowEndsAt === undefined) return null;
  const left = Math.floor(o.disputeWindowEndsAt - nowS);
  if (left <= 0) return "The dispute window has closed";
  if (left < 3600) return `Dispute window ends in ${Math.max(1, Math.ceil(left / 60))} min`;
  const h = Math.floor(left / 3600);
  const m = Math.ceil((left % 3600) / 60);
  return `Dispute window ends in ${h} h${m ? ` ${m} min` : ""}`;
}

/** Merchant order status (Aevum Air vocabulary) in our words. */
export const MERCHANT_STATUS: Record<string, string> = {
  quoted: "Waiting for the payment",
  expired: "Quote expired unpaid",
  funded: "Payment received, booking",
  booking: "Booking the flight",
  fulfilled: "Booked",
  disputed: "Disputed",
  released: "Booked and settled",
  cancelling: "Failed, refunding",
  cancelled: "Cancelled, refunded",
  refunded: "Refunded",
  stuck: "Needs a person to check",
};

/** Merchant failure codes (task-3 vocabulary, incl. the round-2 additions) → our sentence. */
export const MERCHANT_FAILURE: Record<string, string> = {
  no_quote: "The merchant found no quote for this payment and refunds your vault.",
  quote_mismatch: "The payment did not match the quote; the merchant refunds your vault.",
  too_late_to_book: "The payment arrived too late to book; the merchant refunds your vault.",
  booking_failed: "The airline did not accept the booking; the merchant refunds your vault.",
  offer_unavailable: "The flight is no longer available; the merchant refunds your vault.",
  price_changed: "The airline changed the price; the merchant refunds your vault.",
  unknown_outcome_refunded: "The booking could not be confirmed; your vault was refunded.",
  deadline_missed: "The merchant missed its deadline; your vault is refunded.",
  unpaid_booking_cancelled: "The booking was cancelled; nothing was paid to the merchant.",
  unpaid_booking_cancel_pending: "The merchant is still cancelling an unpaid booking.",
  unpaid_booking_needs_manual_cancel: "An unpaid booking needs a person to cancel it.",
  unknown_outcome_needs_manual_check: "The booking outcome needs a person to check it.",
  escrow_refunded: "The escrow was refunded to your vault.",
  dispute_refunded: "The dispute was resolved with a refund to your vault.",
  escrow_unexpected: "The escrow is in an unexpected state; a person must check it.",
  refund_failed: "The refund has not gone through yet; a person must check it.",
  reconciling: "The merchant is confirming the booking with the airline.",
  rate_limited: "The airline is rate limiting the merchant; it will retry.",
  rebooking: "The merchant is rebooking the identical flight.",
  checking_order: "The merchant is checking the order with the airline.",
  chain_lagging: "The merchant is waiting for the chain.",
};
export const merchantFailureCopy = (code: string) => lookupCopy(MERCHANT_FAILURE, code, "The merchant reported a problem with this order.");
export const merchantStatusLabel = (status: string) => lookupCopy(MERCHANT_STATUS, status, "Status unknown");

export type MerchantView =
  | { kind: "ok"; status: string; label: string; bookingReference: string; rebooked: boolean; failure: string | null }
  /** The merchant has no record of the order (the proxy's 404): not yet, or not at all. */
  | { kind: "missing" }
  | { kind: "unreachable" }
  | { kind: "error"; error: unknown };

const BOOKING_REF = /^[A-Z0-9]{1,16}$/i;

export function parseMerchantOrder(v: unknown): MerchantView {
  const o = v && typeof v === "object" ? (v as Record<string, unknown>) : {};
  const status = typeof o.status === "string" && TOKEN.test(o.status) ? o.status : "";
  const failure = typeof o.failure === "string" && TOKEN.test(o.failure) ? o.failure : "";
  return {
    kind: "ok",
    status,
    label: merchantStatusLabel(status),
    bookingReference: typeof o.bookingReference === "string" && BOOKING_REF.test(o.bookingReference) ? o.bookingReference : "",
    rebooked: o.rebooked === true,
    failure: failure ? merchantFailureCopy(failure) : null,
  };
}

/** 404 → the merchant has no record (yet); 502 → unreachable. */
export function merchantViewOfError(e: unknown): MerchantView {
  if (e instanceof ApiError && e.problem.status === 404) return { kind: "missing" };
  if (e instanceof ApiError && e.problem.status === 502) return { kind: "unreachable" };
  return { kind: "error", error: e };
}

const MERCHANT_FINAL = ["released", "cancelled", "refunded", "expired"];
const MERCHANT_BOOKING = ["quoted", "funded", "booking"];

/**
 * True while the merchant's answer should arrive or change soon, i.e. before the order's
 * `fulfillBy` deadline: the merchant is still booking it without a booking reference, or (only
 * while the escrow is freshly paid, `created`) has not registered it yet.
 */
export function merchantAwaited(v: MerchantView | undefined, o: Pick<Order, "status" | "fulfillBy">, nowS: number): boolean {
  if (o.fulfillBy === null || nowS >= o.fulfillBy) return false;
  if (!v || v.kind === "missing") return o.status === "created";
  return v.kind === "ok" && !v.bookingReference && MERCHANT_BOOKING.includes(v.status);
}

/**
 * How often to ask the merchant: every 5 s while its answer is awaited (the server caches an
 * answer for 5 s), never again once the merchant is final or has no record of a settled order,
 * else every 20 s.
 */
export function merchantPollMs(v: MerchantView | undefined, o: Pick<Order, "status" | "fulfillBy">, nowS: number): number | false {
  if (merchantAwaited(v, o, nowS)) return 5000;
  if (v?.kind === "ok" && MERCHANT_FINAL.includes(v.status)) return false;
  if (v?.kind === "missing") return false;
  return 20_000;
}

/** What the Merchant column says when the merchant has no record and none is awaited. */
export function noMerchantRecordNote(o: Pick<Order, "status" | "disputeWindowEndsAt">, nowS: number): string | null {
  if (!hasCopy(ESCROW_LABEL, o.status)) return null;
  return `On chain: ${orderEscrowLabel(o, nowS).label}`;
}

const ESCROW_FINAL = ["released", "refunded"];

/**
 * What the Merchant column says before the merchant has answered. Merchant lookups start only
 * when a row scrolls into view, so a row below the fold has no answer at all: when its escrow is
 * already final on chain, say that instead of "Checking…".
 */
export function merchantLoadingCopy(o: Pick<Order, "status" | "fulfillBy" | "disputeWindowEndsAt">, nowS: number): string {
  if (merchantAwaited(undefined, o, nowS)) return "Waiting for the merchant…";
  if (ESCROW_FINAL.includes(o.status)) return noMerchantRecordNote(o, nowS) ?? "Checking with the merchant…";
  return "Checking with the merchant…";
}

/** Runs at most `n` tasks at once (the per-row merchant lookups). */
export function createLimiter(n: number) {
  let active = 0;
  const queue: (() => void)[] = [];
  const next = () => {
    if (active >= n) return;
    const run = queue.shift();
    if (run) run();
  };
  return function limit<T>(fn: () => Promise<T>): Promise<T> {
    return new Promise<T>((resolve, reject) => {
      queue.push(() => {
        active++;
        fn()
          .then(resolve, reject)
          .finally(() => {
            active--;
            next();
          });
      });
      next();
    });
  };
}
