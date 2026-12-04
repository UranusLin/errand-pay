import { getAddress } from "viem";
import { formatToken, formatUnits, rateLine } from "./amount";
import { cleanLabel } from "./text";
import type { DecodedOp } from "./verifyPrepared";

/** Display-only extras. Token amounts and addresses always come from the decoded calldata. */
export interface DescribeContext {
  /** Unix seconds when the signature expires (prepare deadline). */
  deadline?: bigint;
  /** Current unix seconds (for "in N min"). */
  now?: number;
  /** createTask: USD figures the user entered and the demo rate. verifyPrepared has already
   *  checked that they convert to exactly the decoded tUSD8 amounts. */
  usdBudget?: string;
  usdMaxPerPurchase?: string;
  rate?: string;
  /** Untrusted directory labels, lower-case address → name. Shown after the full address. */
  names?: Record<string, string>;
  /** The vault address could not be checked against the factory (RPC unreachable). */
  vaultUnverified?: boolean;
  /**
   * createTask: each merchant's state on the vault's payee allowlist, from the client's own read
   * of the indexed payees (lower-case address → allowed). Shown on each merchant line.
   */
  allowlist?: Record<string, boolean>;
  /**
   * setRules: the paused state the page showed when the owner pressed Save. When the calldata's
   * flag differs, the headline says so ("This will UNPAUSE your vault").
   */
  shownPaused?: boolean;
  /** IANA zone for local times (display only; the device's zone when absent). */
  timeZone?: string;
  /**
   * For id-only ops (approve, reject, confirmOrder, disputeOrder, closeTask, revokeTask,
   * requestCloseChannel): what the dashboard's INDEXED record says the id refers to. Shown under
   * a separate heading; it is not part of the signature.
   */
  subject?: { lines: SummaryLine[] };
}

/** `sentence`: plain prose (no mono, no break-all); `text`: ids and hashes. */
export type SummaryLineKind = "address" | "amount" | "text" | "time" | "sentence";

export interface SummaryLine {
  label: string;
  /** Full value: addresses are complete and checksummed, never shortened. */
  value: string;
  kind: SummaryLineKind;
  /** Secondary, untrusted context (e.g. a directory label), shown after the value. */
  note?: string;
  /** Technical line shown under a collapsed "Details" disclosure (still in `text`). */
  detail?: true;
}

export const SUBJECT_HEADING = "From the dashboard (not part of the signature)";
export const ID_ONLY_LINE: SummaryLine = {
  label: "What is signed",
  value: "Only this id. Your wallet cannot show what it refers to.",
  kind: "text",
};
const ID_ONLY_OPS = new Set(["approve", "reject", "confirmOrder", "disputeOrder", "closeTask", "revokeTask", "requestCloseChannel"]);

export interface OpSummary {
  /** One plain-language sentence. */
  headline: string;
  /** Label → full value, rendered monospace for addresses/amounts. Only what is signed. */
  lines: SummaryLine[];
  /** Id-only ops: the indexed record the id refers to, under SUBJECT_HEADING. Not signed. */
  subject?: { heading: string; lines: SummaryLine[] };
  /** Always "This sends nothing from your wallet." */
  footer: string;
  /** Accessible plain-text version (live region, tests). */
  text: string;
}

export const SUMMARY_FOOTER = "This sends nothing from your wallet.";

function addr(label: string, a: string, ctx: DescribeContext): SummaryLine {
  const full = getAddress(a);
  const name = ctx.names?.[full.toLowerCase()];
  const clean = name ? cleanLabel(name) : "";
  return clean ? { label, value: full, kind: "address", note: `labelled "${clean}" by the directory` } : { label, value: full, kind: "address" };
}

const amount = (label: string, v: bigint, note?: string): SummaryLine =>
  note ? { label, value: formatToken(v), kind: "amount", note } : { label, value: formatToken(v), kind: "amount" };

function groupUsd(usd: string) {
  const [w, f] = usd.split(".");
  return `$${(w ?? "").replace(/\B(?=(\d{3})+(?!\d))/g, ",")}${f !== undefined ? `.${f}` : ""}`;
}

function utc(seconds: bigint) {
  // Display only: a uint64 unix timestamp → "YYYY-MM-DD HH:MM UTC".
  const d = new Date(Number(seconds) * 1000);
  return Number.isNaN(d.getTime()) ? `${seconds}` : `${d.toISOString().slice(0, 16).replace("T", " ")} UTC`;
}

