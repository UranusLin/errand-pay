"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useReducer, useRef, useState } from "react";
import { ApiError, apiFetch, problemKind } from "./api";
import { isTerminal, parseTask, parseTaskList, type AgentTask } from "./agent";
import { parseApprovals } from "./approvals";
import { createLimiter, merchantPollMs, merchantViewOfError, parseMerchantOrder, parseOrders, type MerchantView, type Order } from "./orders";
import { markSignedOut, probeSession } from "./session";
import { POLL_FALLBACK, createStepStream, pollFallback, reconnectAfterEnd, type EventSourceCtor, type StreamState } from "./sse";
import { initialTimeline, parseStep, timelineReducer, type RawStep } from "./timeline";

export const AGENT_TASKS_KEY = ["agent-tasks"] as const;
export const agentTaskKey = (id: string) => ["agent-task", id] as const;
export const chainTaskKey = (taskId: string) => ["chain-task", taskId.toLowerCase()] as const;
export const APPROVALS_PENDING_KEY = ["approvals", "pending"] as const;
export const APPROVALS_ALL_KEY = ["approvals", "all"] as const;
export const ORDERS_KEY = ["orders"] as const;
export const merchantOrderKey = (k: string) => ["merchant-order", k.toLowerCase()] as const;

/** No retry for 4xx (and never for the agent being off). */
export const retry4xx = (count: number, e: unknown) => count < 2 && !(e instanceof ApiError && e.problem.status >= 400 && e.problem.status < 500) && !isAgentUnavailable(e);

export function isAgentUnavailable(e: unknown): boolean {
  return e instanceof ApiError && (problemKind(e.problem) === "agent-unavailable" || (e.problem.status === 503 && /agent/.test(e.problem.type)));
}

/** A clock for countdowns: re-renders every `ms` (no faster than 1 s). */
export function useNow(ms = 1000): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), Math.max(1000, ms));
    return () => clearInterval(t);
  }, [ms]);
  return now;
}

export function useAgentTasks() {
  return useQuery({
    queryKey: AGENT_TASKS_KEY,
    queryFn: ({ signal }) => apiFetch<unknown>("/api/v1/agent/tasks?limit=50", { signal }).then(parseTaskList),
    retry: retry4xx,
    // Lists move while runs are live; 5 s while any is not terminal, else 30 s.
    refetchInterval: (q) => ((q.state.data as AgentTask[] | undefined)?.some((t) => !isTerminal(t.displayStatus)) ? 5000 : 30_000),
  });
}

export function useAgentTask(id: string) {
  return useQuery({
    queryKey: agentTaskKey(id),
    queryFn: async ({ signal }) => {
      const t = parseTask(await apiFetch<unknown>(`/api/v1/agent/tasks/${encodeURIComponent(id)}`, { signal }));
      if (!t) throw new Error("The task could not be read.");
      return t;
    },
    retry: retry4xx,
    // Terminal → stop, except `succeeded` seen before its result is written (a brief window).
    refetchInterval: (q) => {
      const d = q.state.data;
      if (!d || !isTerminal(d.displayStatus)) return 4000;
      return d.displayStatus === "succeeded" && !d.result ? 2000 : false;
    },
  });
}

export interface ChainTask {
  taskId: string;
  budget: string;
  spent: string;
  expiry: number;
  status: string;
}

export function useChainTask(taskId: string | null, live: boolean) {
  return useQuery({
    queryKey: chainTaskKey(taskId ?? "none"),
    enabled: !!taskId,
    queryFn: async ({ signal }) => {
      try {
        const b = await apiFetch<Record<string, unknown>>(`/api/v1/tasks/${encodeURIComponent(taskId!)}`, { signal });
        const ok = (v: unknown) => typeof v === "string" && /^\d{1,40}$/.test(v);
        if (!ok(b.budget) || !ok(b.spent)) throw new Error("The vault task could not be read.");
        return {
          taskId: String(b.taskId ?? taskId),
          budget: b.budget as string,
          spent: b.spent as string,
          expiry: typeof b.expiry === "number" ? b.expiry : 0,
          status: typeof b.status === "string" ? b.status : "open",
        } satisfies ChainTask;
      } catch (e) {
        // Not indexed yet (just signed): null = "starting…".
        if (e instanceof ApiError && e.problem.status === 404) return null;
        throw e;
      }
    },
    retry: retry4xx,
    refetchInterval: live ? 4000 : 30_000,
  });
}

