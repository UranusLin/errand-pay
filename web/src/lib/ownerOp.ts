/**
 * The owner-operation flow as a pure state machine with injected dependencies.
 *
 *   idle → preparing ─verify─→ signing → relaying → mined → indexed
 *                │      │          │         │        └──→ mined-not-indexed (read lag > 15 s)
 *                │      │          │         ├──→ failed (revert / dropped; errorName, reason)
 *                │      │          └──→ rejected (wallet declined)
 *                │      └──→ error (prepared payload differs from the request; nothing signed)
 *                └─────────────────────────┴──→ error (HTTP problem, network, 90 s timeout)
 *
 * An aborted run (deps.signal) stops at the next await and emits nothing more.
 * The wallet only signs typed data; the relayer sends the transaction.
 */
import { ApiError, NetworkError, apiFetch, errorMessage, type ApiProblem } from "./api";
import { describeOp, type OpSummary, type SummaryLine } from "./describeOp";
import type { VaultCheck } from "./vaultCheck";
import { verifyPrepared, type DecodedOp, type DisplayAmounts, type PreparedOp, type VerifiedPrepared } from "./verifyPrepared";

export type Hex = `0x${string}`;

export type OwnerOpName =
  | "setRules"
  | "setPayee"
  | "setPaused"
  | "withdraw"
  | "createTask"
  | "revokeTask"
  | "closeTask"
  | "requestCloseChannel"
  | "approve"
  | "reject"
  | "confirmOrder"
  | "disputeOrder";

interface TxRef {
  txId: string;
  txHash: string | null;
}

export type OwnerOpState =
  | { state: "idle" }
  | { state: "preparing" }
  | { state: "signing"; summary: OpSummary; decoded: DecodedOp }
  | ({ state: "relaying" } & Partial<TxRef>)
  | ({ state: "mined" } & TxRef)
  | ({ state: "mined-not-indexed" } & TxRef)
  | ({ state: "indexed" } & Partial<TxRef>)
  | ({
      state: "failed";
      errorName?: string;
      reason?: string;
      dropped: boolean;
      requestId?: string;
    } & Partial<TxRef>)
  | { state: "rejected" }
  | ({ state: "error"; message: string; problem?: ApiProblem; detail?: string } & Partial<TxRef>);

export type OwnerOpStateName = OwnerOpState["state"];

export const BUSY_STATES: readonly OwnerOpStateName[] = ["preparing", "signing", "relaying", "mined"];
export const isBusy = (s: OwnerOpState) => BUSY_STATES.includes(s.state);

export const MISMATCH_MESSAGE = "The server prepared something different from what you asked for. Nothing was signed.";
export const CLOCK_MESSAGE = "The request's expiry looks wrong for your device clock. Check your device time and try again.";

export interface OwnerOpDeps {
  fetch: typeof fetch;
  /** Signs only what verifyPrepared produced (branded; checked again at runtime by the signer). */
  signTypedData: (v: VerifiedPrepared) => Promise<Hex>;
  /** Must reject (AbortError) when `signal` aborts. Use `abortableSleep`. */
  sleep: (ms: number, signal?: AbortSignal) => Promise<void>;
  uuid: () => string;
  /** Unix milliseconds (for the deadline check and the summary). */
  now: () => number;
  onState?: (s: OwnerOpState) => void;
  /** Aborting stops all fetches and sleeps; nothing is emitted afterwards. */
  signal?: AbortSignal;
  /** Independent vault check (factory.vaultOf(owner) over the public RPC); omitted = skipped. */
  checkVault?: (vault: string) => Promise<VaultCheck>;
  /** Called when a flow is aborted after the relay accepted its tx (keep confirming it elsewhere). */
  onAbandoned?: (txId: string) => void;
}

/** A read endpoint and the predicate that says the indexer reflects the change. */
export interface Confirm {
  path: string;
  predicate: (body: unknown) => boolean;
}

export const TX_POLL = { first: 1000, factor: 1.5, max: 3000, cap: 90_000 } as const;
export const READ_POLL = { interval: 1000, cap: 15_000 } as const;
const RELAY_RETRIES = 3;

interface RelayTx {
  id: string;
  status: "queued" | "sent" | "mined" | "failed" | "dropped";
  txHash: string | null;
  errorName?: string;
  reason?: string;
}

/** A signing failure whose message is meant for the user (wrong network, wrong account, no wallet). */
export class SignError extends Error {
  override name = "SignError";
}

class Aborted extends Error {
  override name = "AbortError";
}

export function isAbort(e: unknown): boolean {
  return e instanceof Aborted || (e instanceof Error && e.name === "AbortError");
}

