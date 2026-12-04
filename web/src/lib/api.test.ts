import { afterEach, describe, expect, it, vi } from "vitest";
import {
  ApiError,
  NetworkError,
  apiFetch,
  formatRetryAfter,
  parseProblem,
  problemKind,
  problemMessage,
  setUnauthorizedHandler,
} from "./api";

function problemResponse(status: number, body: Record<string, unknown>, headers: Record<string, string> = {}) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "content-type": "application/problem+json", ...headers },
  });
}

afterEach(() => setUnauthorizedHandler(null));

describe("apiFetch", () => {
  it("calls same-origin relative paths with credentials and JSON body", async () => {
    const fetch = vi.fn(async () => new Response(JSON.stringify({ ok: 1 }), { status: 200 }));
    const out = await apiFetch<{ ok: number }>("/api/v1/vault/ops/prepare", {
      method: "POST",
      json: { op: "setPaused", params: { paused: true } },
      idempotencyKey: "k-1",
      fetch,
    });
    expect(out).toEqual({ ok: 1 });
    const [url, init] = fetch.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe("/api/v1/vault/ops/prepare");
    expect(init.credentials).toBe("same-origin");
    expect(init.method).toBe("POST");
    expect(init.body).toBe('{"op":"setPaused","params":{"paused":true}}');
    const h = new Headers(init.headers);
    expect(h.get("content-type")).toBe("application/json");
    expect(h.get("idempotency-key")).toBe("k-1");
  });

  it("refuses absolute URLs", async () => {
    await expect(apiFetch("https://evil.example/v1", { fetch: vi.fn() })).rejects.toThrow(/relative/);
  });

  it("returns undefined for 204", async () => {
    const fetch = vi.fn(async () => new Response(null, { status: 204 }));
    await expect(apiFetch("/api/v1/auth/logout", { method: "POST", fetch })).resolves.toBeUndefined();
  });

  it("parses a contract-revert problem with reason", async () => {
    const fetch = vi.fn(async () =>
      problemResponse(422, {
        type: "urn:errand:problem:contract-revert",
        title: "Error",
        status: 422,
        detail: "the contract rejected the operation: ERC20: transfer amount exceeds balance",
        errorName: "Error",
        reason: "ERC20: transfer amount exceeds balance",
        txId: "6f1c",
        requestId: "9f2a4c1e5b7d8a03",
      }),
    );
    const err = await apiFetch("/api/v1/vault/ops", { method: "POST", fetch }).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    const p = (err as ApiError).problem;
    expect(p).toMatchObject({
      type: "urn:errand:problem:contract-revert",
      status: 422,
      errorName: "Error",
      reason: "ERC20: transfer amount exceeds balance",
      requestId: "9f2a4c1e5b7d8a03",
      txId: "6f1c",
    });
    expect(problemKind(p)).toBe("contract-revert");
  });

  it("drops non-string fields from a hostile problem body", async () => {
    const fetch = vi.fn(async () =>
      problemResponse(400, { type: 7, title: { x: 1 }, status: "400", detail: ["<b>"], errorName: null }),
    );
    const err = (await apiFetch("/api/v1/x", { fetch }).catch((e: unknown) => e)) as ApiError;
    expect(err.problem.status).toBe(400);
    expect(err.problem.type).toBe("about:blank");
    expect(typeof err.problem.title).toBe("string");
    expect(err.problem.detail).toBe("");
    expect(err.problem.errorName).toBeUndefined();
  });

  it("synthesises a problem for a non-JSON error", async () => {
    const fetch = vi.fn(async () => new Response("<html>bad gateway</html>", { status: 502, statusText: "Bad Gateway" }));
    const err = (await apiFetch("/api/v1/vault", { fetch }).catch((e: unknown) => e)) as ApiError;
    expect(err.problem).toMatchObject({ status: 502, type: "about:blank" });
    expect(err.problem.detail).not.toContain("<html>");
  });

  it("401 notifies the global signed-out handler", async () => {
    const onUnauth = vi.fn();
    setUnauthorizedHandler(onUnauth);
    const fetch = vi.fn(async () =>
      problemResponse(401, { type: "urn:errand:problem:unauthorized", title: "Unauthorized", status: 401, detail: "no session" }),
    );
    await expect(apiFetch("/api/v1/vault", { fetch })).rejects.toBeInstanceOf(ApiError);
    expect(onUnauth).toHaveBeenCalledTimes(1);
  });

  it("reads Retry-After on 429", async () => {
    const fetch = vi.fn(async () =>
      problemResponse(
        429,
        { type: "urn:errand:problem:rate-limited-owner", title: "Too Many Requests", status: 429, detail: "slow down" },
        { "retry-after": "12" },
      ),
    );
    const err = (await apiFetch("/api/v1/vault/ops", { method: "POST", fetch }).catch((e: unknown) => e)) as ApiError;
    expect(err.problem.retryAfter).toBe(12);
    expect(problemKind(err.problem)).toBe("rate-limited-owner");
  });

  it("wraps transport failures in NetworkError", async () => {
    const fetch = vi.fn(async () => {
      throw new TypeError("Failed to fetch");
    });
    await expect(apiFetch("/api/v1/vault", { fetch })).rejects.toBeInstanceOf(NetworkError);
  });
});

