import { describe, expect, it } from "vitest";
import { PAUSE_HOLD_MS, createPauseIntentStore, pauseIntentOnState, rulesPauseGuard, type PauseIntent } from "./pauseIntent";

const V = "0x00000000000000000000000000000000000000aa";
const intent = (target: boolean, since = 1000): PauseIntent => ({ vault: V, target, since });

describe("rules vs a pending pause change (W9)", () => {
  it("no pause change from this session: Save works and sends the shown flag", () => {
    expect(rulesPauseGuard(null, { vault: V, paused: true }, 5000)).toEqual({ saveDisabled: false, note: null, sendPaused: true, settled: false });
    // Another vault's intent is ignored.
    expect(rulesPauseGuard({ ...intent(true), vault: "0xbb" }, { vault: V, paused: false }, 5000).sendPaused).toBe(false);
  });

  it("while the pause is not indexed: Save is disabled and would send the pending flag", () => {
    expect(rulesPauseGuard(intent(true), { vault: V, paused: false }, 2000)).toEqual({
      saveDisabled: true,
      note: "Waiting for your pause change to be indexed",
      sendPaused: true,
      settled: false,
    });
    expect(rulesPauseGuard(intent(false), { vault: V, paused: true }, 2000)).toMatchObject({ saveDisabled: true, sendPaused: false });
  });

  it("indexed (the read shows it): settled, Save sends the read", () => {
    expect(rulesPauseGuard(intent(true), { vault: V, paused: true }, 2000)).toEqual({ saveDisabled: false, note: null, sendPaused: true, settled: true });
  });

  it("past the hold: Save works again but keeps the pause the owner asked for (never undoes it)", () => {
    const g = rulesPauseGuard(intent(true), { vault: V, paused: false }, 1000 + PAUSE_HOLD_MS);
    expect(g).toEqual({
      saveDisabled: false,
      note: "Your pause change is not indexed yet. Saving rules keeps it; check the summary before you sign.",
      sendPaused: true,
      settled: false,
    });
  });

  it("the intent follows the pause op: recorded once relayed, kept until settled, dropped when it failed", () => {
    expect(pauseIntentOnState(null, V, true, "signing", 1)).toBeNull();
    expect(pauseIntentOnState(null, V, true, "rejected", 1)).toBeNull();
    const relayed = pauseIntentOnState(null, V, true, "relaying", 1);
    expect(relayed).toEqual(intent(true, 1));
    expect(pauseIntentOnState(relayed, V, true, "mined-not-indexed", 9)).toBe(relayed); // keeps its start
    expect(pauseIntentOnState(relayed, V, true, "indexed", 9)).toBe(relayed); // until the read shows it
    expect(pauseIntentOnState(relayed, V, true, "error", 9)).toBe(relayed); // after a relay: may still land
    expect(pauseIntentOnState(relayed, V, true, "failed", 9)).toBeNull();
    expect(pauseIntentOnState(relayed, V, false, "relaying", 9)).toEqual(intent(false, 9)); // a new change
  });

  it("the store notifies subscribers and clears", () => {
    const s = createPauseIntentStore();
    let n = 0;
    const off = s.subscribe(() => n++);
    s.set(intent(true));
    expect(s.get()).toEqual(intent(true));
    s.set(s.get()); // same object: no notification
    s.clear();
    expect(s.get()).toBeNull();
    expect(n).toBe(2);
    off();
  });
});