/** setTimeout-based sleep that rejects with AbortError as soon as `signal` aborts. */
export function abortableSleep(ms: number, signal?: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    if (signal?.aborted) return reject(new Aborted("aborted"));
    const t = setTimeout(() => {
      signal?.removeEventListener("abort", onAbort);
      resolve();
    }, ms);
    const onAbort = () => {
      clearTimeout(t);
      reject(new Aborted("aborted"));
    };
    signal?.addEventListener("abort", onAbort, { once: true });
  });
}

export function isUserRejection(e: unknown): boolean {
  for (let cur = e, depth = 0; cur && typeof cur === "object" && depth < 8; depth++) {
    const o = cur as { code?: unknown; name?: unknown; cause?: unknown };
    if (o.code === 4001 || o.name === "UserRejectedRequestError") return true;
    cur = o.cause;
  }
  return false;
}

type Emit = <S extends OwnerOpState>(s: S) => S;

function emitter(deps: OwnerOpDeps): Emit {
  return (s) => {
    if (!deps.signal?.aborted) deps.onState?.(s);
    return s;
  };
}

function checkAbort(deps: OwnerOpDeps) {
  if (deps.signal?.aborted) throw new Aborted("aborted");
}

function errorState(e: unknown, ref: Partial<TxRef> = {}): OwnerOpState {
  if (e instanceof ApiError) return { state: "error", message: errorMessage(e), problem: e.problem, ...ref };
  return { state: "error", message: errorMessage(e), ...ref };
}

function api<T>(deps: OwnerOpDeps, path: string, init: Parameters<typeof apiFetch>[1] = {}) {
  return apiFetch<T>(path, { ...init, fetch: deps.fetch, signal: deps.signal });
}

type TxOutcome = { kind: "mined"; ref: TxRef } | { kind: "final"; state: OwnerOpState };

/** Polls GET /txs/{id}: 1 s, ×1.5 up to 3 s, honours 429 Retry-After (clamped to the budget), 90 s cap. */
async function pollTx(txId: string, deps: OwnerOpDeps, emit: Emit): Promise<TxOutcome> {
  let interval: number = TX_POLL.first;
  let elapsed = 0;
  let txHash: string | null = null;
  for (;;) {
    checkAbort(deps);
    let wait = interval;
    let advance = true;
    try {
      const tx = await api<RelayTx>(deps, `/api/v1/txs/${encodeURIComponent(txId)}`);
      if (tx.txHash && tx.txHash !== txHash) {
        txHash = tx.txHash;
        emit({ state: "relaying", txId, txHash });
      }
      switch (tx.status) {
        case "mined":
          return { kind: "mined", ref: { txId, txHash: tx.txHash } };
        case "failed":
        case "dropped": {
          const s: OwnerOpState = { state: "failed", txId, txHash: tx.txHash, dropped: tx.status === "dropped" };
          if (tx.errorName) s.errorName = tx.errorName;
          if (tx.reason) s.reason = tx.reason;
          return { kind: "final", state: s };
        }
      }
    } catch (e) {
      if (isAbort(e)) throw e;
      if (e instanceof ApiError && e.problem.status === 429) {
        wait = (e.problem.retryAfter ?? Math.ceil(interval / 1000)) * 1000;
        advance = false;
      } else if (!(e instanceof NetworkError)) {
        return { kind: "final", state: errorState(e, { txId, txHash }) };
      }
    }
    const left = TX_POLL.cap - elapsed;
    if (left <= 0) {
      return {
        kind: "final",
        state: {
          state: "error",
          message: "The relayer has not confirmed this transaction after 90 seconds. It may still land; check the explorer before trying again.",
          txId,
          txHash,
        },
      };
    }
    wait = Math.min(wait, left);
    await deps.sleep(wait, deps.signal);
    elapsed += wait;
    if (advance) interval = Math.min(interval * TX_POLL.factor, TX_POLL.max);
  }
}

/** Polls the read endpoint until the predicate holds (indexed) or 15 s pass (mined-not-indexed). */
async function pollRead(confirm: Confirm, ref: Partial<TxRef>, deps: OwnerOpDeps): Promise<OwnerOpState> {
  let elapsed = 0;
  for (;;) {
    checkAbort(deps);
    try {
      const body = await api<unknown>(deps, confirm.path);
      if (confirm.predicate(body)) return { state: "indexed", ...ref };
    } catch (e) {
      if (isAbort(e)) throw e;
      // 404 vault-not-found, 429 and network errors mean "not yet"; a 401 ends the flow.
      if (e instanceof ApiError && e.problem.status === 401) return errorState(e, ref);
    }
    if (elapsed >= READ_POLL.cap) {
      if (ref.txId) return { state: "mined-not-indexed", txId: ref.txId, txHash: ref.txHash ?? null };
      return { state: "error", message: "The indexer has not caught up yet. Reload in a moment." };
    }
    await deps.sleep(READ_POLL.interval, deps.signal);
    elapsed += READ_POLL.interval;
  }
}

