import { problemMessage } from "./api";
import { describe, expect, it, vi } from "vitest";
import golden from "./__fixtures__/prepare-setPaused.json";
import { FIXTURE_NOW_S, FIXTURE_VAULT, calldata, preparedFor } from "./__fixtures__/prepared";
import { isVerified } from "./verifyPrepared";
import { afterEach } from "vitest";
import { CLOCK_MESSAGE, MISMATCH_MESSAGE, SignError, abortableSleep, createOwnerOpRunner, isUserRejection, runCreateVault, runOwnerOp, type OwnerOpDeps, type OwnerOpState } from "./ownerOp";

type Handler = (url: string, init: RequestInit) => Response | Promise<Response>;

function json(status: number, body: unknown, headers: Record<string, string> = {}) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "content-type": status >= 400 ? "application/problem+json" : "application/json", ...headers },
  });
}

/** A scripted fake backend: each route has a queue of handlers; the last one repeats. */
function backend(routes: Record<string, Handler[]>) {
  const calls: { url: string; init: RequestInit }[] = [];
  const fetch = vi.fn(async (input: RequestInfo | URL, init: RequestInit = {}) => {
    const url = String(input);
    calls.push({ url, init });
    const key = `${init.method ?? "GET"} ${url}`;
    const q = routes[key];
    if (!q) throw new Error(`unexpected ${key}`);
    const h = q.length > 1 ? q.shift()! : q[0]!;
    return h(url, init);
  });
  return { fetch: fetch as unknown as typeof globalThis.fetch, calls };
}

function deps(fetch: typeof globalThis.fetch, over: Partial<OwnerOpDeps> = {}) {
  const states: OwnerOpState[] = [];
  const sleeps: number[] = [];
  let n = 0;
  const d: OwnerOpDeps = {
    fetch,
    signTypedData: vi.fn(async () => "0xsig" as `0x${string}`),
    sleep: async (ms) => {
      sleeps.push(ms);
    },
    uuid: () => `key-${++n}`,
    now: () => FIXTURE_NOW_S * 1000,
    onState: (s) => states.push(s),
    ...over,
  };
  return { d, states, sleeps };
}

const prepareOk: Handler = () => json(200, golden.response);
const relayOk: Handler = () => json(200, { id: "tx1", status: "queued", txHash: null });
const vaultWith = (paused: boolean): Handler => () => json(200, { vault: "0xV", paused });
const confirm = { path: "/api/v1/vault", predicate: (b: unknown) => (b as { paused: boolean }).paused === true };

