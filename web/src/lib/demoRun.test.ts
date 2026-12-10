import { describe, expect, it } from "vitest";
import { getAddress } from "viem";
import { formatToken } from "./amount";
import { TX_HASH_RE } from "./chain";
import { allDemoHashes, DEMO_CASES, DEMO_RUN, DEMO_STEPS, DEMO_TRAIL } from "./demoRun";
import { buildTimeline, initialTimeline, parseStep, timelineReducer, type RawStep } from "./timeline";

describe("demo run data", () => {
  it("has 12 well-formed, distinct transaction hashes", () => {
    const hashes = allDemoHashes();
    expect(hashes).toHaveLength(12);
    for (const h of hashes) expect(h).toMatch(TX_HASH_RE);
    expect(new Set(hashes.map((h) => h.toLowerCase())).size).toBe(hashes.length);
    expect(DEMO_TRAIL).toHaveLength(5);
    expect(DEMO_CASES).toHaveLength(3);
  });

  it("uses checksummed addresses", () => {
    expect(getAddress(DEMO_RUN.vault)).toBe(DEMO_RUN.vault);
    expect(getAddress(DEMO_RUN.merchant.address)).toBe(DEMO_RUN.merchant.address);
  });

  it("states the limits in tUSD8", () => {
    expect(formatToken(DEMO_RUN.limits.dailyLimit)).toMatch(/^10(\.0+)? tUSD8$/);
    expect(formatToken(DEMO_RUN.paid)).toBe("1.0261 tUSD8");
  });
});

describe("demo run steps", () => {
  const parsed = DEMO_STEPS.map(parseStep);

  it("has 20 steps that all parse, in seq order", () => {
    expect(DEMO_STEPS).toHaveLength(20);
    expect(parsed.every((s) => s !== null)).toBe(true);
    expect(parsed.map((s) => s!.seq)).toEqual(Array.from({ length: 20 }, (_, i) => i + 1));
  });

  it("projects to a paid payment and a succeeded run", () => {
    const state = timelineReducer(initialTimeline, { type: "steps", items: parsed as RawStep[] });
    expect(state.steps).toHaveLength(20);
    const items = buildTimeline(state.steps);
    const paid = items.find((i) => i.type === "payment" && i.look === "paid");
    expect(paid).toBeDefined();
    // The recorded payment is the escrow payment in the on-chain trail.
    expect(paid?.type === "payment" ? paid.txHash : null).toBe(DEMO_TRAIL[1]!.hash);
    expect(paid?.type === "payment" ? paid.merchantAddress?.toLowerCase() : null).toBe(DEMO_RUN.merchant.address.toLowerCase());
    expect(paid?.type === "payment" ? paid.amountBaseUnits : null).toBe(DEMO_RUN.paid.toString());
    const lines = items.flatMap((i) => (i.type === "status" ? i.lines : []));
    expect(lines.some((l) => l.event === "succeeded" && l.tone === "ok")).toBe(true);
    const order = items.find((i) => i.type === "tool" && i.view.tool === "order_status");
    expect(order?.type === "tool" && order.view.tool === "order_status" ? order.view.bookingReference : null).toBe(DEMO_RUN.bookingReference);
  });
});
