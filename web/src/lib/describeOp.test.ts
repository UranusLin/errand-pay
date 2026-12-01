import { describe, expect, it } from "vitest";
import { describeOp } from "./describeOp";
import type { DecodedOp } from "./verifyPrepared";

const A = "0x3C44CdDdB6a900fa2b585dd299e03d12FA4293BC" as const;
const H = `0x${"ab".repeat(32)}` as const;
const ctx = { deadline: 1_000_600n, now: 1_000_000 };
const tail = " Expires in 10 min. This sends nothing from your wallet.";

describe("describeOp", () => {
  const cases: [DecodedOp, string][] = [
    [
      { op: "setRules", dailyLimit: 50_000_000n, autoApproveThreshold: 5_500_000n, paused: false },
      "You are signing: set rules: daily limit 50.00 tUSD8, auto-approve up to 5.50 tUSD8, not paused.",
    ],
    [{ op: "setPayee", payee: A, allowed: true }, "You are signing: allow payee 0x3C44…93BC."],
    [{ op: "setPayee", payee: A, allowed: false }, "You are signing: remove payee 0x3C44…93BC."],
    [{ op: "setPaused", paused: true }, "You are signing: pause the vault (all payments stop)."],
    [{ op: "setPaused", paused: false }, "You are signing: resume the vault."],
    [{ op: "withdraw", to: A, amount: 1_234_560_000n }, "You are signing: withdraw 1,234.56 tUSD8 to 0x3C44…93BC."],
    [{ op: "revokeTask", taskId: H }, "You are signing: revoke task 0xababab…abab."],
    [{ op: "closeTask", taskId: H }, "You are signing: close task 0xababab…abab."],
    [{ op: "requestCloseChannel", channelId: H }, "You are signing: close payment channel 0xababab…abab."],
    [{ op: "approve", id: 7n }, "You are signing: approve payment request #7."],
    [{ op: "reject", id: 7n }, "You are signing: reject payment request #7."],
    [{ op: "confirmOrder", orderKey: H }, "You are signing: confirm delivery of order 0xababab…abab."],
    [{ op: "disputeOrder", orderKey: H }, "You are signing: dispute order 0xababab…abab."],
  ];
  it.each(cases.map(([d, want], i) => ({ name: `${i} ${d.op}`, d, want })))("$name", ({ d, want }) => {
    expect(describeOp(d, ctx)).toBe(want + tail);
  });

  const task: DecodedOp = {
    op: "createTask",
    taskId: H,
    sessionKey: A,
    budget: 2_680_000n,
    hotAllowance: 500_000n,
    expiry: 1_893_456_000n,
    merchants: [A],
    maxPerPurchase: 1_000_000n,
    constraintsHash: H,
  };

  it("createTask leads with the budget, USD from context, tUSD8 from calldata", () => {
    expect(describeOp(task, { ...ctx, usdBudget: "268.00", rate: "0.01" })).toBe(
      "You are authorising up to $268.00 (= 2.68 tUSD8) for this task: hot allowance 0.50 tUSD8, at most 1.00 tUSD8 per purchase, 1 merchant, until 2030-01-01 00:00 UTC, session key 0x3C44…93BC." +
        tail,
    );
  });

  it("createTask without USD context", () => {
    expect(describeOp(task, ctx)).toMatch(/^You are authorising up to 2\.68 tUSD8 for this task: /);
  });

  it("names merchants when labels are given; omits expiry without a deadline", () => {
    expect(describeOp({ op: "setPayee", payee: A, allowed: true }, { names: { [A.toLowerCase()]: "Aevum Air" } })).toBe(
      "You are signing: allow payee Aevum Air (0x3C44…93BC). This sends nothing from your wallet.",
    );
  });
});