describe("runOwnerOp", () => {
  it("prepare → sign verbatim → relay → mined → indexed", async () => {
    const { fetch, calls } = backend({
      "POST /api/v1/vault/ops/prepare": [prepareOk],
      "POST /api/v1/vault/ops": [relayOk],
      "GET /api/v1/txs/tx1": [
        () => json(200, { id: "tx1", status: "sent", txHash: "0xh" }),
        () => json(200, { id: "tx1", status: "mined", txHash: "0xh", kind: "ownerOp:setPaused" }),
      ],
      "GET /api/v1/vault": [vaultWith(false), vaultWith(true)],
    });
    const { d, states } = deps(fetch);
    const out = await runOwnerOp({ op: "setPaused", params: { paused: true }, confirm, vault: FIXTURE_VAULT }, d);

    expect(out).toEqual({ state: "indexed", txId: "tx1", txHash: "0xh" });
    expect(states.map((s) => s.state)).toEqual(["preparing", "signing", "relaying", "relaying", "relaying", "mined", "indexed"]);
    expect(states[1]).toMatchObject({
      state: "signing",
      summary: {
        headline: "You are pausing your vault: every payment stops.",
        lines: [{ label: "Signature expires", value: "in 10 min", kind: "time" }],
      },
    });

    // prepare body
    expect(JSON.parse(String(calls[0]!.init.body))).toEqual({ op: "setPaused", params: { paused: true } });
    // signed the typed data from the response, converted for viem only
    const signed = (d.signTypedData as ReturnType<typeof vi.fn>).mock.calls[0]![0];
    expect(isVerified(signed)).toBe(true);
    expect(signed.typed.domain).toEqual(golden.response.typedData.domain);
    expect(signed.typed.primaryType).toBe("OwnerOp");
    expect(signed.typed.message.nonce).toBe(1n);
    // relay body + idempotency key
    const relay = calls[1]!;
    expect(new Headers(relay.init.headers).get("idempotency-key")).toBe("key-1");
    expect(JSON.parse(String(relay.init.body))).toEqual({
      data: golden.response.data,
      nonce: golden.response.nonce,
      deadline: golden.response.deadline,
      signature: "0xsig",
    });
  });

  it("user declines the signature → rejected, nothing relayed", async () => {
    const { fetch, calls } = backend({ "POST /api/v1/vault/ops/prepare": [prepareOk] });
    const err = Object.assign(new Error("User rejected the request."), { code: 4001 });
    const { d } = deps(fetch, { signTypedData: vi.fn(async () => Promise.reject(err)) });
    const out = await runOwnerOp({ op: "setPaused", params: { paused: true }, confirm, vault: FIXTURE_VAULT }, d);
    expect(out).toEqual({ state: "rejected" });
    expect(calls).toHaveLength(1);
  });

  it("a SignError reaches the user verbatim (wrong network, no wallet)", async () => {
    const { fetch } = backend({ "POST /api/v1/vault/ops/prepare": [prepareOk] });
    const { d } = deps(fetch, { signTypedData: vi.fn(async () => Promise.reject(new SignError("Switch the wallet to QDAY Aevum."))) });
    const out = await runOwnerOp({ op: "setPaused", params: { paused: true }, confirm, vault: FIXTURE_VAULT }, d);
    expect(out).toEqual({ state: "error", message: "Switch the wallet to QDAY Aevum." });
  });

  it("relay 422 simulation revert → failed with errorName", async () => {
    const { fetch } = backend({
      "POST /api/v1/vault/ops/prepare": [prepareOk],
      "POST /api/v1/vault/ops": [
        () =>
          json(422, {
            type: "urn:errand:problem:contract-revert",
            title: "ThresholdAboveLimit",
            status: 422,
            detail: "the contract rejected the operation: ThresholdAboveLimit",
            errorName: "ThresholdAboveLimit",
            requestId: "r1",
          }),
      ],
    });
    const { d } = deps(fetch);
    const out = await runOwnerOp({ op: "setPaused", params: { paused: true }, confirm, vault: FIXTURE_VAULT }, d);
    expect(out).toMatchObject({ state: "failed", errorName: "ThresholdAboveLimit", requestId: "r1" });
  });

  it("tx ends failed with errorName and reason", async () => {
    const { fetch } = backend({
      "POST /api/v1/vault/ops/prepare": [prepareOk],
      "POST /api/v1/vault/ops": [relayOk],
      "GET /api/v1/txs/tx1": [
        () => json(200, { id: "tx1", status: "failed", txHash: "0xh", errorName: "Error", reason: "ERC20: nope" }),
      ],
    });
    const { d } = deps(fetch);
    const out = await runOwnerOp({ op: "setPaused", params: { paused: true }, confirm, vault: FIXTURE_VAULT }, d);
    expect(out).toEqual({ state: "failed", txId: "tx1", txHash: "0xh", errorName: "Error", reason: "ERC20: nope", dropped: false });
  });

  it("dropped tx is failed with dropped=true", async () => {
    const { fetch } = backend({
      "POST /api/v1/vault/ops/prepare": [prepareOk],
      "POST /api/v1/vault/ops": [relayOk],
      "GET /api/v1/txs/tx1": [() => json(200, { id: "tx1", status: "dropped", txHash: null })],
    });
    const { d } = deps(fetch);
    const out = await runOwnerOp({ op: "setPaused", params: { paused: true }, confirm, vault: FIXTURE_VAULT }, d);
    expect(out).toMatchObject({ state: "failed", dropped: true });
  });

  it("honours 429 Retry-After while polling the tx, backs off 1 s → 3 s", async () => {
    const { fetch } = backend({
      "POST /api/v1/vault/ops/prepare": [prepareOk],
      "POST /api/v1/vault/ops": [relayOk],
      "GET /api/v1/txs/tx1": [
        () => json(200, { id: "tx1", status: "queued", txHash: null }),
        () => json(200, { id: "tx1", status: "queued", txHash: null }),
        () => json(429, { type: "urn:errand:problem:rate-limited-ip", title: "Too Many Requests", status: 429, detail: "x" }, { "retry-after": "7" }),
        () => json(200, { id: "tx1", status: "queued", txHash: null }),
        () => json(200, { id: "tx1", status: "queued", txHash: null }),
        () => json(200, { id: "tx1", status: "mined", txHash: "0xh" }),
      ],
      "GET /api/v1/vault": [vaultWith(true)],
    });
    const { d, sleeps } = deps(fetch);
    const out = await runOwnerOp({ op: "setPaused", params: { paused: true }, confirm, vault: FIXTURE_VAULT }, d);
    expect(out.state).toBe("indexed");
    expect(sleeps).toEqual([1000, 1500, 7000, 2250, 3000]);
  });

  it("relay POST 429 → error carrying the rate-limit problem", async () => {
    const { fetch } = backend({
      "POST /api/v1/vault/ops/prepare": [prepareOk],
      "POST /api/v1/vault/ops": [
        () =>
          json(
            429,
            { type: "urn:errand:problem:daily-relay-cap", title: "Too Many Requests", status: 429, detail: "cap" },
            { "retry-after": "3600" },
          ),
      ],
    });
    const { d } = deps(fetch);
    const out = await runOwnerOp({ op: "setPaused", params: { paused: true }, confirm, vault: FIXTURE_VAULT }, d);
    expect(out).toMatchObject({ state: "error", problem: { type: "urn:errand:problem:daily-relay-cap", retryAfter: 3600 } });
    if (out.state === "error") expect(out.message).toMatch(/daily transaction budget/);
  });

  it("network error during relay retries the SAME body with the SAME key", async () => {
    const { fetch, calls } = backend({
      "POST /api/v1/vault/ops/prepare": [prepareOk],
      "POST /api/v1/vault/ops": [
        () => {
          throw new TypeError("Failed to fetch");
        },
        relayOk,
      ],
      "GET /api/v1/txs/tx1": [() => json(200, { id: "tx1", status: "mined", txHash: "0xh" })],
      "GET /api/v1/vault": [vaultWith(true)],
    });
    const { d } = deps(fetch);
    const out = await runOwnerOp({ op: "setPaused", params: { paused: true }, confirm, vault: FIXTURE_VAULT }, d);
    expect(out.state).toBe("indexed");
    const relays = calls.filter((c) => c.url === "/api/v1/vault/ops");
    expect(relays).toHaveLength(2);
    expect(new Headers(relays[0]!.init.headers).get("idempotency-key")).toBe("key-1");
    expect(new Headers(relays[1]!.init.headers).get("idempotency-key")).toBe("key-1");
    expect(relays[1]!.init.body).toBe(relays[0]!.init.body);
  });

  it("indexer lag past 15 s → mined-not-indexed", async () => {
    const { fetch } = backend({
      "POST /api/v1/vault/ops/prepare": [prepareOk],
      "POST /api/v1/vault/ops": [relayOk],
      "GET /api/v1/txs/tx1": [() => json(200, { id: "tx1", status: "mined", txHash: "0xh" })],
      "GET /api/v1/vault": [vaultWith(false)],
    });
    const { d, sleeps } = deps(fetch);
    const out = await runOwnerOp({ op: "setPaused", params: { paused: true }, confirm, vault: FIXTURE_VAULT }, d);
    expect(out).toEqual({ state: "mined-not-indexed", txId: "tx1", txHash: "0xh" });
    expect(sleeps.reduce((a, b) => a + b, 0)).toBeLessThanOrEqual(16_000);
  });

  it("tx poll stops after 90 s with an error that keeps the tx id", async () => {
    const { fetch } = backend({
      "POST /api/v1/vault/ops/prepare": [prepareOk],
      "POST /api/v1/vault/ops": [relayOk],
      "GET /api/v1/txs/tx1": [() => json(200, { id: "tx1", status: "sent", txHash: "0xh" })],
    });
    const { d, sleeps } = deps(fetch);
    const out = await runOwnerOp({ op: "setPaused", params: { paused: true }, confirm, vault: FIXTURE_VAULT }, d);
    expect(out).toMatchObject({ state: "error", txId: "tx1", txHash: "0xh" });
    const total = sleeps.reduce((a, b) => a + b, 0);
    expect(total).toBeGreaterThanOrEqual(90_000);
    expect(total).toBeLessThan(94_000);
  });

  it("prepare failure → error with the problem", async () => {
    const { fetch } = backend({
      "POST /api/v1/vault/ops/prepare": [
        () => json(409, { type: "urn:errand:problem:vault-not-deployed", title: "ErrVaultNotDeployed", status: 409, detail: "deploy first", requestId: "q" }),
      ],
    });
    const { d } = deps(fetch);
    const out = await runOwnerOp({ op: "setPaused", params: { paused: true }, confirm, vault: FIXTURE_VAULT }, d);
    expect(out).toMatchObject({ state: "error", problem: { status: 409, requestId: "q" } });
  });

  it("each run uses a fresh idempotency key (re-submit after failure)", async () => {
    const { fetch, calls } = backend({
      "POST /api/v1/vault/ops/prepare": [prepareOk],
      "POST /api/v1/vault/ops": [relayOk],
      "GET /api/v1/txs/tx1": [() => json(200, { id: "tx1", status: "failed", txHash: null, errorName: "NonceUsed" })],
    });
    const { d } = deps(fetch);
    await runOwnerOp({ op: "setPaused", params: { paused: true }, confirm, vault: FIXTURE_VAULT }, d);
    await runOwnerOp({ op: "setPaused", params: { paused: true }, confirm, vault: FIXTURE_VAULT }, d);
    const keys = calls.filter((c) => c.url === "/api/v1/vault/ops").map((c) => new Headers(c.init.headers).get("idempotency-key"));
    expect(keys).toEqual(["key-1", "key-2"]);
    expect(calls.filter((c) => c.url === "/api/v1/vault/ops/prepare")).toHaveLength(2);
  });
});

