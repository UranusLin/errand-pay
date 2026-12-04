import { describe, expect, it } from "vitest";
import { createApprovalTxStore, paidTxLinks } from "./approvalTxs";

const H1 = `0x${"7a".repeat(32)}`;
const H2 = `0x${"9f".repeat(32)}`;
const T = `0x${"11".repeat(32)}`;

describe("paid row tx links (approval path)", () => {
  it("auto-approved: the payment tx is the one that moved the money", () => {
    expect(paidTxLinks({ txHash: H1, history: ["submitting", "submitted", "paid"] }, null)).toEqual([{ label: "Payment tx", hash: H1 }]);
  });
  it("approval path: the step's tx is the request; the owner's approve tx moved the money when known", () => {
    const p = { txHash: H1, history: ["submitting", "submitted", "needs_approval", "paid"] };
    expect(paidTxLinks(p, null)).toEqual([{ label: "Approval request tx", hash: H1 }]);
    expect(paidTxLinks(p, H2)).toEqual([
      { label: "Approval tx (moved the money)", hash: H2 },
      { label: "Approval request tx", hash: H1 },
    ]);
    expect(paidTxLinks({ txHash: null, history: p.history }, null)).toEqual([]);
    expect(paidTxLinks({ txHash: null, history: p.history }, "0xnope")).toEqual([]);
  });
  it("the store keeps this session's approve tx per task and approval id", () => {
    const s = createApprovalTxStore();
    let n = 0;
    s.subscribe(() => n++);
    s.record(T.toUpperCase().replace("0X", "0x"), "1", H2);
    expect(s.get(T, "1")).toBe(H2);
    expect(s.get(T, "2")).toBeNull();
    s.record(T, "1", "not a hash");
    expect(s.get(T, "1")).toBe(H2);
    expect(n).toBe(1);
  });
});
