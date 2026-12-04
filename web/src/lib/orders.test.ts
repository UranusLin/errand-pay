import { describe, expect, it } from "vitest";
import { ApiError } from "./api";
import { MERCHANT_FAILURE, canConfirmOrDispute, createLimiter, escrowLabel, merchantAwaited, merchantLoadingCopy, merchantPollMs, merchantViewOfError, noMerchantRecordNote, parseMerchantOrder, parseOrders, sortOrders, type Order } from "./orders";

const K = `0x${"5e".repeat(32)}`;
const M = "0x90F79bf6EB2c4f870365E785982E1f101E93b906";
const problem = (status: number) => new ApiError({ type: "urn:errand:problem:x", title: "x", status, detail: "upstream said <script>" });

describe("order rows", () => {
  it("parses indexed orders, dropping malformed ones", () => {
    const rows = parseOrders({
      items: [
        { orderKey: K, orderId: K, taskId: K, merchant: M.toLowerCase(), amount: "2680000", fulfillBy: 1893456000, status: "fulfilled", proofHash: null },
        { orderKey: "0x1", merchant: M, amount: "1", status: "created" },
        { orderKey: K, merchant: M, amount: "-1", status: "created" },
      ],
    });
    expect(rows).toEqual([{ orderKey: K, orderId: K, taskId: K, merchant: M, amount: "2680000", fulfillBy: 1893456000, status: "fulfilled", proofHash: null }]);
  });

  it("escrow labels; confirm/dispute only while fulfilled", () => {
    expect(escrowLabel("created").label).toBe("Paid into escrow");
    expect(escrowLabel("brand_new").label).toBe("Unknown escrow state");
    expect(canConfirmOrDispute({ status: "fulfilled" })).toBe(true);
    for (const s of ["created", "released", "disputed", "refunded"]) expect(canConfirmOrDispute({ status: s })).toBe(false);
  });

  it("merchant status and failure codes map to our sentences; unknown codes get a generic one; refs are validated", () => {
    expect(parseMerchantOrder({ status: "booking", failure: "rebooking", bookingReference: "ABC123", rebooked: true })).toEqual({
      kind: "ok",
      status: "booking",
      label: "Booking the flight",
      bookingReference: "ABC123",
      rebooked: true,
      failure: "The merchant is rebooking the identical flight.",
    });
    expect(parseMerchantOrder({ status: "cancelled", failure: "brand_new_code" }).kind === "ok" && parseMerchantOrder({ status: "cancelled", failure: "brand_new_code" })).toMatchObject({
      failure: "The merchant reported a problem with this order.",
    });
    expect(parseMerchantOrder({ status: "<b>", bookingReference: "<img>" })).toMatchObject({ label: "Status unknown", bookingReference: "" });
    for (const code of ["no_quote", "booking_failed", "unknown_outcome_needs_manual_check", "unpaid_booking_needs_manual_cancel", "chain_lagging"]) {
      expect(MERCHANT_FAILURE[code]).toBeDefined();
    }
  });

  it("404 → no merchant record, 502 → unreachable, other → error (never the upstream text)", () => {
    expect(merchantViewOfError(problem(404))).toEqual({ kind: "missing" });
    expect(merchantViewOfError(problem(502))).toEqual({ kind: "unreachable" });
    expect(merchantViewOfError(problem(500)).kind).toBe("error");
  });
});

describe("sortOrders", () => {
  const o = (key: string, fulfillBy: number | null): Order => ({
    orderKey: `0x${key.repeat(32)}`,
    orderId: "",
    taskId: "",
    merchant: M,
    amount: "1",
    fulfillBy,
    status: "created",
    proofHash: null,
  });

  it("newest first by fulfillBy, whatever order the API sends (it sorts by order key)", () => {
    const rows = [o("01", 1000), o("ff", 3000), o("7a", 2000)];
    expect(sortOrders(rows).map((r) => r.fulfillBy)).toEqual([3000, 2000, 1000]);
    expect(rows.map((r) => r.fulfillBy)).toEqual([1000, 3000, 2000]); // input untouched
  });

  it("is stable: ties break on the order key, rows without fulfillBy go last", () => {
    const rows = [o("bb", null), o("cc", 2000), o("aa", 2000), o("01", null)];
    const want = [o("aa", 2000), o("cc", 2000), o("01", null), o("bb", null)].map((r) => r.orderKey);
    expect(sortOrders(rows).map((r) => r.orderKey)).toEqual(want);
    expect(sortOrders(rows.toReversed()).map((r) => r.orderKey)).toEqual(want);
  });
});