describe("runCreateVault", () => {
  it("polls the deployment tx then waits until GET /vault stops 404-ing", async () => {
    const notFound: Handler = () =>
      json(404, { type: "urn:errand:problem:vault-not-found", title: "Not Found", status: 404, detail: "no vault" });
    const { fetch, calls } = backend({
      "POST /api/v1/vault": [() => json(200, { vault: "0xV", tx: { id: "tx9", status: "queued", txHash: null } })],
      "GET /api/v1/txs/tx9": [() => json(200, { id: "tx9", status: "mined", txHash: "0xh" })],
      "GET /api/v1/vault": [notFound, () => json(200, { vault: "0xV" })],
    });
    const { d, states } = deps(fetch);
    const out = await runCreateVault(d);
    expect(out).toEqual({ state: "indexed", txId: "tx9", txHash: "0xh" });
    expect(states[0]).toEqual({ state: "relaying" });
    expect(JSON.parse(String(calls[0]!.init.body))).toEqual({});
  });

  it("already deployed (tx null) goes straight to the read poll", async () => {
    const { fetch } = backend({
      "POST /api/v1/vault": [() => json(200, { vault: "0xV", tx: null })],
      "GET /api/v1/vault": [() => json(200, { vault: "0xV" })],
    });
    const { d } = deps(fetch);
    expect(await runCreateVault(d)).toEqual({ state: "indexed" });
  });

  it("daily-vault-cap → error with the problem", async () => {
    const { fetch } = backend({
      "POST /api/v1/vault": [
        () =>
          json(429, { type: "urn:errand:problem:daily-vault-cap", title: "Too Many Requests", status: 429, detail: "cap" }, { "retry-after": "3600" }),
      ],
    });
    const { d } = deps(fetch);
    const out = await runCreateVault(d);
    expect(out).toMatchObject({ state: "error", problem: { type: "urn:errand:problem:daily-vault-cap" } });
  });
});

