/**
 * A small, dependency-free client for the task step stream (GET /agent/tasks/{id}/stream):
 *
 * - resumes with `?after=<last seq>` on every (re)connect (a browser EventSource cannot set
 *   Last-Event-ID on its first connect, and we replace its own retry with ours);
 * - on `error` closes the native EventSource at once (its built-in auto-retry would race ours
 *   and use up the per-owner stream cap) and reconnects with exponential backoff 1 s → 15 s
 *   plus up to 20 % jitter; the backoff resets only when an event arrives (a server that opens
 *   and drops at once still backs off); no reconnect while the page is hidden;
 * - reports "retrying" only after 3 consecutive failed attempts AND ≥ 10 s without data
 *   (a routine reconnect stays silent);
 * - EventSource cannot see HTTP status codes, so a 401 is detected as a connection that fails
 *   before opening, followed by a session probe that says signed-out → onSignedOut, stop;
 * - de-duplicates by seq (only steps above the last seen are forwarded);
 * - `event: end` closes the stream; the caller decides whether a non-terminal end (an idle
 *   stream closed by the server) is worth a lazy reconnect;
 * - close() (unmount) stops everything.
 */
import { parseStep, type RawStep } from "./timeline";

export interface EventSourceLike {
  addEventListener(type: string, fn: (ev: { data?: unknown }) => void): void;
  close(): void;
}
export type EventSourceCtor = new (url: string, init?: { withCredentials?: boolean }) => EventSourceLike;

export type StreamState = "connecting" | "open" | "retrying" | "ended" | "signed-out" | "closed";

export const STEP_KINDS = ["status", "thought", "tool_call", "tool_result", "payment", "error"] as const;
export const BACKOFF = { first: 1000, max: 15_000, jitter: 0.2 } as const;

export interface StepStreamOptions {
  /** Path for a given resume point, e.g. (after) => `/api/v1/agent/tasks/${id}/stream?after=${after}`. */
  url: (after: number) => string;
  after: number;
  EventSource: EventSourceCtor;
  onStep: (s: RawStep) => void;
  /** `event: end` with its status (terminal or not). */
  onEnd: (status: string) => void;
  onState?: (s: StreamState) => void;
  /** Session probe after a failed connect (401 detection). */
  probe: () => Promise<"signed-in" | "signed-out">;
  onSignedOut: () => void;
  setTimer?: (fn: () => void, ms: number) => unknown;
  clearTimer?: (h: unknown) => void;
  random?: () => number;
  /** Unix ms (for "≥ 10 s without data"). */
  now?: () => number;
  /** Page visibility (defaults to document.hidden / visibilitychange). */
  isHidden?: () => boolean;
  onVisible?: (fn: () => void) => () => void;
}

export const RETRY_NOTICE = { failures: 3, quietMs: 10_000 } as const;

const docHidden = () => typeof document !== "undefined" && document.hidden;
function docOnVisible(fn: () => void): () => void {
  if (typeof document === "undefined") return () => {};
  const h = () => {
    if (!document.hidden) fn();
  };
  document.addEventListener("visibilitychange", h);
  return () => document.removeEventListener("visibilitychange", h);
}

export function backoffDelay(failures: number, random: () => number): number {
  const base = Math.min(BACKOFF.max, BACKOFF.first * 2 ** Math.max(0, failures - 1));
  return Math.min(BACKOFF.max, Math.round(base * (1 + BACKOFF.jitter * random())));
}

