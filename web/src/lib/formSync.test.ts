import { describe, expect, it } from "vitest";
import { initSync, payeeRows, prunePending, syncReducer } from "./formSync";

type R = { limit: string; threshold: string };
const eq = (a: R, b: R) => a.limit === b.limit && a.threshold === b.threshold;
const reduce = syncReducer(eq);
const old: R = { limit: "5.00", threshold: "2.00" };
const sub: R = { limit: "50.00", threshold: "5.50" };

describe("rules form sync", () => {
  it("follows the server until edited", () => {
    let s = initSync(old);
    s = reduce(s, { type: "server", value: sub });
    expect(s.draft).toEqual(sub);
    s = reduce(s, { type: "edit", draft: { ...sub, limit: "60" } });
    s = reduce(s, { type: "server", value: old });
    expect(s.draft.limit).toBe("60");
  });

  it("mined-not-indexed keeps the submitted values read-only instead of snapping back", () => {
    let s = reduce(initSync(old), { type: "edit", draft: sub });
    s = reduce(s, { type: "result", outcome: "mined-not-indexed", submitted: sub, server: old });
    expect(s).toEqual({ draft: sub, editing: false, awaiting: sub });
    // A stale refetch does not snap back.
    s = reduce(s, { type: "server", value: old });
    expect(s.draft).toEqual(sub);
    expect(s.awaiting).toEqual(sub);
    // The indexer catches up.
    s = reduce(s, { type: "server", value: sub });
    expect(s).toEqual({ draft: sub, editing: false, awaiting: null });
  });

  it("editing while awaiting the indexer releases the hold", () => {
    let s = reduce(initSync(old), { type: "result", outcome: "mined-not-indexed", submitted: sub, server: old });
    s = reduce(s, { type: "edit", draft: { ...sub, threshold: "1" } });
    expect(s.awaiting).toBeNull();
    expect(s.editing).toBe(true);
  });

  it("indexed takes the server value; failures keep the draft for a retry", () => {
    const edited = reduce(initSync(old), { type: "edit", draft: sub });
    expect(reduce(edited, { type: "result", outcome: "indexed", submitted: sub, server: sub })).toEqual(initSync(sub));
    expect(reduce(edited, { type: "result", outcome: "other", submitted: sub, server: old })).toBe(edited);
  });
});

describe("payee rows", () => {
  const A = "0x3c44cdddb6a900fa2b585dd299e03d12fa4293bc";
  const B = "0x70997970c51812dc3a010c7d01b50e0d17dc79c8";
  it("shows a pending row for an add that is on chain but not indexed", () => {
    expect(payeeRows([], { [A]: true })).toEqual([{ payee: A, pending: "adding" }]);
  });
  it("marks a pending removal and hides disallowed rows", () => {
    expect(payeeRows([{ payee: B, allowed: true }, { payee: A, allowed: false }], { [B]: false })).toEqual([{ payee: B, pending: "removing" }]);
  });
  it("prunes pending entries once the server reflects them", () => {
    expect(prunePending([{ payee: A, allowed: true }], { [A]: true, [B]: false })).toEqual({});
    expect(prunePending([], { [A]: true })).toEqual({ [A]: true });
  });
});