describe("merchant column: awaited, polling and no record", () => {
  const NOW = 1_000_000;
  const paid = { status: "created", fulfillBy: NOW + 1800 };
  const missing = { kind: "missing" } as const;
  const ok = (status: string, bookingReference = "") => parseMerchantOrder({ status, bookingReference });

  it("right after a payment the merchant's answer is awaited and polled every 5 s", () => {
    for (const v of [undefined, missing, ok("quoted"), ok("funded"), ok("booking")]) {
      expect(merchantAwaited(v, paid, NOW)).toBe(true);
      expect(merchantPollMs(v, paid, NOW)).toBe(5000);
    }
  });

  it("stops awaiting once the booking reference arrives, the escrow moves on, or fulfillBy passes", () => {
    expect(merchantAwaited(ok("booking", "ABC123"), paid, NOW)).toBe(false);
    expect(merchantPollMs(ok("booking", "ABC123"), paid, NOW)).toBe(20_000);
    expect(merchantAwaited(ok("cancelling"), paid, NOW)).toBe(false);
    expect(merchantAwaited(missing, paid, NOW + 1800)).toBe(false);
    for (const status of ["fulfilled", "released", "disputed", "refunded", "unknown"]) expect(merchantAwaited(missing, { status, fulfillBy: NOW + 1800 }, NOW)).toBe(false);
    expect(merchantAwaited(missing, { status: "created", fulfillBy: null }, NOW)).toBe(false); // no deadline: never wait forever
  });

  it("keeps waiting for the reference when the escrow moves on before the merchant's answer does", () => {
    expect(merchantAwaited(ok("funded"), { status: "fulfilled", fulfillBy: NOW + 1800 }, NOW)).toBe(true);
    expect(merchantPollMs(ok("booking"), { status: "fulfilled", fulfillBy: NOW + 1800 }, NOW)).toBe(5000);
    expect(merchantAwaited(ok("funded"), { status: "fulfilled", fulfillBy: NOW + 1800 }, NOW + 1800)).toBe(false);
  });

  it("never polls again once the merchant is final or has no record of a settled order", () => {
    for (const s of ["released", "cancelled", "refunded", "expired"]) expect(merchantPollMs(ok(s, "ABC123"), { status: "released", fulfillBy: NOW }, NOW)).toBe(false);
    expect(merchantPollMs(missing, { status: "released", fulfillBy: NOW - 60 }, NOW)).toBe(false);
    expect(merchantPollMs(missing, paid, NOW + 1800)).toBe(false);
    expect(merchantPollMs({ kind: "unreachable" }, paid, NOW + 1800)).toBe(20_000);
  });

  it("with no merchant record the column shows the on-chain escrow state, never 'pending'", () => {
    expect(noMerchantRecordNote({ status: "released" }, NOW)).toBe("On chain: Released to the merchant");
    expect(noMerchantRecordNote({ status: "refunded" }, NOW)).toBe("On chain: Refunded to your vault");
    expect(noMerchantRecordNote({ status: "fulfilled", disputeWindowEndsAt: NOW + 60 }, NOW)).toBe("On chain: Delivered: confirm or dispute");
    expect(noMerchantRecordNote({ status: "fulfilled", disputeWindowEndsAt: NOW - 60 }, NOW)).toBe("On chain: Delivered");
    expect(noMerchantRecordNote({ status: "unknown" }, NOW)).toBeNull();
    expect(noMerchantRecordNote({ status: "constructor" }, NOW)).toBeNull();
  });
});

describe("merchant column before the merchant answers (lookups start when the row scrolls into view)", () => {
  const NOW = 1_000_000;
  it("a row whose escrow is final shows its on-chain state, never an endless 'Checking…'", () => {
    expect(merchantLoadingCopy({ status: "released", fulfillBy: NOW - 3600 }, NOW)).toBe("On chain: Released to the merchant");
    expect(merchantLoadingCopy({ status: "refunded", fulfillBy: NOW - 3600 }, NOW)).toBe("On chain: Refunded to your vault");
    expect(merchantLoadingCopy({ status: "released", fulfillBy: NOW + 600 }, NOW)).toBe("On chain: Released to the merchant");
  });

  it("a freshly paid row waits for the merchant; anything else is being checked", () => {
    expect(merchantLoadingCopy({ status: "created", fulfillBy: NOW + 600 }, NOW)).toBe("Waiting for the merchant…");
    expect(merchantLoadingCopy({ status: "created", fulfillBy: NOW - 1 }, NOW)).toBe("Checking with the merchant…");
    expect(merchantLoadingCopy({ status: "fulfilled", fulfillBy: NOW - 1 }, NOW)).toBe("Checking with the merchant…");
    expect(merchantLoadingCopy({ status: "constructor", fulfillBy: null }, NOW)).toBe("Checking with the merchant…");
  });
});

