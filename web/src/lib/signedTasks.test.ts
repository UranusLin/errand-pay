import { QueryClient } from "@tanstack/react-query";
import { afterEach, describe, expect, it, vi } from "vitest";
import { consoleMode } from "./agent";
import { markSignedOut, probeSession } from "./session";
import golden from "./__fixtures__/prepare-setPaused.json";
import { FIXTURE_NOW_S, FIXTURE_VAULT } from "./__fixtures__/prepared";
import { runOwnerOp } from "./ownerOp";
import { MAX_ATTEMPTS, MAX_TASKS, createSignedTaskStore, newAttemptId, nextAttempt, signedTasks, signingTap, summarize, type Attempt, type OpStateLike } from "./signedTasks";

const ID = "5b0c2a7e-1d2f-4c3b-9a8e-7f6d5c4b3a21";
const OWNER = "0x70997970C51812dc3A010C7d01b50e0d17dc79C8";
const OTHER = "0x3C44CdDdB6a900fa2b585dd299e03d12FA4293BC";
const NOW = Date.parse("2026-12-03T12:00:00Z");
const task = (status: string, expiresAt: string | null = "2026-12-03T12:30:00Z") =>
  ({ status, displayStatus: status, expiresAt }) as Parameters<typeof consoleMode>[0];

/** Runs one attempt through a sequence of op states. */
const run = (...states: OpStateLike[]) => states.reduce<Attempt | undefined>((a, s) => nextAttempt(a, s), undefined);
const S = (state: string, txId?: string): OpStateLike => ({ state, txId: txId ?? null });

describe("one signing attempt", () => {
  it.each([
    ["wallet rejected", [S("preparing"), S("signing"), S("rejected")], { stage: "stopped", txId: null }],
    ["verification refused (error before the relay)", [S("preparing"), S("error")], { stage: "stopped", txId: null }],
    ["relay POST network error after retries", [S("signing"), S("relaying"), S("error")], { stage: "in-flight", txId: null }],
    ["relay POST 503", [S("relaying"), S("error")], { stage: "in-flight", txId: null }],
    ["relay POST 429", [S("relaying"), S("error")], { stage: "in-flight", txId: null }],
    ["tx poll timeout after the relay accepted it", [S("relaying"), S("relaying", "tx1"), S("error", "tx1")], { stage: "in-flight", txId: "tx1" }],
    ["relay explicitly refused (422 problem)", [S("relaying"), S("failed")], { stage: "stopped", txId: null }],
    ["relayer reports the accepted tx failed / dropped", [S("relaying", "tx1"), S("failed", "tx1")], { stage: "failed", txId: "tx1" }],
    ["mined, not indexed yet", [S("relaying", "tx1"), S("mined", "tx1"), S("mined-not-indexed", "tx1")], { stage: "in-flight", txId: "tx1" }],
  ] as const)("%s", (_name, states, want) => {
    expect(run(...states)).toEqual(want);
  });

  it("nothing is recorded before the wallet is asked", () => {
    expect(run(S("preparing"), S("signing"))).toBeUndefined();
  });
});

