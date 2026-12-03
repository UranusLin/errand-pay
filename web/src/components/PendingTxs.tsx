"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useSyncExternalStore } from "react";
import { ApiError, apiFetch } from "@/lib/api";
import { pendingTxs } from "@/lib/pendingTxs";
import { useSessionOwner } from "@/lib/session";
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
    const poll = async () => {
      for (const id of idsKey.split(",")) {
        try {
          const tx = await apiFetch<{ status: string }>(`/api/v1/txs/${encodeURIComponent(id)}`, { signal: ctrl.signal, silent401: true });
          if (tx.status === "mined" || tx.status === "failed" || tx.status === "dropped") {
            pendingTxs.remove(key, id);
            await qc.invalidateQueries();
          }
        } catch (e) {
          if (e instanceof ApiError && (e.problem.status === 404 || e.problem.status === 401)) pendingTxs.remove(key, id);
        }
      }
    };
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