export function createStepStream(o: StepStreamOptions) {
  const setTimer = o.setTimer ?? ((fn, ms) => setTimeout(fn, ms));
  const clearTimer = o.clearTimer ?? ((h) => clearTimeout(h as ReturnType<typeof setTimeout>));
  const random = o.random ?? Math.random;
  const now = o.now ?? (() => Date.now());
  const isHidden = o.isHidden ?? docHidden;
  const onVisible = o.onVisible ?? docOnVisible;
  let lastDataAt = now();
  let unwatch: (() => void) | null = null;
  let last = o.after;
  let es: EventSourceLike | null = null;
  let timer: unknown = null;
  let failures = 0;
  let stopped = false;
  const state = (s: StreamState) => {
    if (!stopped || s === "ended" || s === "signed-out" || s === "closed") o.onState?.(s);
  };

  const stop = () => {
    stopped = true;
    unwatch?.();
    unwatch = null;
    es?.close();
    es = null;
    if (timer !== null) clearTimer(timer);
    timer = null;
  };

  const gotData = () => {
    failures = 0;
    lastDataAt = now();
  };

  const reconnect = () => {
    if (stopped) return;
    if (isHidden()) {
      // Hidden tab: wait until it is visible again (no reconnect loop in the background).
      unwatch = onVisible(() => {
        unwatch?.();
        unwatch = null;
        if (!stopped) connect();
      });
      return;
    }
    connect();
  };

  const retry = () => {
    failures++;
    const loud = failures >= RETRY_NOTICE.failures && now() - lastDataAt >= RETRY_NOTICE.quietMs;
    state(loud ? "retrying" : "connecting");
    timer = setTimer(() => {
      timer = null;
      reconnect();
    }, backoffDelay(failures, random));
  };

  function connect() {
    let opened = false;
    state("connecting");
    const src = new o.EventSource(o.url(last), { withCredentials: true });
    es = src;
    src.addEventListener("open", () => {
      if (es !== src) return;
      opened = true;
      state("open");
    });
    const onData = (ev: { data?: unknown }) => {
      if (es !== src || typeof ev.data !== "string") return;
      let v: unknown;
      try {
        v = JSON.parse(ev.data);
      } catch {
        return;
      }
      gotData(); // any event (even a duplicate) proves the stream delivers
      const step = parseStep(v);
      if (!step || step.seq <= last) return;
      last = step.seq;
      o.onStep(step);
    };
    for (const k of STEP_KINDS) src.addEventListener(k, onData);
    src.addEventListener("end", (ev) => {
      if (es !== src) return;
      gotData();
      let status = "";
      try {
        const v = typeof ev.data === "string" ? (JSON.parse(ev.data) as { status?: unknown }) : null;
        status = typeof v?.status === "string" ? v.status.slice(0, 32) : "";
      } catch {
        /* malformed end: treat as non-terminal */
      }
      stop();
      state("ended");
      o.onEnd(status);
    });
    src.addEventListener("error", () => {
      if (es !== src) return;
      src.close(); // our own backoff, not the browser's auto-retry
      es = null;
      if (stopped) return;
      if (opened) return retry();
      // Never opened: maybe the session ended (EventSource cannot see the 401).
      void o.probe().then(
        (s) => {
          if (stopped) return;
          if (s === "signed-out") {
            stop();
            state("signed-out");
            o.onSignedOut();
          } else retry();
        },
        () => {
          if (!stopped) retry();
        },
      );
    });
  }

  connect();
  return {
    close() {
      stop();
      state("closed");
    },
    lastSeq: () => last,
  };
}

/**
 * After `event: end`: a terminal status stops for good; a non-terminal one (an idle stream the
 * server closed) reconnects lazily — only while the page is visible and only if a fresh read of
 * the task still says it is not terminal. Unknown task status (read failed) → stop.
 */
export function reconnectAfterEnd(p: { endStatus: string; hidden: boolean; taskStatus: string | null }, isTerminal: (s: string) => boolean): "stop" | "wait-visible" | "reconnect" {
  if (isTerminal(p.endStatus)) return "stop";
  if (p.hidden) return "wait-visible";
  if (p.taskStatus === null || isTerminal(p.taskStatus)) return "stop";
  return "reconnect";
}

/**
 * Fallback for a stream that is open but silent (a proxy that buffers or compresses
 * text/event-stream): after 6 s without a streamed step on a live task, read
 * GET /steps?after=<lastSeq> every 2 s until the stream delivers again. The reducer de-duplicates
 * by seq, so polling next to a healthy stream is harmless.
 */
export const POLL_FALLBACK = { quietMs: 6000, everyMs: 2000 } as const;

export function pollFallback(p: { live: boolean; ended: boolean; lastStepAt: number; lastPollAt: number; now: number }): boolean {
  if (!p.live || p.ended) return false;
  if (p.now - p.lastStepAt < POLL_FALLBACK.quietMs) return false;
  return p.now - p.lastPollAt >= POLL_FALLBACK.everyMs;
}
