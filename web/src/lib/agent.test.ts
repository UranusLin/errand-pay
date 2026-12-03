import { describe, expect, it, vi } from "vitest";
import goHashes from "./__fixtures__/go-hashes.json";
import { FIXTURE_NOW_S, FIXTURE_VAULT, calldata, preparedFor } from "./__fixtures__/prepared";
import {
  confirmAndPrepare,
  constraintsCanonicalJson,
  constraintsHash,
  intentStructHash,
  RATE_MESSAGE,
  RULES_MISMATCH_MESSAGE,
  constraintsLine,
  countdown,
  createTaskParams,
  draftToForm,
  effectiveStatus,
  failureRefs,
  parseDraftResponse,
  parseTask,
  setBlockedDemo,
  sortMerchants,
  toConfirmInput,
  validateForm,
  type ConfirmInput,
  type ConfirmResponse,
  type Draft,
} from "./agent";
import { CLOCK_MESSAGE, MISMATCH_MESSAGE, runOwnerOp, type OwnerOpDeps, type OwnerOpState } from "./ownerOp";

const AEVUM = "0x90F79bf6EB2c4f870365E785982E1f101E93b906";
const SHADY = "0x15d34AAf54267DB7D7c367839AAf71A00a2C6A65";
const SESSION = "0x9965507D1a55bcC2695C58ba16FB37d819B0A4dc";
const TASK_ID = `0x${"11".repeat(32)}`;
const UUID = "5b0c2a7e-1d2f-4c3b-9a8e-7f6d5c4b3a21";

const draft: Draft = {
  constraints: { kind: "flight", origin: "tpe", destination: "NRT", date: "2026-12-20", cabin: "economy", adults: 1, maxStops: 1, note: "" },
  budgetUsd: "300.00",
  merchants: [
    { name: "Aevum Air", merchant: AEVUM, rate: "0.01", allowlisted: true, rateMismatch: false },
    { name: "ShadyFly", merchant: SHADY, rate: "0.01", allowlisted: false, rateMismatch: false },
  ],
  questions: [],
  warnings: [],
};

describe("draft → form → confirm body", () => {
  it("defaults: upper-cased route, max per purchase = budget, 60 min, allowlisted merchants only", () => {
    const v = draftToForm(draft);
    expect(v).toMatchObject({ origin: "TPE", destination: "NRT", maxPerPurchaseUsd: "300.00", expiryMinutes: "60", merchants: [AEVUM], allowBlockedDemo: false });
  });

  it("the blocked-purchase demo pre-selects non-allowlisted merchants and unticks them when off", () => {
    const on = setBlockedDemo(draftToForm(draft), draft.merchants, true);
    expect(on.merchants).toEqual([AEVUM, SHADY]);
    expect(on.allowBlockedDemo).toBe(true);
    expect(setBlockedDemo(on, draft.merchants, false).merchants).toEqual([AEVUM]);
  });

  it("validates like the backend", () => {
    const v = draftToForm(draft);
    const today = "2026-12-03";
    expect(validateForm(v, draft.merchants, today, "0.01")).toEqual({});
    const bad = validateForm(
      { ...v, origin: "TP", destination: "TPE", date: "2026-12-01", budgetUsd: "1.234", maxPerPurchaseUsd: "0", expiryMinutes: "10", merchants: [] },
      draft.merchants,
      today,
      "0.01",
    );
    expect(Object.keys(bad).sort()).toEqual(["budgetUsd", "date", "expiryMinutes", "maxPerPurchaseUsd", "merchants", "origin"]);
    expect(validateForm({ ...v, origin: "TPE", destination: "TPE" }, draft.merchants, today, null).destination).toMatch(/different/);
    expect(validateForm({ ...v, maxPerPurchaseUsd: "300.01" }, draft.merchants, today, null).maxPerPurchaseUsd).toBe("Can't be more than the budget.");
    expect(validateForm({ ...v, merchants: [SHADY] }, draft.merchants, today, null).merchants).toMatch(/not on your allowlist/);
    expect(validateForm({ ...v, merchants: [SHADY], allowBlockedDemo: true }, draft.merchants, today, null).merchants).toBeUndefined();
    expect(validateForm({ ...v, budgetUsd: "0.001" }, draft.merchants, today, null).budgetUsd).toBeDefined();
    expect(validateForm({ ...v, note: " window seat " }, draft.merchants, today, null).note).toBeUndefined(); // trimmed on send
    expect(validateForm({ ...v, note: "a\u202Eb" }, draft.merchants, today, null).note).toBeDefined();
    expect(validateForm({ ...v, note: "two\nlines" }, draft.merchants, today, null).note).toBeDefined();
  });

  it("the confirm body is canonical: cents, upper-case IATA, merchants sorted bytewise ascending", () => {
    const v = { ...setBlockedDemo(draftToForm(draft), draft.merchants, true), budgetUsd: "300", maxPerPurchaseUsd: "120.5" };
    const body = toConfirmInput(v);
    expect(body.budgetUsd).toBe("300.00");
    expect(body.maxPerPurchaseUsd).toBe("120.50");
    expect(body.merchants).toEqual([SHADY, AEVUM]); // 0x15… < 0x90…
    expect(sortMerchants([AEVUM.toLowerCase(), SHADY, AEVUM])).toEqual([SHADY, AEVUM]);
  });
});