async function afterRelay(txId: string, confirm: Confirm, deps: OwnerOpDeps, emit: Emit) {
  const out = await pollTx(txId, deps, emit);
  if (out.kind === "final") return emit(out.state);
  emit({ state: "mined", ...out.ref });
  return emit(await pollRead(confirm, out.ref, deps));
}

/**
 * An already-prepared payload from another endpoint (createTask: POST /agent/tasks/{id}/confirm
 * returns `prepared`). Called once per run, so each retry gets a fresh nonce. It returns the
 * params verifyPrepared compares the calldata with (built from what the owner confirmed) and may
 * override the read that confirms indexing. Throw `{ name: "PreparedMismatch" }` when the response
 * disagrees with the owner's input: that is refused like any other mismatch, nothing signed.
 */
export type InjectedPrepare = (deps: OwnerOpDeps) => Promise<{
  prepared: PreparedOp;
  params: Record<string, unknown>;
  confirm?: Confirm;
}>;

export interface OwnerOpRequest {
  op: OwnerOpName;
  /** Required unless `prepare` is given (then the params come from it). */
  params?: Record<string, unknown>;
  /** Replaces POST /vault/ops/prepare; verification, signing, relay and polling are unchanged. */
  prepare?: InjectedPrepare;
  confirm: Confirm;
  /** The owner's vault (from GET /vault): the typed data must be for this verifyingContract. */
  vault: string;
  /** USD figures the user saw (cross-checked against the calldata by verifyPrepared). */
  display?: DisplayAmounts;
  /** Untrusted directory labels for addresses (lower-case address → name). */
  names?: Record<string, string>;
  /** Id-only ops: what the dashboard's indexed record says the id refers to (not signed). */
  subject?: { lines: SummaryLine[] };
  /** createTask: the vault's payee allowlist as read by the client (lower-case address → allowed). */
  allowlist?: Record<string, boolean>;
  /** setRules: the paused state the page showed (the summary says so when the calldata differs). */
  shownPaused?: boolean;
}

const IDLE: OwnerOpState = { state: "idle" };

/**
 * prepare → verify the prepared payload against the request → show the summary and sign the
 * returned typed data → relay with a fresh Idempotency-Key → poll the tx → poll the read
 * endpoint. Every call starts over from prepare (new nonce, new key). Aborting returns idle.
 */
