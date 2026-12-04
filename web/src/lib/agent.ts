/**
 * The agent API (docs/api.md "Agent"): types, defensive parsing, status vocabulary, the intent
 * form (draft → reviewed values → confirm body) and the createTask signing request built from
 * what the OWNER confirmed. Pure; React lives in components.
 */
import { decodeFunctionData, getAddress, hashStruct, isAddress, keccak256, stringToBytes, type Hex } from "viem";
import { apiFetch } from "./api";
import { AmountError, canonicalUsd, parseUnits, usdToBase } from "./amount";
import { CLOCK_MESSAGE, type Confirm, type OwnerOpDeps } from "./ownerOp";
import { cleanLabel } from "./text";
import { lookupCopy } from "./copy";
import type { PreparedOp } from "./verifyPrepared";
import { VAULT_OWNER_ABI } from "./vaultAbi";

/* ------------------------------------------------------------------ vocabulary */

export const AGENT_STATUSES = [
  "draft",
  "awaiting_signature",
  "running",
  "waiting_approval",
  "succeeded",
  "failed",
  "cancelled",
  "expired",
] as const;
export type AgentStatus = (typeof AGENT_STATUSES)[number];
export const TERMINAL_STATUSES: readonly AgentStatus[] = ["succeeded", "failed", "cancelled", "expired"];
export const isTerminal = (s: string): boolean => (TERMINAL_STATUSES as readonly string[]).includes(s);
export const isAgentStatus = (s: unknown): s is AgentStatus => typeof s === "string" && (AGENT_STATUSES as readonly string[]).includes(s);

export type StatusTone = "pending" | "mined" | "ok" | "fail" | "blocked" | "neutral";

export const STATUS_LABEL: Record<AgentStatus, { label: string; tone: StatusTone }> = {
  draft: { label: "Draft", tone: "neutral" },
  awaiting_signature: { label: "Waiting for your signature", tone: "pending" },
  running: { label: "Running", tone: "mined" },
  waiting_approval: { label: "Needs your approval", tone: "pending" },
  succeeded: { label: "Booked", tone: "ok" },
  failed: { label: "Failed", tone: "fail" },
  cancelled: { label: "Cancelled", tone: "neutral" },
  expired: { label: "Expired", tone: "neutral" },
};

/* ------------------------------------------------------------------ shapes */

export const CABINS = ["economy", "premium_economy", "business", "first"] as const;
export type Cabin = (typeof CABINS)[number];
export const CABIN_LABEL: Record<Cabin, string> = {
  economy: "Economy",
  premium_economy: "Premium economy",
  business: "Business",
  first: "First",
};

export interface Constraints {
  kind: "flight";
  origin: string;
  destination: string;
  date: string;
  cabin: string;
  adults: number;
  maxStops: number;
  note: string;
}

export interface DraftMerchant {
  name: string;
  merchant: `0x${string}`;
  rate: string;
  allowlisted: boolean;
  rateMismatch: boolean;
}

export interface Draft {
  /** The server's demo rate, when the API sends it (preferred over the merchants' rates). */
  rate?: string;
  constraints: Constraints;
  budgetUsd: string;
  merchants: DraftMerchant[];
  questions: string[];
  warnings: string[];
}

export interface TaskResult {
  bookingReference: string;
  merchant: string;
  flight: string;
  priceUsd: string;
  amount: string;
  orderKey: string;
  txHash?: string;
  summary: string;
}

export interface AgentTask {
  id: string;
  taskId: string | null;
  status: AgentStatus;
  displayStatus: AgentStatus;
  prompt: string;
  constraints: Partial<Constraints> | null;
  budgetUsd?: string;
  sessionAddress: string | null;
  expiresAt: string | null;
  createdAt: string;
  result?: TaskResult;
  failure?: string;
  /** Detail only: the indexed vault task exists and is open (e.g. created after a cancel). */
  chainTaskOpen?: boolean;
  /**
   * Detail only: the task has the `chain_task_open` status step (its vault task was created on
   * chain after it ended here). Absent from older servers: then the step itself is the evidence.
   */
  chainTaskNote?: boolean;
}

export interface ConfirmInput {
  constraints: Constraints;
  budgetUsd: string;
  maxPerPurchaseUsd: string;
  merchants: string[];
  expiryMinutes: number;
  allowBlockedDemo: boolean;
}

export interface ConfirmResponse {
  taskId: string;
  sessionKey: string;
  intentHash: string;
  budget: string;
  maxPerPurchase: string;
  expiry: number;
  merchants: string[];
  rate: string;
  prepared: PreparedOp;
}

