"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useSyncExternalStore } from "react";
import { pendingTxs, pollPendingOnce } from "@/lib/pendingTxs";
import { markSignedOut, useSessionOwner } from "@/lib/session";
import { StatusPill, Tick } from "./ui";

/**
 * Operations whose page was left after the relay accepted them: keeps polling GET /txs/{id}
 * until each is terminal, then refreshes every query and drops it.
 */
export function PendingTxsIndicator() {
  const qc = useQueryClient();
  const owner = useSessionOwner();
  useSyncExternalStore(pendingTxs.subscribe, pendingTxs.version, () => 0);
  const ids = owner ? pendingTxs.list(owner).map((x) => x.id) : [];
  const idsKey = ids.join(",");

  // The 10-minute age-out also runs on a timer, not only when the list is read.
  useEffect(() => {
    const t = setInterval(() => pendingTxs.pruneExpired(), 30_000);
    return () => clearInterval(t);
  }, []);

  useEffect(() => {
    if (!idsKey || !owner) return;
    const key = owner;
    const ctrl = new AbortController();
    const poll = () =>
      pollPendingOnce(key, idsKey.split(","), {
        signal: ctrl.signal,
        // A 401 here means the session is gone: drop to signed-out (clears every pending id).
        onSignedOut: () => markSignedOut(qc),
        onSettled: () => qc.invalidateQueries(),
      });
    void poll();
    const t = setInterval(() => void poll(), 2000);
    return () => {
      ctrl.abort();
      clearInterval(t);
    };
  }, [idsKey, owner, qc]);

  if (ids.length === 0) return null;
  return (
    <span data-testid="pending-txs" aria-live="polite">
      <StatusPill tone="pending">
        {ids.length === 1 ? "1 operation still confirming" : `${ids.length} operations still confirming`}
        <Tick />
      </StatusPill>
    </span>
  );
}
