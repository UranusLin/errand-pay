import { QueryClient } from "@tanstack/react-query";
import { afterEach, describe, expect, it, vi } from "vitest";
import { consoleMode } from "./agent";
import { markSignedOut, probeSession } from "./session";
import { createSignedTaskStore, nextAttempt, signedTasks, summarize, type Attempt, type OpStateLike } from "./signedTasks";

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
    s.update(OWNER, ID, "a", S("relaying"));
    s.update(OWNER, ID, "b", S("rejected"));
    expect(s.get(OWNER, ID)?.kind).toBe("in-flight");
    s.update(OWNER, ID, "a", S("relaying", "X"));
    s.update(OWNER, ID, "c", S("relaying", "Y"));
    s.relayerFailed(OWNER, ID, "Y");
    expect(s.get(OWNER, ID)).toEqual({ kind: "in-flight", txIds: ["X"], ambiguous: false });
    s.relayerFailed(OWNER, ID, "X");
    expect(s.get(OWNER, ID)).toEqual({ kind: "not-started" });
  });

  it("returns a stable summary object until something changes (useSyncExternalStore)", () => {
    const s = createSignedTaskStore(mem(), () => 1);
    s.update(OWNER, ID, "a", S("relaying", "X"));
    expect(s.get(OWNER, ID)).toBe(s.get(OWNER, ID));
  });
});

describe("cleared on sign-out and on a 401", () => {
  afterEach(() => signedTasks.clear());
  it("sign-out", () => {
    signedTasks.update(OWNER, ID, "a", S("relaying"));
    markSignedOut(new QueryClient());
    expect(signedTasks.get(OWNER, ID)).toBeNull();
  });
  it("the silent-401 session probe", async () => {
    signedTasks.update(OWNER, ID, "a", S("relaying"));
    const f = vi.fn(async () => new Response(JSON.stringify({ type: "x", title: "x", status: 401, detail: "" }), { status: 401, headers: { "content-type": "application/problem+json" } }));
    await probeSession(f as unknown as typeof fetch);
    expect(signedTasks.get(OWNER, ID)).toBeNull();
  });
});
