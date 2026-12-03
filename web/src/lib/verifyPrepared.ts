/**
 * Client-side check of what POST /v1/vault/ops/prepare returned, BEFORE anything is signed:
 * the EIP-712 envelope (chain, domain, vault, types), the binding of message to calldata
 * (keccak256(data) = dataHash, nonce, deadline), and that the calldata decodes to exactly the
 * operation and arguments the caller asked for. Pure and synchronous.
 */
import { decodeFunctionData, encodeFunctionData, keccak256, type Address, type Hex } from "viem";
import { AmountError, usdToBase } from "./amount";
import { CHAIN_ID } from "./chain";
import { toViemTypedData, type ViemTypedData } from "./typedData";
import { VAULT_OWNER_ABI } from "./vaultAbi";

export const MAX_DEADLINE_AHEAD_S = 3600;

export type DecodedOp =
  | { op: "setRules"; dailyLimit: bigint; autoApproveThreshold: bigint; paused: boolean }
  | { op: "setPayee"; payee: Address; allowed: boolean }
  | { op: "setPaused"; paused: boolean }
  | { op: "withdraw"; to: Address; amount: bigint }
  | {
      op: "createTask";
      taskId: Hex;
      sessionKey: Address;
      budget: bigint;
      hotAllowance: bigint;
      expiry: bigint;
      merchants: readonly Address[];
      maxPerPurchase: bigint;
      constraintsHash: Hex;
    }
  | { op: "revokeTask" | "closeTask"; taskId: Hex }
  | { op: "requestCloseChannel"; channelId: Hex }
  | { op: "approve" | "reject"; id: bigint }
  | { op: "confirmOrder" | "disputeOrder"; orderKey: Hex };

/**
 * Display-only USD figures the user saw. When given, they are cross-checked against the decoded
 * tUSD8 amounts with the backend's conversion (core/commerce ToBaseUnits): a mismatch is refused.
 */
export interface DisplayAmounts {
  usdBudget?: string;
  usdMaxPerPurchase?: string;
  /** Demo rate, tUSD8 per USD (e.g. "0.01"). Required whenever a USD figure is given. */
  rate?: string;
}

export interface PrepareRequest {
  op: string;
  params: Record<string, unknown>;
  display?: DisplayAmounts;
}

export interface PreparedOp {
  typedData: unknown;
  nonce: string;
  deadline: string;
  data: string;
}

declare const verifiedBrand: unique symbol;

/**
 * A prepare response that passed verifyPrepared. Only verifyPrepared can make one (TypeScript
 * brand + runtime registry), and the wallet signer accepts nothing else.
 */
export type VerifiedPrepared = {
  readonly decoded: DecodedOp;
  readonly typed: ViemTypedData;
  readonly deadline: bigint;
  readonly display?: DisplayAmounts;
  readonly [verifiedBrand]: true;
};

const registry = new WeakSet<object>();

/** Freezes an object graph so same-origin code cannot change verified data before signing. */
function deepFreeze<T>(v: T): T {
  if (v && typeof v === "object" && !Object.isFrozen(v)) {
    Object.freeze(v);
    for (const k of Object.keys(v)) deepFreeze((v as Record<string, unknown>)[k]);
  }
  return v;
}

/** Runtime half of the brand: true only for objects created by verifyPrepared. */
export function isVerified(v: unknown): v is VerifiedPrepared {
  return typeof v === "object" && v !== null && registry.has(v);
}

/** `mismatch`: the server prepared something else. `clock`: the deadline is off for this device. */
export type VerifyResult = { ok: true; verified: VerifiedPrepared } | { ok: false; kind: "mismatch" | "clock"; reason: string };

const HEX = /^0x[0-9a-fA-F]*$/;
const DEC = /^\d+$/;
const ADDR = /^0x[0-9a-fA-F]{40}$/;
const B32 = /^0x[0-9a-fA-F]{64}$/;

const OWNER_OP_TYPE = [
  { name: "dataHash", type: "bytes32" },
  { name: "nonce", type: "uint256" },
  { name: "deadline", type: "uint64" },
];
const DOMAIN_TYPE = [
  { name: "name", type: "string" },
  { name: "version", type: "string" },
  { name: "chainId", type: "uint256" },
  { name: "verifyingContract", type: "address" },
];

class Mismatch extends Error {
  constructor(
    message: string,
    readonly kind: "mismatch" | "clock" = "mismatch",
  ) {
    super(message);
  }
}
const fail = (reason: string): never => {
  throw new Mismatch(reason);
};

function sameFields(got: unknown, want: { name: string; type: string }[]): boolean {
  if (!Array.isArray(got) || got.length !== want.length) return false;
  return got.every((f, i) => {
    const o = f as { name?: unknown; type?: unknown } | null;
    return !!o && o.name === want[i]!.name && o.type === want[i]!.type && Object.keys(o).length === 2;
  });
}