describe("isUserRejection", () => {
  it.each([
    [{ code: 4001 }, true],
    [{ name: "UserRejectedRequestError" }, true],
    [{ cause: { cause: { code: 4001 } } }, true],
    [new Error("boom"), false],
    [null, false],
  ])("%j", (e, want) => {
    expect(isUserRejection(e)).toBe(want);
  });
});

describe("verification before signing", () => {
  it("a prepared payload that differs from the request is never signed", async () => {
    // The server answers a setPaused(false) request with setPaused(true) calldata.
    const { fetch, calls } = backend({ "POST /api/v1/vault/ops/prepare": [prepareOk] });
    const { d, states } = deps(fetch);
    const out = await runOwnerOp({ op: "setPaused", params: { paused: false }, confirm, vault: FIXTURE_VAULT }, d);
    expect(out).toMatchObject({ state: "error", message: MISMATCH_MESSAGE, detail: "paused differs from the request" });
    expect(d.signTypedData).not.toHaveBeenCalled();
    expect(states.map((s) => s.state)).toEqual(["preparing", "error"]);
    expect(calls).toHaveLength(1);
  });

  it("typed data for another vault is never signed", async () => {
    const { fetch } = backend({ "POST /api/v1/vault/ops/prepare": [prepareOk] });
    const { d } = deps(fetch);
    const out = await runOwnerOp(
      { op: "setPaused", params: { paused: true }, confirm, vault: "0x00000000000000000000000000000000000000B0" },
      d,
    );
    expect(out).toMatchObject({ state: "error", message: MISMATCH_MESSAGE, detail: "verifyingContract is not your vault" });
    expect(d.signTypedData).not.toHaveBeenCalled();
  });

  it("the summary comes from the decoded calldata", async () => {
    const data = calldata("setRules", [{ dailyLimit: 50_000_000n, autoApproveThreshold: 5_500_000n, paused: false }]);
    const { fetch } = backend({
      "POST /api/v1/vault/ops/prepare": [() => json(200, preparedFor(data))],
      "POST /api/v1/vault/ops": [() => json(422, { type: "urn:errand:problem:contract-revert", title: "X", status: 422, detail: "", errorName: "X" })],
    });
    const { d, states } = deps(fetch);
    await runOwnerOp(
      { op: "setRules", params: { dailyLimit: "50000000", autoApproveThreshold: "5500000", paused: false }, confirm, vault: FIXTURE_VAULT },
      d,
    );
    const signing = states.find((s) => s.state === "signing");
    expect(signing?.state === "signing" && signing.summary.text).toBe(
      "You are signing new rules for your vault. Daily limit: 50.00 tUSD8. Auto-approve up to: 5.50 tUSD8. Paused: No. Signature expires: in 10 min. This sends nothing from your wallet.",
    );
  });
});

