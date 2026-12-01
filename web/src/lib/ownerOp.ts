/**
 * The owner-operation flow as a pure state machine with injected dependencies.
 *
 *   idle → preparing → signing → relaying → mined → indexed
 *                │          │         │        └──→ mined-not-indexed (read lag > 15 s)
 *                │          │         ├──→ failed (revert / dropped; errorName, reason)
 *                │          └──→ rejected (wallet declined)
 *                └──────────┴─────────┴──→ error (HTTP problem, network, 90 s timeout)
 *
 * The wallet only signs typed data; the relayer sends the transaction.
 */
import { ApiError, NetworkError, apiFetch, errorMessage, type ApiProblem } from "./api";
import { toViemTypedData, type ViemTypedData } from "./typedData";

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
  | { state: "signing" }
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
  | ({ state: "error"; message: string; problem?: ApiProblem } & Partial<TxRef>);

export type OwnerOpStateName = OwnerOpState["state"];

export const BUSY_STATES: readonly OwnerOpStateName[] = ["preparing", "signing", "relaying", "mined"];
export const isBusy = (s: OwnerOpState) => BUSY_STATES.includes(s.state);

export interface OwnerOpDeps {
  fetch: typeof fetch;
  signTypedData: (td: ViemTypedData) => Promise<Hex>;
  sleep: (ms: number) => Promise<void>;
  uuid: () => string;
  onState?: (s: OwnerOpState) => void;
}

/** A read endpoint and the predicate that says the indexer reflects the change. */
export interface Confirm {
  path: string;
  predicate: (body: unknown) => boolean;
}

export const TX_POLL = { first: 1000, factor: 1.5, max: 3000, cap: 90_000 } as const;
export const READ_POLL = { interval: 1000, cap: 15_000 } as const;
const RELAY_RETRIES = 3;

interface PrepareResponse {
  typedData: unknown;
  nonce: string;
  deadline: string;
  data: string;
}

interface RelayTx {
  id: string;
  status: "queued" | "sent" | "mined" | "failed" | "dropped";
  txHash: string | null;
  errorName?: string;
  reason?: string;
}

/** A signing failure whose message is meant for the user (wrong network, no wallet). */
export class SignError extends Error {
  override name = "SignError";
}

export function isUserRejection(e: unknown): boolean {
  for (let cur = e, depth = 0; cur && typeof cur === "object" && depth < 8; depth++) {
    const o = cur as { code?: unknown; name?: unknown; cause?: unknown };
    if (o.code === 4001 || o.name === "UserRejectedRequestError") return true;
    cur = o.cause;
  }
  return false;
}

function emitter(deps: OwnerOpDeps) {
  return <S extends OwnerOpState>(s: S): S => {
    deps.onState?.(s);
    return s;
  };
}

function errorState(e: unknown, ref: Partial<TxRef> = {}): OwnerOpState {
  if (e instanceof ApiError) return { state: "error", message: errorMessage(e), problem: e.problem, ...ref };
  return { state: "error", message: errorMessage(e), ...ref };
}

type TxOutcome = { kind: "mined"; ref: TxRef } | { kind: "final"; state: OwnerOpState };

