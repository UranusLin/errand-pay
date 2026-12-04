import { describe, expect, it } from "vitest";
import { HOLD_MS, initSync, payeeRows, prunePending, syncReducer } from "./formSync";

type R = { limit: string; threshold: string };
const eq = (a: R, b: R) => a.limit === b.limit && a.threshold === b.threshold;
const reduce = syncReducer(eq);
const old: R = { limit: "5.00", threshold: "2.00" };
const sub: R = { limit: "50.00", threshold: "5.50" };
const other: R = { limit: "9.00", threshold: "1.00" };
const T0 = 1_000_000;

const awaitingState = () => {
  const s = reduce(initSync(old), { type: "edit", draft: sub });
  return reduce(s, { type: "result", outcome: "mined-not-indexed", submitted: sub, server: old, snapshot: old, now: T0 });
};

describe("rules form sync", () => {
  it("follows the server until edited", () => {
    let s = reduce(initSync(old), { type: "server", value: sub });
    expect(s.draft).toEqual(sub);
    s = reduce(s, { type: "edit", draft: { ...sub, limit: "60" } });
    s = reduce(s, { type: "server", value: old });
    expect(s.draft.limit).toBe("60");
  });

  it("mined-not-indexed keeps the submitted values; a stale refetch does not snap back", () => {
    let s = awaitingState();
    expect(s).toMatchObject({ draft: sub, editing: false, awaiting: sub, snapshot: old, since: T0 });
    s = reduce(s, { type: "server", value: old });
    expect(s.draft).toEqual(sub);
    expect(s.awaiting).toEqual(sub);
  });

  it("indexed as submitted: released without a notice", () => {
    const s = reduce(awaitingState(), { type: "server", value: sub });
    expect(s).toEqual(initSync(sub));
  });

  it("changed elsewhere: shows the server value with a notice", () => {
    const s = reduce(awaitingState(), { type: "server", value: other });
    expect(s).toMatchObject({ draft: other, awaiting: null, notice: "changed-elsewhere" });
  });

  it("changed elsewhere already at result time", () => {
    const edited = reduce(initSync(old), { type: "edit", draft: sub });
    const s = reduce(edited, { type: "result", outcome: "mined-not-indexed", submitted: sub, server: other, snapshot: old, now: T0 });
    expect(s).toMatchObject({ draft: other, awaiting: null, notice: "changed-elsewhere" });
  });

  it("times out after 2 minutes with the last confirmed values", () => {
    let s = reduce(awaitingState(), { type: "tick", now: T0 + HOLD_MS - 1 });
    expect(s.awaiting).toEqual(sub);
    s = reduce(s, { type: "tick", now: T0 + HOLD_MS });
    expect(s).toMatchObject({ draft: old, awaiting: null, notice: "timeout" });
  });

  it("user edits again: hold released, no notice", () => {
    const s = reduce(awaitingState(), { type: "edit", draft: { ...sub, threshold: "1" } });
    expect(s).toMatchObject({ awaiting: null, editing: true, notice: null });
  });

  it("indexed takes the server value; failures keep the draft for a retry", () => {
    const edited = reduce(initSync(old), { type: "edit", draft: sub });
    expect(reduce(edited, { type: "result", outcome: "indexed", submitted: sub, server: sub, snapshot: old, now: T0 })).toEqual(initSync(sub));
    expect(reduce(edited, { type: "result", outcome: "other", submitted: sub, server: old, snapshot: old, now: T0 })).toBe(edited);
  });
});

describe("payee pending rows", () => {
  const A = "0x3c44cdddb6a900fa2b585dd299e03d12fa4293bc";
  const B = "0x70997970c51812dc3a010c7d01b50e0d17dc79c8";
  const add = { want: true, snapshot: "absent" as const, since: T0 };

  it("a pending row for an add on chain but not indexed", () => {
    expect(payeeRows([], { [A]: add })).toEqual([{ payee: A, pending: "adding" }]);
  });
  it("marks a pending removal and hides disallowed rows", () => {
    expect(payeeRows([{ payee: B, allowed: true }, { payee: A, allowed: false }], { [B]: { want: false, snapshot: "allowed", since: T0 } })).toEqual([
      { payee: B, pending: "removing" },
    ]);
  });
  it("indexed: pruned silently", () => {
    expect(prunePending([{ payee: A, allowed: true }], { [A]: add }, T0)).toEqual({ pending: {}, notice: null });
  });
  it("still waiting: kept", () => {
    expect(prunePending([], { [A]: add }, T0 + 1000)).toEqual({ pending: { [A]: add }, notice: null });
  });
  it("removed elsewhere after our add (absent → disallowed): dropped with a notice", () => {
    expect(prunePending([{ payee: A, allowed: false }], { [A]: add }, T0)).toEqual({ pending: {}, notice: "changed-elsewhere" });
  });
  it("times out after 2 minutes", () => {
    expect(prunePending([], { [A]: add }, T0 + HOLD_MS)).toEqual({ pending: {}, notice: "timeout" });
  });
});
