/**
 * What THIS tab knows about the createTask operation of an agent task, by agent task id:
 *   pending → a signature was sent (relayed, or relaying); not known to have failed;
 *   failed  → it is known that nothing went out (wallet declined, verification refused, relay
 *             refused) or the relayed op ended failed / dropped.
 * The console uses it to tell "starting" from "unknown" from "declined" while the backend still
 * says awaiting_signature. Ids only; memory + sessionStorage (per tab); cleared on sign-out.
 * The confirmed form input is kept in memory only, for "Sign again".
 */
import type { ConfirmInput } from "./agent";

export type SignedState = "pending" | "failed";

export interface SignedTask {
  txId: string | null;
  state: SignedState;
  at: number;
}

/** What "Sign again" needs to re-run confirm → sign with the same values. Memory only. */
export interface SignAgainInput {
  input: ConfirmInput;
  rate: string;
  names: Record<string, string>;
  allowlist: Record<string, boolean>;
}

const KEY = "errand.signedTasks";
const ID = /^[0-9a-f-]{36}$/i;
const TX = /^[0-9A-Za-z-]{1,64}$/;
const MAX_AGE_MS = 6 * 3600_000;

type MiniStorage = Pick<Storage, "getItem" | "setItem" | "removeItem">;

export function createSignedTaskStore(storage: MiniStorage | null, now: () => number) {
  let memory: Record<string, SignedTask> | null = null;
  const inputs = new Map<string, SignAgainInput>();
  const listeners = new Set<() => void>();
  let version = 0;
  const load = (): Record<string, SignedTask> => {
    if (memory) return memory;
    memory = {};
    try {
      const v: unknown = JSON.parse(storage?.getItem(KEY) ?? "{}");
      if (v && typeof v === "object") {
        for (const [k, x] of Object.entries(v as Record<string, unknown>)) {
          const o = x as { txId?: unknown; at?: unknown; state?: unknown } | null;
          if (
            ID.test(k) &&
            o &&
            typeof o.at === "number" &&
            (o.state === "pending" || o.state === "failed") &&
            (o.txId === null || (typeof o.txId === "string" && TX.test(o.txId)))
          ) {
            memory[k] = { txId: o.txId as string | null, state: o.state, at: o.at };
          }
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
    version++;
    for (const l of listeners) l();
  };
  return {
    /** Records the op's state for a task (a newer call replaces the older record). */
    mark(taskId: string, state: SignedState, txId: string | null) {
      if (!ID.test(taskId)) return;
      const m = load();
      const prev = m[taskId.toLowerCase()];
      // A later attempt that failed must not hide an earlier signature that may still land.
      if (state === "failed" && prev?.state === "pending" && prev.txId && prev.txId !== txId) return;
      m[taskId.toLowerCase()] = { txId: txId && TX.test(txId) ? txId : (prev?.txId ?? null), state, at: now() };
      save();
    },
    get(taskId: string): SignedTask | null {
      return load()[taskId.toLowerCase()] ?? null;
    },
    rememberInput(taskId: string, v: SignAgainInput) {
      if (ID.test(taskId)) inputs.set(taskId.toLowerCase(), v);
    },
    input(taskId: string): SignAgainInput | null {
      return inputs.get(taskId.toLowerCase()) ?? null;
    },
    clear() {
      memory = {};
      inputs.clear();
      try {
        storage?.removeItem(KEY);
      } catch {
        /* unavailable */
      }
      version++;
      for (const l of listeners) l();
    },
    subscribe(fn: () => void) {
      listeners.add(fn);
      return () => {
        listeners.delete(fn);
      };
    },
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

export const signedTasks = createSignedTaskStore(sessionStorageOrNull(), () => Date.now());