describe("cancellation", () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it("abort mid-poll stops all fetches and emits nothing more", async () => {
    vi.useFakeTimers();
    const { fetch, calls } = backend({
      "POST /api/v1/vault/ops/prepare": [prepareOk],
      "POST /api/v1/vault/ops": [relayOk],
      "GET /api/v1/txs/tx1": [() => json(200, { id: "tx1", status: "sent", txHash: "0xh" })],
    });
    const ctrl = new AbortController();
    const states: OwnerOpState[] = [];
    const d: OwnerOpDeps = {
      fetch,
      signTypedData: vi.fn(async () => "0xsig" as `0x${string}`),
      sleep: abortableSleep,
      uuid: () => "k",
      now: () => FIXTURE_NOW_S * 1000,
      onState: (s) => states.push(s),
      signal: ctrl.signal,
    };
    const run = runOwnerOp({ op: "setPaused", params: { paused: true }, confirm, vault: FIXTURE_VAULT }, d);
    await vi.advanceTimersByTimeAsync(5_000);
    const fetchesAtAbort = calls.length;
    const statesAtAbort = states.length;
    expect(fetchesAtAbort).toBeGreaterThan(3);
    ctrl.abort();
    await vi.advanceTimersByTimeAsync(120_000);
    expect(await run).toEqual({ state: "idle" });
    expect(calls.length).toBe(fetchesAtAbort);
    expect(states.length).toBe(statesAtAbort);
  });

  it("navigating away while the wallet is open does not relay", async () => {
    const ctrl = new AbortController();
    const { fetch, calls } = backend({ "POST /api/v1/vault/ops/prepare": [prepareOk] });
    const { d } = deps(fetch, {
      signal: ctrl.signal,
      signTypedData: vi.fn(async () => {
        ctrl.abort();
        return "0xsig" as `0x${string}`;
      }),
    });
    expect(await runOwnerOp({ op: "setPaused", params: { paused: true }, confirm, vault: FIXTURE_VAULT }, d)).toEqual({ state: "idle" });
    expect(calls.map((c) => c.url)).toEqual(["/api/v1/vault/ops/prepare"]);
  });

  it("a 429 Retry-After never sleeps past the 90 s budget", async () => {
    const { fetch } = backend({
      "POST /api/v1/vault/ops/prepare": [prepareOk],
      "POST /api/v1/vault/ops": [relayOk],
      "GET /api/v1/txs/tx1": [
        () => json(429, { type: "urn:errand:problem:rate-limited-ip", title: "T", status: 429, detail: "" }, { "retry-after": "3600" }),
      ],
    });
    const { d, sleeps } = deps(fetch);
    const out = await runOwnerOp({ op: "setPaused", params: { paused: true }, confirm, vault: FIXTURE_VAULT }, d);
    expect(out.state).toBe("error");
    expect(Math.max(...sleeps)).toBeLessThanOrEqual(90_000);
    expect(sleeps.reduce((a, b) => a + b, 0)).toBeLessThanOrEqual(90_000);
  });
});