/* ------------------------------------------------------------------ createTask signing */

const input: ConfirmInput = {
  constraints: { kind: "flight", origin: "TPE", destination: "NRT", date: "2026-12-20", cabin: "economy", adults: 1, maxStops: 1, note: "" },
  budgetUsd: "300.00",
  maxPerPurchaseUsd: "200.00",
  merchants: [SHADY, AEVUM],
  expiryMinutes: 30,
  allowBlockedDemo: true,
};
const EXPIRY = FIXTURE_NOW_S + 30 * 60;
const CHASH = constraintsHash(input.constraints);
const GOOD_PARAMS = {
  taskId: TASK_ID,
  sessionKey: SESSION,
  budget: "3000000",
  hotAllowance: "0",
  expiry: String(EXPIRY),
  merchants: [SHADY, AEVUM],
  maxPerPurchase: "2000000",
  constraintsHash: CHASH,
};

function intentCalldata(over: Partial<Record<string, unknown>> = {}) {
  return calldata("createTask", [
    {
      taskId: TASK_ID,
      sessionKey: SESSION,
      budget: 3_000_000n,
      hotAllowance: 0n,
      expiry: BigInt(EXPIRY),
      merchants: [SHADY, AEVUM],
      maxPerPurchase: 2_000_000n,
      constraintsHash: CHASH,
      ...over,
    },
  ]);
}

function confirmBody(over: Partial<ConfirmResponse> = {}, data = intentCalldata()): ConfirmResponse {
  return {
    taskId: TASK_ID,
    sessionKey: SESSION,
    intentHash: intentStructHash(GOOD_PARAMS),
    budget: "3000000",
    maxPerPurchase: "2000000",
    expiry: EXPIRY,
    merchants: [SHADY, AEVUM],
    rate: "0.01",
    prepared: preparedFor(data),
    ...over,
  };
}

function json(status: number, body: unknown) {
  return new Response(JSON.stringify(body), { status, headers: { "content-type": status >= 400 ? "application/problem+json" : "application/json" } });
}