function decimal(v: unknown, what: string): bigint {
  if (typeof v === "bigint") return v;
  if (typeof v === "number" && Number.isSafeInteger(v) && v >= 0) return BigInt(v);
  if (typeof v === "string" && DEC.test(v)) return BigInt(v);
  return fail(`requested ${what} is not a decimal integer`);
}

function address(v: unknown, what: string): string {
  if (typeof v !== "string" || !ADDR.test(v)) return fail(`requested ${what} is not an address`);
  return v.toLowerCase();
}

function bytes32(v: unknown, what: string): string {
  if (typeof v !== "string" || !B32.test(v)) return fail(`requested ${what} is not bytes32`);
  return v.toLowerCase();
}

function bool(v: unknown, what: string): boolean {
  if (typeof v !== "boolean") return fail(`requested ${what} is not a boolean`);
  return v;
}

function expectEq<T>(got: T, want: T, what: string) {
  if (got !== want) fail(`${what} differs from the request`);
}

function usd(value: string | undefined, rate: string | undefined, what: string): bigint | null {
  if (value === undefined) return null;
  if (rate === undefined) return fail(`a USD ${what} was given without a rate`);
  try {
    return usdToBase(value, rate);
  } catch (e) {
    return fail(`USD ${what} is not convertible: ${e instanceof AmountError ? e.message : "bad input"}`);
  }
}

/** Decodes the calldata and compares every argument with the request. */
function decodeAndMatch(req: PrepareRequest, data: Hex): DecodedOp {
  let decoded: { functionName: string; args: readonly unknown[] };
  try {
    decoded = decodeFunctionData({ abi: VAULT_OWNER_ABI, data }) as { functionName: string; args: readonly unknown[] };
  } catch {
    return fail("calldata is not an allow-listed vault owner function");
  }
  // Canonical encoding only: re-encoding the decoded call must reproduce the calldata exactly
  // (rejects trailing bytes and non-canonical encodings).
  const again = encodeFunctionData({ abi: VAULT_OWNER_ABI, functionName: decoded.functionName, args: decoded.args } as Parameters<
    typeof encodeFunctionData
  >[0]);
  if (again.toLowerCase() !== data.toLowerCase()) fail("calldata is not canonically encoded");
  if (decoded.functionName !== req.op) fail(`calldata calls ${decoded.functionName}, not ${req.op}`);
  const p = req.params;
  const a = decoded.args;
  const lc = (x: unknown) => String(x).toLowerCase();
  switch (decoded.functionName) {
    case "setRules": {
      const r = a[0] as { dailyLimit: bigint; autoApproveThreshold: bigint; paused: boolean };
      expectEq(r.dailyLimit, decimal(p.dailyLimit, "dailyLimit"), "dailyLimit");
      expectEq(r.autoApproveThreshold, decimal(p.autoApproveThreshold, "autoApproveThreshold"), "autoApproveThreshold");
      expectEq(r.paused, bool(p.paused, "paused"), "paused");
      return { op: "setRules", dailyLimit: r.dailyLimit, autoApproveThreshold: r.autoApproveThreshold, paused: r.paused };
    }
    case "setPayee": {
      expectEq(lc(a[0]), address(p.payee, "payee"), "payee");
      expectEq(a[1] as boolean, bool(p.allowed, "allowed"), "allowed");
      return { op: "setPayee", payee: a[0] as Address, allowed: a[1] as boolean };
    }
    case "setPaused":
      expectEq(a[0] as boolean, bool(p.paused, "paused"), "paused");
      return { op: "setPaused", paused: a[0] as boolean };
    case "withdraw":
      expectEq(lc(a[0]), address(p.to, "to"), "to");
      expectEq(a[1] as bigint, decimal(p.amount, "amount"), "amount");
      return { op: "withdraw", to: a[0] as Address, amount: a[1] as bigint };
    case "createTask": {
      const t = a[0] as Omit<Extract<DecodedOp, { op: "createTask" }>, "op">;
      expectEq(lc(t.taskId), bytes32(p.taskId, "taskId"), "taskId");
      expectEq(lc(t.sessionKey), address(p.sessionKey, "sessionKey"), "sessionKey");
      expectEq(t.budget, decimal(p.budget, "budget"), "budget");
      expectEq(t.hotAllowance, decimal(p.hotAllowance, "hotAllowance"), "hotAllowance");
      expectEq(t.maxPerPurchase, decimal(p.maxPerPurchase, "maxPerPurchase"), "maxPerPurchase");
      expectEq(t.expiry, decimal(p.expiry, "expiry"), "expiry");
      expectEq(lc(t.constraintsHash), bytes32(p.constraintsHash, "constraintsHash"), "constraintsHash");
      if (!Array.isArray(p.merchants)) fail("requested merchants is not an array");
      const want = (p.merchants as unknown[]).map((m, i) => address(m, `merchants[${i}]`));
      if (want.length !== t.merchants.length || want.some((m, i) => m !== lc(t.merchants[i]))) fail("merchants differ from the request");
      // The USD the user saw must convert to exactly the tUSD8 in the calldata.
      const d = req.display ?? {};
      const budgetUsd = usd(d.usdBudget, d.rate, "budget");
      if (budgetUsd !== null && budgetUsd !== t.budget) fail("the USD budget does not match the tUSD8 budget");
      const maxUsd = usd(d.usdMaxPerPurchase, d.rate, "max per purchase");
      if (maxUsd !== null && maxUsd !== t.maxPerPurchase) fail("the USD max per purchase does not match the tUSD8 amount");
      return { op: "createTask", ...t };
    }
    case "revokeTask":
    case "closeTask":
      expectEq(lc(a[0]), bytes32(p.taskId, "taskId"), "taskId");
      return { op: decoded.functionName, taskId: a[0] as Hex };
    case "requestCloseChannel":
      expectEq(lc(a[0]), bytes32(p.channelId, "channelId"), "channelId");
      return { op: "requestCloseChannel", channelId: a[0] as Hex };
    case "approve":
    case "reject":
      expectEq(a[0] as bigint, decimal(p.id, "id"), "id");
      return { op: decoded.functionName, id: a[0] as bigint };
    case "confirmOrder":
    case "disputeOrder":
      expectEq(lc(a[0]), bytes32(p.orderKey, "orderKey"), "orderKey");
      return { op: decoded.functionName, orderKey: a[0] as Hex };
    default:
      return fail(`unexpected function ${decoded.functionName}`);
  }
}