function local(seconds: bigint, timeZone?: string) {
  // Display only: the same instant in the device's zone → "YYYY-MM-DD HH:MM GMT+8".
  const d = new Date(Number(seconds) * 1000);
  if (Number.isNaN(d.getTime())) return `${seconds}`;
  try {
    const parts = new Intl.DateTimeFormat("en-US", {
      timeZone,
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
      hourCycle: "h23",
      timeZoneName: "short",
    }).formatToParts(d);
    const p = (t: Intl.DateTimeFormatPartTypes) => parts.find((x) => x.type === t)?.value ?? "";
    return `${p("year")}-${p("month")}-${p("day")} ${p("hour")}:${p("minute")} ${p("timeZoneName")}`.trim();
  } catch {
    return utc(seconds);
  }
}

function body(d: DecodedOp, ctx: DescribeContext): { headline: string; lines: SummaryLine[] } {
  switch (d.op) {
    case "setRules": {
      // The flag is the calldata's; the page's state only decides how loudly it is said.
      const change = ctx.shownPaused === undefined || ctx.shownPaused === d.paused ? "" : d.paused ? " This will PAUSE your vault." : " This will UNPAUSE your vault.";
      const keeps = d.paused && ctx.shownPaused === true;
      return {
        headline: `You are signing new rules for your vault.${change}`,
        lines: [
          amount("Daily limit", d.dailyLimit),
          amount("Auto-approve up to", d.autoApproveThreshold),
          { label: "Paused", value: d.paused ? (keeps ? "Yes (keeps your vault paused)" : "Yes") : "No", kind: "text" },
        ],
      };
    }
    case "setPayee":
      return {
        headline: d.allowed ? "You are allowing your agents to pay this address." : "You are removing this address from your payees.",
        lines: [addr("Payee", d.payee, ctx)],
      };
    case "setPaused":
      return { headline: d.paused ? "You are pausing your vault: every payment stops." : "You are resuming your vault.", lines: [] };
    case "withdraw":
      return {
        headline: `You are withdrawing ${formatToken(d.amount)} from your vault.`,
        lines: [amount("Amount", d.amount), addr("To", d.to, ctx)],
      };
    case "createTask": {
      const budget = ctx.usdBudget ? `${groupUsd(ctx.usdBudget)} (= ${formatUnits(d.budget, { group: true })} tUSD8)` : formatToken(d.budget);
      const allow = (m: string): boolean | undefined => (ctx.allowlist && Object.hasOwn(ctx.allowlist, m.toLowerCase()) ? ctx.allowlist[m.toLowerCase()] : undefined);
      const merchants: SummaryLine[] =
        d.merchants.length === 0
          ? [{ label: "Merchants", value: "any allowed payee", kind: "text" }]
          : d.merchants.map((m, i) => {
              const line = addr(d.merchants.length === 1 ? "Merchant" : `Merchant ${i + 1}`, m, ctx);
              const a = allow(m);
              if (a === undefined) return line;
              const state = a ? "on your allowlist" : "NOT on your allowlist: your vault will block payments to it";
              return { ...line, note: line.note ? `${line.note}; ${state}` : state };
            });
      const offList = d.merchants.some((m) => allow(m) === false);
      const left = ctx.now !== undefined ? Number(d.expiry) - Math.floor(ctx.now) : null;
      const inMin = left === null ? "" : left <= 0 ? " (already passed)" : ` (in ${Math.max(1, Math.round(left / 60))} min)`;
      return {
        headline: `You are authorising up to ${budget} for this task.`,
        lines: [
          ...(offList
            ? [{ label: "Demo", value: "this task names a merchant your vault does not allow. Nothing can be paid to it.", kind: "sentence" as const }]
            : []),
          amount("Budget", d.budget, ctx.usdBudget && ctx.rate ? `${groupUsd(ctx.usdBudget)} at ${rateLine(ctx.rate)}` : undefined),
          amount("Max per purchase", d.maxPerPurchase, ctx.usdMaxPerPurchase ? `${groupUsd(ctx.usdMaxPerPurchase)}` : undefined),
          { label: "Task expires", value: `${local(d.expiry, ctx.timeZone)}${inMin}`, kind: "time" },
          ...merchants,
          { ...addr("Session key", d.sessionKey, ctx), detail: true },
          { ...amount("Hot allowance", d.hotAllowance), detail: true },
          { label: "Task ID", value: d.taskId, kind: "text", detail: true },
          { label: "Constraints hash", value: d.constraintsHash, kind: "text", detail: true },
          { label: "Task expires (UTC)", value: utc(d.expiry), kind: "time", detail: true },
        ],
      };
    }
    case "revokeTask":
      return { headline: "You are revoking a task. Its session key stops working.", lines: [{ label: "Task ID", value: d.taskId, kind: "text" }] };
    case "closeTask":
      return { headline: "You are closing a task.", lines: [{ label: "Task ID", value: d.taskId, kind: "text" }] };
    case "requestCloseChannel":
      return { headline: "You are closing a payment channel.", lines: [{ label: "Channel ID", value: d.channelId, kind: "text" }] };
    case "approve":
      return { headline: `You are approving payment request #${d.id}.`, lines: [{ label: "Approval ID", value: d.id.toString(), kind: "text" }] };
    case "reject":
      return { headline: `You are rejecting payment request #${d.id}.`, lines: [{ label: "Approval ID", value: d.id.toString(), kind: "text" }] };
    case "confirmOrder":
      return { headline: "You are confirming delivery of an order.", lines: [{ label: "Order key", value: d.orderKey, kind: "text" }] };
    case "disputeOrder":
      return { headline: "You are disputing an order.", lines: [{ label: "Order key", value: d.orderKey, kind: "text" }] };
  }
}

