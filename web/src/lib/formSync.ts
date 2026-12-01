/**
 * Keeps a form honest about chain vs indexer lag. The draft follows the server until the user
 * edits; after a submit that is confirmed on chain but not yet indexed, the submitted values stay
 * visible (read-only) until the server reflects them or the user edits again.
 */
export interface SyncState<T> {
  draft: T;
  editing: boolean;
  /** Submitted values confirmed on chain, waiting for the indexer. */
  awaiting: T | null;
}

export type SyncAction<T> =
  | { type: "server"; value: T }
  | { type: "edit"; draft: T }
  | { type: "result"; outcome: "indexed" | "mined-not-indexed" | "other"; submitted: T; server: T }
  | { type: "discard"; server: T };

export function initSync<T>(server: T): SyncState<T> {
  return { draft: server, editing: false, awaiting: null };
}

export function syncReducer<T>(eq: (a: T, b: T) => boolean) {
  return (s: SyncState<T>, a: SyncAction<T>): SyncState<T> => {
    switch (a.type) {
      case "server":
        if (s.awaiting) return eq(a.value, s.awaiting) ? { draft: a.value, editing: false, awaiting: null } : s;
        return s.editing ? s : { ...s, draft: a.value };
      case "edit":
        return { draft: a.draft, editing: true, awaiting: null };
      case "result":
        if (a.outcome === "indexed") return { draft: a.server, editing: false, awaiting: null };
        if (a.outcome === "mined-not-indexed") {
          return eq(a.server, a.submitted)
            ? { draft: a.server, editing: false, awaiting: null }
            : { draft: a.submitted, editing: false, awaiting: a.submitted };
        }
        return s;
      case "discard":
        return { draft: a.server, editing: false, awaiting: null };
    }
  };
}

/** Payee rows: server allow-list plus changes confirmed on chain but not indexed yet. */
export interface PayeeRow {
  payee: string;
  pending: "adding" | "removing" | null;
}

export function payeeRows(server: { payee: string; allowed: boolean }[], pending: Record<string, boolean>): PayeeRow[] {
  const lc = (a: string) => a.toLowerCase();
  const allowed = server.filter((p) => p.allowed);
  const rows: PayeeRow[] = allowed.map((p) => ({
    payee: p.payee,
    pending: pending[lc(p.payee)] === false ? "removing" : null,
  }));
  for (const [addr, want] of Object.entries(pending)) {
    if (want && !allowed.some((p) => lc(p.payee) === addr)) rows.push({ payee: addr, pending: "adding" });
  }
  return rows;
}

/** Drops pending entries the server already reflects. */
export function prunePending(server: { payee: string; allowed: boolean }[], pending: Record<string, boolean>): Record<string, boolean> {
  const out: Record<string, boolean> = {};
  for (const [addr, want] of Object.entries(pending)) {
    const isAllowed = server.some((p) => p.payee.toLowerCase() === addr && p.allowed);
    if (isAllowed !== want) out[addr] = want;
  }
  return out;
}
