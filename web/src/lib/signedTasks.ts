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

  const load = (): Record<string, Entry> => {
    if (memory) return memory;
    memory = {};
    try {
      const v: unknown = JSON.parse(storage?.getItem(KEY) ?? "{}");
      if (v && typeof v === "object") {
        for (const [k, e] of Object.entries(v as Record<string, unknown>)) {
          const o = e as { at?: unknown; attempts?: unknown } | null;
          if (!o || typeof o.at !== "number" || !o.attempts || typeof o.attempts !== "object") continue;
          const attempts: Record<string, Attempt> = {};
          for (const [id, a] of Object.entries(o.attempts as Record<string, unknown>)) {
            const x = a as { txId?: unknown; stage?: unknown } | null;
            if (x && (x.stage === "stopped" || x.stage === "in-flight" || x.stage === "failed") && (x.txId === null || tx(x.txId))) {
              attempts[id.slice(0, 40)] = { stage: x.stage, txId: x.txId as string | null };
            }
          }
          memory[k] = { at: o.at, attempts };
        }
      }
    } catch {
      /* corrupt or unavailable */
    }
    return memory;
  };
  const save = () => {
    const m = load();
    for (const [k, v] of Object.entries(m)) if (now() - v.at > MAX_AGE_MS) delete m[k];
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
      const e = m[k] ?? { at: now(), attempts: {} };
      const next = nextAttempt(e.attempts[attemptId], s);
      if (!next) return;
      const prev = e.attempts[attemptId];
      if (prev && prev.stage === next.stage && prev.txId === next.txId) return;
      m[k] = { at: now(), attempts: { ...e.attempts, [attemptId]: next } };
      save();
    },
    /** The relayer reported this tx terminally failed / dropped. */
    relayerFailed(owner: string | null | undefined, taskId: string, txId: string) {
      if (!owner || !valid(owner, taskId)) return;
      const m = load();
      const e = m[key(owner, taskId)];
      if (!e) return;
      const attempts = { ...e.attempts };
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
      const entry = load()[k];
      const hit = cache.get(k);
      if (hit && hit.entry === entry) return hit.summary;
      const summary = entry ? summarize(Object.values(entry.attempts)) : null;
      cache.set(k, { entry, summary });
      return summary;
    },
    clear() {
      memory = {};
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

let attemptCounter = 0;
/** A fresh id for one signing attempt in this tab. */
export const newAttemptId = () => `a${Date.now().toString(36)}${(attemptCounter++).toString(36)}`;
