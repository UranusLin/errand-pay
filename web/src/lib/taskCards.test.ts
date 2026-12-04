import { describe, expect, it } from "vitest";
import { parseTask, type AgentTask } from "./agent";
import { chainTaskCard, failurePayment, resultPrice } from "./taskCards";
import { buildTimeline, finalPaymentRef, type RawStep } from "./timeline";

const UUID = "5b0c2a7e-1d2f-4c3b-9a8e-7f6d5c4b3a21";
const TASK_ID = `0x${"55".repeat(32)}`;
const ORDER = `0x${"5e".repeat(32)}`;

const view = {
  id: UUID,
  taskId: TASK_ID,
  status: "succeeded",
  displayStatus: "succeeded",
  prompt: "Fly",
  constraints: null,
  sessionAddress: null,
  expiresAt: "2026-12-02T13:00:00Z",
  createdAt: "2026-12-02T12:00:00Z",
};
const result = { bookingReference: "QX7K2M", merchant: "Aevum Air", flight: "AV 802", priceUsd: "104.58", orderKey: ORDER, summary: "" };

describe("result amount (C1)", () => {
  it("reads base units (the contract) and converts a legacy tUSD8 decimal", () => {
    expect(parseTask({ ...view, result: { ...result, amount: "1045800" } })!.result!.amount).toBe("1045800");
    // Rows written before the backend fix carry a tUSD8 decimal.
    expect(parseTask({ ...view, result: { ...result, amount: "1.0458" } })!.result!.amount).toBe("1045800");
    expect(parseTask({ ...view, result: { ...result, amount: "2.68" } })!.result!.amount).toBe("2680000");
    // Anything else is dropped (never guessed).
    for (const bad of ["1.0000001", "-1", "1e6", "", "0x10", "1,000.00", 12]) {
      expect(parseTask({ ...view, result: { ...result, amount: bad } })!.result!.amount).toBe("");
    }
  });

  it("the success card always has a price: dual when it can, else what is known", () => {
    const r = (amount: string, priceUsd = "104.58") => parseTask({ ...view, result: { ...result, amount, priceUsd } })!.result!;
    expect(resultPrice(r("1045800"), "0.01")).toBe("$104.58 → 1.0458 tUSD8 (demo rate 1:100)");
    expect(resultPrice(r("1.0458"), "0.01")).toBe("$104.58 → 1.0458 tUSD8 (demo rate 1:100)");
    // No rate known: both figures, no rate claim.
    expect(resultPrice(r("1045800"), null)).toBe("$104.58 → 1.0458 tUSD8");
    // No amount on the result: the paid payment's signed amount, else the USD alone.
    expect(resultPrice(r(""), "0.01", "1045800")).toBe("$104.58 → 1.0458 tUSD8 (demo rate 1:100)");
    expect(resultPrice(r(""), "0.01")).toBe("$104.58");
    // No USD: derived from the amount at the demo rate, or the token amount alone.
    expect(resultPrice(r("1045800", ""), "0.01")).toBe("$104.58 → 1.0458 tUSD8 (demo rate 1:100)");
    expect(resultPrice(r("1045800", ""), null)).toBe("1.0458 tUSD8");
    expect(resultPrice(r("", ""), null)).toBe("");
  });
});

describe("payment banner on an ended task (C3)", () => {
  const cancelledSteps: RawStep[] = [
    { seq: 1, kind: "status", payload: { event: "run_started", merchants: [] }, createdAt: "" },
    { seq: 2, kind: "payment", payload: { quoteId: "q1", merchant: "Aevum Air", status: "needs_approval", approvalId: 2 }, createdAt: "" },
    {
      seq: 3,
      kind: "status",
      payload: { event: "cancelled", message: "cancelled by the owner", payment: { state: "needs_approval", approvalId: 2, relayTxId: "7a2b3c4d-1e2f-4a5b-9c8d-b1c2d3e4f5a6" } },
      createdAt: "",
    },
  ];

  it("a cancelled task renders the structured payment exactly like a failed one", () => {
    const ref = finalPaymentRef(buildTimeline(cancelledSteps));
    expect(failurePayment(ref, "cancelled by the owner")).toEqual({ kind: "pending", to: "approvals" });
    const paidRef = finalPaymentRef(
      buildTimeline([{ seq: 1, kind: "status", payload: { event: "cancelled", payment: { state: "paid", orderKey: ORDER } }, createdAt: "" }]),
    );
    expect(failurePayment(paidRef, "cancelled by the owner")).toEqual({ kind: "paid", orderKey: ORDER });
    const flight = finalPaymentRef(buildTimeline([{ seq: 1, kind: "status", payload: { event: "cancelled", payment: { state: "in_flight" } }, createdAt: "" }]));
    expect(failurePayment(flight, "cancelled by the owner")).toEqual({ kind: "pending", to: "orders" });
  });

  it("falls back to the documented failure texts, and is null without a payment", () => {
    expect(failurePayment(null, `cancelled by the owner; a payment was made (order ${ORDER}): check the order`)).toEqual({ kind: "paid", orderKey: ORDER });
    expect(failurePayment(null, "x; a payment is waiting for approval (approval 4, relay tx pending)")).toEqual({ kind: "pending", to: "approvals" });
    expect(failurePayment(null, "x; a payment is in flight (relay tx pending): check it before paying again")).toEqual({ kind: "pending", to: "orders" });
    expect(failurePayment(null, "cancelled by the owner")).toBeNull();
    expect(failurePayment(null, undefined)).toBeNull();
    // A paid ref without its key still says a payment was made (the text may carry the key).
    expect(failurePayment({ state: "paid" }, `y (order ${ORDER})`)).toEqual({ kind: "paid", orderKey: ORDER });
    expect(failurePayment({ state: "paid" }, "y")).toEqual({ kind: "paid", orderKey: null });
  });
});

