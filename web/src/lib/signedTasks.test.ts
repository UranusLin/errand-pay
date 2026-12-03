import { describe, expect, it } from "vitest";
import { consoleMode } from "./agent";
import { STARTING_WINDOW_MS, createSignedTaskStore } from "./signedTasks";

const ID = "5b0c2a7e-1d2f-4c3b-9a8e-7f6d5c4b3a21";
const NOW = Date.parse("2026-12-03T12:00:00Z");
const task = (status: string, expiresAt: string | null = "2026-12-03T12:30:00Z") =>
  ({ status, displayStatus: status, expiresAt }) as Parameters<typeof consoleMode>[0];
const none = { signedHere: false, chainTaskIndexed: false };

describe("console mode", () => {
  it("awaiting_signature without evidence of a signature is 'unsigned' (no stream, no 'Working')", () => {
    expect(consoleMode(task("awaiting_signature"), NOW, none)).toBe("unsigned");
  });
  it("…but 'starting' when this session just signed it, or the vault task is indexed", () => {
    expect(consoleMode(task("awaiting_signature"), NOW, { signedHere: true, chainTaskIndexed: false })).toBe("starting");
    expect(consoleMode(task("awaiting_signature"), NOW, { signedHere: false, chainTaskIndexed: true })).toBe("starting");
  });
  it("other statuses", () => {
    expect(consoleMode(task("draft", null), NOW, none)).toBe("draft");
    expect(consoleMode(task("running"), NOW, none)).toBe("live");
    expect(consoleMode(task("waiting_approval"), NOW, none)).toBe("live");
    expect(consoleMode(task("succeeded"), NOW, none)).toBe("terminal");
    expect(consoleMode(task("running", "2026-12-03T11:59:00Z"), NOW, none)).toBe("terminal"); // derived expiry
    expect(consoleMode(task("awaiting_signature", "2026-12-03T11:59:00Z"), NOW, { signedHere: true, chainTaskIndexed: true })).toBe("terminal");
  });
});

describe("signed-task record", () => {
  it("is kept for the starting window only, per task id, and cleared on sign-out", () => {
    let t = 1000;
    const m = new Map<string, string>();
    const storage = { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v), removeItem: (k: string) => void m.delete(k) };
    const s = createSignedTaskStore(storage, () => t);
    s.mark(ID, "tx-1");
    expect(s.get(ID)).toEqual({ txId: "tx-1", at: 1000 });
    expect(s.get("1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d")).toBeNull();
    expect(createSignedTaskStore(storage, () => t).get(ID)).toEqual({ txId: "tx-1", at: 1000 }); // survives a reload
    t += STARTING_WINDOW_MS + 1;
    expect(s.get(ID)).toBeNull();
    s.mark("not-a-uuid", "x");
    s.mark(ID, "../bad");
    expect(s.peek(ID)).toEqual({ txId: null, at: t });
    s.clear();
    expect(s.peek(ID)).toBeNull();
  });
});
