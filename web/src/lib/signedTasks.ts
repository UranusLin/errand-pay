/**
 * What THIS tab knows about the createTask signing attempts for an agent task, keyed by
 * owner + task id (memory + sessionStorage, per tab; cleared on sign-out and on a 401).
 *
 * Each attempt (one runOwnerOp run) is
 *   stopped   → it ended BEFORE the relay stage (wallet declined, verification refused, or the
 *               relay explicitly refused it with a problem: nothing was sent for it);
 *   in-flight → it reached the relay stage ("relaying" onward), tx id known or not. An error
 *               after that (network, timeout, 5xx, 429) never downgrades it: it may still land;
 *   failed    → the relayer reported THIS attempt's tx terminally failed or dropped.
 *
 * The task's summary is monotonic toward "may be in flight": any in-flight attempt wins.
 */
export type AttemptStage = "stopped" | "in-flight" | "failed";

export interface Attempt {
  txId: string | null;
  stage: AttemptStage;
}

/** The op state fields the record needs (OwnerOpState-compatible). */
export interface OpStateLike {
  state: string;
  txId?: string | null;
}

const TX = /^[0-9A-Za-z-]{1,64}$/;
const ID = /^[0-9a-f-]{36}$/i;
const ADDR = /^0x[0-9a-fA-F]{40}$/;
const KEY = "errand.signedTasks.v2";
const MAX_AGE_MS = 6 * 3600_000;
export const MAX_TASKS = 50;
export const MAX_ATTEMPTS = 10;
const MAX_RAW = 64 * 1024;
const ENTRY_KEY = /^0x[0-9a-f]{40}\|[0-9a-f-]{36}$/;
const ATTEMPT_ID = /^a[0-9a-z]{1,30}$/;
const IN_FLIGHT = new Set(["relaying", "mined", "mined-not-indexed", "indexed"]);

const tx = (v: unknown): string | null => (typeof v === "string" && TX.test(v) ? v : null);

/** One attempt's next state after an op state (pure). undefined = nothing to record yet. */
export function nextAttempt(prev: Attempt | undefined, s: OpStateLike): Attempt | undefined {
  if (IN_FLIGHT.has(s.state)) return { stage: "in-flight", txId: tx(s.txId) ?? prev?.txId ?? null };
  switch (s.state) {
    case "rejected":
      return prev?.stage === "in-flight" ? prev : { stage: "stopped", txId: null };
    case "error":
      // After the relay stage an error is ambiguous: keep it in flight (adopt a tx id if any).
      if (prev?.stage === "in-flight") return { stage: "in-flight", txId: tx(s.txId) ?? prev.txId };
      return prev ?? { stage: "stopped", txId: null };
    case "failed":
      // With a tx id the relay accepted earlier, `failed` is the relayer's terminal report for
      // that tx (reverted or dropped). Without one, the relay POST itself was refused (422).
      if (prev?.stage === "in-flight" && prev.txId) return { stage: "failed", txId: prev.txId };
      return { stage: "stopped", txId: tx(s.txId) };
    default:
      return prev;
  }
}

export type TaskSigning =
  | { kind: "in-flight"; txIds: string[]; ambiguous: boolean }
  | { kind: "not-started" }
  | { kind: "not-signed-here" }
  | null;

/** The task's summary over its attempts (pure). */
export function summarize(attempts: readonly Attempt[]): TaskSigning {
  const flying = attempts.filter((a) => a.stage === "in-flight");
  if (flying.length) {
    const txIds = flying.map((a) => a.txId).filter((x): x is string => !!x);
    return { kind: "in-flight", txIds, ambiguous: txIds.length === 0 };
  }
  if (attempts.some((a) => a.stage === "failed")) return { kind: "not-started" };
  if (attempts.some((a) => a.stage === "stopped")) return { kind: "not-signed-here" };
  return null;
}

type MiniStorage = Pick<Storage, "getItem" | "setItem" | "removeItem">;
type Entry = { at: number; attempts: Record<string, Attempt> };