describe("parseProblem fields", () => {
  it("keeps well-formed validation fields, capped, and drops the rest", async () => {
    const res = new Response(
      JSON.stringify({
        type: "urn:errand:problem:validation-failed",
        title: "Bad",
        status: 400,
        detail: "d",
        fields: [{ field: "budgetUsd", message: "must be positive" }, { field: 3, message: "x" }, "junk", { field: "merchants", message: "m".repeat(500) }],
      }),
      { status: 400, headers: { "content-type": "application/problem+json" } },
    );
    const p = await parseProblem(res);
    expect(p.fields).toEqual([
      { field: "budgetUsd", message: "must be positive" },
      { field: "merchants", message: "m".repeat(200) },
    ]);
  });
});

describe("problemMessage", () => {
  const base = { title: "Too Many Requests", status: 429, detail: "x" };
  it.each([
    ["urn:errand:problem:rate-limited-ip", 30, "Too many requests from your network. Try again in 30 s."],
    ["urn:errand:problem:rate-limited-owner", 5, "You are sending changes faster than one owner may. Try again in 5 s."],
    ["urn:errand:problem:rate-limited-task", 61, "This task hit its operation limit. Try again in 1 min 1 s."],
    ["urn:errand:problem:daily-vault-cap", 3600, "The demo's daily budget for new vaults is used up. Try again in 1 h."],
    ["urn:errand:problem:daily-relay-cap", 3600, "The demo relayer's daily transaction budget is used up. Try again in 1 h."],
    ["urn:errand:problem:agent-runs-hourly", 900, "You started the most agent runs allowed in an hour. Try again in 15 min."],
    ["urn:errand:problem:agent-runs-daily", 3600, "The demo's agent runs for today are used up. Try again in 1 h."],
    ["urn:errand:problem:agent-drafts-daily", 3600, "You drafted the most tasks allowed in 24 hours. Try again in 1 h."],
    ["urn:errand:problem:agent-drafts-global", 3600, "The demo's task drafts for today are used up. Try again in 1 h."],
    ["urn:errand:problem:some-new-limit", 7, "Slow down. Try again in 7 s."],
  ])("%s", (type, retryAfter, want) => {
    expect(problemMessage({ ...base, type, retryAfter })).toBe(want);
  });

  it("uses reason, then errorName, then detail for other problems", () => {
    expect(
      problemMessage({ type: "urn:errand:problem:contract-revert", title: "Error", status: 422, detail: "d", errorName: "Error", reason: "nope" }),
    ).toBe("The contract rejected the operation: nope");
    expect(
      problemMessage({ type: "urn:errand:problem:contract-revert", title: "ThresholdAboveLimit", status: 422, detail: "d", errorName: "ThresholdAboveLimit" }),
    ).toBe("The contract rejected the operation: ThresholdAboveLimit");
    expect(problemMessage({ type: "urn:errand:problem:bad-request", title: "Bad Request", status: 400, detail: "params is required" })).toBe(
      "params is required",
    );
  });

  it("agent problems get our copy, never the detail (which may name env vars)", () => {
    const p = (type: string, status: number) => problemMessage({ type: `urn:errand:problem:${type}`, title: "t", status, detail: "missing: ANTHROPIC_API_KEY" });
    expect(p("agent-unavailable", 503)).toBe("The agent is not configured on this server.");
    expect(p("agent-task-status", 409)).toBe("This draft is no longer open. Start a new task.");
    expect(p("agent-merchant-not-allowed", 400)).toMatch(/not on your vault's allowlist/);
    expect(p("merchant-unavailable", 502)).toBe("The merchant could not be reached.");
    expect(p("agent-intent-expired", 409)).not.toContain("ANTHROPIC");
  });

  it("formatRetryAfter", () => {
    expect(formatRetryAfter(undefined)).toBe("a moment");
    expect(formatRetryAfter(1)).toBe("1 s");
    expect(formatRetryAfter(120)).toBe("2 min");
    expect(formatRetryAfter(7200)).toBe("2 h");
  });
});