export function usePendingApprovals(pollMs = 15_000) {
  return useQuery({
    queryKey: APPROVALS_PENDING_KEY,
    queryFn: ({ signal }) => apiFetch<unknown>("/api/v1/approvals?status=pending", { signal }).then(parseApprovals),
    retry: retry4xx,
    // TanStack pauses interval refetches while the tab is hidden (refetchIntervalInBackground: false).
    refetchInterval: pollMs,
  });
}

export function useAllApprovals() {
  return useQuery({
    queryKey: APPROVALS_ALL_KEY,
    queryFn: ({ signal }) => apiFetch<unknown>("/api/v1/approvals", { signal }).then(parseApprovals),
    retry: retry4xx,
    refetchInterval: 30_000,
  });
}

export function useOrders() {
  return useQuery({
    queryKey: ORDERS_KEY,
    queryFn: ({ signal }) => apiFetch<unknown>("/api/v1/orders", { signal }).then(parseOrders),
    retry: retry4xx,
    refetchInterval: 15_000,
  });
}

const merchantLimit = createLimiter(3);

/** The merchant's view of one order: lazy (only when the row is visible), 3 at a time. */
export function useMerchantOrder(order: Order, visible: boolean) {
  return useQuery<MerchantView>({
    queryKey: merchantOrderKey(order.orderKey),
    enabled: visible,
    queryFn: ({ signal }) =>
      merchantLimit(async () => {
        if (signal.aborted) throw new DOMException("Aborted", "AbortError");
        try {
          return parseMerchantOrder(await apiFetch<unknown>(`/api/v1/agent/orders/${encodeURIComponent(order.orderKey)}`, { signal }));
        } catch (e) {
          if (e instanceof DOMException && e.name === "AbortError") throw e;
          return merchantViewOfError(e);
        }
      }),
    retry: false,
    staleTime: 10_000,
    // Fast while the merchant's answer is awaited (right after a payment), then slow, then never.
    refetchInterval: (q) => merchantPollMs(q.state.data, order, Date.now() / 1000),
  });
}

/* ------------------------------------------------------------------ steps */

const PAGE = 200;

export async function loadSteps(id: string, after: number, signal: AbortSignal): Promise<{ items: RawStep[]; next: number }> {
  const out: RawStep[] = [];
  let cursor = after;
  for (let page = 0; page < 20; page++) {
    const b = await apiFetch<{ items?: unknown[]; next?: unknown }>(
      `/api/v1/agent/tasks/${encodeURIComponent(id)}/steps?after=${cursor}&limit=${PAGE}`,
      { signal },
    );
    const items = (b.items ?? []).map(parseStep).filter((s): s is RawStep => s !== null);
    out.push(...items);
    const next = typeof b.next === "number" && Number.isSafeInteger(b.next) ? b.next : cursor;
    if (items.length < PAGE || next <= cursor) return { items: out, next };
    cursor = next;
  }
  return { items: out, next: cursor };
}

export type StepsStatus = "loading" | "error" | StreamState;

/**
 * Initial load from /steps, then the SSE stream from the last seq. A non-terminal `end` (an idle
 * stream closed by the server) reconnects lazily: only when the page is visible and the task is
 * still not terminal after a detail refetch. `live` false = no stream (terminal task).
 */
