import { describe, expect, it } from "vitest";
import {
  AmountError,
  formatDual,
  formatToken,
  formatUnits,
  parseUnits,
  tryParseUnits,
  MAX_UINT128,
} from "./amount";

describe("parseUnits", () => {
  it.each([
    ["0", 0n],
    ["1", 1_000_000n],
    ["1.5", 1_500_000n],
    ["0.000001", 1n],
    ["12.345678", 12_345_678n],
    ["007.10", 7_100_000n],
    ["5.", null],
    // 39-digit whole part: exact, no float rounding.
    ["123456789012345678901234567890123", 123456789012345678901234567890123000000n],
  ])("parses %s", (input, want) => {
    if (want === null) {
      expect(() => parseUnits(input)).toThrow(AmountError);
    } else {
      expect(parseUnits(input)).toBe(want);
    }
  });

  it.each(["1e3", "-1", "+1", "1.0000001", "", " ", " 1", "1 ", "1,000", ".5", "0x10", "1..2", "NaN", "Infinity", "١"])(
    "rejects %j",
    (input) => {
      expect(() => parseUnits(input)).toThrow(AmountError);
      expect(tryParseUnits(input).ok).toBe(false);
    },
  );

  it("rejects values above uint128", () => {
    expect(() => parseUnits("340282366920938463463374607431768.211456")).toThrow(/too large/);
    expect(parseUnits("340282366920938463463374607431768.211455")).toBe(2n ** 128n - 1n);
  });

  it("supports other decimals", () => {
    expect(parseUnits("1.5", 18)).toBe(1_500_000_000_000_000_000n);
    expect(parseUnits("7", 0)).toBe(7n);
    expect(() => parseUnits("7.1", 0)).toThrow(AmountError);
  });

  it("tryParseUnits explains the problem", () => {
    const r = tryParseUnits("1.0000001");
    expect(r).toEqual({ ok: false, error: "Use at most 6 decimal places." });
    expect(tryParseUnits("")).toEqual({ ok: false, error: "Enter an amount." });
    expect(tryParseUnits("2.5")).toEqual({ ok: true, value: 2_500_000n });
  });
});

describe("formatUnits", () => {
  it.each([
    ["0", "0.00"],
    ["1", "0.000001"],
    ["10", "0.00001"],
    ["2680000", "2.68"],
    ["12345678", "12.345678"],
    ["5000000", "5.00"],
    ["5100000", "5.10"],
    ["123456789012345678901234567890123000000", "123456789012345678901234567890123.00"],
  ])("formats %s", (base, want) => {
    expect(formatUnits(base)).toBe(want);
    expect(formatUnits(BigInt(base))).toBe(want);
  });

  it("groups thousands when asked", () => {
    expect(formatUnits("1234567890000", { group: true })).toBe("1,234,567.89");
    expect(formatUnits("999000000", { group: true })).toBe("999.00");
  });

  it("rejects non-decimal input", () => {
    expect(() => formatUnits("1.5")).toThrow(AmountError);
    expect(() => formatUnits("-1")).toThrow(AmountError);
    expect(() => formatUnits(-1n)).toThrow(AmountError);
  });

  it("round-trips with parseUnits", () => {
    for (const s of ["0.000001", "1.00", "12.345678", "1000000.10"]) {
      expect(parseUnits(formatUnits(parseUnits(s)))).toBe(parseUnits(s));
    }
  });

  it("formatToken appends the unit", () => {
    expect(formatToken("2680000")).toBe("2.68 tUSD8");
    expect(formatToken("1000000000")).toBe("1,000.00 tUSD8");
  });
});

describe("formatDual (mirrors core/commerce TestFormatDual)", () => {
  it.each([
    ["268.00", "2680000", "0.01", "$268.00 → 2.68 tUSD8 (demo rate 1:100)"],
    ["1268.00", "12680000", "0.01", "$1,268.00 → 12.68 tUSD8 (demo rate 1:100)"],
    ["1234567.89", "12345678900", "0.01", "$1,234,567.89 → 12345.6789 tUSD8 (demo rate 1:100)"],
    ["0.01", "100", "0.01", "$0.01 → 0.0001 tUSD8 (demo rate 1:100)"],
    ["0.00", "0", "0.01", "$0.00 → 0.00 tUSD8 (demo rate 1:100)"],
    ["1.23", "12345678", "0.01", "$1.23 → 12.345678 tUSD8 (demo rate 1:100)"],
    ["5.00", "5000000", "1", "$5.00 → 5.00 tUSD8 (demo rate 1:1)"],
    ["5.00", "50000", "0.01", "$5.00 → 0.05 tUSD8 (demo rate 1:100)"],
    ["5.00", "1666650", "0.333333", "$5.00 → 1.66665 tUSD8 (demo rate 0.333333)"],
    ["5.00", "10000000", "2", "$5.00 → 10.00 tUSD8 (demo rate 2)"],
    ["999.00", "1000000", "0.001001", "$999.00 → 1.00 tUSD8 (demo rate 0.001001)"],
  ])("%s at %s", (usd, base, rate, want) => {
    expect(formatDual(usd, base, rate)).toBe(want);
  });
});

