import { describe, expect, it } from "vitest";
import { hashTypedData, recoverTypedDataAddress } from "viem";
import { privateKeyToAccount } from "viem/accounts";
import golden from "./__fixtures__/prepare-setPaused.json";
import { toViemTypedData } from "./typedData";

describe("toViemTypedData", () => {
  it("golden: viem digest of the prepare response equals the Go/Solidity digest", () => {
    const td = toViemTypedData(golden.response.typedData);
    expect(hashTypedData(td)).toBe(golden.expectedDigest);
  });

  it("removes EIP712Domain and converts integer fields to bigint", () => {
    const td = toViemTypedData(golden.response.typedData);
    expect(Object.keys(td.types)).toEqual(["OwnerOp"]);
    expect(td.message).toEqual({
      dataHash: golden.response.typedData.message.dataHash,
      nonce: 1n,
      deadline: 2000000000n,
    });
    expect(td.domain).toEqual({ ...golden.response.typedData.domain });
  });

  it("does not mutate its input", () => {
    const input = structuredClone(golden.response.typedData);
    toViemTypedData(input);
    expect(input).toEqual(golden.response.typedData);
  });

  it("keeps 256-bit nonces exact", () => {
    const big = "115792089237316195423570985008687907853269984665640564039457584007913129639935";
    const td = toViemTypedData({ ...golden.response.typedData, message: { ...golden.response.typedData.message, nonce: big } });
    expect(td.message.nonce).toBe(2n ** 256n - 1n);
  });

  it("rejects malformed typed data", () => {
    expect(() => toViemTypedData(null)).toThrow();
    expect(() => toViemTypedData({ types: {}, primaryType: "X", domain: {}, message: {} })).toThrow(/primaryType/);
    expect(() =>
      toViemTypedData({ ...golden.response.typedData, message: { ...golden.response.typedData.message, nonce: "1.5" } }),
    ).toThrow(/nonce/);
  });

  it("a signature over the converted data recovers the signer", async () => {
    // anvil dev key #1 (public test key)
    const account = privateKeyToAccount("0x59c6995e998f97a5a0044966f0945389dc9e86dae88c7a8412f4603b6b78690d");
    const td = toViemTypedData(golden.response.typedData);
    const sig = await account.signTypedData(td);
    expect(await recoverTypedDataAddress({ ...td, signature: sig })).toBe(account.address);
  });
});