function run(body: unknown, opts: { shownRate?: string; inputOver?: Partial<ConfirmInput>; display?: Record<string, string> } = {}) {
  const calls: string[] = [];
  const fetch = vi.fn(async (u: RequestInfo | URL, init: RequestInit = {}) => {
    const key = `${init.method ?? "GET"} ${String(u)}`;
    calls.push(key);
    if (key === `POST /api/v1/agent/tasks/${UUID}/confirm`) return json(200, body);
    if (key === "POST /api/v1/vault/ops") return json(200, { id: "tx1", status: "queued", txHash: null });
    if (key === "GET /api/v1/txs/tx1") return json(200, { id: "tx1", status: "mined", txHash: `0x${"aa".repeat(32)}` });
    if (key === `GET /api/v1/tasks/${TASK_ID}`) return json(200, { taskId: TASK_ID, status: "open" });
    throw new Error(`unexpected ${key}`);
  }) as unknown as typeof globalThis.fetch;
  const states: OwnerOpState[] = [];
  const signTypedData = vi.fn(async () => "0xsig" as `0x${string}`);
  const deps: OwnerOpDeps = {
    fetch,
    signTypedData,
    sleep: async () => {},
    uuid: () => "k",
    now: () => FIXTURE_NOW_S * 1000,
    onState: (s) => states.push(s),
  };
  const inp = { ...input, ...opts.inputOver };
  const out = runOwnerOp(
    {
      op: "createTask",
      prepare: confirmAndPrepare(UUID, inp, opts.shownRate ?? "0.01"),
      confirm: { path: "/unused", predicate: () => false },
      vault: FIXTURE_VAULT,
      display: opts.display ?? { usdBudget: inp.budgetUsd, usdMaxPerPurchase: inp.maxPerPurchaseUsd, rate: "0.01" },
      names: { [AEVUM.toLowerCase()]: "Aevum Air", [SHADY.toLowerCase()]: "ShadyFly" },
    },
    deps,
  );
  return { out, states, signTypedData, calls };
}

