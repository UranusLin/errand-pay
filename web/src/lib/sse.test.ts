import { describe, expect, it, vi } from "vitest";
import { BACKOFF, backoffDelay, createStepStream, reconnectAfterEnd, type EventSourceLike } from "./sse";
import type { RawStep } from "./timeline";

class FakeES implements EventSourceLike {
  static all: FakeES[] = [];
  closed = false;
  listeners = new Map<string, ((ev: { data?: unknown }) => void)[]>();
  constructor(
    readonly url: string,
    readonly init?: { withCredentials?: boolean },
  ) {
    FakeES.all.push(this);
  }
  addEventListener(type: string, fn: (ev: { data?: unknown }) => void) {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), fn]);
  }
  close() {
    this.closed = true;
  }
  open() {
    for (const fn of this.listeners.get("open") ?? []) fn({});
  }
  emit(type: string, data: unknown) {
    for (const fn of this.listeners.get(type) ?? []) fn({ data: typeof data === "string" ? data : JSON.stringify(data) });
  }
  fail() {
    for (const fn of this.listeners.get("error") ?? []) fn({});
  }
}

const step = (seq: number, kind = "thought"): RawStep => ({ seq, kind, payload: { text: `t${seq}` }, createdAt: "" });

function harness(probe: () => Promise<"signed-in" | "signed-out"> = async () => "signed-in", env: { hidden?: boolean; clock?: { t: number } } = {}) {
  FakeES.all = [];
  const visibleFns: (() => void)[] = [];
  const page = { hidden: env.hidden ?? false };
  const clock = env.clock ?? { t: 0 };
  const timers: { fn: () => void; ms: number }[] = [];
  const delays: number[] = [];
  const got: number[] = [];
  const ends: string[] = [];
  const states: string[] = [];
  const onSignedOut = vi.fn();
  const s = createStepStream({
    url: (after) => `/api/v1/agent/tasks/x/stream?after=${after}`,
    after: 3,
    EventSource: FakeES,
    onStep: (st) => got.push(st.seq),
    onEnd: (st) => ends.push(st),
    onState: (st) => states.push(st),
    probe,
    onSignedOut,
    setTimer: (fn, ms) => {
      timers.push({ fn, ms });
      delays.push(ms);
      return timers.length;
    },
    clearTimer: () => {},
    random: () => 0,
    now: () => clock.t,
    isHidden: () => page.hidden,
    onVisible: (fn) => {
      visibleFns.push(fn);
      return () => visibleFns.splice(visibleFns.indexOf(fn), 1);
    },
  });
  const fire = () => timers.shift()!.fn();
  const show = () => {
    page.hidden = false;
    for (const fn of visibleFns.slice()) fn();
  };
  return { s, timers, delays, got, ends, states, onSignedOut, fire, page, show, clock };
}

const flush = () => new Promise((r) => setTimeout(r, 0));

