import { describe, expect, it } from "vitest";
import golden from "./__fixtures__/prepare-setPaused.json";
import { FIXTURE_NOW_S as NOW, FIXTURE_VAULT as VAULT, calldata, preparedFor } from "./__fixtures__/prepared";
import { isVerified, verifyPrepared } from "./verifyPrepared";

const PAYEE = "0x3C44CdDdB6a900fa2b585dd299e03d12FA4293BC";
const TASK = `0x${"ab".repeat(32)}`;
const HASH = `0x${"cd".repeat(32)}`;
const rulesData = calldata("setRules", [{ dailyLimit: 50_000_000n, autoApproveThreshold: 5_500_000n, paused: false }]);
const rulesReq = { op: "setRules", params: { dailyLimit: "50000000", autoApproveThreshold: "5500000", paused: false } };

const reason = (r: ReturnType<typeof verifyPrepared>) => (r.ok ? "ok" : r.reason);

describe("verifyPrepared", () => {
  it("accepts the golden backend response verbatim", () => {
    const r = verifyPrepared({ op: "setPaused", params: { paused: true } }, golden.response, VAULT, NOW);
    expect(r).toMatchObject({ ok: true, verified: { decoded: { op: "setPaused", paused: true }, deadline: 2000000000n } });
    expect(r.ok && isVerified(r.verified)).toBe(true);
  });

  it("accepts every op the dashboard and the next task send", () => {
    const cases: [string, readonly unknown[], Record<string, unknown>][] = [
      ["setRules", [{ dailyLimit: 50_000_000n, autoApproveThreshold: 5_500_000n, paused: false }], rulesReq.params],
      ["setPayee", [PAYEE, true], { payee: PAYEE.toLowerCase(), allowed: true }],
      ["setPaused", [false], { paused: false }],
      ["withdraw", [PAYEE, 7n], { to: PAYEE, amount: "7" }],
      [
        "createTask",
        [{ taskId: TASK, sessionKey: PAYEE, budget: 268_000_000n, hotAllowance: 10n, expiry: 1_999_999_999n, merchants: [PAYEE], maxPerPurchase: 5n, constraintsHash: HASH }],
        { taskId: TASK, sessionKey: PAYEE, budget: "268000000", hotAllowance: "10", expiry: "1999999999", merchants: [PAYEE.toLowerCase()], maxPerPurchase: "5", constraintsHash: HASH },
      ],
      ["revokeTask", [TASK], { taskId: TASK }],
      ["closeTask", [TASK], { taskId: TASK.toUpperCase().replace("0X", "0x") }],
      ["requestCloseChannel", [HASH], { channelId: HASH }],
      ["approve", [12n], { id: "12" }],
      ["reject", [12n], { id: "12" }],
      ["confirmOrder", [HASH], { orderKey: HASH }],
      ["disputeOrder", [HASH], { orderKey: HASH }],
    ];
    for (const [op, args, params] of cases) {
      expect(reason(verifyPrepared({ op, params }, preparedFor(calldata(op, args)), VAULT, NOW)), op).toBe("ok");
    }
  });

  it("wrong function", () => {
    expect(reason(verifyPrepared({ op: "setPaused", params: { paused: false } }, preparedFor(rulesData), VAULT, NOW))).toBe(
      "calldata calls setRules, not setPaused",
    );
  });

  it("wrong amount", () => {
    const req = { op: "setRules", params: { ...rulesReq.params, dailyLimit: "50000001" } };
    expect(reason(verifyPrepared(req, preparedFor(rulesData), VAULT, NOW))).toBe("dailyLimit differs from the request");
  });

  it("wrong address", () => {
    const data = calldata("setPayee", [PAYEE, true]);
    const req = { op: "setPayee", params: { payee: "0x70997970C51812dc3A010C7d01b50e0d17dc79C8", allowed: true } };
    expect(reason(verifyPrepared(req, preparedFor(data), VAULT, NOW))).toBe("payee differs from the request");
  });

  it("wrong merchant list", () => {
    const t = { taskId: TASK, sessionKey: PAYEE, budget: 1n, hotAllowance: 0n, expiry: 1n, merchants: [PAYEE], maxPerPurchase: 1n, constraintsHash: HASH };
    const params = { taskId: TASK, sessionKey: PAYEE, budget: "1", hotAllowance: "0", expiry: "1", merchants: [], maxPerPurchase: "1", constraintsHash: HASH };
    expect(reason(verifyPrepared({ op: "createTask", params }, preparedFor(calldata("createTask", [t])), VAULT, NOW))).toBe(
      "merchants differ from the request",
    );
  });

  it("wrong chain", () => {
    expect(reason(verifyPrepared(rulesReq, preparedFor(rulesData, { chainId: 1 }), VAULT, NOW))).toBe("domain chainId is 1, not 44005");
  });

  it("wrong verifyingContract", () => {
    const p = preparedFor(rulesData, { vault: "0x00000000000000000000000000000000000000B0" });
    expect(reason(verifyPrepared(rulesReq, p, VAULT, NOW))).toBe("verifyingContract is not your vault");
  });

  it("dataHash mismatch", () => {
    const p = preparedFor(rulesData);
    p.typedData.message.dataHash = `0x${"00".repeat(32)}`;
    expect(reason(verifyPrepared(rulesReq, p, VAULT, NOW))).toBe("dataHash does not match the calldata");
  });

  it("nonce / deadline of the message must equal the envelope", () => {
    const p = preparedFor(rulesData);
    p.nonce = "2";
    expect(reason(verifyPrepared(rulesReq, p, VAULT, NOW))).toBe("message nonce differs");
  });

  it("stale deadline and a deadline too far ahead are a clock problem, not a mismatch", () => {
    const r = verifyPrepared(rulesReq, preparedFor(rulesData, { deadline: String(NOW) }), VAULT, NOW);
    expect(r).toEqual({ ok: false, kind: "clock", reason: "deadline has passed" });
    expect(reason(verifyPrepared(rulesReq, preparedFor(rulesData, { deadline: String(NOW) }), VAULT, NOW))).toBe("deadline has passed");
    expect(reason(verifyPrepared(rulesReq, preparedFor(rulesData, { deadline: String(NOW + 3601) }), VAULT, NOW))).toBe(
      "deadline is more than an hour ahead",
    );
  });

  it("altered types, primaryType or domain", () => {
    const p1 = preparedFor(rulesData);
    p1.typedData.types.OwnerOp[2] = { name: "deadline", type: "uint256" };
    expect(reason(verifyPrepared(rulesReq, p1, VAULT, NOW))).toBe("OwnerOp type differs");
    const p2 = preparedFor(rulesData);
    (p2.typedData as { primaryType: string }).primaryType = "Other";
    expect(reason(verifyPrepared(rulesReq, p2, VAULT, NOW))).toBe("primaryType is not OwnerOp");
    const p3 = preparedFor(rulesData);
    p3.typedData.domain.name = "Evil";
    expect(reason(verifyPrepared(rulesReq, p3, VAULT, NOW))).toBe("domain is not AgentVault v1");
  });

  it("calldata that is not an allow-listed owner function", () => {
    const transfer = "0xa9059cbb000000000000000000000000" + PAYEE.slice(2) + "0".repeat(63) + "1";
    expect(reason(verifyPrepared(rulesReq, preparedFor(transfer as `0x${string}`), VAULT, NOW))).toBe(
      "calldata is not an allow-listed vault owner function",
    );
  });
});

