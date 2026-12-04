import { describe, expect, it, vi } from "vitest";
import { checkVaultAddress, createVaultChecker, type VaultReader } from "./vaultCheck";

const OWNER = "0x70997970C51812dc3A010C7d01b50e0d17dc79C8";
const VAULT = "0xF65024FD739D4e65281420964c21ac7a8fEE8867";
const OTHER = "0x00000000000000000000000000000000000000B0";
const FACTORY = "0x8ce361602B935680E8DeC218b820ff5056BeB7af";
const reader = (impl: VaultReader["vaultOf"]): VaultReader => ({ vaultOf: vi.fn(impl) });

describe("checkVaultAddress", () => {
  it("match (case-insensitive)", async () => {
    expect(await checkVaultAddress(OWNER, VAULT.toLowerCase(), FACTORY, reader(async () => VAULT))).toBe("match");
  });
  it("mismatch: the backend's vault is not the factory's", async () => {
    expect(await checkVaultAddress(OWNER, VAULT, FACTORY, reader(async () => OTHER))).toBe("mismatch");
  });
  it("unreachable RPC or no factory: unverified, never blocking", async () => {
    expect(await checkVaultAddress(OWNER, VAULT, FACTORY, reader(async () => Promise.reject(new Error("fetch failed"))))).toBe("unverified");
    expect(await checkVaultAddress(OWNER, VAULT, undefined, reader(async () => VAULT))).toBe("unverified");
  });
});

describe("createVaultChecker", () => {
  it("caches a match for the session; re-checks after unverified", async () => {
    let up = false;
    const r = reader(async () => {
      if (!up) throw new Error("down");
      return VAULT;
    });
    const check = createVaultChecker(r, FACTORY);
    expect(await check(OWNER, VAULT)).toBe("unverified");
    up = true;
    expect(await check(OWNER, VAULT)).toBe("match");
    expect(await check(OWNER, VAULT)).toBe("match");
    expect(r.vaultOf).toHaveBeenCalledTimes(2);
  });
});
