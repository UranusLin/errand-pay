import { describe, expect, it } from "vitest";
import { constraintsLine } from "./agent";
import { lookupCopy } from "./copy";
import { escrowLabel, merchantFailureCopy, merchantStatusLabel, parseMerchantOrder } from "./orders";
import { blockedCopy, revertCopy } from "./revertCopy";
import { stepErrorCopy, toolErrorCopy } from "./timeline";

const HOSTILE = ["constructor", "toString", "__proto__", "hasOwnProperty", "valueOf", "isPrototypeOf"];

describe.each(HOSTILE)("copy tables never return Object.prototype members for %s", (key) => {
  it("lookupCopy", () => {
    expect(lookupCopy({ a: "x" }, key, "fallback")).toBe("fallback");
  });
  it("revertCopy / blockedCopy", () => {
    expect(revertCopy(key)).toBe(`The contract rejected it: ${key}`);
    expect(blockedCopy(key)).toBe("The vault's rules refused this payment.");
  });
  it("tool and step errors", () => {
    expect(toolErrorCopy(key)).toBe("The tool call failed.");
    expect(stepErrorCopy(key)).toBe("The agent hit an error.");
  });
  it("orders", () => {
    expect(escrowLabel(key)).toEqual({ label: "Unknown escrow state", tone: "neutral" });
    expect(merchantFailureCopy(key)).toBe("The merchant reported a problem with this order.");
    expect(merchantStatusLabel(key)).toBe("Status unknown");
    const v = parseMerchantOrder({ status: key, failure: key });
    if (v.kind !== "ok") throw new Error();
    expect(typeof v.label).toBe("string");
    expect(typeof v.failure === "string" || v.failure === null).toBe(true);
  });
  it("cabin label", () => {
    expect(constraintsLine({ cabin: key })).toBe(key === "__proto__" ? "__proto__" : key);
  });
});

it("known keys still map", () => {
  expect(revertCopy("NotAllowedPayee")).toMatch(/allowlist/);
  expect(toolErrorCopy("price_changed")).toMatch(/quoted more/);
  expect(escrowLabel("created").label).toBe("Paid into escrow");
  expect(constraintsLine({ cabin: "premium_economy" })).toBe("Premium economy");
});

it("an empty vault: the token's own errors read as our sentence (W19)", () => {
  const empty = "Your vault does not hold enough tUSD8. No money moved.";
  // OpenZeppelin v5 ERC20 custom error (the test token) and the v4 Error(string) reason.
  expect(revertCopy("ERC20InsufficientBalance")).toBe(empty);
  expect(blockedCopy("ERC20InsufficientBalance")).toBe(empty);
  expect(revertCopy("Error", "ERC20: transfer amount exceeds balance")).toBe(empty);
  // Other Error(string) reasons are still shown as the contract's text.
  expect(revertCopy("Error", "ERC20: something else")).toBe("The contract rejected it: ERC20: something else");
});
