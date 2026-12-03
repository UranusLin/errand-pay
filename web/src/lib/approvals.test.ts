import { describe, expect, it } from "vitest";
import { HOLD_MS, NOTICE_COPY } from "./formSync";
import { age, approvalSubject, cardDisabled, cardReducer, initialCard, isPastTtl, parseApprovals, type CardState } from "./approvals";
import { describeOp } from "./describeOp";

const M = "0x90F79bf6EB2c4f870365E785982E1f101E93b906";
const T = `0x${"11".repeat(32)}`;

describe("approval card state machine", () => {
  const run = (...as: Parameters<typeof cardReducer>[1][]) => as.reduce<CardState>(cardReducer, initialCard);

  it("click → disabled until the op is terminal; a second click while busy is ignored", () => {
    const s = run({ type: "click", op: "approve" });
    expect(s).toEqual({ phase: "running", op: "approve" });
    expect(cardDisabled(s)).toBe(true);
    expect(cardReducer(s, { type: "click", op: "reject" })).toBe(s);
  });

  it("mined → held (still disabled) until the indexed read drops it; never optimistic", () => {
    const held = run({ type: "click", op: "approve" }, { type: "settled", outcome: "mined-not-indexed", now: 1000 });
    expect(held).toEqual({ phase: "held", op: "approve", since: 1000 });
    expect(cardDisabled(held)).toBe(true);
    expect(cardReducer(held, { type: "server", stillPending: true })).toBe(held);
    expect(cardReducer(held, { type: "server", stillPending: false })).toEqual({ phase: "gone", op: "approve" });
  });

  it("indexed also waits for the list read to drop it", () => {
    const held = run({ type: "click", op: "reject" }, { type: "settled", outcome: "indexed", now: 5 });
    expect(held.phase).toBe("held");
  });

  it("failed / rejected / error → re-enabled with the error", () => {
    for (const outcome of ["failed", "rejected", "error"] as const) {
      const s = run({ type: "click", op: "approve" }, { type: "settled", outcome, message: "nope", now: 0 });
      expect(s).toEqual({ phase: "idle", error: "nope", notice: null });
      expect(cardDisabled(s)).toBe(false);
    }
  });

  it("an aborted run returns to idle silently", () => {
    expect(run({ type: "click", op: "approve" }, { type: "settled", outcome: "idle", now: 0 })).toEqual(initialCard);
  });

  it("the hold ends after HOLD_MS with the indexer notice and the card is usable again", () => {
    const held = run({ type: "click", op: "approve" }, { type: "settled", outcome: "mined-not-indexed", now: 0 });
    expect(cardReducer(held, { type: "tick", now: HOLD_MS - 1 })).toBe(held);
    expect(cardReducer(held, { type: "tick", now: HOLD_MS })).toEqual({ phase: "idle", error: null, notice: NOTICE_COPY.timeout });
  });

  it("settled without a running op is ignored", () => {
    expect(cardReducer(initialCard, { type: "settled", outcome: "indexed", now: 0 })).toBe(initialCard);
  });
});

describe("approvals data", () => {
  it("parses and drops malformed items", () => {
    const items = parseApprovals({
      items: [
        { id: 1, taskId: T, orderId: T, merchant: M.toLowerCase(), amount: "2680000", status: "pending" },
        { id: -1, taskId: T, merchant: M, amount: "1", status: "pending" },
        { id: 2, taskId: "0x1", merchant: M, amount: "1", status: "pending" },
        { id: 3, taskId: T, merchant: M, amount: "1", status: "weird" },
      ],
    });
    expect(items).toEqual([{ id: "1", taskId: T, orderId: T, merchant: M, amount: "2680000", status: "pending" }]);
  });

  it("24 h TTL and age", () => {
    expect(isPastTtl(1000, (1000 + 86_399) * 1000)).toBe(false);
    expect(isPastTtl(1000, (1000 + 86_400) * 1000)).toBe(true);
    expect(isPastTtl(null, Date.now())).toBe(false);
    expect(age(0, 90_000)).toBe("1 min ago");
    expect(age(0, 7_200_000)).toBe("2 h ago");
  });

  it("the subject shows merchant (full address + name), amount (tUSD8 and USD) and the task prompt, separately from the signed id", () => {
    const [a] = parseApprovals({ items: [{ id: 1, taskId: T, orderId: T, merchant: M, amount: "2680000", status: "pending" }] });
    const subject = approvalSubject(a!, { merchantName: "Aevum Air", rate: "0.01", prompt: "Book an economy flight TPE→NRT on 12/20, budget 300" });
    const s = describeOp({ op: "approve", id: 1n }, { subject });
    expect(s.lines.map((l) => l.label)).toEqual(["Approval ID", "What is signed"]);
    expect(s.subject!.lines).toEqual([
      { label: "Merchant", value: M, kind: "address", note: 'labelled "Aevum Air" by the directory' },
      { label: "Amount", value: "2.68 tUSD8 ($268.00 at the demo rate)", kind: "amount" },
      { label: "Task", value: "Book an economy flight TPE→NRT on 12/20, budget 300", kind: "text" },
    ]);
  });
});