/* ------------------------------------------------------------------ parsing */

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const B32 = /^0x[0-9a-fA-F]{64}$/;
const DEC = /^\d{1,40}$/;
const USD = /^\d{1,9}(\.\d{1,2})?$/;
const RATE = /^\d{1,6}(\.\d{1,6})?$/;

export const isTaskUuid = (s: unknown): s is string => typeof s === "string" && UUID.test(s);
export const isBytes32 = (s: unknown): s is string => typeof s === "string" && B32.test(s);
export const isUsd = (s: unknown): s is string => typeof s === "string" && USD.test(s);
export const isBaseUnits = (s: unknown): s is string => typeof s === "string" && DEC.test(s);
export const isRate = (s: unknown): s is string => typeof s === "string" && RATE.test(s);

type Obj = Record<string, unknown>;
const obj = (v: unknown): Obj | null => (v && typeof v === "object" && !Array.isArray(v) ? (v as Obj) : null);
const str = (v: unknown, max = 500): string | undefined => (typeof v === "string" ? v.slice(0, max) : undefined);
const int = (v: unknown): number | undefined => (typeof v === "number" && Number.isSafeInteger(v) ? v : undefined);

function parseConstraints(v: unknown): Partial<Constraints> | null {
  const o = obj(v);
  if (!o) return null;
  const c: Partial<Constraints> = {};
  if (o.kind === "flight") c.kind = "flight";
  for (const k of ["origin", "destination", "date", "cabin", "note"] as const) {
    const s = str(o[k], 300);
    if (s !== undefined) c[k] = s;
  }
  for (const k of ["adults", "maxStops"] as const) {
    const n = int(o[k]);
    if (n !== undefined) c[k] = n;
  }
  return c;
}

const LEGACY_TOKEN_DECIMAL = /^\d{1,30}\.\d{1,6}$/;

/**
 * `result.amount` is tUSD8 base units (digits only). Rows written before the backend fix carry a
 * tUSD8 decimal ("1.0458"): a string WITH a decimal point is converted; anything else is dropped.
 */
function resultAmount(v: unknown): string {
  if (isBaseUnits(v)) return v;
  if (typeof v !== "string" || !LEGACY_TOKEN_DECIMAL.test(v)) return "";
  try {
    return parseUnits(v).toString();
  } catch {
    return "";
  }
}

function parseResult(v: unknown): TaskResult | undefined {
  const o = obj(v);
  if (!o) return undefined;
  const r: TaskResult = {
    bookingReference: cleanLabel(str(o.bookingReference, 64) ?? "", 32),
    merchant: cleanLabel(str(o.merchant, 120) ?? ""),
    flight: cleanLabel(str(o.flight, 120) ?? ""),
    priceUsd: isUsd(o.priceUsd) ? o.priceUsd : "",
    amount: resultAmount(o.amount),
    orderKey: isBytes32(o.orderKey) ? o.orderKey : "",
    summary: cleanLabel(str(o.summary, 1000) ?? "", 600),
  };
  if (typeof o.txHash === "string" && B32.test(o.txHash)) r.txHash = o.txHash;
  return r;
}

/** One task view, or null when it is not shaped like one (never trusted further). */
export function parseTask(v: unknown): AgentTask | null {
  const o = obj(v);
  if (!o || !isTaskUuid(o.id) || !isAgentStatus(o.status)) return null;
  const t: AgentTask = {
    id: o.id,
    taskId: isBytes32(o.taskId) ? o.taskId : null,
    status: o.status,
    displayStatus: isAgentStatus(o.displayStatus) ? o.displayStatus : o.status,
    prompt: str(o.prompt, 600) ?? "",
    constraints: parseConstraints(o.constraints),
    sessionAddress: typeof o.sessionAddress === "string" && isAddress(o.sessionAddress, { strict: false }) ? o.sessionAddress : null,
    expiresAt: str(o.expiresAt, 40) ?? null,
    createdAt: str(o.createdAt, 40) ?? "",
  };
  if (isUsd(o.budgetUsd)) t.budgetUsd = o.budgetUsd;
  const result = parseResult(o.result);
  if (result) t.result = result;
  const failure = str(o.failure, 1000);
  if (failure) t.failure = failure;
  if (typeof o.chainTaskOpen === "boolean") t.chainTaskOpen = o.chainTaskOpen;
  if (typeof o.chainTaskNote === "boolean") t.chainTaskNote = o.chainTaskNote;
  return t;
}

export function parseTaskList(v: unknown): AgentTask[] {
  const items = obj(v)?.items;
  return Array.isArray(items) ? items.map(parseTask).filter((t): t is AgentTask => t !== null) : [];
}

