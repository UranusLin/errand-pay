/**
 * Keeps a form honest about chain vs indexer lag. The draft follows the server until the user
 * edits. After a submit that is confirmed on chain but not yet indexed, the submitted values stay
 * visible (read-only) until one of:
 *   - the server shows them                      → released, no notice;
 *   - the server shows something that is neither the submitted values nor the pre-submit
 *     snapshot (changed elsewhere)               → server values, notice "changed-elsewhere";
 *   - HOLD_MS passes                             → last confirmed server values, notice "timeout";
 *   - the user edits                             → released.
 */
export const HOLD_MS = 120_000;

export type SyncNotice = "changed-elsewhere" | "timeout" | null;

export interface SyncState<T> {
  draft: T;
  editing: boolean;
  /** Submitted values confirmed on chain, waiting for the indexer. */
  awaiting: T | null;
  /** Server values just before the submit. */
  snapshot: T | null;
  since: number | null;
  /** Latest server values seen. */
  server: T;
  notice: SyncNotice;
}

export type SyncAction<T> =
  | { type: "server"; value: T }
  | { type: "edit"; draft: T }
  | { type: "result"; outcome: "indexed" | "mined-not-indexed" | "other"; submitted: T; server: T; snapshot: T; now: number }
  | { type: "tick"; now: number }
  | { type: "discard" };

export function initSync<T>(server: T): SyncState<T> {
  return { draft: server, editing: false, awaiting: null, snapshot: null, since: null, server, notice: null };
}

export function syncReducer<T>(eq: (a: T, b: T) => boolean) {
  const settled = (server: T, notice: SyncNotice): SyncState<T> => ({ ...initSync(server), notice });
  return (s: SyncState<T>, a: SyncAction<T>): SyncState<T> => {
    switch (a.type) {
      case "server": {
        if (s.awaiting) {
          if (eq(a.value, s.awaiting)) return settled(a.value, null);
          if (s.snapshot && !eq(a.value, s.snapshot)) return settled(a.value, "changed-elsewhere");
          return { ...s, server: a.value };
        }
        return s.editing ? { ...s, server: a.value } : { ...s, server: a.value, draft: a.value };
      }
      case "edit":
        return { ...s, draft: a.draft, editing: true, awaiting: null, snapshot: null, since: null, notice: null };
      case "result":
        if (a.outcome === "indexed") return settled(a.server, null);
        if (a.outcome === "mined-not-indexed") {
          if (eq(a.server, a.submitted)) return settled(a.server, null);
          if (!eq(a.server, a.snapshot)) return settled(a.server, "changed-elsewhere");
          return { draft: a.submitted, editing: false, awaiting: a.submitted, snapshot: a.snapshot, since: a.now, server: a.server, notice: null };
        }
        return s;
      case "tick":
        if (s.awaiting && s.since !== null && a.now - s.since >= HOLD_MS) return settled(s.server, "timeout");
        return s;
      case "discard":
        return settled(s.server, null);
    }
  };
}

/* ------------------------------------------------------------------ payees */

export type PayeeStatus = "absent" | "allowed" | "disallowed";

export interface PendingPayee {
  want: boolean;
  /** Status just before the change. */
  snapshot: PayeeStatus;
  since: number;
}

export function payeeStatus(server: { payee: string; allowed: boolean }[], addr: string): PayeeStatus {
  const row = server.find((p) => p.payee.toLowerCase() === addr.toLowerCase());
  return row ? (row.allowed ? "allowed" : "disallowed") : "absent";
}

/** Payee rows: server allow-list plus changes confirmed on chain but not indexed yet. */
export interface PayeeRow {
  payee: string;
  pending: "adding" | "removing" | null;
}

export function payeeRows(server: { payee: string; allowed: boolean }[], pending: Record<string, PendingPayee>): PayeeRow[] {
  const lc = (a: string) => a.toLowerCase();
  const allowed = server.filter((p) => p.allowed);
  const rows: PayeeRow[] = allowed.map((p) => ({
    payee: p.payee,
    pending: pending[lc(p.payee)]?.want === false ? "removing" : null,
  }));
  for (const [addr, p] of Object.entries(pending)) {
    if (p.want && !allowed.some((x) => lc(x.payee) === addr)) rows.push({ payee: addr, pending: "adding" });
  }
  return rows;
}

/**
 * Drops pending entries the server reflects, entries changed elsewhere (status is neither the
 * wanted one nor the snapshot) and entries older than HOLD_MS; reports why something was dropped.
 */
export function prunePending(
  server: { payee: string; allowed: boolean }[],
  pending: Record<string, PendingPayee>,
  now: number,
): { pending: Record<string, PendingPayee>; notice: SyncNotice } {
  const out: Record<string, PendingPayee> = {};
  let notice: SyncNotice = null;
  for (const [addr, p] of Object.entries(pending)) {
    const st = payeeStatus(server, addr);
    const reached = p.want ? st === "allowed" : st !== "allowed";
    if (reached) continue;
    if (st !== p.snapshot) {
      notice = "changed-elsewhere";
      continue;
    }
    if (now - p.since >= HOLD_MS) {
      notice = notice ?? "timeout";
      continue;
    }
    out[addr] = p;
  }
  return { pending: out, notice };
}

export const NOTICE_COPY: Record<Exclude<SyncNotice, null>, string> = {
  "changed-elsewhere": "Changed elsewhere. Showing the latest indexed values.",
  timeout: "Still waiting for the indexer. Showing the last confirmed values — reload to check again.",
};