describe("usdToBase (mirrors core/commerce TestToBaseUnits_table)", async () => {
  const { usdToBase } = await import("./amount");
  it.each([
    ["268.00", "0.01", 2680000n],
    ["0.01", "0.01", 100n],
    ["0.00", "0.01", 0n],
    ["1", "1", 1000000n],
    ["1.5", "2", 3000000n],
    ["0.01", "0.000001", 0n],
    ["0.50", "0.000001", 1n],
    ["0.49", "0.000001", 0n],
    ["1.51", "0.000001", 2n],
    ["1.50", "0.000001", 2n],
    ["1.49", "0.000001", 1n],
    ["0.05", "0.00001", 1n],
    ["0.04", "0.00001", 0n],
    ["1234567.89", "0.01", 12345678900n],
  ])("$%s at %s", (usd, rate, want) => {
    expect(usdToBase(usd, rate)).toBe(want);
  });
  it.each([["0.005", "0.01"], ["-1.00", "0.01"], ["1e2", "0.01"], [" 1.00", "0.01"], ["1.00", "0"], ["1.00", "0.0000001"]])(
    "rejects $%s at %s",
    (usd, rate) => {
      expect(() => usdToBase(usd, rate)).toThrow(AmountError);
    },
  );
  it("rejects overflow like the backend", () => {
    expect(usdToBase("340282366920938463463374607431768.21", "1") <= MAX_UINT128).toBe(true);
    expect(() => usdToBase("340282366920938463463374607431768.22", "1")).toThrow(/too large/);
  });
});

describe("baseToUsd / formatDualFromBase / canonicalUsd", () => {
  it("converts base units back to USD at the demo rate, half up", async () => {
    const { baseToUsd, formatDualFromBase, canonicalUsd } = await import("./amount");
    expect(baseToUsd("1050000", "0.01")).toBe("105.00");
    expect(baseToUsd("3000000", "0.01")).toBe("300.00");
    expect(baseToUsd("1", "0.01")).toBe("0.00");
    expect(baseToUsd("5000", "0.01")).toBe("0.50");
    expect(baseToUsd("5", "0.01")).toBe("0.00");
    expect(baseToUsd("50", "0.01")).toBe("0.01"); // 0.005 → 0.01
    expect(baseToUsd("10", "0")).toBeNull();
    expect(baseToUsd("x", "0.01")).toBeNull();
    expect(formatDualFromBase("1050000", "0.01")).toBe("$105.00 → 1.05 tUSD8 (demo rate 1:100)");
    expect(formatDualFromBase("1050000", null)).toBe("1.05 tUSD8");
    expect(canonicalUsd("300")).toBe("300.00");
    expect(canonicalUsd("12.5")).toBe("12.50");
    expect(canonicalUsd("0300.1")).toBe("300.10");
  });
});

describe("rate line and approximate USD (W10, W12)", () => {
  it("states the rate one way", async () => {
    const { rateLine } = await import("./amount");
    expect(rateLine("0.01")).toBe("1 USD = 0.01 tUSD8 (demo rate 1:100)");
    expect(rateLine("1")).toBe("1 USD = 1.00 tUSD8 (demo rate 1:1)");
    expect(rateLine("0.03")).toBe("1 USD = 0.03 tUSD8 (demo rate 0.03)");
  });

  it("≈ $X next to a tUSD8 figure at the demo rate, or nothing without a usable rate", async () => {
    const { approxUsd } = await import("./amount");
    expect(approxUsd("50000000", "0.01")).toBe("≈ $5,000.00");
    expect(approxUsd(5_500_000n, "0.01")).toBe("≈ $550.00");
    expect(approxUsd("0", "0.01")).toBe("≈ $0.00");
    expect(approxUsd("1", null)).toBeNull();
    expect(approxUsd("1", "0")).toBeNull();
    expect(approxUsd("x", "0.01")).toBeNull();
  });
});