function parseMerchant(v: unknown): DraftMerchant | null {
  const o = obj(v);
  if (!o || typeof o.merchant !== "string" || !isAddress(o.merchant, { strict: false })) return null;
  const name = cleanLabel(str(o.name, 120) ?? "");
  if (!name || !isRate(o.rate)) return null;
  return {
    name,
    merchant: getAddress(o.merchant),
    rate: o.rate,
    allowlisted: o.allowlisted === true,
    rateMismatch: o.rateMismatch === true,
  };
}

const textList = (v: unknown, max: number) =>
  Array.isArray(v) ? v.filter((x): x is string => typeof x === "string").slice(0, max).map((s) => cleanLabel(s, 300)).filter(Boolean) : [];

export function parseDraftResponse(v: unknown): { id: string; draft: Draft } | null {
  const o = obj(v);
  const d = obj(o?.draft);
  if (!o || !d || !isTaskUuid(o.id)) return null;
  const c = parseConstraints(d.constraints) ?? {};
  const rate = isRate(d.rate) ? d.rate : isRate(o.rate) ? o.rate : undefined;
  return {
    id: o.id,
    draft: {
      ...(rate ? { rate } : {}),
      constraints: {
        kind: "flight",
        origin: c.origin ?? "",
        destination: c.destination ?? "",
        date: c.date ?? "",
        cabin: c.cabin ?? "economy",
        adults: c.adults ?? 1,
        maxStops: c.maxStops ?? 1,
        note: c.note ?? "",
      },
      budgetUsd: isUsd(d.budgetUsd) ? d.budgetUsd : "",
      merchants: Array.isArray(d.merchants) ? d.merchants.map(parseMerchant).filter((m): m is DraftMerchant => m !== null) : [],
      questions: textList(d.questions, 10),
      warnings: textList(d.warnings, 10),
    },
  };
}

/* ------------------------------------------------------------------ status / time */

/** The status to show: "expired" once expiresAt has passed for a non-terminal task. */
export function effectiveStatus(t: Pick<AgentTask, "displayStatus" | "expiresAt">, nowMs: number): AgentStatus {
  if (isTerminal(t.displayStatus)) return t.displayStatus;
  const exp = t.expiresAt ? Date.parse(t.expiresAt) : NaN;
  if (Number.isFinite(exp) && exp <= nowMs) return "expired";
  return t.displayStatus;
}

/**
 * What the console should be. For awaiting_signature (confirmed, not yet seen on chain), from
 * this tab's record of its signing attempts (lib/signedTasks) and the indexed vault task:
 *   starting        → the vault task is indexed, or an attempt here reached the relay stage and
 *                     is not known to have failed (tx id known or not: may be in flight);
 *   not-started     → the relayer reported this tab's only relayed tx failed or dropped;
 *   not-signed-here → every attempt here stopped before the relay stage;
 *   unknown         → no record here (maybe signed elsewhere).
 * None of them offers anything destructive: an unsigned task expires on its own.
 */
export type ConsoleMode = "draft" | "starting" | "not-started" | "not-signed-here" | "unknown" | "live" | "terminal";

export function consoleMode(
  t: Pick<AgentTask, "status" | "displayStatus" | "expiresAt">,
  nowMs: number,
  evidence: { signing: "in-flight" | "not-started" | "not-signed-here" | null; chainTaskIndexed: boolean },
): ConsoleMode {
  const s = effectiveStatus(t, nowMs);
  if (isTerminal(s)) return "terminal";
  if (s === "draft") return "draft";
  if (s === "awaiting_signature") {
    if (evidence.chainTaskIndexed || evidence.signing === "in-flight") return "starting";
    if (evidence.signing === "not-started") return "not-started";
    if (evidence.signing === "not-signed-here") return "not-signed-here";
    return "unknown";
  }
  return "live";
}

/** "in 12 min", "in 1 h 5 min", "Expired". */
export function countdown(expiresAt: string | null, nowMs: number): string | null {
  if (!expiresAt) return null;
  const exp = Date.parse(expiresAt);
  if (!Number.isFinite(exp)) return null;
  const s = Math.floor((exp - nowMs) / 1000);
  if (s <= 0) return "Expired";
  if (s < 60) return `in ${s} s`;
  const m = Math.ceil(s / 60);
  if (m < 60) return `in ${m} min`;
  return `in ${Math.floor(m / 60)} h${m % 60 ? ` ${m % 60} min` : ""}`;
}