describe("createTask with an injected prepared payload (confirm)", () => {
  it("happy path: verified against the form, summary leads with the budget, signed, relayed, indexed via GET /tasks/{taskId}", async () => {
    const { out, states, signTypedData, calls } = run(confirmBody());
    expect(await out).toMatchObject({ state: "indexed", txId: "tx1" });
    expect(signTypedData).toHaveBeenCalledOnce();
    const signing = states.find((s) => s.state === "signing");
    if (signing?.state !== "signing") throw new Error("no signing state");
    expect(signing.summary.headline).toBe("You are authorising up to $300.00 (= 3.00 tUSD8) for this task.");
    expect(signing.summary.lines.map((l) => l.label).slice(0, 5)).toEqual(["Budget", "Max per purchase", "Task expires", "Merchant 1", "Merchant 2"]);
    expect(signing.summary.lines[2]!.value).toMatch(/\(in 30 min\)$/);
    expect(signing.summary.lines[3]).toMatchObject({ value: SHADY, note: 'labelled "ShadyFly" by the directory' });
    expect(signing.summary.lines).toContainEqual(expect.objectContaining({ label: "Session key", value: SESSION }));
    expect(signing.summary.lines).toContainEqual(expect.objectContaining({ label: "Constraints hash", value: CHASH }));
    expect(signing.summary.footer).toBe("This sends nothing from your wallet.");
    expect(calls).toContain(`GET /api/v1/tasks/${TASK_ID}`);
    // No call to the generic prepare endpoint.
    expect(calls.some((c) => c.includes("/vault/ops/prepare"))).toBe(false);
  });

  /** Runs to the end and returns the mismatch detail, asserting nothing was signed or relayed. */
  const refusedDetail = async (r: ReturnType<typeof run>): Promise<string> => {
    const s = await r.out;
    expect(s.state).toBe("error");
    expect(r.signTypedData).not.toHaveBeenCalled();
    expect(r.calls).not.toContain("POST /api/v1/vault/ops");
    if (s.state !== "error") return "";
    expect(s.message).toBe(MISMATCH_MESSAGE);
    return s.detail ?? "";
  };

  it("calldata with merchants in another order than the sorted request → refused", async () => {
    expect(await refusedDetail(run(confirmBody({}, intentCalldata({ merchants: [AEVUM, SHADY] }))))).toMatch(/merchants differ/);
  });

  it("an unsorted response merchant list → refused before verification", async () => {
    expect(await refusedDetail(run(confirmBody({ merchants: [AEVUM, SHADY] })))).toMatch(/merchants differ from the ones you ticked/);
  });

  it("a merchant the owner did not tick → refused", async () => {
    const third = "0x976EA74026E726554dB657fA54763abd0C3a0aa9";
    expect(await refusedDetail(run(confirmBody({ merchants: [SHADY, AEVUM, third] })))).toMatch(/merchants differ/);
  });

  it("USD mismatch: the calldata budget does not convert from the USD the owner saw → refused", async () => {
    expect(await refusedDetail(run(confirmBody({}, intentCalldata({ budget: 3_100_000n }))))).toMatch(/budget/);
  });

  it("USD mismatch: the response claims another budget → refused before verification", async () => {
    expect(await refusedDetail(run(confirmBody({ budget: "3100000" })))).toMatch(/budget differs/);
  });

  it("USD mismatch: the displayed USD does not convert to the signed amount → refused by verifyPrepared", async () => {
    expect(await refusedDetail(run(confirmBody(), { display: { usdBudget: "310.00", usdMaxPerPurchase: "200.00", rate: "0.01" } }))).toMatch(/USD budget/);
  });

  it("a rate other than the one the form showed → refused", async () => {
    expect(await refusedDetail(run(confirmBody({ rate: "0.02", budget: "6000000", maxPerPurchase: "4000000" })))).toMatch(/rate/);
  });

  it("hotAllowance ≠ 0 → refused", async () => {
    expect(await refusedDetail(run(confirmBody({}, intentCalldata({ hotAllowance: 1n }))))).toMatch(/hotAllowance/);
  });

  it("a max per purchase other than the owner's → refused", async () => {
    expect(await refusedDetail(run(confirmBody({}, intentCalldata({ maxPerPurchase: 3_000_000n }))))).toMatch(/maxPerPurchase/);
  });

  it("a task expiry far beyond the minutes chosen → refused", async () => {
    expect(await refusedDetail(run(confirmBody({ expiry: EXPIRY + 3600 }, intentCalldata({ expiry: BigInt(EXPIRY + 3600) }))))).toMatch(/expiry/);
  });

  it("calldata whose expiry differs from the response → refused", async () => {
    expect(await refusedDetail(run(confirmBody({}, intentCalldata({ expiry: BigInt(EXPIRY - 60) }))))).toMatch(/expiry/);
  });

  it("a session key in the calldata other than the response's → refused", async () => {
    expect(await refusedDetail(run(confirmBody({}, intentCalldata({ sessionKey: AEVUM }))))).toMatch(/sessionKey/);
  });

  it("a different call than createTask → refused", async () => {
    const r = run(confirmBody({}, calldata("setPaused", [true])));
    expect(await refusedDetail(r)).toMatch(/createTask/);
    expect(r.calls).toHaveLength(1);
  });

  it("a malformed confirm response → refused", async () => {
    const r = run({ ...confirmBody(), taskId: "0x12" });
    expect(await refusedDetail(r)).toMatch(/taskId/);
    expect(r.calls).toHaveLength(1);
  });

  it("a confirm problem (409 agent-task-status) is an error with our copy, not a mismatch", async () => {
    const r = run({});
    const fetch = vi.fn(async () => json(409, { type: "urn:errand:problem:agent-task-status", title: "x", status: 409, detail: "x" }));
    const s = await runOwnerOp(
      { op: "createTask", prepare: confirmAndPrepare(UUID, input, "0.01"), confirm: { path: "/x", predicate: () => true }, vault: FIXTURE_VAULT },
      { fetch: fetch as unknown as typeof globalThis.fetch, signTypedData: vi.fn(), sleep: async () => {}, uuid: () => "k", now: () => FIXTURE_NOW_S * 1000 },
    );
    expect(s).toMatchObject({ state: "error", message: "This draft is no longer open. Start a new task." });
    void r;
  });

  it("constraints hash recomputed from what the owner confirmed: a different hash in the calldata is refused", async () => {
    const other = constraintsHash({ ...input.constraints, maxStops: 2 });
    const r = run(confirmBody({}, intentCalldata({ constraintsHash: other })));
    const s = await r.out;
    expect(s).toMatchObject({ state: "error", message: RULES_MISMATCH_MESSAGE });
    expect(r.signTypedData).not.toHaveBeenCalled();
  });

  it("a response intentHash that is not the hash of the verified fields is refused", async () => {
    expect(await refusedDetail(run(confirmBody({ intentHash: `0x${"33".repeat(32)}` })))).toMatch(/intent hash/);
  });

  it("a rate above 1 tUSD8 per USD is refused as unexpected", async () => {
    const r = run(confirmBody({ rate: "2", budget: "600000000", maxPerPurchase: "400000000" }), { shownRate: "2" });
    expect(await r.out).toMatchObject({ state: "error", message: RATE_MESSAGE });
  });

  it("an expiry off only because the device clock is wrong gets the clock message", async () => {
    // The server is consistent (expiry = its now + 30 min, deadline = its now + 10 min), our clock is 2 h behind.
    const serverNow = FIXTURE_NOW_S + 7200;
    const data = intentCalldata({ expiry: BigInt(serverNow + 1800) });
    const body = confirmBody({ expiry: serverNow + 1800, prepared: preparedFor(data, { deadline: String(serverNow + 600) }) }, data);
    expect(await run(body).out).toMatchObject({ state: "error", message: CLOCK_MESSAGE });
  });

  it("createTaskParams builds the request from the form, never from the response's amounts", () => {
    const p = createTaskParams(input, confirmBody(), "0.01", FIXTURE_NOW_S);
    expect(p).toEqual({
      taskId: TASK_ID,
      sessionKey: SESSION,
      budget: "3000000",
      hotAllowance: "0",
      maxPerPurchase: "2000000",
      expiry: String(EXPIRY),
      merchants: [SHADY, AEVUM],
      constraintsHash: CHASH,
    });
  });
});

