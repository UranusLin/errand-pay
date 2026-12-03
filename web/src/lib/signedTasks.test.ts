import { describe, expect, it } from "vitest";
import { consoleMode, signedStateOf } from "./agent";
import { createSignedTaskStore } from "./signedTasks";

const ID = "5b0c2a7e-1d2f-4c3b-9a8e-7f6d5c4b3a21";
const NOW = Date.parse("2026-12-03T12:00:00Z");
const task = (status: string, expiresAt: string | null = "2026-12-03T12:30:00Z") =>
  ({ status, displayStatus: status, expiresAt }) as Parameters<typeof consoleMode>[0];
const ev = (record: "pending" | "failed" | null, chainTaskIndexed = false) => ({ record, chainTaskIndexed });

describe("console mode for awaiting_signature", () => {
  it.each([
    [ev(null), "unknown"], // no record in this tab: never claims "nothing is on chain"
    [ev("pending"), "starting"], // this tab sent it and it is not known to have failed (no time limit)
    [ev("failed"), "declined"], // this tab knows nothing went out
    [ev(null, true), "starting"], // the vault task is indexed
    [ev("failed", true), "starting"], // the chain wins over what this tab believed
  ] as const)("%o → %s", (e, want) => {
    expect(consoleMode(task("awaiting_signature"), NOW, e)).toBe(want);
  });

  it("transitions: pending record → failed op → declined; unknown → indexed → live", () => {
    expect(consoleMode(task("awaiting_signature"), NOW, ev("pending"))).toBe("starting");
    expect(consoleMode(task("awaiting_signature"), NOW, ev("failed"))).toBe("declined");
    expect(consoleMode(task("awaiting_signature"), NOW, ev(null))).toBe("unknown");
    expect(consoleMode(task("awaiting_signature"), NOW, ev(null, true))).toBe("starting");
    expect(consoleMode(task("running"), NOW, ev(null, true))).toBe("live");
  });

  it("other statuses", () => {
    expect(consoleMode(task("draft", null), NOW, ev(null))).toBe("draft");
    expect(consoleMode(task("running"), NOW, ev(null))).toBe("live");
    expect(consoleMode(task("waiting_approval"), NOW, ev(null))).toBe("live");
    expect(consoleMode(task("succeeded"), NOW, ev(null))).toBe("terminal");
    expect(consoleMode(task("running", "2026-12-03T11:59:00Z"), NOW, ev(null))).toBe("terminal"); // derived expiry
    expect(consoleMode(task("awaiting_signature", "2026-12-03T11:59:00Z"), NOW, ev("pending", true))).toBe("terminal");
  });
});

describe("what a createTask op outcome tells this tab", () => {
  it.each([
    [{ state: "relaying", txId: "tx" }, "pending"],
    [{ state: "mined", txId: "tx" }, "pending"],
    [{ state: "mined-not-indexed", txId: "tx" }, "pending"],
    [{ state: "indexed", txId: "tx" }, "pending"],
    [{ state: "rejected" }, "failed"], // wallet declined
    [{ state: "error" }, "failed"], // verification refused / relay refused before a tx existed
    [{ state: "error", txId: "tx" }, "pending"], // e.g. the poll timed out: it may still land
    [{ state: "failed", txId: "tx" }, "failed"], // reverted or dropped
    [{ state: "failed" }, "failed"], // relay simulation refused (422)
    [{ state: "idle" }, null],
    [{ state: "preparing" }, null],
    [{ state: "signing" }, null],
  ] as const)("%o → %s", (s, want) => {
    expect(signedStateOf(s)).toBe(want);
  });
});

describe("signed-task record", () => {
  it("per task id, per tab (sessionStorage), keeps the tx id, cleared on sign-out", () => {
    const t = 1000;
    const m = new Map<string, string>();
    const storage = { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v), removeItem: (k: string) => void m.delete(k) };
    const s = createSignedTaskStore(storage, () => t);
    s.mark(ID, "pending", "tx-1");
    expect(s.get(ID)).toEqual({ txId: "tx-1", state: "pending", at: 1000 });
    expect(s.get("1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d")).toBeNull();
    expect(createSignedTaskStore(storage, () => t).get(ID)).toEqual({ txId: "tx-1", state: "pending", at: 1000 }); // survives a reload
    s.mark(ID, "failed", null);
    expect(s.get(ID)!.state).toBe("pending"); // a later refused attempt cannot hide tx-1, which may still land
    s.mark(ID, "failed", "tx-1");
    expect(s.get(ID)).toEqual({ txId: "tx-1", state: "failed", at: 1000 }); // tx-1 itself failed
    s.mark("not-a-uuid", "pending", "x");
    s.mark(ID, "pending", "../bad");
    expect(s.get(ID)!.txId).toBe("tx-1");
    s.rememberInput(ID, { input: {} as never, rate: "0.01", names: {}, allowlist: {} });
    expect(s.input(ID)).not.toBeNull();
    s.clear();
    expect(s.get(ID)).toBeNull();
    expect(s.input(ID)).toBeNull();
  });
});