describe("createLimiter", () => {
  it("runs at most n at once, in order", async () => {
    const limit = createLimiter(3);
    let active = 0;
    let peak = 0;
    const order: number[] = [];
    const job = (i: number) =>
      limit(async () => {
        active++;
        peak = Math.max(peak, active);
        await new Promise((r) => setTimeout(r, 5));
        order.push(i);
        active--;
        return i;
      });
    const out = await Promise.all([1, 2, 3, 4, 5, 6, 7].map(job));
    expect(out).toEqual([1, 2, 3, 4, 5, 6, 7]);
    expect(peak).toBe(3);
    expect(order.slice(0, 3).sort()).toEqual([1, 2, 3]);
  });

  it("a failing job frees its slot", async () => {
    const limit = createLimiter(1);
    await expect(limit(async () => Promise.reject(new Error("x")))).rejects.toThrow("x");
    await expect(limit(async () => 2)).resolves.toBe(2);
  });
});

describe("optional fields the API may add", () => {
  it("fulfilledAt is used when present and absent otherwise", () => {
    const base = { orderKey: K, merchant: M, amount: "1", status: "fulfilled" };
    expect(parseOrders({ items: [{ ...base, fulfilledAt: 1796400000 }] })[0]!.fulfilledAt).toBe(1796400000);
    expect(parseOrders({ items: [{ ...base }] })[0]!.fulfilledAt).toBeUndefined();
    expect(parseOrders({ items: [{ ...base, fulfilledAt: "soon" }] })[0]!.fulfilledAt).toBeUndefined();
  });
});

describe("dispute window from the API", () => {
  it("actions only inside the window; copy for open, closed and unknown", async () => {
    const { canConfirmOrDispute: can, disputeWindowText } = await import("./orders");
    const parsed = parseOrders({ items: [{ orderKey: K, merchant: M, amount: "1", status: "fulfilled", fulfilledAt: 1000, disputeWindowEndsAt: 5000 }] })[0]!;
    expect(parsed).toMatchObject({ fulfilledAt: 1000, disputeWindowEndsAt: 5000 });
    expect(can(parsed, 4000)).toBe(true);
    expect(can(parsed, 5000)).toBe(false);
    expect(disputeWindowText(parsed, 4400)).toBe("Dispute window ends in 10 min");
    expect(disputeWindowText(parsed, 5000)).toBe("The dispute window has closed");
    const old = parseOrders({ items: [{ orderKey: K, merchant: M, amount: "1", status: "fulfilled" }] })[0]!;
    expect(old.disputeWindowEndsAt).toBeUndefined();
    expect(can(old, 1e12)).toBe(true); // unknown window: the contract enforces it
    expect(disputeWindowText(old, 1)).toBeNull();
  });
});

describe("escrow pill after the dispute window (W7)", () => {
  it("reads Delivered once the window closed; confirm-or-dispute only while it is open or unknown", async () => {
    const { orderEscrowLabel } = await import("./orders");
    const open = { status: "fulfilled", disputeWindowEndsAt: 5000 };
    expect(orderEscrowLabel(open, 4999)).toEqual({ label: "Delivered: confirm or dispute", tone: "pending" });
    expect(orderEscrowLabel(open, 5000)).toEqual({ label: "Delivered", tone: "neutral" });
    expect(orderEscrowLabel(open, 9999).label).not.toMatch(/confirm|dispute/);
    // Without the field the contract enforces the window: keep the action wording.
    expect(orderEscrowLabel({ status: "fulfilled" }, 9999)).toEqual({ label: "Delivered: confirm or dispute", tone: "pending" });
    expect(orderEscrowLabel({ status: "released", disputeWindowEndsAt: 5000 }, 9999)).toEqual(escrowLabel("released"));
    expect(orderEscrowLabel({ status: "constructor" }, 1)).toEqual({ label: "Unknown escrow state", tone: "neutral" });
  });

  it("ticks every 5 s in the last 2 min before the window closes, else every 30 s", async () => {
    const { escrowTickMs } = await import("./orders");
    const o = { status: "fulfilled", disputeWindowEndsAt: 5000 };
    expect(escrowTickMs(o, 4000)).toBe(30_000);
    expect(escrowTickMs(o, 4880)).toBe(5000);
    expect(escrowTickMs(o, 4999)).toBe(5000);
    expect(escrowTickMs(o, 5000)).toBe(30_000);
    expect(escrowTickMs({ status: "fulfilled" }, 4999)).toBe(30_000);
    expect(escrowTickMs({ status: "created", disputeWindowEndsAt: 5000 }, 4999)).toBe(30_000);
  });
});