/* ------------------------------------------------------------------ views */

describe("hashes match the Go implementation (vectors printed from core/commerce and core/eip712)", () => {
  it.each(goHashes.constraints.map((v) => [v.hash, v]))("%s", (_h, v) => {
    const c = v.constraints as Parameters<typeof constraintsHash>[0];
    expect(constraintsCanonicalJson(c)).toBe(v.json);
    expect(constraintsHash(c)).toBe(v.hash);
  });
  it("intent struct hash", () => {
    const { hash, ...fields } = goHashes.intent;
    expect(intentStructHash(fields)).toBe(hash);
  });
});

describe("merchantsInProblem", () => {
  it("names refused merchants only by validated address from the merchants field", async () => {
    const { merchantsInProblem } = await import("./agent");
    expect(
      merchantsInProblem([
        { field: "merchants", message: `not on the payee allowlist: ${SHADY.toLowerCase()}, 0x12, ${AEVUM}` },
        { field: "budgetUsd", message: AEVUM },
      ]),
    ).toEqual([SHADY, AEVUM]);
    expect(merchantsInProblem(undefined)).toEqual([]);
  });
});

describe("task views", () => {
  const view = {
    id: UUID,
    taskId: TASK_ID,
    status: "running",
    displayStatus: "running",
    prompt: "Fly TPE to NRT",
    constraints: { kind: "flight", origin: "TPE", destination: "NRT", date: "2026-12-20", cabin: "economy", adults: 1, maxStops: 1, note: "" },
    budgetUsd: "300.00",
    sessionAddress: SESSION,
    expiresAt: "2026-12-02T13:00:00Z",
    createdAt: "2026-12-02T12:00:00Z",
  };

  it("chainTaskOpen (detail only) when sent, absent otherwise", () => {
    expect(parseTask({ ...view, status: "cancelled", displayStatus: "cancelled", chainTaskOpen: true })!.chainTaskOpen).toBe(true);
    expect(parseTask(view)!.chainTaskOpen).toBeUndefined();
    expect(parseTask({ ...view, chainTaskOpen: "yes" })!.chainTaskOpen).toBeUndefined();
  });

  it("parses a view and drops malformed ones", () => {
    expect(parseTask(view)).toMatchObject({ id: UUID, status: "running", budgetUsd: "300.00" });
    expect(parseTask({ ...view, id: "nope" })).toBeNull();
    expect(parseTask({ ...view, status: "weird" })).toBeNull();
    expect(parseTask({ ...view, taskId: "0x1" })!.taskId).toBeNull();
  });

  it("a non-terminal task past its expiry shows as expired, even if the API says running", () => {
    const t = parseTask(view)!;
    expect(effectiveStatus(t, Date.parse("2026-12-02T12:59:59Z"))).toBe("running");
    expect(effectiveStatus(t, Date.parse("2026-12-02T13:00:00Z"))).toBe("expired");
    expect(effectiveStatus({ ...t, displayStatus: "succeeded" }, Date.parse("2026-12-03T00:00:00Z"))).toBe("succeeded");
    expect(countdown(t.expiresAt, Date.parse("2026-12-02T12:30:00Z"))).toBe("in 30 min");
    expect(countdown(t.expiresAt, Date.parse("2026-12-02T13:00:01Z"))).toBe("Expired");
  });

  it("constraints line", () => {
    expect(constraintsLine(parseTask(view)!.constraints)).toBe("TPE → NRT · 2026-12-20 · Economy · 1 adult · ≤ 1 stop");
  });

  it("draft response parsing keeps only well-formed merchants and cleans names", () => {
    const d = parseDraftResponse({
      id: UUID,
      draft: { ...draft, merchants: [...draft.merchants, { name: "x", merchant: "0xnope", rate: "0.01" }, { name: "Evil‮", merchant: AEVUM, rate: "0.01", allowlisted: true }] },
    })!;
    expect(d.draft.merchants.map((m) => m.name)).toEqual(["Aevum Air", "ShadyFly", "Evil"]);
  });

  it("finds the order key / relay tx / approval in a failure text", () => {
    const key = `0x${"ab".repeat(32)}`;
    expect(failureRefs(`internal error; a payment was made (order ${key}): check the order`)).toEqual({ orderKey: key });
    expect(failureRefs("x; a payment is waiting for approval (approval 4, relay tx 6f1c2d3e-aaaa-bbbb-cccc-111122223333)")).toEqual({
      approvalId: "4",
      relayTxId: "6f1c2d3e-aaaa-bbbb-cccc-111122223333",
    });
    expect(failureRefs("x; a payment is in flight (relay tx 6f1c2d3e-aaaa): check it")).toEqual({ relayTxId: "6f1c2d3e-aaaa" });
    expect(failureRefs("plain")).toEqual({});
    expect(failureRefs("x; a payment is in flight (relay tx 00000000-0000-0000-0000-000000000000): check it")).toEqual({});
    // Since the backend wave: no relay row known yet reads "relay tx pending".
    expect(failureRefs("x; a payment is in flight (relay tx pending): check it before paying again")).toEqual({ relayPending: true });
    expect(failureRefs("x; a payment is waiting for approval (approval 4, relay tx pending)")).toEqual({ approvalId: "4", relayPending: true });
  });
});

