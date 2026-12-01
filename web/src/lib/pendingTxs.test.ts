import { describe, expect, it, vi } from "vitest";
import { PENDING_MAX_AGE_MS, createPendingTxStore } from "./pendingTxs";

function fakeStorage() {
  const m = new Map<string, string>();
  return {
    m,
    getItem: (k: string) => m.get(k) ?? null,
    setItem: (k: string, v: string) => void m.set(k, v),
    removeItem: (k: string) => void m.delete(k),
  };
}
const OWNER = "0xAbC0000000000000000000000000000000000001";

describe("pending tx store", () => {
  it("adds, persists per owner (lower-cased key) and removes", () => {
    const st = fakeStorage();
    let t = 1_000;
    const s = createPendingTxStore(st, () => t);
    const fn = vi.fn();
    s.subscribe(fn);
    s.add(OWNER, "6f1c-1");
    expect(s.list(OWNER)).toEqual([{ id: "6f1c-1", at: 1000 }]);
    expect(st.m.get(`errand.pendingTxs.${OWNER.toLowerCase()}`)).toBe('[{"id":"6f1c-1","at":1000}]');
    // A new page (new memory) reads it back.
    expect(createPendingTxStore(st, () => t).list(OWNER)).toEqual([{ id: "6f1c-1", at: 1000 }]);
    s.remove(OWNER, "6f1c-1");
    expect(s.list(OWNER)).toEqual([]);
    expect(st.m.size).toBe(0);
    expect(fn).toHaveBeenCalledTimes(2);
    t += 1;
  });

  it("drops entries older than 10 minutes", () => {
    let t = 0;
    const s = createPendingTxStore(fakeStorage(), () => t);
    s.add(OWNER, "a");
    t = PENDING_MAX_AGE_MS;
    expect(s.list(OWNER)).toEqual([]);
  });

  it("ignores junk ids and corrupt or missing storage", () => {
    const st = fakeStorage();
    st.m.set(`errand.pendingTxs.${OWNER.toLowerCase()}`, '[{"id":"<script>","at":1},{"id":"ok","at":1},"x"]');
    const s = createPendingTxStore(st, () => 2);
    expect(s.list(OWNER)).toEqual([{ id: "ok", at: 1 }]);
    s.add(OWNER, "bad id with spaces");
    expect(s.list(OWNER)).toHaveLength(1);
    const broken = createPendingTxStore(
      { getItem: () => { throw new Error("blocked"); }, setItem: () => { throw new Error("blocked"); }, removeItem: () => {} },
      () => 0,
    );
    broken.add(OWNER, "z");
    expect(broken.list(OWNER)).toEqual([{ id: "z", at: 0 }]);
  });
});