describe("createOwnerOpRunner", () => {
  it("a double start fires one prepare", async () => {
    const { fetch, calls } = backend({
      "POST /api/v1/vault/ops/prepare": [prepareOk],
      "POST /api/v1/vault/ops": [relayOk],
      "GET /api/v1/txs/tx1": [() => json(200, { id: "tx1", status: "mined", txHash: "0xh" })],
      "GET /api/v1/vault": [vaultWith(true)],
    });
    const { d } = deps(fetch);
    const runner = createOwnerOpRunner(d, () => {});
    const req = { op: "setPaused" as const, params: { paused: true }, confirm, vault: FIXTURE_VAULT };
    const [a, b] = await Promise.all([runner.start((x) => runOwnerOp(req, x)), runner.start((x) => runOwnerOp(req, x))]);
    expect(a?.state).toBe("indexed");
    expect(b).toBeNull();
    expect(calls.filter((c) => c.url === "/api/v1/vault/ops/prepare")).toHaveLength(1);
    expect(runner.busy).toBe(false);
  });

  it("abort() silences the running flow", async () => {
    vi.useFakeTimers();
    const { fetch } = backend({
      "POST /api/v1/vault/ops/prepare": [prepareOk],
      "POST /api/v1/vault/ops": [relayOk],
      "GET /api/v1/txs/tx1": [() => json(200, { id: "tx1", status: "sent", txHash: null })],
    });
    const seen: string[] = [];
    const { d } = deps(fetch, { sleep: abortableSleep });
    const runner = createOwnerOpRunner(d, (s) => seen.push(s.state));
    const p = runner.start((x) => runOwnerOp({ op: "setPaused", params: { paused: true }, confirm, vault: FIXTURE_VAULT }, x));
    await vi.advanceTimersByTimeAsync(3_000);
    const n = seen.length;
    runner.abort();
    await vi.advanceTimersByTimeAsync(100_000);
    expect(await p).toEqual({ state: "idle" });
    expect(seen.length).toBe(n);
    vi.useRealTimers();
  });
});