export function createSignedTaskStore(storage: MiniStorage | null, now: () => number) {
  let memory: Record<string, Entry> | null = null;
  const listeners = new Set<() => void>();
  const key = (owner: string, taskId: string) => `${owner.toLowerCase()}|${taskId.toLowerCase()}`;
  const valid = (owner: string, taskId: string) => ADDR.test(owner) && ID.test(taskId);
  const cache = new Map<string, { entry: Entry | undefined; summary: TaskSigning }>();

  const fresh = (e: Entry) => now() - e.at <= MAX_AGE_MS;
  const load = (): Record<string, Entry> => {
    if (memory) return memory;
    // Null-prototype records: keys such as "__proto__" can never touch Object.prototype.
    memory = Object.create(null) as Record<string, Entry>;
    try {
      const raw = storage?.getItem(KEY) ?? "{}";
      const v: unknown = raw.length > MAX_RAW ? null : JSON.parse(raw);
      if (v && typeof v === "object" && !Array.isArray(v)) {
        for (const [k, e] of Object.entries(v as Record<string, unknown>)) {
          const o = e as { at?: unknown; attempts?: unknown } | null;
          if (!ENTRY_KEY.test(k) || !o || typeof o !== "object" || typeof o.at !== "number" || !Number.isFinite(o.at)) continue;
          if (!o.attempts || typeof o.attempts !== "object" || Array.isArray(o.attempts)) continue;
          const attempts = Object.create(null) as Record<string, Attempt>;
          for (const [id, a] of Object.entries(o.attempts as Record<string, unknown>).slice(-MAX_ATTEMPTS)) {
            const x = a as { txId?: unknown; stage?: unknown } | null;
            if (ATTEMPT_ID.test(id) && x && typeof x === "object" && (x.stage === "stopped" || x.stage === "in-flight" || x.stage === "failed") && (x.txId === null || tx(x.txId))) {
              attempts[id] = { stage: x.stage, txId: x.txId as string | null };
            }
          }
          const entry = { at: o.at, attempts };
          if (fresh(entry)) memory[k] = entry;
        }
      }
    } catch {
      /* corrupt or unavailable: start empty */
    }
    return memory;
  };
  const save = () => {
    const m = load();
    for (const [k, v] of Object.entries(m)) if (!fresh(v)) delete m[k];
    // At most MAX_TASKS tasks. A task that may be in flight is never evicted while another can
    // go; only when every task may be in flight does the oldest one go (documented exception).
    const flying = (e: Entry) => Object.values(e.attempts).some((a) => a.stage === "in-flight");
    let keys = Object.keys(m).sort((a, b) => m[a]!.at - m[b]!.at);
    while (keys.length > MAX_TASKS) {
      const victim = keys.find((k) => !flying(m[k]!)) ?? keys[0]!;
      delete m[victim];
      keys = keys.filter((k) => k !== victim);
    }
    try {
      storage?.setItem(KEY, JSON.stringify(m));
    } catch {
      /* best effort */
    }
    cache.clear();
    for (const l of listeners) l();
  };

  return {
    /** Applies an op state to one attempt (attemptId: unique per runOwnerOp run in this tab). */
    update(owner: string | null | undefined, taskId: string, attemptId: string, s: OpStateLike) {
      if (!owner || !valid(owner, taskId)) return;
      const m = load();
      const k = key(owner, taskId);
      if (!ATTEMPT_ID.test(attemptId)) return;
      const e = m[k] && fresh(m[k]) ? m[k] : { at: now(), attempts: Object.create(null) as Record<string, Attempt> };
      const prev = Object.hasOwn(e.attempts, attemptId) ? e.attempts[attemptId] : undefined;
      const next = nextAttempt(prev, s);
      if (!next) return;
      if (prev && prev.stage === next.stage && prev.txId === next.txId) return;
      const attempts = Object.assign(Object.create(null) as Record<string, Attempt>, e.attempts, { [attemptId]: next });
      // At most MAX_ATTEMPTS per task: the oldest settled attempt goes first; only when every
      // attempt may be in flight does the oldest in-flight one go (documented exception).
      let ids = Object.keys(attempts);
      while (ids.length > MAX_ATTEMPTS) {
        const victim = ids.find((id) => attempts[id]!.stage !== "in-flight" && id !== attemptId) ?? ids[0]!;
        delete attempts[victim];
        ids = Object.keys(attempts);
      }
      m[k] = { at: now(), attempts };
      save(); // synchronous: persisted before the caller goes on (e.g. before the relay POST)
    },
    /** The relayer reported this tx terminally failed / dropped. */
    relayerFailed(owner: string | null | undefined, taskId: string, txId: string) {
      if (!owner || !valid(owner, taskId)) return;
      const m = load();
      const e = m[key(owner, taskId)];
      if (!e || !fresh(e)) return;
      const attempts = Object.assign(Object.create(null) as Record<string, Attempt>, e.attempts);
      let changed = false;
      for (const [id, a] of Object.entries(attempts)) {
        if (a.stage === "in-flight" && a.txId === txId) {
          attempts[id] = { stage: "failed", txId };
          changed = true;
        }
      }
      if (!changed) return;
      m[key(owner, taskId)] = { at: now(), attempts };
      save();
    },
    /** This owner's summary for the task (stable object until it changes). */
    get(owner: string | null | undefined, taskId: string): TaskSigning {
      if (!owner || !valid(owner, taskId)) return null;
      const k = key(owner, taskId);
      const stored = load()[k];
      const entry = stored && fresh(stored) ? stored : undefined; // the age limit applies on read too
      const hit = cache.get(k);
      if (hit && hit.entry === entry) return hit.summary;
      const summary = entry ? summarize(Object.values(entry.attempts)) : null;
      cache.set(k, { entry, summary });
      return summary;
    },
    /** Another owner signed in: forget every other owner's records. */
    retainOwner(owner: string | null | undefined) {
      if (!owner || !ADDR.test(owner)) return;
      const m = load();
      const prefix = `${owner.toLowerCase()}|`;
      let changed = false;
      for (const k of Object.keys(m)) {
        if (!k.startsWith(prefix)) {
          delete m[k];
          changed = true;
        }
      }
      if (changed) save();
    },
    clear() {
      memory = Object.create(null) as Record<string, Entry>;
      cache.clear();
      try {
        storage?.removeItem(KEY);
      } catch {
        /* unavailable */
      }
      for (const l of listeners) l();
    },
    subscribe(fn: () => void) {
      listeners.add(fn);
      return () => {
        listeners.delete(fn);
      };
    },
  };
}