/** "TPE → NRT · 2026-12-20 · Economy · 1 adult · ≤ 1 stop". */
export function constraintsLine(c: Partial<Constraints> | null): string {
  if (!c) return "";
  const parts: string[] = [];
  if (c.origin && c.destination) parts.push(`${c.origin} → ${c.destination}`);
  if (c.date) parts.push(c.date);
  if (c.cabin) parts.push(lookupCopy<string>(CABIN_LABEL, c.cabin, c.cabin));
  if (c.adults !== undefined) parts.push(c.adults === 1 ? "1 adult" : `${c.adults} adults`);
  if (c.maxStops !== undefined) parts.push(c.maxStops === 0 ? "nonstop" : `≤ ${c.maxStops} stop${c.maxStops === 1 ? "" : "s"}`);
  return cleanLabel(parts.join(" · "), 200);
}

/* ------------------------------------------------------------------ the form */

export interface IntentFormValues {
  origin: string;
  destination: string;
  date: string;
  cabin: string;
  adults: string;
  maxStops: string;
  note: string;
  budgetUsd: string;
  maxPerPurchaseUsd: string;
  expiryMinutes: string;
  /** Checksummed addresses the owner ticked. */
  merchants: string[];
  allowBlockedDemo: boolean;
}

export type FormField = keyof IntentFormValues;
export type FormErrors = Partial<Record<FormField, string>>;

export const EXPIRY_MIN = 15;
export const EXPIRY_MAX = 120;
export const EXPIRY_DEFAULT = 60;
export const MAX_BUDGET_USD = "100000.00";
export const MAX_TASK_MERCHANTS = 8;
export const PROMPT_MAX = 500;

/** The demo rate: the draft's own `rate` when the API sends one, else a merchant that agrees with the server. */
export function draftRate(d: Pick<Draft, "rate" | "merchants">): string | null {
  return d.rate ?? demoRateOf(d.merchants);
}

/** The rate of a merchant that agrees with the server. */
export function demoRateOf(merchants: readonly Pick<DraftMerchant, "rate" | "rateMismatch">[]): string | null {
  return merchants.find((m) => !m.rateMismatch)?.rate ?? null;
}

/** A merchant can be selected when it is allowlisted, or (demo toggle on) to show the block. */
export function selectable(m: DraftMerchant, allowBlockedDemo: boolean): boolean {
  return m.allowlisted || allowBlockedDemo;
}

export function draftToForm(d: Draft): IntentFormValues {
  return {
    origin: d.constraints.origin.toUpperCase(),
    destination: d.constraints.destination.toUpperCase(),
    date: d.constraints.date,
    cabin: (CABINS as readonly string[]).includes(d.constraints.cabin) ? d.constraints.cabin : "economy",
    adults: String(d.constraints.adults),
    maxStops: String(d.constraints.maxStops),
    note: d.constraints.note,
    budgetUsd: d.budgetUsd,
    maxPerPurchaseUsd: d.budgetUsd,
    expiryMinutes: String(EXPIRY_DEFAULT),
    merchants: d.merchants.filter((m) => m.allowlisted && !m.rateMismatch).map((m) => m.merchant),
    allowBlockedDemo: false,
  };
}

/**
 * Turning the blocked-purchase demo on pre-selects the non-allowlisted merchants; turning it
 * off unticks them (they cannot be paid and the backend would refuse the confirm).
 */
export function setBlockedDemo(v: IntentFormValues, merchants: DraftMerchant[], on: boolean): IntentFormValues {
  const blocked = merchants.filter((m) => !m.allowlisted).map((m) => m.merchant);
  const kept = v.merchants.filter((a) => !blocked.includes(a as `0x${string}`));
  return { ...v, allowBlockedDemo: on, merchants: on ? [...kept, ...blocked] : kept };
}

function usdError(v: string, what: string): string | null {
  if (v.trim() === "") return `Enter ${what}.`;
  if (!/^\d+(\.\d{1,2})?$/.test(v)) return "Use dollars with at most 2 decimals, like 300 or 120.50.";
  let cents: bigint;
  try {
    cents = parseUnits(v, 2);
  } catch (e) {
    return e instanceof AmountError ? e.message : "Invalid amount.";
  }
  if (cents <= 0n) return "Must be more than $0.";
  if (cents > parseUnits(MAX_BUDGET_USD, 2)) return "The demo caps a task at $100,000.";
  return null;
}

