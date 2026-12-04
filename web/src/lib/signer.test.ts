import { describe, expect, it } from "vitest";
import { problemMessage } from "./api";
import { signerMismatch } from "./signer";

const A = "0x70997970C51812dc3A010C7d01b50e0d17dc79C8";
const B = "0x3C44CdDdB6a900fa2b585dd299e03d12FA4293BC";

describe("signerMismatch", () => {
  it("matches case-insensitively", () => expect(signerMismatch(A.toLowerCase(), A)).toBeNull());
  it("unknown owner or no wallet: let the backend decide", () => {
    expect(signerMismatch(A, null)).toBeNull();
    expect(signerMismatch(undefined, A)).toBeNull();
  });
  it("explains a different account", () =>
    expect(signerMismatch(B, A)).toBe(
      "Your wallet is on account 0x3C44…93BC; you signed in as 0x7099…79C8. Switch account in your wallet or sign out.",
    ));
  it("ErrBadSigner from the backend gets friendly copy", () =>
    expect(problemMessage({ type: "urn:errand:problem:bad-signer", title: "ErrBadSigner", status: 403, detail: "x" })).toBe(
      "That signature isn't from the account you signed in with. Switch account in your wallet, or sign out and sign in again.",
    ));
});