/** Polls GET /txs/{id}: 1 s, ×1.5 up to 3 s, honours 429 Retry-After, gives up after 90 s. */
async function pollTx(txId: string, deps: OwnerOpDeps, emit: ReturnType<typeof emitter>): Promise<TxOutcome> {
  let interval: number = TX_POLL.first;
  let elapsed = 0;
  let txHash: string | null = null;
  for (;;) {
    let wait = interval;
    let advance = true;
    try {
      const tx = await apiFetch<RelayTx>(`/api/v1/txs/${encodeURIComponent(txId)}`, { fetch: deps.fetch });
      if (tx.txHash && tx.txHash !== txHash) {
        txHash = tx.txHash;
        emit({ state: "relaying", txId, txHash });
      }
      switch (tx.status) {
        case "mined":
          return { kind: "mined", ref: { txId, txHash: tx.txHash } };
        case "failed":
        case "dropped": {
          const s: OwnerOpState = {
            state: "failed",
            txId,
            txHash: tx.txHash,
            dropped: tx.status === "dropped",
          };
          if (tx.errorName) s.errorName = tx.errorName;
          if (tx.reason) s.reason = tx.reason;
          return { kind: "final", state: s };
        }
      }
    } catch (e) {
      if (e instanceof ApiError && e.problem.status === 429) {
        wait = (e.problem.retryAfter ?? Math.ceil(interval / 1000)) * 1000;
        advance = false;
      } else if (!(e instanceof NetworkError)) {
        return { kind: "final", state: errorState(e, { txId, txHash }) };
      }
    }
    if (elapsed >= TX_POLL.cap) {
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
    await deps.sleep(wait);
    elapsed += wait;
    if (advance) interval = Math.min(interval * TX_POLL.factor, TX_POLL.max);
  }
}

/** Polls the read endpoint until the predicate holds (indexed) or 15 s pass (mined-not-indexed). */
async function pollRead(confirm: Confirm, ref: Partial<TxRef>, deps: OwnerOpDeps): Promise<OwnerOpState> {
  let elapsed = 0;
  for (;;) {
    try {
      const body = await apiFetch<unknown>(confirm.path, { fetch: deps.fetch });
      if (confirm.predicate(body)) return { state: "indexed", ...ref };
    } catch (e) {
      // 404 vault-not-found, 429 and network errors mean "not yet"; a 401 ends the flow.
      if (e instanceof ApiError && e.problem.status === 401) return errorState(e, ref);
    }
    if (elapsed >= READ_POLL.cap) {
      if (ref.txId) return { state: "mined-not-indexed", txId: ref.txId, txHash: ref.txHash ?? null };
      return { state: "error", message: "The indexer has not caught up yet. Reload in a moment." };
    }
    await deps.sleep(READ_POLL.interval);
    elapsed += READ_POLL.interval;
  }
}

async function afterRelay(txId: string, confirm: Confirm, deps: OwnerOpDeps, emit: ReturnType<typeof emitter>) {
  const out = await pollTx(txId, deps, emit);
  if (out.kind === "final") return emit(out.state);
  emit({ state: "mined", ...out.ref });
  return emit(await pollRead(confirm, out.ref, deps));
}

export interface OwnerOpRequest {
  op: OwnerOpName;
  params: Record<string, unknown>;
  confirm: Confirm;
}

/**
 * prepare → sign the returned typed data verbatim → relay with a fresh Idempotency-Key →
 * poll the tx → poll the read endpoint. Every call starts over from prepare (new nonce, new key).
 */
export async function runOwnerOp(req: OwnerOpRequest, deps: OwnerOpDeps): Promise<OwnerOpState> {
  const emit = emitter(deps);
  emit({ state: "preparing" });
  let prep: PrepareResponse;
  let typed: ViemTypedData;
  try {
    prep = await apiFetch<PrepareResponse>("/api/v1/vault/ops/prepare", {
      method: "POST",
      json: { op: req.op, params: req.params },
      fetch: deps.fetch,
    });
    typed = toViemTypedData(prep.typedData);
  } catch (e) {
    return emit(errorState(e));
  }

  emit({ state: "signing" });
  let signature: Hex;
  try {
    signature = await deps.signTypedData(typed);
  } catch (e) {
    if (isUserRejection(e)) return emit({ state: "rejected" });
    return emit({ state: "error", message: e instanceof SignError ? e.message : "The wallet could not sign this operation." });
  }

  emit({ state: "relaying" });
  const key = deps.uuid();
  const body = { data: prep.data, nonce: prep.nonce, deadline: prep.deadline, signature };
  let tx: RelayTx | undefined;
  for (let attempt = 0; ; attempt++) {
    try {
      tx = await apiFetch<RelayTx>("/api/v1/vault/ops", { method: "POST", json: body, idempotencyKey: key, fetch: deps.fetch });
      break;
    } catch (e) {
      if (e instanceof NetworkError && attempt < RELAY_RETRIES) {
        // Same body, same key: the server returns the original relay tx if the first POST landed.
        await deps.sleep(1000 * (attempt + 1));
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
  emit({ state: "relaying", txId: tx.id, txHash: tx.txHash });
  return afterRelay(tx.id, req.confirm, deps, emit);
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
  emit({ state: "relaying" });
  let res: CreateVaultResponse;
  try {
    res = await apiFetch<CreateVaultResponse>("/api/v1/vault", { method: "POST", json: {}, fetch: deps.fetch });
  } catch (e) {
    return emit(errorState(e));
  }
  if (!res.tx) return emit(await pollRead(confirm, {}, deps));
  if (res.tx.status === "failed" || res.tx.status === "dropped") {
    return emit({ state: "failed", txId: res.tx.id, txHash: res.tx.txHash, dropped: res.tx.status === "dropped" });
  }
  emit({ state: "relaying", txId: res.tx.id, txHash: res.tx.txHash });
  return afterRelay(res.tx.id, confirm, deps, emit);
}