describe("a task's attempts → console mode", () => {
  const mode = (attempts: (Attempt | undefined)[], chainTaskIndexed = false) =>
    consoleMode(task("awaiting_signature"), NOW, { signing: summarize(attempts.filter((a): a is Attempt => !!a))?.kind ?? null, chainTaskIndexed });
  const rejected = run(S("signing"), S("rejected"));
  const refused = run(S("relaying"), S("failed"));
  const ambiguous = run(S("relaying"), S("error"));
  const pending = (tx: string) => run(S("relaying", tx));
  const relayerFailed = (tx: string) => run(S("relaying", tx), S("failed", tx));

  it.each([
    ["no record", [], "unknown"],
    ["wallet rejected", [rejected], "not-signed-here"],
    ["relay refused it explicitly, nothing else in flight", [refused], "not-signed-here"],
    ["relay refused B while A may be in flight", [ambiguous, refused], "starting"],
    ["relay POST ambiguous (network / 503 / 429 / timeout)", [ambiguous], "starting"],
    ["A relaying (no tx id), then B rejected", [ambiguous, rejected], "starting"],
    ["A pending X, B pending Y, Y failed", [pending("X"), relayerFailed("Y")], "starting"],
    ["X failed and it is the only attempt", [relayerFailed("X")], "not-started"],
  ] as const)("%s → %s", (_name, attempts, want) => {
    expect(mode([...attempts])).toBe(want);
  });

  it("the indexed vault task wins over any record; then live once running", () => {
    expect(mode([rejected], true)).toBe("starting");
    expect(mode([relayerFailed("X")], true)).toBe("starting");
    expect(consoleMode(task("running"), NOW, { signing: "not-started", chainTaskIndexed: true })).toBe("live");
  });

  it("ambiguous variant: in flight with no tx id known", () => {
    expect(summarize([ambiguous!])).toEqual({ kind: "in-flight", txIds: [], ambiguous: true });
    expect(summarize([ambiguous!, pending("X")!])).toEqual({ kind: "in-flight", txIds: ["X"], ambiguous: false });
  });

  it("other statuses", () => {
    const none = { signing: null, chainTaskIndexed: false } as const;
    expect(consoleMode(task("draft", null), NOW, none)).toBe("draft");
    expect(consoleMode(task("running"), NOW, none)).toBe("live");
    expect(consoleMode(task("succeeded"), NOW, none)).toBe("terminal");
    expect(consoleMode(task("awaiting_signature", "2026-12-03T11:59:00Z"), NOW, { signing: "in-flight", chainTaskIndexed: false })).toBe("terminal");
  });
});

describe("the store", () => {
  const mem = () => {
    const m = new Map<string, string>();
    return { m, getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v), removeItem: (k: string) => void m.delete(k) };
  };

  it("records attempts per owner + task; another owner's record is not read; survives a reload", () => {
    const st = mem();
    const s = createSignedTaskStore(st, () => 1000);
    s.update(OWNER, ID, "a1", S("relaying"));
    s.update(OWNER, ID, "a1", S("error"));
    expect(s.get(OWNER, ID)).toEqual({ kind: "in-flight", txIds: [], ambiguous: true });
    expect(s.get(OTHER, ID)).toBeNull();
    expect(s.get(null, ID)).toBeNull();
    expect(createSignedTaskStore(st, () => 1000).get(OWNER, ID)).toEqual({ kind: "in-flight", txIds: [], ambiguous: true });
  });

  it("is monotonic toward 'may be in flight': a later refused attempt cannot hide an earlier one", () => {
    const s = createSignedTaskStore(mem(), () => 1);
    s.update(OWNER, ID, "a1", S("relaying"));
    s.update(OWNER, ID, "a2", S("rejected"));
    expect(s.get(OWNER, ID)?.kind).toBe("in-flight");
    s.update(OWNER, ID, "a1", S("relaying", "X"));
    s.update(OWNER, ID, "a3", S("relaying", "Y"));
    s.relayerFailed(OWNER, ID, "Y");
    expect(s.get(OWNER, ID)).toEqual({ kind: "in-flight", txIds: ["X"], ambiguous: false });
    s.relayerFailed(OWNER, ID, "X");
    expect(s.get(OWNER, ID)).toEqual({ kind: "not-started" });
  });

  it("returns a stable summary object until something changes (useSyncExternalStore)", () => {
    const s = createSignedTaskStore(mem(), () => 1);
    s.update(OWNER, ID, "a1", S("relaying", "X"));
    expect(s.get(OWNER, ID)).toBe(s.get(OWNER, ID));
  });
});

describe("cleared on sign-out and on a 401", () => {
  afterEach(() => signedTasks.clear());
  it("sign-out", () => {
    signedTasks.update(OWNER, ID, "a1", S("relaying"));
    markSignedOut(new QueryClient());
    expect(signedTasks.get(OWNER, ID)).toBeNull();
  });
  it("the silent-401 session probe", async () => {
    signedTasks.update(OWNER, ID, "a1", S("relaying"));
    const f = vi.fn(async () => new Response(JSON.stringify({ type: "x", title: "x", status: 401, detail: "" }), { status: 401, headers: { "content-type": "application/problem+json" } }));
    await probeSession(f as unknown as typeof fetch);
    expect(signedTasks.get(OWNER, ID)).toBeNull();
  });
});

const mem = () => {
  const m = new Map<string, string>();
  return { m, getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v), removeItem: (k: string) => void m.delete(k) };
};
const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { "content-type": status >= 400 ? "application/problem+json" : "application/json" } });

