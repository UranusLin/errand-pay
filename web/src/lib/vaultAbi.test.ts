import { readFileSync } from "node:fs";
import path from "node:path";
import { toFunctionSelector } from "viem";
import { describe, expect, it } from "vitest";
import { OWNER_OP_NAMES, VAULT_OWNER_ABI } from "./vaultAbi";

// Selectors from the compiled AgentVault artifact (forge methodIdentifiers), independent of viem.
const ARTIFACT_SELECTORS: Record<string, string> = {
  setRules: "0x65be2e5f",
  setPayee: "0x34764f3d",
  setPaused: "0x16c38b3c",
  withdraw: "0x08fab167",
  createTask: "0xd96f4f93",
  revokeTask: "0xb6145185",
  closeTask: "0xe853202f",
  requestCloseChannel: "0x89ff9d78",
  approve: "0xb759f954",
  reject: "0xb8adaa11",
  confirmOrder: "0x50d18b70",
  disputeOrder: "0x3e4e3792",
};

describe("VAULT_OWNER_ABI", () => {
  it("selectors match the compiled contract", () => {
    for (const f of VAULT_OWNER_ABI) expect(toFunctionSelector(f), f.name).toBe(ARTIFACT_SELECTORS[f.name]);
  });

  it("covers exactly the owner ops allow-listed in docs/api.md", () => {
    const api = readFileSync(path.join(import.meta.dirname, "..", "..", "..", "docs", "api.md"), "utf8");
    const table = api.slice(api.indexOf("`params` per op"), api.indexOf("An unknown `op`"));
    const documented = [...table.matchAll(/^\| `(\w+)` \|/gm)].map((m) => m[1]).sort();
    expect(documented).toEqual([...OWNER_OP_NAMES].sort());
    expect(VAULT_OWNER_ABI.map((f) => f.name).sort()).toEqual([...OWNER_OP_NAMES].sort());
  });
});
