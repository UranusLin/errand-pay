import { describe, expect, it } from "vitest";
import { checkAddress, checkRules } from "./rules";

describe("checkRules", () => {
  it("accepts threshold ≤ limit", () => {
    expect(checkRules({ dailyLimit: "50", autoApproveThreshold: "5.5" })).toEqual({
      ok: true,
      dailyLimit: 50_000_000n,
      autoApproveThreshold: 5_500_000n,
    });
    expect(checkRules({ dailyLimit: "5", autoApproveThreshold: "5" }).ok).toBe(true);
  });
  it("rejects threshold above limit (ThresholdAboveLimit)", () => {
    expect(checkRules({ dailyLimit: "5", autoApproveThreshold: "5.000001" })).toEqual({
      ok: false,
      errors: { autoApproveThreshold: "Must not be above the daily limit." },
    });
  });
  it("reports both malformed fields", () => {
    const r = checkRules({ dailyLimit: "1e3", autoApproveThreshold: "-1" });
    expect(r.ok).toBe(false);
    if (!r.ok) expect(Object.keys(r.errors).sort()).toEqual(["autoApproveThreshold", "dailyLimit"]);
  });
});

describe("checkAddress", () => {
  const good = "0x70997970C51812dc3A010C7d01b50e0d17dc79C8";
  it("accepts a checksummed address", () => expect(checkAddress(good)).toEqual({ ok: true, address: good }));
  it("accepts and checksums lowercase", () => expect(checkAddress(good.toLowerCase())).toEqual({ ok: true, address: good }));
  it("trims surrounding spaces", () => expect(checkAddress(`  ${good} `).ok).toBe(true));
  it("rejects a bad checksum", () =>
    expect(checkAddress("0x70997970c51812dc3A010C7d01b50e0d17dc79C8")).toEqual({
      ok: false,
      error: "The checksum doesn't match. Check for a typo.",
    }));
  it.each(["", "0x123", "70997970C51812dc3A010C7d01b50e0d17dc79C8", "0x0000000000000000000000000000000000000000"])(
    "rejects %j",
    (v) => expect(checkAddress(v).ok).toBe(false),
  );
});
