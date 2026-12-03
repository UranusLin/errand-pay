import { describe, expect, it } from "vitest";
import { fundingWarnings } from "./funding";

const vault = (balance: string, remainingToday: string) => ({ balance, remainingToday });

describe("under-funded vault warnings before signing a task (W4)", () => {
  it("balance below the budget → a balance warning naming both amounts", () => {
    expect(fundingWarnings(vault("1000000", "50000000"), 3_000_000n)).toEqual({
      balance: "Your vault holds 1.00 tUSD8; this task could spend up to 3.00 tUSD8.",
    });
    expect(fundingWarnings(vault("0", "50000000"), 3_000_000n).balance).toBe("Your vault holds 0.00 tUSD8; this task could spend up to 3.00 tUSD8.");
  });

  it("daily allowance below the budget → a daily-limit warning", () => {
    expect(fundingWarnings(vault("9000000", "2000000"), 3_000_000n)).toEqual({
      daily: "Your daily limit has 2.00 tUSD8 left today; this task could spend up to 3.00 tUSD8. The vault refuses payments past it until the 24-hour window resets.",
    });
  });

  it("exactly enough, or more, warns about nothing; both short warns about both", () => {
    expect(fundingWarnings(vault("3000000", "3000000"), 3_000_000n)).toEqual({});
    expect(fundingWarnings(vault("9000000", "9000000"), 3_000_000n)).toEqual({});
    const both = fundingWarnings(vault("0", "0"), 1n);
    expect(Object.keys(both).sort()).toEqual(["balance", "daily"]);
  });

  it("unreadable numbers or no budget yet → no claim", () => {
    expect(fundingWarnings(vault("x", "9000000"), 3_000_000n)).toEqual({});
    expect(fundingWarnings(vault("1", "x1"), 3_000_000n)).toEqual({ balance: "Your vault holds 0.000001 tUSD8; this task could spend up to 3.00 tUSD8." });
    expect(fundingWarnings(vault("0", "0"), null)).toEqual({});
    expect(fundingWarnings(vault("0", "0"), 0n)).toEqual({});
  });
});
