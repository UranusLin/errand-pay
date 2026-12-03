import { describe, expect, it, vi } from "vitest";
import { BACKOFF, backoffDelay, createStepStream, type EventSourceLike } from "./sse";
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

function harness(probe: () => Promise<"signed-in" | "signed-out"> = async () => "signed-in") {
  FakeES.all = [];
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
  });
  const fire = () => timers.shift()!.fn();
  return { s, timers, delays, got, ends, states, onSignedOut, fire };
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

  it("backoff doubles from 1 s to a 15 s cap, with ≤ 20 % jitter, and resets after a successful open", async () => {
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
    FakeES.all[3]!.open(); // success resets
    FakeES.all[3]!.fail();
    expect(h.delays.at(-1)).toBe(1000);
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