describe("close card / orphan note (W1, W2, C2)", () => {
  const task = (over: Record<string, unknown>): AgentTask => parseTask({ ...view, status: "cancelled", displayStatus: "cancelled", ...over })!;
  const noteStep: RawStep = {
    seq: 1,
    kind: "status",
    payload: { event: "chain_task_open", chainTaskOpen: true, message: "This task was created on chain after it was cancelled here." },
    createdAt: "",
  };
  const items = buildTimeline([noteStep]);
  const open = { status: "open" };

  it("orphan wording only with chainTaskNote (or, without the field, the chain_task_open step)", () => {
    expect(chainTaskCard(task({ chainTaskOpen: true, chainTaskNote: true }), "cancelled", open, [])).toBe("orphan");
    expect(chainTaskCard(task({ chainTaskOpen: true, chainTaskNote: false }), "cancelled", open, items)).toBe("close-ended"); // the field wins
    expect(chainTaskCard(task({ chainTaskOpen: true }), "cancelled", open, items)).toBe("orphan"); // legacy: the step
    expect(chainTaskCard(task({ chainTaskOpen: true }), "cancelled", open, [])).toBe("close-ended");
    expect(chainTaskCard(task({ status: "expired", displayStatus: "expired", chainTaskOpen: true, chainTaskNote: true }), "expired", open, [])).toBe("orphan");
  });

  it("any other ended task with an open chain task gets the normal Close card", () => {
    expect(chainTaskCard(task({ status: "failed", displayStatus: "failed" }), "failed", open, [])).toBe("close-ended");
    // A failed task never carries the orphan wording, even with the flag.
    expect(chainTaskCard(task({ status: "failed", displayStatus: "failed", chainTaskNote: true }), "failed", open, [])).toBe("close-ended");
    expect(chainTaskCard(task({ status: "succeeded", displayStatus: "succeeded" }), "succeeded", open, [])).toBe("close-succeeded");
  });

  it("the chain read wins: closed or revoked hides every Close affordance; unknown uses the API flag", () => {
    expect(chainTaskCard(task({ chainTaskOpen: true, chainTaskNote: true }), "cancelled", { status: "closed" }, items)).toBeNull();
    expect(chainTaskCard(task({ chainTaskOpen: true }), "cancelled", { status: "revoked" }, [])).toBeNull();
    expect(chainTaskCard(task({ chainTaskOpen: true }), "cancelled", undefined, [])).toBe("close-ended"); // not read yet
    expect(chainTaskCard(task({ chainTaskOpen: false }), "cancelled", undefined, [])).toBeNull();
    expect(chainTaskCard(task({ chainTaskOpen: true }), "cancelled", null, [])).toBeNull(); // read: not indexed
  });

  it("nothing for a live task or one with no vault task", () => {
    expect(chainTaskCard(task({ status: "running", displayStatus: "running" }), "running", open, [])).toBeNull();
    expect(chainTaskCard(task({ taskId: null, chainTaskOpen: true }), "cancelled", open, [])).toBeNull();
  });

  it("chainTaskNote is parsed only as a boolean", () => {
    expect(task({ chainTaskNote: true }).chainTaskNote).toBe(true);
    expect(task({ chainTaskNote: "yes" }).chainTaskNote).toBeUndefined();
    expect(task({}).chainTaskNote).toBeUndefined();
  });
});

describe("reveal the result when the run finishes under the user's eyes", () => {
  it("only on the live → succeeded transition, and only when the user was following the tail", async () => {
    const { revealResult } = await import("./taskCards");
    expect(revealResult({ prev: "running", status: "succeeded", followingTail: true })).toBe(true);
    expect(revealResult({ prev: "waiting_approval", status: "succeeded", followingTail: true })).toBe(true);
    expect(revealResult({ prev: "running", status: "succeeded", followingTail: false })).toBe(false); // scrolled away
    expect(revealResult({ prev: "succeeded", status: "succeeded", followingTail: true })).toBe(false); // opened finished
    expect(revealResult({ prev: null, status: "succeeded", followingTail: true })).toBe(false);
    expect(revealResult({ prev: "running", status: "failed", followingTail: true })).toBe(false);
  });
});
