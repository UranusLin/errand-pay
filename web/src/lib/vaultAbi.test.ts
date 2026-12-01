import { existsSync, readFileSync } from "node:fs";
import path from "node:path";
import { toFunctionSelector } from "viem";
import { describe, expect, it } from "vitest";
import { OWNER_OP_NAMES, VAULT_OWNER_ABI } from "./vaultAbi";

// Pinned selectors (forge methodIdentifiers at the time of writing), used when the forge output
// is absent (the web CI job does not build contracts).
const PINNED_SELECTORS: Record<string, string> = {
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

const ARTIFACT = path.join(import.meta.dirname, "..", "..", "..", "contracts", "out", "AgentVault.sol", "AgentVault.json");

/** name → selector from the forge artifact when it exists, else the pinned constants. */
function expectedSelectors(): { source: string; selectors: Record<string, string> } {
  if (!existsSync(ARTIFACT)) {
    console.info(`vaultAbi.test: ${ARTIFACT} not found (no forge build); using pinned selectors`);
    return { source: "pinned", selectors: PINNED_SELECTORS };
  }
  const ids = (JSON.parse(readFileSync(ARTIFACT, "utf8")) as { methodIdentifiers: Record<string, string> }).methodIdentifiers;
  const selectors: Record<string, string> = {};
  for (const [sig, sel] of Object.entries(ids)) selectors[sig.slice(0, sig.indexOf("("))] = `0x${sel}`;
  return { source: "artifact", selectors };
}

describe("VAULT_OWNER_ABI", () => {
  it("selectors match the compiled contract (artifact when built, pinned otherwise)", () => {
    const { selectors } = expectedSelectors();
    for (const f of VAULT_OWNER_ABI) expect(toFunctionSelector(f)).toBe(selectors[f.name]);
  });

  it("the pinned constants agree with the artifact when it exists", () => {
    const { source, selectors } = expectedSelectors();
    const want = source === "artifact" ? PINNED_SELECTORS : selectors;
    expect(Object.fromEntries(Object.keys(PINNED_SELECTORS).map((n) => [n, selectors[n]]))).toEqual(want);
  });

  it("covers exactly the owner ops allow-listed in docs/api.md", () => {
    const api = readFileSync(path.join(import.meta.dirname, "..", "..", "..", "docs", "api.md"), "utf8");
    const table = api.slice(api.indexOf("`params` per op"), api.indexOf("An unknown `op`"));
    const documented = [...table.matchAll(/^\| `(\w+)` \|/gm)].map((m) => m[1]).sort();
    expect(documented).toEqual([...OWNER_OP_NAMES].sort());
    expect(VAULT_OWNER_ABI.map((f) => f.name).sort()).toEqual([...OWNER_OP_NAMES].sort());
  });
});
