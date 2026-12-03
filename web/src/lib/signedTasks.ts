/**
 * createTask operations this browser session just got on chain, by agent task id. The console
 * uses it to tell "signed, starting…" from "prepared but never signed" while the backend still
 * says awaiting_signature. Ids only; memory + sessionStorage; cleared on sign-out.
 */
export interface SignedTask {
  txId: string | null;
  at: number;
}

const KEY = "errand.signedTasks";
const ID = /^[0-9a-f-]{36}$/i;
const TX = /^[0-9A-Za-z-]{1,64}$/;
export const STARTING_WINDOW_MS = 90_000;

type MiniStorage = Pick<Storage, "getItem" | "setItem" | "removeItem">;

export function createSignedTaskStore(storage: MiniStorage | null, now: () => number) {
  let memory: Record<string, SignedTask> | null = null;
  const load = (): Record<string, SignedTask> => {
    if (memory) return memory;
    memory = {};
    try {
      const v: unknown = JSON.parse(storage?.getItem(KEY) ?? "{}");
      if (v && typeof v === "object") {
        for (const [k, x] of Object.entries(v as Record<string, unknown>)) {
          const o = x as { txId?: unknown; at?: unknown } | null;
          if (ID.test(k) && o && typeof o.at === "number" && (o.txId === null || (typeof o.txId === "string" && TX.test(o.txId)))) {
            memory[k] = { txId: o.txId as string | null, at: o.at };
          }
        }
      }
    } catch {
      /* corrupt or unavailable */
    }
    return memory;
  };
  const save = () => {
    try {
      storage?.setItem(KEY, JSON.stringify(memory ?? {}));
    } catch {
      /* best effort */
    }
  };
  return {
    mark(taskId: string, txId: string | null) {
      if (!ID.test(taskId)) return;
      const m = load();
      m[taskId.toLowerCase()] = { txId: txId && TX.test(txId) ? txId : null, at: now() };
      for (const [k, v] of Object.entries(m)) if (now() - v.at > STARTING_WINDOW_MS) delete m[k];
      save();
    },
    /** The record when it is still within the starting window, else null. */
    get(taskId: string): SignedTask | null {
      const r = load()[taskId.toLowerCase()];
      return r && now() - r.at <= STARTING_WINDOW_MS ? r : null;
    },
    /** The raw record (the caller compares `at` with its own clock). */
    peek(taskId: string): SignedTask | null {
      return load()[taskId.toLowerCase()] ?? null;
    },
    clear() {
      memory = {};
      try {
        storage?.removeItem(KEY);
      } catch {
        /* unavailable */
      }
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