/** Mirrors the backend's confirm validation (agent/create.go, core/commerce). `today` = local YYYY-MM-DD. */
export function validateForm(v: IntentFormValues, merchants: DraftMerchant[], today: string, rate: string | null): FormErrors {
  const e: FormErrors = {};
  const iata = /^[A-Z]{3}$/;
  if (!iata.test(v.origin)) e.origin = "Three letters, like TPE.";
  if (!iata.test(v.destination)) e.destination = "Three letters, like NRT.";
  else if (v.origin === v.destination) e.destination = "Pick a different airport from the origin.";
  if (!/^\d{4}-\d{2}-\d{2}$/.test(v.date) || Number.isNaN(Date.parse(`${v.date}T00:00:00Z`))) e.date = "Pick a date.";
  else if (v.date < today) e.date = "That date is in the past.";
  if (!(CABINS as readonly string[]).includes(v.cabin)) e.cabin = "Pick a cabin.";
  if (!/^[1-4]$/.test(v.adults)) e.adults = "1 to 4 adults.";
  if (!/^[0-2]$/.test(v.maxStops)) e.maxStops = "0, 1 or 2 stops.";
  // The confirm body trims the note; only what the backend rejects (control / format / line
  // separator characters) is an error.
  const note = v.note.trim();
  if ([...note].length > 280) e.note = "At most 280 characters.";
  else if (/[\p{Cc}\p{Cf}\u2028\u2029]/u.test(note) || /[\uD800-\uDBFF](?![\uDC00-\uDFFF])|(?<![\uD800-\uDBFF])[\uDC00-\uDFFF]/.test(note)) {
    e.note = "Plain text on one line, please.";
  }

  const be = usdError(v.budgetUsd, "a budget");
  if (be) e.budgetUsd = be;
  const me = usdError(v.maxPerPurchaseUsd, "a maximum per purchase");
  if (me) e.maxPerPurchaseUsd = me;
  if (!be && !me && parseUnits(v.maxPerPurchaseUsd, 2) > parseUnits(v.budgetUsd, 2)) {
    e.maxPerPurchaseUsd = "Can't be more than the budget.";
  }
  if (rate && !be && usdToBase(v.budgetUsd, rate) === 0n) e.budgetUsd = "Rounds to 0 tUSD8 at the demo rate.";
  if (rate && !me && !e.maxPerPurchaseUsd && usdToBase(v.maxPerPurchaseUsd, rate) === 0n) e.maxPerPurchaseUsd = "Rounds to 0 tUSD8 at the demo rate.";

  const mins = /^\d{1,3}$/.test(v.expiryMinutes) ? Number(v.expiryMinutes) : NaN;
  if (!(mins >= EXPIRY_MIN && mins <= EXPIRY_MAX)) e.expiryMinutes = `${EXPIRY_MIN} to ${EXPIRY_MAX} minutes.`;

  const known = new Map(merchants.map((m) => [m.merchant.toLowerCase(), m]));
  const chosen = v.merchants.filter((a) => known.has(a.toLowerCase()));
  if (chosen.length === 0) e.merchants = "Choose at least one merchant.";
  else if (chosen.length > MAX_TASK_MERCHANTS) e.merchants = `Choose at most ${MAX_TASK_MERCHANTS} merchants.`;
  else if (!v.allowBlockedDemo && chosen.some((a) => !known.get(a.toLowerCase())!.allowlisted)) {
    e.merchants = "A merchant you chose is not on your allowlist. Untick it or turn on the blocked-purchase demo.";
  }
  return e;
}

/** Bytewise ascending (lower-case hex compare): the backend's canonical merchant order. */
export function sortMerchants(addrs: readonly string[]): string[] {
  return [...new Set(addrs.map((a) => getAddress(a)))].sort((a, b) => {
    const x = a.toLowerCase();
    const y = b.toLowerCase();
    return x < y ? -1 : x > y ? 1 : 0;
  });
}

/** The confirm body, normalised the way the backend canonicalises it. Call after validateForm. */
export function toConfirmInput(v: IntentFormValues): ConfirmInput {
  return {
    constraints: {
      kind: "flight",
      origin: v.origin.trim().toUpperCase(),
      destination: v.destination.trim().toUpperCase(),
      date: v.date.trim(),
      cabin: v.cabin,
      adults: Number(v.adults),
      maxStops: Number(v.maxStops),
      note: v.note.trim(),
    },
    budgetUsd: canonicalUsd(v.budgetUsd),
    maxPerPurchaseUsd: canonicalUsd(v.maxPerPurchaseUsd),
    merchants: sortMerchants(v.merchants),
    expiryMinutes: Number(v.expiryMinutes),
    allowBlockedDemo: v.allowBlockedDemo,
  };
}