export async function runOwnerOp(req: OwnerOpRequest, deps: OwnerOpDeps): Promise<OwnerOpState> {
  const emit = emitter(deps);
  let relayed: string | null = null;
  try {
    emit({ state: "preparing" });
    let prep: PreparedOp;
    let params = req.params;
    let confirm = req.confirm;
    try {
      if (req.prepare) {
        const injected = await req.prepare(deps);
        prep = injected.prepared;
        params = injected.params;
        if (injected.confirm) confirm = injected.confirm;
      } else {
        prep = await api<PreparedOp>(deps, "/api/v1/vault/ops/prepare", {
          method: "POST",
          json: { op: req.op, params: req.params },
        });
      }
    } catch (e) {
      if (isAbort(e)) throw e;
      if (e instanceof Error && e.name === "PreparedMismatch") {
        const userMessage = (e as { userMessage?: unknown }).userMessage;
        return emit({ state: "error", message: typeof userMessage === "string" ? userMessage : MISMATCH_MESSAGE, detail: e.message });
      }
      return emit(errorState(e));
    }
    checkAbort(deps);
    if (!params) return emit({ state: "error", message: MISMATCH_MESSAGE, detail: "no request to verify against" });

    const nowS = Math.floor(deps.now() / 1000);
    const v = verifyPrepared({ op: req.op, params, display: req.display }, prep, req.vault, nowS);
    if (!v.ok) return emit({ state: "error", message: v.kind === "clock" ? CLOCK_MESSAGE : MISMATCH_MESSAGE, detail: v.reason });

    const vaultCheck = deps.checkVault ? await deps.checkVault(req.vault) : "match";
    checkAbort(deps);
    if (vaultCheck === "mismatch") {
      return emit({ state: "error", message: MISMATCH_MESSAGE, detail: "the vault address differs from AgentVaultFactory.vaultOf(owner)" });
    }
    const { decoded, deadline } = v.verified;
    const summary = describeOp(decoded, {
      ...req.display,
      names: req.names,
      subject: req.subject,
      allowlist: req.allowlist,
      shownPaused: req.shownPaused,
      deadline,
      now: nowS,
      vaultUnverified: vaultCheck === "unverified",
    });

    emit({ state: "signing", summary, decoded });
    let signature: Hex;
    try {
      signature = await deps.signTypedData(v.verified);
    } catch (e) {
      if (isUserRejection(e)) return emit({ state: "rejected" });
      return emit({ state: "error", message: e instanceof SignError ? e.message : "The wallet could not sign this operation." });
    }
    // Navigated away while the wallet was open: do not relay.
    checkAbort(deps);

    emit({ state: "relaying" });
    const key = deps.uuid();
    const body = { data: prep.data, nonce: prep.nonce, deadline: prep.deadline, signature };
    let tx: RelayTx | undefined;
    for (let attempt = 0; ; attempt++) {
      try {
        tx = await api<RelayTx>(deps, "/api/v1/vault/ops", { method: "POST", json: body, idempotencyKey: key });
        break;
      } catch (e) {
        if (isAbort(e)) throw e;
        if (e instanceof NetworkError && attempt < RELAY_RETRIES) {
          // Same body, same key: the server returns the original relay tx if the first POST landed.
          await deps.sleep(1000 * (attempt + 1), deps.signal);
          continue;
        }
        if (e instanceof ApiError && e.problem.status === 422) {
          const s: OwnerOpState = { state: "failed", dropped: false };
          if (e.problem.errorName) s.errorName = e.problem.errorName;
          if (e.problem.reason) s.reason = e.problem.reason;
          if (e.problem.requestId) s.requestId = e.problem.requestId;
          if (e.problem.txId) s.txId = e.problem.txId;
          return emit(s);
        }
        return emit(errorState(e));
      }
    }
    relayed = tx.id;
    emit({ state: "relaying", txId: tx.id, txHash: tx.txHash });
    return await afterRelay(tx.id, confirm, deps, emit);
  } catch (e) {
    if (isAbort(e)) {
      if (relayed) deps.onAbandoned?.(relayed);
      return IDLE;
    }
    throw e;
  }
}

interface CreateVaultResponse {
  vault: string;
  tx: RelayTx | null;
}

/** POST /v1/vault (no signature), then the same tx and read polls; GET /vault 404 = not yet. */
export async function runCreateVault(
  deps: OwnerOpDeps,
  confirm: Confirm = { path: "/api/v1/vault", predicate: (b) => !!b && typeof b === "object" && "vault" in b },
): Promise<OwnerOpState> {
  const emit = emitter(deps);
  let relayed: string | null = null;
  try {
    emit({ state: "relaying" });
    let res: CreateVaultResponse;
    try {
      res = await api<CreateVaultResponse>(deps, "/api/v1/vault", { method: "POST", json: {} });
    } catch (e) {
      if (isAbort(e)) throw e;
      return emit(errorState(e));
    }
    if (!res.tx) return emit(await pollRead(confirm, {}, deps));
    if (res.tx.status === "failed" || res.tx.status === "dropped") {
      return emit({ state: "failed", txId: res.tx.id, txHash: res.tx.txHash, dropped: res.tx.status === "dropped" });
    }
    relayed = res.tx.id;
    emit({ state: "relaying", txId: res.tx.id, txHash: res.tx.txHash });
    return await afterRelay(res.tx.id, confirm, deps, emit);
  } catch (e) {
    if (isAbort(e)) {
      if (relayed) deps.onAbandoned?.(relayed);
      return IDLE;
    }
    throw e;
  }
}

/**
 * Runs at most one flow at a time for one control. A start while busy is ignored (guarded by
 * this object, not by render state); starting a new flow aborts the previous controller;
 * `abort()` (unmount) stops polling and silences further states.
 */
export function createOwnerOpRunner(base: Omit<OwnerOpDeps, "signal" | "onState">, onState: (s: OwnerOpState) => void) {
  let controller: AbortController | null = null;
  let busy = false;
  return {
    get busy() {
      return busy;
    },
    async start(flow: (deps: OwnerOpDeps) => Promise<OwnerOpState>): Promise<OwnerOpState | null> {
      if (busy) return null;
      busy = true;
      controller?.abort();
      const mine = new AbortController();
      controller = mine;
      try {
        return await flow({ ...base, signal: mine.signal, onState: (s) => !mine.signal.aborted && onState(s) });
      } finally {
        if (controller === mine) busy = false;
      }
    },
    abort() {
      controller?.abort();
      controller = null;
      busy = false;
    },
  };
}
