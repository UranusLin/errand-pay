import { describe, expect, it } from "vitest";
import { parseSiweMessage } from "viem/siwe";
import { buildSiweMessage } from "./siwe";

describe("buildSiweMessage", () => {
  it("uses the page host/origin, chain 44005 and the server nonce", () => {
    const msg = buildSiweMessage({
      address: "0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266",
      nonce: "3f9c0a8e5d7b4c21a6e8f0d3b5c7a9e1",
      location: { host: "localhost:3100", origin: "http://localhost:3100" },
      issuedAt: new Date("2026-12-02T10:00:00Z"),
    });
    expect(msg.startsWith("localhost:3100 wants you to sign in with your Ethereum account:\n0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266\n")).toBe(true);
    const p = parseSiweMessage(msg);
    expect(p).toMatchObject({
      domain: "localhost:3100",
      uri: "http://localhost:3100",
      chainId: 44005,
      nonce: "3f9c0a8e5d7b4c21a6e8f0d3b5c7a9e1",
      version: "1",
      statement: "Sign in to Errand",
    });
    expect(msg).toContain("Issued At: 2026-12-02T10:00:00.000Z");
  });
});