describe("recorded synchronously at emit time, before the relay POST", () => {
  /** A run whose relay POST fails fast (503) — relaying and error are emitted with no render between. */
  async function fastFailure(onPost: (st: ReturnType<typeof mem>) => void) {
    const st = mem();
    const store = createSignedTaskStore(st, () => 1);
    const attemptId = newAttemptId();
    const fetch = vi.fn(async (u: RequestInfo | URL, init: RequestInit = {}) => {
      const key = `${init.method ?? "GET"} ${String(u)}`;
      if (key === "POST /api/v1/vault/ops/prepare") return json(200, golden.response);
      if (key === "POST /api/v1/vault/ops") {
        onPost(st);
        return json(503, { type: "urn:errand:problem:unavailable", title: "Unavailable", status: 503, detail: "x" });
      }
      throw new Error(`unexpected ${key}`);
    }) as unknown as typeof globalThis.fetch;
    const out = await runOwnerOp(
      { op: "setPaused", params: { paused: true }, confirm: { path: "/x", predicate: () => true }, vault: FIXTURE_VAULT },
      {
        fetch,
        signTypedData: vi.fn(async () => "0xsig" as `0x${string}`),
        sleep: async () => {},
        uuid: () => "k",
        now: () => FIXTURE_NOW_S * 1000,
        // The exported tap New task passes to useOwnerOp.run: called synchronously as each state is emitted.
        onState: signingTap(store, OWNER, ID, attemptId),
      },
    );
    return { st, store, out };
  }

  it("relaying then error in the same tick → starting (ambiguous), never 'not signed here'", async () => {
    const { store, out } = await fastFailure(() => {});
    expect(out.state).toBe("error");
    expect(store.get(OWNER, ID)).toEqual({ kind: "in-flight", txIds: [], ambiguous: true });
    expect(consoleMode(task("awaiting_signature"), NOW, { signing: store.get(OWNER, ID)!.kind, chainTaskIndexed: false })).toBe("starting");
  });

  it("a reload right after the relaying emit (fresh store, same storage) already sees it in flight", async () => {
    let seenAtPost: unknown = "not called";
    await fastFailure((st) => {
      // The POST is being issued now: what would a reloaded page read?
      seenAtPost = createSignedTaskStore(st, () => 1).get(OWNER, ID);
    });
    expect(seenAtPost).toEqual({ kind: "in-flight", txIds: [], ambiguous: true });
  });
});