describe("verifyPrepared hardening", () => {
  it("rejects trailing bytes after canonical calldata", () => {
    const padded = `${rulesData}00000000` as `0x${string}`;
    expect(reason(verifyPrepared(rulesReq, preparedFor(padded), VAULT, NOW))).toBe("calldata is not canonically encoded");
  });

  it("a hand-made object is never 'verified'", () => {
    expect(isVerified({ decoded: {}, typed: {}, deadline: 1n })).toBe(false);
    expect(isVerified(null)).toBe(false);
  });

  const task = (budget: bigint, maxPerPurchase: bigint) => ({
    taskId: TASK,
    sessionKey: PAYEE,
    budget,
    hotAllowance: 0n,
    expiry: 1n,
    merchants: [],
    maxPerPurchase,
    constraintsHash: HASH,
  });
  const taskParams = (budget: string, max: string) => ({
    taskId: TASK,
    sessionKey: PAYEE,
    budget,
    hotAllowance: "0",
    expiry: "1",
    merchants: [],
    maxPerPurchase: max,
    constraintsHash: HASH,
  });

  it("USD budget must convert to the decoded tUSD8 budget ($268.00 at 0.01 = 2.68 tUSD8)", () => {
    const data = calldata("createTask", [task(2_680_000n, 100n)]);
    const ok = verifyPrepared(
      { op: "createTask", params: taskParams("2680000", "100"), display: { usdBudget: "268.00", usdMaxPerPurchase: "0.01", rate: "0.01" } },
      preparedFor(data),
      VAULT,
      NOW,
    );
    expect(reason(ok)).toBe("ok");
  });

  it("a wrong USD figure is refused (would print $300.00 (= 2.68 tUSD8))", () => {
    const data = calldata("createTask", [task(2_680_000n, 100n)]);
    const r = verifyPrepared(
      { op: "createTask", params: taskParams("2680000", "100"), display: { usdBudget: "300.00", rate: "0.01" } },
      preparedFor(data),
      VAULT,
      NOW,
    );
    expect(r).toEqual({ ok: false, kind: "mismatch", reason: "the USD budget does not match the tUSD8 budget" });
  });

  it("a wrong USD max per purchase is refused", () => {
    const data = calldata("createTask", [task(2_680_000n, 100n)]);
    expect(
      reason(
        verifyPrepared(
          { op: "createTask", params: taskParams("2680000", "100"), display: { usdMaxPerPurchase: "1.00", rate: "0.01" } },
          preparedFor(data),
          VAULT,
          NOW,
        ),
      ),
    ).toBe("the USD max per purchase does not match the tUSD8 amount");
  });

  it("a USD figure without a rate cannot be verified", () => {
    const data = calldata("createTask", [task(2_680_000n, 100n)]);
    expect(
      reason(verifyPrepared({ op: "createTask", params: taskParams("2680000", "100"), display: { usdBudget: "268.00" } }, preparedFor(data), VAULT, NOW)),
    ).toBe("a USD budget was given without a rate");
  });
});

describe("verified payload is immutable", () => {
  it("domain, types and message are deep-frozen (mutation throws in strict mode)", () => {
    const r = verifyPrepared({ op: "setPaused", params: { paused: true } }, golden.response, VAULT, NOW);
    if (!r.ok) throw new Error("expected ok");
    const t = r.verified.typed as unknown as { domain: Record<string, unknown>; types: Record<string, { type: string }[]>; message: Record<string, unknown> };
    expect(() => {
      t.domain.verifyingContract = "0x0000000000000000000000000000000000000bad";
    }).toThrow(TypeError);
    expect(() => {
      t.message.dataHash = "0x00";
    }).toThrow(TypeError);
    expect(() => {
      t.types.OwnerOp![0]!.type = "uint8";
    }).toThrow(TypeError);
    expect(() => {
      (r.verified as unknown as { decoded: { paused: boolean } }).decoded.paused = false;
    }).toThrow(TypeError);
    // The golden input itself was copied, not frozen.
    expect(Object.isFrozen(golden.response.typedData.domain)).toBe(false);
  });
});