/** Maps the backend's validation-failed fields onto the form (with our own words). */
export function fieldErrorsFromProblem(fields: { field: string; message: string }[] | undefined): FormErrors {
  const e: FormErrors = {};
  for (const f of fields ?? []) {
    if (f.field === "budgetUsd") e.budgetUsd = "The server refused this budget. Check the amount.";
    else if (f.field === "maxPerPurchaseUsd") e.maxPerPurchaseUsd = "The server refused this amount. Check it is not above the budget.";
    else if (f.field === "expiryMinutes") e.expiryMinutes = `${EXPIRY_MIN} to ${EXPIRY_MAX} minutes.`;
    else if (f.field === "merchants") e.merchants = "The server refused a merchant. It may not be on your allowlist any more.";
    else if (f.field.startsWith("constraints")) e.origin = "The server refused the trip details. Check the route and date.";
  }
  return e;
}

/**
 * The merchant addresses an `agent-merchant-not-allowed` (or a merchants validation) problem
 * names in its field data, validated and checksummed; shown as text with their directory names.
 */
export function merchantsInProblem(fields: { field: string; message: string }[] | undefined): string[] {
  const out = new Set<string>();
  for (const f of fields ?? []) {
    if (f.field !== "merchants") continue;
    for (const m of f.message.match(/0x[0-9a-fA-F]{40}/g) ?? []) if (isAddress(m, { strict: false })) out.add(getAddress(m));
  }
  return [...out];
}

/* ------------------------------------------------------------------ createTask signing */

/** The confirm response disagrees with what the owner confirmed: refused before verification. */
export class PreparedMismatch extends Error {
  override name = "PreparedMismatch";
  /** The sentence for the owner; defaults to the generic mismatch message. */
  constructor(
    reason: string,
    readonly userMessage?: string,
  ) {
    super(reason);
  }
}

export const RULES_MISMATCH_MESSAGE = "The task's rules do not match what you confirmed.";
export const RATE_MESSAGE = "Unexpected exchange rate. Nothing was signed.";

/**
 * core/commerce canonicalJSON of Constraints: Go's encoding/json with SetEscapeHTML(false), keys
 * in struct order, no omitted fields. For the strings the form allows (no control or format
 * characters) JSON.stringify produces the same bytes; U+2028/2029 are escaped like Go does.
 */
export function constraintsCanonicalJson(c: Constraints): string {
  const q = (v: string) => JSON.stringify(v).replace(/\u2028/g, "\\u2028").replace(/\u2029/g, "\\u2029");
  const n = (v: number) => {
    if (!Number.isSafeInteger(v)) throw new PreparedMismatch("a constraint number is not an integer");
    return String(v);
  };
  return `{"kind":${q(c.kind)},"origin":${q(c.origin)},"destination":${q(c.destination)},"date":${q(c.date)},"cabin":${q(c.cabin)},"adults":${n(c.adults)},"maxStops":${n(c.maxStops)},"note":${q(c.note)}}`;
}

/** keccak256 of the canonical JSON (core/commerce Constraints.Hash). */
export function constraintsHash(c: Constraints): Hex {
  return keccak256(stringToBytes(constraintsCanonicalJson(c)));
}

const INTENT_TYPES = {
  Intent: [
    { name: "taskId", type: "bytes32" },
    { name: "sessionKey", type: "address" },
    { name: "budget", type: "uint128" },
    { name: "hotAllowance", type: "uint128" },
    { name: "expiry", type: "uint64" },
    { name: "merchants", type: "address[]" },
    { name: "maxPerPurchase", type: "uint128" },
    { name: "constraintsHash", type: "bytes32" },
  ],
} as const;

/** core/eip712 IntentStructHash: the EIP-712 struct hash of the intent (not the full digest). */
export function intentStructHash(p: {
  taskId: string;
  sessionKey: string;
  budget: string;
  hotAllowance: string;
  expiry: string;
  merchants: readonly string[];
  maxPerPurchase: string;
  constraintsHash: string;
}): Hex {
  return hashStruct({
    types: INTENT_TYPES,
    primaryType: "Intent",
    data: {
      taskId: p.taskId as Hex,
      sessionKey: p.sessionKey as Hex,
      budget: BigInt(p.budget),
      hotAllowance: BigInt(p.hotAllowance),
      expiry: BigInt(p.expiry),
      merchants: p.merchants as Hex[],
      maxPerPurchase: BigInt(p.maxPerPurchase),
      constraintsHash: p.constraintsHash as Hex,
    },
  });
}