/**
 * Verifies a prepare response against the request and the owner's vault. `nowSeconds` is the
 * current unix time. On success returns the decoded operation (the only source the summary is
 * built from) and the viem-ready typed data to sign.
 */
export function verifyPrepared(req: PrepareRequest, prep: PreparedOp, vault: string, nowSeconds: number): VerifyResult {
  try {
    if (!prep || typeof prep.data !== "string" || !HEX.test(prep.data) || prep.data.length < 10) fail("calldata is malformed");
    if (!DEC.test(String(prep.nonce)) || !DEC.test(String(prep.deadline))) fail("nonce or deadline is malformed");
    const td = prep.typedData as {
      types?: Record<string, unknown>;
      primaryType?: unknown;
      domain?: Record<string, unknown>;
      message?: Record<string, unknown>;
    } | null;
    if (!td || typeof td !== "object" || !td.domain || !td.message || !td.types) fail("typed data is malformed");
    const { domain, message, types } = td as Required<NonNullable<typeof td>>;

    // Envelope.
    if (td!.primaryType !== "OwnerOp") fail("primaryType is not OwnerOp");
    const typeNames = Object.keys(types).sort();
    if (typeNames.join() !== ["EIP712Domain", "OwnerOp"].join() && typeNames.join() !== "OwnerOp") fail("unexpected EIP-712 types");
    if (!sameFields(types.OwnerOp, OWNER_OP_TYPE)) fail("OwnerOp type differs");
    if (types.EIP712Domain !== undefined && !sameFields(types.EIP712Domain, DOMAIN_TYPE)) fail("EIP712Domain type differs");
    if (Object.keys(domain).sort().join() !== "chainId,name,verifyingContract,version") fail("domain has unexpected fields");
    if (String(domain.chainId) !== String(CHAIN_ID)) fail(`domain chainId is ${String(domain.chainId)}, not ${CHAIN_ID}`);
    if (domain.name !== "AgentVault" || domain.version !== "1") fail("domain is not AgentVault v1");
    if (typeof domain.verifyingContract !== "string" || domain.verifyingContract.toLowerCase() !== vault.toLowerCase()) {
      fail("verifyingContract is not your vault");
    }

    // Message ↔ calldata binding.
    if (Object.keys(message).sort().join() !== "dataHash,deadline,nonce") fail("message has unexpected fields");
    if (String(message.dataHash).toLowerCase() !== keccak256(prep.data as Hex).toLowerCase()) fail("dataHash does not match the calldata");
    if (String(message.nonce) !== String(prep.nonce)) fail("message nonce differs");
    if (String(message.deadline) !== String(prep.deadline)) fail("message deadline differs");
    const deadline = BigInt(String(prep.deadline));
    const now = BigInt(Math.floor(nowSeconds));

    // Calldata ↔ request.
    const decoded = decodeAndMatch(req, prep.data as Hex);

    // Clock last: a payload that differs is a mismatch whatever the time says.
    if (deadline <= now) throw new Mismatch("deadline has passed", "clock");
    if (deadline > now + BigInt(MAX_DEADLINE_AHEAD_S)) throw new Mismatch("deadline is more than an hour ahead", "clock");

    const verified = deepFreeze({
      decoded,
      typed: toViemTypedData(td),
      deadline,
      display: req.display ? { ...req.display } : undefined,
    }) as VerifiedPrepared;
    registry.add(verified);
    return { ok: true, verified };
  } catch (e) {
    if (e instanceof Mismatch) return { ok: false, kind: e.kind, reason: e.message };
    return { ok: false, kind: "mismatch", reason: e instanceof Error ? e.message : "unverifiable" };
  }
}