describe("round 2: clock, vault check, abandoned tx", () => {
  it("a deadline off for the device clock gets its own message", async () => {
    const { fetch } = backend({ "POST /api/v1/vault/ops/prepare": [prepareOk] });
    const { d } = deps(fetch, { now: () => 2_100_000_000 * 1000 });
    const out = await runOwnerOp({ op: "setPaused", params: { paused: true }, confirm, vault: FIXTURE_VAULT }, d);
    expect(out).toEqual({ state: "error", message: CLOCK_MESSAGE, detail: "deadline has passed" });
    expect(d.signTypedData).not.toHaveBeenCalled();
  });

  it("vault mismatch against the factory: refused, nothing signed", async () => {
    const { fetch } = backend({ "POST /api/v1/vault/ops/prepare": [prepareOk] });
    const { d } = deps(fetch, { checkVault: async () => "mismatch" });
    const out = await runOwnerOp({ op: "setPaused", params: { paused: true }, confirm, vault: FIXTURE_VAULT }, d);
    expect(out).toMatchObject({ state: "error", message: MISMATCH_MESSAGE });
    expect(d.signTypedData).not.toHaveBeenCalled();
  });

  it("vault unverifiable (RPC down): proceeds, and the summary says so", async () => {
    const { fetch } = backend({
      "POST /api/v1/vault/ops/prepare": [prepareOk],
      "POST /api/v1/vault/ops": [() => json(422, { type: "urn:errand:problem:contract-revert", title: "X", status: 422, detail: "", errorName: "X" })],
    });
    const { d, states } = deps(fetch, { checkVault: async () => "unverified" });
    await runOwnerOp({ op: "setPaused", params: { paused: true }, confirm, vault: FIXTURE_VAULT }, d);
    expect(d.signTypedData).toHaveBeenCalledTimes(1);
    const signing = states.find((s) => s.state === "signing");
    expect(signing?.state === "signing" && signing.summary.lines).toContainEqual({
      label: "Vault",
      value: "could not independently verify the vault address",
      kind: "text",
    });
  });

  it("abort after the relay accepted the tx hands the id over", async () => {
    vi.useFakeTimers();
    const { fetch } = backend({
      "POST /api/v1/vault/ops/prepare": [prepareOk],
      "POST /api/v1/vault/ops": [relayOk],
      "GET /api/v1/txs/tx1": [() => json(200, { id: "tx1", status: "sent", txHash: null })],
    });
    const ctrl = new AbortController();
    const abandoned: string[] = [];
    const { d } = deps(fetch, { sleep: abortableSleep, signal: ctrl.signal, onAbandoned: (id) => abandoned.push(id) });
    const run = runOwnerOp({ op: "setPaused", params: { paused: true }, confirm, vault: FIXTURE_VAULT }, d);
    await vi.advanceTimersByTimeAsync(2_000);
    ctrl.abort();
    await vi.advanceTimersByTimeAsync(10_000);
    expect(await run).toEqual({ state: "idle" });
    expect(abandoned).toEqual(["tx1"]);
    vi.useRealTimers();
  });

  it("the backend's deadline-expired problem has its own copy", () => {
    expect(problemMessage({ type: "urn:errand:problem:deadline-expired", title: "ErrDeadlineExpired", status: 400, detail: "x" })).toBe(
      "That took too long to sign. Start again.",
    );
  });
});