function parseConfirmResponse(v: unknown): ConfirmResponse {
  const o = obj(v);
  const p = obj(o?.prepared);
  if (!o || !p) throw new PreparedMismatch("the confirm response is malformed");
  if (!isBytes32(o.taskId)) throw new PreparedMismatch("taskId is not bytes32");
  if (typeof o.sessionKey !== "string" || !isAddress(o.sessionKey, { strict: false })) throw new PreparedMismatch("sessionKey is not an address");
  if (!isBaseUnits(o.budget) || !isBaseUnits(o.maxPerPurchase)) throw new PreparedMismatch("budget or maxPerPurchase is not a base-unit amount");
  if (typeof o.expiry !== "number" || !Number.isSafeInteger(o.expiry) || o.expiry <= 0) throw new PreparedMismatch("expiry is not unix seconds");
  if (!Array.isArray(o.merchants) || !o.merchants.every((m) => typeof m === "string" && isAddress(m, { strict: false }))) {
    throw new PreparedMismatch("merchants is not a list of addresses");
  }
  if (!isRate(o.rate)) throw new PreparedMismatch("rate is malformed");
  return {
    taskId: o.taskId,
    sessionKey: o.sessionKey,
    intentHash: isBytes32(o.intentHash) ? o.intentHash : "",
    budget: o.budget,
    maxPerPurchase: o.maxPerPurchase,
    expiry: o.expiry,
    merchants: o.merchants as string[],
    rate: o.rate,
    prepared: p as unknown as PreparedOp,
  };
}

/** The constraints hash is opaque to the client (not in the confirm response): read from the calldata, shown, signed. */
function calldataConstraintsHash(data: string): string {
  try {
    const d = decodeFunctionData({ abi: VAULT_OWNER_ABI, data: data as Hex });
    if (d.functionName !== "createTask") throw new Error();
    return (d.args[0] as { constraintsHash: string }).constraintsHash;
  } catch {
    throw new PreparedMismatch("the prepared calldata is not a createTask call");
  }
}

/** Slack for the task expiry against "now + expiry minutes" (clock skew, request time). */
export const EXPIRY_SLACK_S = 180;

/**
 * Checks the confirm response against what the owner confirmed and builds the createTask
 * params that verifyPrepared compares with the calldata:
 *   budget / maxPerPurchase = usdToBase(form USD, rate) — must equal the response;
 *   rate = the rate the form showed (when it showed one) — must equal the response;
 *   merchants = the sorted set the owner ticked — must equal the response;
 *   hotAllowance = 0;
 *   taskId, sessionKey, expiry from the response (shown in full in the summary), expiry within
 *   (now, now + minutes + slack]; constraintsHash from the calldata (opaque, shown).
 */
export function createTaskParams(input: ConfirmInput, res: ConfirmResponse, shownRate: string, nowS: number): Record<string, unknown> {
  if (res.rate !== shownRate) throw new PreparedMismatch(`the server's rate ${res.rate} differs from the rate you saw (${shownRate})`);
  // Sanity: at most 1 tUSD8 per USD (the demo rate is 0.01): a USD figure never buys more tUSD8.
  if (!isRate(res.rate) || parseUnits(res.rate, 6) > 1_000_000n || parseUnits(res.rate, 6) === 0n) {
    throw new PreparedMismatch(`rate ${res.rate} is outside (0, 1]`, RATE_MESSAGE);
  }
  const budget = usdToBase(input.budgetUsd, res.rate).toString();
  const maxPerPurchase = usdToBase(input.maxPerPurchaseUsd, res.rate).toString();
  if (res.budget !== budget) throw new PreparedMismatch("the budget differs from the one you confirmed");
  if (res.maxPerPurchase !== maxPerPurchase) throw new PreparedMismatch("the max per purchase differs from the one you confirmed");
  const merchants = sortMerchants(input.merchants);
  const theirs = res.merchants.map((m) => m.toLowerCase());
  if (theirs.length !== merchants.length || merchants.some((m, i) => m.toLowerCase() !== theirs[i])) {
    throw new PreparedMismatch("the merchants differ from the ones you ticked");
  }
  if (res.expiry <= nowS || res.expiry > nowS + input.expiryMinutes * 60 + EXPIRY_SLACK_S) {
    // Consistent with the server's own deadline (≈ server now + 10 min) → our clock is off.
    const deadline = /^\d{1,20}$/.test(String(res.prepared?.deadline)) ? Number(res.prepared.deadline) : NaN;
    const serverNow = deadline - 600;
    const consistent = Number.isFinite(serverNow) && Math.abs(res.expiry - (serverNow + input.expiryMinutes * 60)) <= EXPIRY_SLACK_S + input.expiryMinutes * 60;
    if (consistent && Math.abs(serverNow - nowS) > EXPIRY_SLACK_S) {
      throw new PreparedMismatch("the task expiry is off for this device's clock", CLOCK_MESSAGE);
    }
    throw new PreparedMismatch("the task expiry is not within the time you chose");
  }
  // The constraints hash must be the one of what the owner confirmed (recomputed here).
  const ours = constraintsHash(input.constraints);
  const signed = calldataConstraintsHash(res.prepared.data);
  if (signed.toLowerCase() !== ours.toLowerCase()) throw new PreparedMismatch("the constraints hash differs from the confirmed constraints", RULES_MISMATCH_MESSAGE);
  const params = {
    taskId: res.taskId,
    sessionKey: res.sessionKey,
    budget,
    hotAllowance: "0",
    maxPerPurchase,
    expiry: String(res.expiry),
    merchants,
    constraintsHash: ours,
  };
  // The intent hash the server reports must be the one of exactly these fields.
  if (!isBytes32(res.intentHash) || intentStructHash(params).toLowerCase() !== res.intentHash.toLowerCase()) {
    throw new PreparedMismatch("the intent hash differs from the intent built from what you confirmed");
  }
  return params;
}