describe("step stream", () => {
  it("connects with ?after= the last seq and credentials, forwards new steps once, in seq order", () => {
    const h = harness();
    const es = FakeES.all[0]!;
    expect(es.url).toBe("/api/v1/agent/tasks/x/stream?after=3");
    expect(es.init).toEqual({ withCredentials: true });
    es.open();
    es.emit("thought", step(4));
    es.emit("tool_call", step(5, "tool_call"));
    es.emit("thought", step(5)); // duplicate seq
    es.emit("thought", step(2)); // older than the resume point
    es.emit("thought", "{not json");
    es.emit("payment", { seq: "6" }); // malformed
    expect(h.got).toEqual([4, 5]);
    expect(h.s.lastSeq()).toBe(5);
  });

  it("on error: closes the native EventSource, reconnects with backoff from the last seq", () => {
    const h = harness();
    const first = FakeES.all[0]!;
    first.open();
    first.emit("thought", step(7));
    first.fail();
    expect(first.closed).toBe(true); // no browser auto-retry racing ours
    expect(h.timers.map((t) => t.ms)).toEqual([1000]);
    h.fire();
    const second = FakeES.all[1]!;
    expect(second.url).toBe("/api/v1/agent/tasks/x/stream?after=7");
    // an event from the old source is ignored
    first.emit("thought", step(8));
    expect(h.got).toEqual([7]);
  });

  it("backoff doubles from 1 s to a 15 s cap, with ≤ 20 % jitter, and resets only when an event arrives", async () => {
    expect([1, 2, 3, 4, 5, 6, 9].map((n) => backoffDelay(n, () => 0))).toEqual([1000, 2000, 4000, 8000, 15000, 15000, 15000]);
    expect(backoffDelay(1, () => 1)).toBe(1200);
    expect(backoffDelay(5, () => 1)).toBe(BACKOFF.max);
    const h = harness();
    FakeES.all[0]!.open();
    FakeES.all[0]!.fail();
    h.fire();
    // second connect fails before opening → probe (signed in) → longer wait
    FakeES.all[1]!.fail();
    await flush();
    h.fire();
    FakeES.all[2]!.fail();
    await flush();
    expect(h.delays).toEqual([1000, 2000, 4000]);
    h.fire();
    FakeES.all[3]!.open();
    FakeES.all[3]!.emit("thought", step(9)); // data resets
    FakeES.all[3]!.fail();
    expect(h.delays.at(-1)).toBe(1000);
  });

  it("a server that opens and drops at once still backs off (open alone does not reset)", () => {
    const h = harness();
    for (let i = 0; i < 4; i++) {
      FakeES.all[i]!.open();
      FakeES.all[i]!.fail();
      h.fire();
    }
    expect(h.delays).toEqual([1000, 2000, 4000, 8000]);
  });

  it("a duplicate event (nothing new) still counts as data for the backoff", () => {
    const h = harness();
    FakeES.all[0]!.open();
    FakeES.all[0]!.fail();
    h.fire();
    FakeES.all[1]!.open();
    FakeES.all[1]!.emit("thought", step(2)); // older than the resume point: ignored, but proves delivery
    FakeES.all[1]!.fail();
    expect(h.delays).toEqual([1000, 1000]);
    expect(h.got).toEqual([]);
  });

  it("does not reconnect while the page is hidden; reconnects when it is visible again", () => {
    const h = harness(undefined, { hidden: false });
    FakeES.all[0]!.open();
    h.page.hidden = true;
    FakeES.all[0]!.fail();
    h.fire();
    expect(FakeES.all).toHaveLength(1);
    h.show();
    expect(FakeES.all).toHaveLength(2);
    expect(FakeES.all[1]!.url).toContain("after=3");
  });

  it("reports 'retrying' only after 3 failed attempts and ≥ 10 s without data", () => {
    const clock = { t: 0 };
    const h = harness(undefined, { clock });
    const loud = () => h.states.filter((x) => x === "retrying").length;
    FakeES.all[0]!.open();
    FakeES.all[0]!.fail(); // 1
    h.fire();
    FakeES.all[1]!.open();
    FakeES.all[1]!.fail(); // 2
    h.fire();
    FakeES.all[2]!.open();
    clock.t = 5000;
    FakeES.all[2]!.fail(); // 3, but only 5 s quiet
    expect(loud()).toBe(0);
    h.fire();
    FakeES.all[3]!.open();
    clock.t = 12_000;
    FakeES.all[3]!.fail(); // 4, 12 s quiet
    expect(loud()).toBe(1);
  });

  it("a connect that fails before opening probes the session; signed-out stops and reports", async () => {
    const probe = vi.fn(async () => "signed-out" as const);
    const h = harness(probe);
    FakeES.all[0]!.fail();
    await flush();
    expect(probe).toHaveBeenCalledOnce();
    expect(h.onSignedOut).toHaveBeenCalledOnce();
    expect(h.timers).toEqual([]);
    expect(h.states.at(-1)).toBe("signed-out");
  });

  it("an error after a successful open does not probe (plain reconnect)", () => {
    const probe = vi.fn(async () => "signed-in" as const);
    harness(probe);
    FakeES.all[0]!.open();
    FakeES.all[0]!.fail();
    expect(probe).not.toHaveBeenCalled();
  });

  it("stops on `end` (terminal or not) and reports its status; no reconnect", () => {
    const h = harness();
    const es = FakeES.all[0]!;
    es.open();
    es.emit("end", { status: "succeeded" });
    expect(es.closed).toBe(true);
    expect(h.ends).toEqual(["succeeded"]);
    es.fail();
    expect(h.timers).toEqual([]);
    expect(FakeES.all).toHaveLength(1);
  });

  it("close() on unmount closes the source and cancels a pending reconnect", async () => {
    const h = harness();
    FakeES.all[0]!.open();
    FakeES.all[0]!.fail();
    h.s.close();
    h.fire(); // the timer fires anyway (our fake cannot cancel): nothing reconnects
    expect(FakeES.all).toHaveLength(1);
    expect(h.states.at(-1)).toBe("closed");
  });
});

describe("reconnectAfterEnd (lazy reconnect after `event: end`)", () => {
  const terminal = (s: string) => ["succeeded", "failed", "cancelled", "expired"].includes(s);
  it.each([
    [{ endStatus: "succeeded", hidden: false, taskStatus: "running" }, "stop"],
    [{ endStatus: "expired", hidden: true, taskStatus: null }, "stop"],
    [{ endStatus: "draft", hidden: true, taskStatus: null }, "wait-visible"],
    [{ endStatus: "running", hidden: false, taskStatus: "running" }, "reconnect"],
    [{ endStatus: "draft", hidden: false, taskStatus: "waiting_approval" }, "reconnect"],
    [{ endStatus: "running", hidden: false, taskStatus: "succeeded" }, "stop"],
    [{ endStatus: "running", hidden: false, taskStatus: null }, "stop"],
    [{ endStatus: "", hidden: false, taskStatus: "running" }, "reconnect"],
  ] as const)("%o → %s", (input, want) => {
    expect(reconnectAfterEnd(input, terminal)).toBe(want);
  });
});

describe("pollFallback (a buffering proxy must never freeze the timeline)", () => {
  const base = { live: true, ended: false, lastStepAt: 0, lastPollAt: 0 };
  it("polls /steps only after 6 s without a streamed step, then every 2 s", async () => {
    const { pollFallback, POLL_FALLBACK } = await import("./sse");
    expect(POLL_FALLBACK).toEqual({ quietMs: 6000, everyMs: 2000 });
    expect(pollFallback({ ...base, now: 5999 })).toBe(false);
    expect(pollFallback({ ...base, now: 6000 })).toBe(true);
    expect(pollFallback({ ...base, lastPollAt: 6000, now: 7999 })).toBe(false);
    expect(pollFallback({ ...base, lastPollAt: 6000, now: 8000 })).toBe(true);
    // The stream delivered again: quiet.
    expect(pollFallback({ ...base, lastStepAt: 7000, lastPollAt: 6000, now: 9000 })).toBe(false);
  });
  it("never for a run that is over or not streamed", async () => {
    const { pollFallback } = await import("./sse");
    expect(pollFallback({ ...base, live: false, now: 60_000 })).toBe(false);
    expect(pollFallback({ ...base, ended: true, now: 60_000 })).toBe(false);
  });
});
