import { describe, expect, it } from "vitest";
import { vaultGate } from "./vaultGate";

describe("owner ops wait for the vault read (a direct /tasks/<id> load)", () => {
  it("loading → disabled with a note; loaded → ready; none or failed → disabled with its reason", () => {
    expect(vaultGate({ isPending: true, isError: false, data: undefined })).toEqual({ ready: false, note: "Loading your vault…" });
    expect(vaultGate({ isPending: false, isError: false, data: { vault: "0xabc" } })).toEqual({ ready: true, note: null });
    expect(vaultGate({ isPending: false, isError: false, data: null })).toEqual({ ready: false, note: "No vault found for this wallet." });
    expect(vaultGate({ isPending: false, isError: true, data: undefined })).toEqual({ ready: false, note: "Could not read your vault. Reload to try again." });
  });
});