export function useTaskSteps(id: string, live: boolean, enabled = true, EventSourceImpl?: EventSourceCtor) {
  const qc = useQueryClient();
  const [state, dispatch] = useReducer(timelineReducer, initialTimeline);
  const [status, setStatus] = useState<StepsStatus>("loading");
  const [error, setError] = useState<unknown>(null);
  const [generation, setGeneration] = useState(0);
  const lastSeq = useRef(0);
  useEffect(() => {
    lastSeq.current = state.lastSeq;
  }, [state.lastSeq]);
  // When the stream last delivered a step (or was started): see pollFallback.
  const lastStepAt = useRef(0);
  const ended = state.ended !== null;

  // A stream that is open but silent for 6 s on a live task (a buffering proxy): read /steps
  // every 2 s until the stream delivers again.
  useEffect(() => {
    if (!enabled || !live || ended) return;
    const ctrl = new AbortController();
    let lastPollAt = 0;
    let busy = false;
    const t = setInterval(() => {
      const now = Date.now();
      if (busy || !pollFallback({ live, ended, lastStepAt: lastStepAt.current, lastPollAt, now })) return;
      lastPollAt = now;
      busy = true;
      loadSteps(id, lastSeq.current, ctrl.signal)
        .then(({ items }) => {
          if (!ctrl.signal.aborted && items.length) dispatch({ type: "steps", items });
        })
        .catch(() => {})
        .finally(() => {
          busy = false;
        });
    }, POLL_FALLBACK.everyMs / 2);
    return () => {
      ctrl.abort();
      clearInterval(t);
    };
  }, [id, live, enabled, ended]);

  useEffect(() => {
    // Nothing to read for a draft or a task that was never signed.
    if (!enabled) return;
    const ctrl = new AbortController();
    let stream: ReturnType<typeof createStepStream> | null = null;
    let onVisible: (() => void) | null = null;
    (async () => {
      try {
        // A reconnect (generation > 0) keeps the timeline and only fetches what is newer.
        await Promise.resolve();
        if (generation > 0 && !ctrl.signal.aborted) setStatus("connecting");
        const { items } = await loadSteps(id, lastSeq.current, ctrl.signal);
        if (ctrl.signal.aborted) return;
        dispatch({ type: "steps", items });
        setError(null);
        const after = Math.max(lastSeq.current, ...items.map((s) => s.seq), 0);
        if (!live) {
          setStatus("closed");
          return;
        }
        lastStepAt.current = Date.now();
        const ES = EventSourceImpl ?? (typeof EventSource === "undefined" ? null : (EventSource as unknown as EventSourceCtor));
        if (!ES) return setStatus("closed");
        stream = createStepStream({
          url: (a) => `/api/v1/agent/tasks/${encodeURIComponent(id)}/stream?after=${a}`,
          after,
          EventSource: ES,
          onStep: (s) => {
            lastStepAt.current = Date.now();
            dispatch({ type: "steps", items: [s] });
          },
          onState: setStatus,
          probe: () => probeSession(),
          onSignedOut: () => markSignedOut(qc),
          onEnd: (st) => {
            dispatch({ type: "end", status: st });
            void qc.invalidateQueries({ queryKey: agentTaskKey(id) });
            // Idle close: reconnect lazily, never in a loop (see reconnectAfterEnd).
            const decide = async () => {
              if (ctrl.signal.aborted) return;
              let taskStatus: string | null = null;
              if (!document.hidden) {
                const t = await qc.fetchQuery({ queryKey: agentTaskKey(id), staleTime: 0 }).catch(() => null);
                taskStatus = t ? (t as AgentTask).displayStatus : null;
              }
              if (ctrl.signal.aborted) return;
              const next = reconnectAfterEnd({ endStatus: st, hidden: document.hidden, taskStatus }, isTerminal);
              if (next === "reconnect") setGeneration((g) => g + 1);
              else if (next === "wait-visible") {
                onVisible = () => {
                  if (!document.hidden) {
                    document.removeEventListener("visibilitychange", onVisible!);
                    onVisible = null;
                    void decide();
                  }
                };
                document.addEventListener("visibilitychange", onVisible);
              }
            };
            if (isTerminal(st)) return;
            setTimeout(() => void decide(), 5000);
          },
        });
      } catch (e) {
        if (ctrl.signal.aborted) return;
        setError(e);
        setStatus("error");
      }
    })();
    return () => {
      ctrl.abort();
      stream?.close();
      if (onVisible) document.removeEventListener("visibilitychange", onVisible);
    };
  }, [id, live, enabled, generation, qc, EventSourceImpl]);

  return { state, status, error, retry: () => setGeneration((g) => g + 1) };
}

/**
 * When an approval was requested (chain time), from the agent task's payment step: the
 * approvals list itself has no timestamp. Null when unknown (no agent task, agent off).
 */
export function useApprovalCreatedAt(agentTaskId: string | null, approvalId: string) {
  return useQuery({
    queryKey: ["approval-created", agentTaskId, approvalId],
    enabled: !!agentTaskId,
    queryFn: async ({ signal }) => {
      const { items } = await loadSteps(agentTaskId!, 0, signal);
      for (const s of items) {
        const p = s.payload as { approvalId?: unknown; approvalCreatedAt?: unknown } | null;
        if (s.kind === "payment" && p && String(p.approvalId) === approvalId && typeof p.approvalCreatedAt === "number") return p.approvalCreatedAt;
      }
      return null;
    },
    staleTime: Infinity,
    retry: false,
  });
}