/** The read that says the vault task exists (the indexer saw TaskCreated). */
export function taskCreatedConfirm(taskId: string): Confirm {
  return {
    path: `/api/v1/tasks/${encodeURIComponent(taskId)}`,
    predicate: (b) => !!b && typeof b === "object" && String((b as { taskId?: unknown }).taskId ?? "").toLowerCase() === taskId.toLowerCase(),
  };
}

/**
 * The injected prepare step for runOwnerOp: POST confirm (a fresh call on every attempt, so a
 * retry gets a new nonce), check it against the form, return what verifyPrepared compares.
 */
export function confirmAndPrepare(id: string, input: ConfirmInput, shownRate: string) {
  return async (deps: Pick<OwnerOpDeps, "fetch" | "signal" | "now">) => {
    const raw = await apiFetch<unknown>(`/api/v1/agent/tasks/${encodeURIComponent(id)}/confirm`, {
      method: "POST",
      json: input,
      fetch: deps.fetch,
      signal: deps.signal,
    });
    const res = parseConfirmResponse(raw);
    const params = createTaskParams(input, res, shownRate, Math.floor(deps.now() / 1000));
    return { prepared: res.prepared, params, confirm: taskCreatedConfirm(res.taskId), response: res };
  };
}

/* ------------------------------------------------------------------ failure text */

const ORDER_IN_TEXT = /\(order (0x[0-9a-fA-F]{64})\)/;
const RELAY_IN_TEXT = /relay tx ([0-9a-fA-F-]{8,64})\)/;
const APPROVAL_IN_TEXT = /\(approval (\d{1,20}),/;

/** References the backend puts into failure texts (agent/runner.go paymentNote), validated. */
export function failureRefs(text: string | undefined): { orderKey?: string; relayTxId?: string; approvalId?: string; relayPending?: true } {
  if (!text) return {};
  const out: { orderKey?: string; relayTxId?: string; approvalId?: string; relayPending?: true } = {};
  // "(relay tx pending)": a payment is in flight but no relay row is known yet.
  if (/relay tx pending\)/.test(text)) out.relayPending = true;
  const o = ORDER_IN_TEXT.exec(text);
  if (o) out.orderKey = o[1]!;
  const r = RELAY_IN_TEXT.exec(text);
  if (r && r[1] !== "00000000-0000-0000-0000-000000000000") out.relayTxId = r[1]!;
  const a = APPROVAL_IN_TEXT.exec(text);
  if (a) out.approvalId = a[1]!;
  return out;
}

/* ------------------------------------------------------------------ examples */

export const EXAMPLE_PROMPTS = [
  "Book an economy flight TPE→NRT on 12/20, budget 300",
  "Fly me from Taipei to Osaka next Friday, nonstop, under $250",
  "Two adults, business class SFO to Tokyo on 12/22, budget 2000",
] as const;

/* ------------------------------------------------------------------ draft notes */

const ASSUMED = /^assumed:\s*/i;

/**
 * The draft's `questions` mix genuine unknowns with the AI's assumptions ("Assumed: up to 1
 * stop — change if needed"). Assumptions (from questions or warnings) are shown calmly as plain
 * lines, without the prefix; genuine unknowns keep the "could not determine" treatment.
 */
export function splitDraftNotes(questions: readonly string[], warnings: readonly string[]): { assumptions: string[]; questions: string[]; warnings: string[] } {
  const assumptions: string[] = [];
  const take = (list: readonly string[]) =>
    list.filter((q) => {
      if (!ASSUMED.test(q)) return true;
      const rest = q.replace(ASSUMED, "").trim();
      if (rest) assumptions.push(rest.charAt(0).toUpperCase() + rest.slice(1));
      return false;
    });
  const q = take(questions);
  const w = take(warnings);
  return { assumptions, questions: q, warnings: w };
}
