import { ApiError, apiFetch } from "./api";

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
  /** The signed-in owner (lower case). Ids are recorded only for the owner who is signed in now. */
  let active: string | null = null;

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
    /** Set by the app shell from the session; null when signed out. */
    setActiveOwner(owner: string | null) {
      active = owner ? owner.toLowerCase() : null;
    },
    isActiveOwner(owner: string) {
      return active !== null && active === owner.toLowerCase();
    },
    /** Sign-out: forget every id in memory and every sessionStorage key this feature owns. */
    clearAll() {
      active = null;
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

type Recorder = Pick<ReturnType<typeof createPendingTxStore>, "add" | "isActiveOwner">;

/**
 * The onAbandoned hook for a flow: records ids only under a known session owner, and only if
 * that owner is STILL the signed-in one when the flow is abandoned (an abort or a late settle
 * after sign-out records nothing).
 */
export function abandonRecorder(owner: string | null | undefined, store: Recorder = pendingTxs): ((txId: string) => void) | undefined {
  if (!owner) return undefined;
  return (txId) => {
    if (store.isActiveOwner(owner)) store.add(owner, txId);
  };
}

export interface PendingPollDeps {
  fetch?: typeof fetch;
  signal?: AbortSignal;
  /** The session is gone (a 401): the caller drops to signed-out (which clears every id). */
  onSignedOut: () => void;
  /** A tx reached a terminal state: refresh the reads. */
  onSettled: () => Promise<void> | void;
}

/**
 * One pass over the pending ids of `owner`: terminal → removed (+ onSettled); 404 → removed;
 * 401 → the whole session ends (onSignedOut) and the pass stops.
 */
export async function pollPendingOnce(owner: string, ids: string[], deps: PendingPollDeps, store = pendingTxs): Promise<void> {
  for (const id of ids) {
    try {
      const tx = await apiFetch<{ status: string }>(`/api/v1/txs/${encodeURIComponent(id)}`, {
        signal: deps.signal,
        silent401: true,
        fetch: deps.fetch,
      });
      if (tx.status === "mined" || tx.status === "failed" || tx.status === "dropped") {
        store.remove(owner, id);
        await deps.onSettled();
      }
    } catch (e) {
      if (e instanceof ApiError && e.problem.status === 401) {
        store.clearAll();
        deps.onSignedOut();
        return;
      }
      if (e instanceof ApiError && e.problem.status === 404) store.remove(owner, id);
    }
  }
}