describe("store hardening", () => {
  it("the 6 h age limit applies on read too", () => {
    let t = 0;
    const st = mem();
    const s = createSignedTaskStore(st, () => t);
    s.update(OWNER, ID, "a1", S("relaying"));
    t = 6 * 3600_000 + 1;
    expect(s.get(OWNER, ID)).toBeNull();
    expect(createSignedTaskStore(st, () => t).get(OWNER, ID)).toBeNull();
  });

  it("keeps at most 50 tasks (oldest evicted) and 10 attempts per task (settled ones first)", () => {
    let t = 0;
    const s = createSignedTaskStore(mem(), () => t);
    const id = (n: number) => `00000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
    for (let n = 0; n < MAX_TASKS + 5; n++) {
      t = n;
      s.update(OWNER, id(n), "a1", S("signing"));
      s.update(OWNER, id(n), "a1", S("rejected"));
    }
    expect(s.get(OWNER, id(0))).toBeNull();
    expect(s.get(OWNER, id(4))).toBeNull();
    expect(s.get(OWNER, id(5))).toEqual({ kind: "not-signed-here" });
    s.update(OWNER, ID, "a0", S("relaying")); // in flight: must survive the cap
    for (let n = 1; n <= MAX_ATTEMPTS + 5; n++) s.update(OWNER, ID, `a${n}`, S("rejected"));
    expect(s.get(OWNER, ID)).toEqual({ kind: "in-flight", txIds: [], ambiguous: true });
  });

  it("drops other owners' records when another owner signs in", () => {
    const s = createSignedTaskStore(mem(), () => 1);
    s.update(OWNER, ID, "a1", S("relaying"));
    s.update(OTHER, ID, "a1", S("relaying"));
    s.retainOwner(OTHER);
    expect(s.get(OWNER, ID)).toBeNull();
    expect(s.get(OTHER, ID)?.kind).toBe("in-flight");
  });

  it.each([
    ["bad JSON", "{not json"],
    ["an array", "[1,2,3]"],
    ["a string", JSON.stringify("x")],
    ["wrong shapes", JSON.stringify({ [`${OWNER.toLowerCase()}|${ID}`]: { at: "now", attempts: [] } })],
    ["attempts as an array", JSON.stringify({ [`${OWNER.toLowerCase()}|${ID}`]: { at: 1, attempts: [{ stage: "in-flight" }] } })],
    ["bad stage / tx id", JSON.stringify({ [`${OWNER.toLowerCase()}|${ID}`]: { at: 1, attempts: { a1: { stage: "boom", txId: null }, a2: { stage: "in-flight", txId: "../x" } } } })],
    ["__proto__ and constructor keys", `{"__proto__":{"at":1,"attempts":{}},"constructor":{"at":1,"attempts":{}},"${OWNER.toLowerCase()}|${ID}":{"at":1,"attempts":{"__proto__":{"stage":"in-flight","txId":null},"constructor":{"stage":"in-flight","txId":null}}}}`],
    ["oversized", JSON.stringify({ pad: "x".repeat(70_000) })],
  ])("corrupted storage (%s) → no throw, empty result", (_name, raw) => {
    const st = mem();
    st.m.set("errand.signedTasks.v2", raw);
    const s = createSignedTaskStore(st, () => 1);
    expect(() => s.get(OWNER, ID)).not.toThrow();
    expect(s.get(OWNER, ID)).toBeNull();
    // Object.prototype untouched, and no hostile key became an entry or an attempt.
    expect(Object.getOwnPropertyNames(Object.prototype)).not.toContain("attempts");
    expect(Object.getOwnPropertyNames(Object.prototype)).not.toContain("stage");
    expect(Object.getPrototypeOf({})).toBe(Object.prototype);
    expect(s.get(OWNER, "__proto__")).toBeNull();
    // and it still works afterwards
    s.update(OWNER, ID, "a1", S("relaying"));
    expect(s.get(OWNER, ID)?.kind).toBe("in-flight");
  });
});

describe("eviction never drops what may be in flight (unless everything is)", () => {
  const id = (n: number) => `00000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
  const mem2 = () => {
    const m = new Map<string, string>();
    return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v), removeItem: (k: string) => void m.delete(k) };
  };

  it("tasks: settled ones go first; an old in-flight task survives", () => {
    let t = 0;
    const s = createSignedTaskStore(mem2(), () => t);
    s.update(OWNER, id(0), "a1", S("relaying")); // oldest, in flight
    for (let n = 1; n <= MAX_TASKS + 3; n++) {
      t = n;
      s.update(OWNER, id(n), "a1", S("rejected"));
    }
    expect(s.get(OWNER, id(0))?.kind).toBe("in-flight");
    expect(s.get(OWNER, id(1))).toBeNull();
  });

  it("tasks: when every task may be in flight, the oldest goes (documented exception)", () => {
    let t = 0;
    const s = createSignedTaskStore(mem2(), () => t);
    for (let n = 0; n <= MAX_TASKS; n++) {
      t = n;
      s.update(OWNER, id(n), "a1", S("relaying"));
    }
    expect(s.get(OWNER, id(0))).toBeNull();
    expect(s.get(OWNER, id(1))?.kind).toBe("in-flight");
  });

  it("attempts: when every attempt may be in flight, the oldest in-flight one goes", () => {
    const s = createSignedTaskStore(mem2(), () => 1);
    s.update(OWNER, ID, "a00", S("relaying", "X0"));
    for (let n = 1; n <= MAX_ATTEMPTS; n++) s.update(OWNER, ID, `a${String(n).padStart(2, "0")}`, S("relaying", `X${n}`));
    const sum = s.get(OWNER, ID);
    expect(sum?.kind).toBe("in-flight");
    if (sum?.kind !== "in-flight") return;
    expect(sum.txIds).not.toContain("X0");
    expect(sum.txIds).toHaveLength(MAX_ATTEMPTS);
  });
});

describe("signingTap never aborts signing", () => {
  it("swallows a throwing store and warns once", () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    const tap = signingTap({ update: () => { throw new Error("quota"); } }, OWNER, ID, "a1");
    expect(() => tap({ state: "relaying" })).not.toThrow();
    expect(() => tap({ state: "error" })).not.toThrow();
    expect(warn.mock.calls.length).toBeLessThanOrEqual(1);
    warn.mockRestore();
  });
});