export const SUBJECT_LABEL_MAX = 40;
export const SUBJECT_VALUE_MAX = 120;

function cleanSubjectLine(l: SummaryLine): SummaryLine & { note: string | undefined } {
  const note = l.note ? cleanLabel(l.note) : "";
  return {
    label: cleanLabel(l.label, SUBJECT_LABEL_MAX),
    value: cleanLabel(l.value, SUBJECT_VALUE_MAX),
    kind: l.kind,
    note: note || undefined,
  };
}

/** What the user is about to sign, built only from the verified calldata. */
export function describeOp(d: DecodedOp, ctx: DescribeContext = {}): OpSummary {
  const { headline, lines } = body(d, ctx);
  const idOnly = ID_ONLY_OPS.has(d.op);
  if (idOnly) lines.push(ID_ONLY_LINE);
  if (ctx.deadline !== undefined && ctx.now !== undefined) {
    const secs = Number(ctx.deadline - BigInt(Math.floor(ctx.now)));
    lines.push({ label: "Signature expires", value: secs <= 0 ? "expired" : `in ${Math.max(1, Math.round(secs / 60))} min`, kind: "time" });
  }
  if (ctx.vaultUnverified) {
    lines.push({ label: "Vault", value: "could not independently verify the vault address", kind: "text" });
  }
  // The subject is the dashboard's own record (from the indexer and the agent API): every string
  // is cleaned and capped like an untrusted label, and it stays apart from the signed lines.
  const subjectLines = idOnly && ctx.subject?.lines.length ? ctx.subject.lines.map(cleanSubjectLine) : null;
  const line = (l: SummaryLine) => `${l.label}: ${l.value}${l.note ? ` (${l.note})` : ""}.`;
  const text = [
    headline,
    ...lines.map(line),
    ...(subjectLines ? [`${SUBJECT_HEADING}:`, ...subjectLines.map(line)] : []),
    SUMMARY_FOOTER,
  ].join(" ");
  const summary: OpSummary = { headline, lines, footer: SUMMARY_FOOTER, text };
  if (subjectLines) summary.subject = { heading: SUBJECT_HEADING, lines: subjectLines.map(({ note, ...l }) => (note ? { ...l, note } : l)) };
  return summary;
}

const HEX = /^0x[0-9a-fA-F]+$/;

/**
 * Only addresses and hex ids/hashes may break at any character (they have no word boundaries);
 * every other value wraps at word boundaries (prose never breaks mid-word).
 */
export function breaksAnywhere(l: Pick<SummaryLine, "kind" | "value"> & Partial<SummaryLine>): boolean {
  return l.kind === "address" || (l.kind === "text" && HEX.test(l.value));
}