describe("draft rate", () => {
  it("prefers the API's top-level rate, else a merchant that agrees with the server", async () => {
    const { draftRate, parseDraftResponse: parse } = await import("./agent");
    const withRate = parse({ id: UUID, draft: { ...draft, rate: "0.02" } })!;
    expect(draftRate(withRate.draft)).toBe("0.02");
    const without = parse({ id: UUID, draft })!;
    expect(without.draft.rate).toBeUndefined();
    expect(draftRate(without.draft)).toBe("0.01");
    expect(draftRate({ merchants: [{ ...draft.merchants[0]!, rateMismatch: true }] })).toBeNull();
  });
});

describe("draft questions: assumptions vs genuine unknowns", () => {
  it("items starting with 'Assumed:' are assumptions (prefix stripped, capitalised); the rest stay questions", async () => {
    const { splitDraftNotes } = await import("./agent");
    expect(
      splitDraftNotes(["Assumed: up to 1 stop — change if needed", "What date do you want to fly?", "assumed:economy"], ["Assumed: 1 adult", "Prices may change"]),
    ).toEqual({
      assumptions: ["Up to 1 stop — change if needed", "Economy", "1 adult"],
      questions: ["What date do you want to fly?"],
      warnings: ["Prices may change"],
    });
    expect(splitDraftNotes([], [])).toEqual({ assumptions: [], questions: [], warnings: [] });
    expect(splitDraftNotes(["Assumed:   "], []).assumptions).toEqual([]);
  });
});
