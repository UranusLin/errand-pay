/**
 * Same-origin client for the Errand API (docs/api.md). The browser always calls relative
 * `/api/v1/...` paths; Next rewrites them to the backend so the SameSite=Lax session cookie
 * and the Origin check both work.
 */

export interface ApiProblem {
  type: string;
  title: string;
  status: number;
  detail: string;
  errorName?: string;
  reason?: string;
  retryAfter?: number;
  requestId?: string;
  txId?: string;
}

export class ApiError extends Error {
  override name = "ApiError";
  constructor(readonly problem: ApiProblem) {
    super(problem.detail || problem.title);
  }
}

/** The request never produced an HTTP response (offline, proxy down, aborted). */
export class NetworkError extends Error {
  override name = "NetworkError";
}

type UnauthorizedHandler = () => void;
let onUnauthorized: UnauthorizedHandler | null = null;

/** Registers the global "signed out" reaction to any 401. */
export function setUnauthorizedHandler(fn: UnauthorizedHandler | null) {
  onUnauthorized = fn;
}

export interface ApiInit {
  method?: "GET" | "POST";
  json?: unknown;
  idempotencyKey?: string;
  signal?: AbortSignal;
  fetch?: typeof fetch;
  /** Do not call the global 401 handler (probes that must stay silent). */
  silent401?: boolean;
}

const str = (v: unknown): string | undefined => (typeof v === "string" ? v : undefined);

function retryAfterOf(res: Response): number | undefined {
  const h = res.headers.get("retry-after");
  if (h && /^\d{1,7}$/.test(h)) return Number(h);
  return undefined;
}

/** Builds a typed ApiProblem from any error response; unknown fields are dropped, never trusted. */
export async function parseProblem(res: Response): Promise<ApiProblem> {
  let body: Record<string, unknown> = {};
  const ct = res.headers.get("content-type") ?? "";
  if (ct.includes("json")) {
    try {
      const v: unknown = await res.json();
      if (v && typeof v === "object" && !Array.isArray(v)) body = v as Record<string, unknown>;
    } catch {
      /* not JSON after all */
    }
  }
  const p: ApiProblem = {
    type: str(body.type) ?? "about:blank",
    title: str(body.title) ?? (res.statusText || `HTTP ${res.status}`),
    status: res.status,
    detail: str(body.detail) ?? "",
  };
  const errorName = str(body.errorName);
  const reason = str(body.reason);
  const requestId = str(body.requestId) ?? res.headers.get("x-request-id") ?? undefined;
  const txId = str(body.txId);
  const retryAfter = retryAfterOf(res);
  if (errorName) p.errorName = errorName;
  if (reason) p.reason = reason;
  if (requestId) p.requestId = requestId;
  if (txId) p.txId = txId;
  if (retryAfter !== undefined) p.retryAfter = retryAfter;
  return p;
}

export async function apiFetch<T>(path: string, init: ApiInit = {}): Promise<T> {
  if (!path.startsWith("/api/")) throw new Error(`apiFetch takes a relative /api/ path, got ${path}`);
  const f = init.fetch ?? globalThis.fetch;
  const headers = new Headers({ accept: "application/json, application/problem+json" });
  if (init.json !== undefined) headers.set("content-type", "application/json");
  if (init.idempotencyKey) headers.set("idempotency-key", init.idempotencyKey);
  let res: Response;
  try {
    res = await f(path, {
      method: init.method ?? "GET",
      headers,
      body: init.json === undefined ? undefined : JSON.stringify(init.json),
      credentials: "same-origin",
      cache: "no-store",
      signal: init.signal,
    });
  } catch (e) {
    if (e instanceof DOMException && e.name === "AbortError") throw e;
    throw new NetworkError(e instanceof Error ? e.message : "network error");
  }
  if (!res.ok) {
    const problem = await parseProblem(res);
    if (res.status === 401 && !init.silent401) onUnauthorized?.();
    throw new ApiError(problem);
  }
  if (res.status === 204) return undefined as T;
  const text = await res.text();
  return (text ? JSON.parse(text) : undefined) as T;
}

/** The last segment of the problem type URI: "urn:errand:problem:rate-limited-ip" → "rate-limited-ip". */
export function problemKind(p: Pick<ApiProblem, "type">): string {
  const i = p.type.lastIndexOf(":");
  return i >= 0 ? p.type.slice(i + 1) : p.type;
}

export function formatRetryAfter(s: number | undefined): string {
  if (s === undefined) return "a moment";
  if (s < 60) return `${s} s`;
  if (s < 3600) {
    const m = Math.floor(s / 60);
    const r = s % 60;
    return r ? `${m} min ${r} s` : `${m} min`;
  }
  const h = Math.round(s / 3600);
  return `${h} h`;
}

export const RATE_LIMIT_KINDS = [
  "rate-limited-ip",
  "rate-limited-owner",
  "rate-limited-task",
  "daily-vault-cap",
  "daily-relay-cap",
] as const;

export function isRateLimited(p: ApiProblem): boolean {
  return p.status === 429 || (RATE_LIMIT_KINDS as readonly string[]).includes(problemKind(p));
}

/** One plain-text sentence for a problem. Never HTML; server text is shown as text only. */
export function problemMessage(p: ApiProblem): string {
  const wait = `Try again in ${formatRetryAfter(p.retryAfter)}.`;
  switch (problemKind(p)) {
    case "rate-limited-ip":
      return `Too many requests from your network. ${wait}`;
    case "rate-limited-owner":
      return `You are sending changes faster than one owner may. ${wait}`;
    case "rate-limited-task":
      return `This task hit its operation limit. ${wait}`;
    case "daily-vault-cap":
      return `The demo's daily budget for new vaults is used up. ${wait}`;
    case "daily-relay-cap":
      return `The demo relayer's daily transaction budget is used up. ${wait}`;
  }
  if (problemKind(p) === "deadline-expired") return "That took too long to sign. Start again.";
  if (problemKind(p) === "bad-signer") {
    return "That signature isn't from the account you signed in with. Switch account in your wallet, or sign out and sign in again.";
  }
  if (p.reason) return `The contract rejected the operation: ${p.reason}`;
  if (p.errorName) return `The contract rejected the operation: ${p.errorName}`;
  if (p.status === 401) return "Your session ended. Sign in again.";
  if (p.status === 500) return "Something went wrong on the server.";
  if (p.status === 503) return "The chain or the server is unavailable right now. Try again shortly.";
  return p.detail || p.title;
}

/** Message for anything thrown by apiFetch (or elsewhere). */
export function errorMessage(e: unknown): string {
  if (e instanceof ApiError) return problemMessage(e.problem);
  if (e instanceof NetworkError) return "Can't reach the Errand API. Check your connection and try again.";
  return "Something went wrong.";
}
