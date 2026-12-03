/**
 * Relay tx ids whose flow was abandoned (navigation) after the relay accepted them, so the app
 * shell can keep confirming them. Ids only: no signatures, nothing secret. Kept in memory and
 * mirrored to sessionStorage per owner; entries older than 10 minutes are dropped.
 */
export interface PendingTx {
  id: string;
  at: number;
}

export const PENDING_MAX_AGE_MS = 10 * 60_000;
const ID = /^[0-9A-Za-z-]{1,64}$/;

type MiniStorage = Pick<Storage, "getItem" | "setItem" | "removeItem" | "key" | "length">;
export const PENDING_KEY_PREFIX = "errand.pendingTxs.";

export function createPendingTxStore(storage: MiniStorage | null, now: () => number) {
  const memory = new Map<string, PendingTx[]>();
  const listeners = new Set<() => void>();
  const key = (owner: string) => `${PENDING_KEY_PREFIX}${owner.toLowerCase()}`;
  let version = 0;

  const fresh = (xs: PendingTx[]) => xs.filter((x) => now() - x.at < PENDING_MAX_AGE_MS);

  function load(owner: string): PendingTx[] {
    const k = key(owner);
    if (memory.has(k)) return fresh(memory.get(k)!);
    let xs: PendingTx[] = [];
    try {
      const raw = storage?.getItem(k);
      const parsed: unknown = raw ? JSON.parse(raw) : [];
      if (Array.isArray(parsed)) {
        xs = parsed.filter(
          (x): x is PendingTx => !!x && typeof x === "object" && typeof x.id === "string" && ID.test(x.id) && typeof x.at === "number",
        );
      }
    } catch {
      /* storage unavailable or corrupt: start empty */
    }
    memory.set(k, xs);
    return fresh(xs);
  }

  function save(owner: string, xs: PendingTx[]) {
    const k = key(owner);
    const kept = fresh(xs);
    memory.set(k, kept);
    try {
      if (kept.length) storage?.setItem(k, JSON.stringify(kept));
      else storage?.removeItem(k);
    } catch {
      /* best effort */
    }
    version++;
    for (const l of listeners) l();
  }

  return {
    list: load,
    add(owner: string, id: string) {
      if (!ID.test(id)) return;
      const xs = load(owner).filter((x) => x.id !== id);
      save(owner, [...xs, { id, at: now() }]);
    },
    remove(owner: string, id: string) {
      save(
        owner,
        load(owner).filter((x) => x.id !== id),
      );
    },
    /** Applies the 10-minute age-out to every owner (call on a timer; reads also filter). */
    pruneExpired() {
      for (const k of memory.keys()) {
        const owner = k.slice(PENDING_KEY_PREFIX.length);
        const xs = memory.get(k)!;
        if (fresh(xs).length !== xs.length) save(owner, xs);
      }
    },
    /** Sign-out: forget every id in memory and every sessionStorage key this feature owns. */
    clearAll() {
      memory.clear();
      try {
        if (storage) {
          const mine: string[] = [];
          for (let i = 0; i < storage.length; i++) {
            const k = storage.key(i);
            if (k?.startsWith(PENDING_KEY_PREFIX)) mine.push(k);
          }
          for (const k of mine) storage.removeItem(k);
        }
      } catch {
        /* storage unavailable */
      }
      version++;
      for (const l of listeners) l();
    },
    subscribe(fn: () => void) {
      listeners.add(fn);
      return () => listeners.delete(fn);
    },
    /** Changes on every mutation (for useSyncExternalStore). */
    version: () => version,
  };
}

function sessionStorageOrNull(): MiniStorage | null {
  try {
    return typeof window === "undefined" ? null : window.sessionStorage;
  } catch {
    return null;
  }
}

/** The app's store. */
export const pendingTxs = createPendingTxStore(sessionStorageOrNull(), () => Date.now());

/** The onAbandoned hook for a flow: records ids only under a known session owner, else nothing. */
export function abandonRecorder(owner: string | null | undefined, store = pendingTxs): ((txId: string) => void) | undefined {
  return owner ? (txId) => store.add(owner, txId) : undefined;
}