function sessionStorageOrNull(): MiniStorage | null {
  try {
    return typeof window === "undefined" ? null : window.sessionStorage;
  } catch {
    return null;
  }
}

export const signedTasks = createSignedTaskStore(sessionStorageOrNull(), () => Date.now());

let warned = false;

/**
 * The synchronous tap for one signing attempt (pass it as `onState` to useOwnerOp.run /
 * runOwnerOp): records each emitted state. It never throws — a storage or runtime failure must
 * not abort signing — and warns once (no values logged).
 */
export function signingTap(store: Pick<ReturnType<typeof createSignedTaskStore>, "update">, owner: string | null | undefined, taskId: string, attemptId: string) {
  return (s: { state: string; txId?: string | null }) => {
    try {
      store.update(owner, taskId, attemptId, { state: s.state, txId: "txId" in s ? (s.txId ?? null) : null });
    } catch {
      if (!warned) {
        warned = true;
        // oxlint-disable-next-line no-console -- one warning, no values; signing goes on
        console.warn("errand: could not record the signing attempt in this tab");
      }
    }
  };
}

let attemptCounter = 0;
/** A fresh id for one signing attempt in this tab. */
export const newAttemptId = () => `a${Date.now().toString(36)}${(attemptCounter++).toString(36)}`;
