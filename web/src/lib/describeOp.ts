import { getAddress } from "viem";
import { formatToken, formatUnits } from "./amount";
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
}

export type SummaryLineKind = "address" | "amount" | "text" | "time";

export interface SummaryLine {
  label: string;
  /** Full value: addresses are complete and checksummed, never shortened. */
  value: string;
  kind: SummaryLineKind;
  /** Secondary, untrusted context (e.g. a directory label), shown after the value. */
  note?: string;
}

export interface OpSummary {
  /** One plain-language sentence. */
  headline: string;
  /** Label → full value, rendered monospace for addresses/amounts. */
  lines: SummaryLine[];
  /** Always "This sends nothing from your wallet." */
  footer: string;
  /** Accessible plain-text version (live region, tests). */
  text: string;
}

export const SUMMARY_FOOTER = "This sends nothing from your wallet.";

function addr(label: string, a: string, ctx: DescribeContext): SummaryLine {
  const full = getAddress(a);
  const name = ctx.names?.[full.toLowerCase()];
  return name ? { label, value: full, kind: "address", note: `labelled "${name}" by the directory` } : { label, value: full, kind: "address" };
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

function body(d: DecodedOp, ctx: DescribeContext): { headline: string; lines: SummaryLine[] } {
  switch (d.op) {
    case "setRules":
      return {
        headline: "You are signing new rules for your vault.",
        lines: [
          amount("Daily limit", d.dailyLimit),
          amount("Auto-approve up to", d.autoApproveThreshold),
          { label: "Paused", value: d.paused ? "Yes" : "No", kind: "text" },
        ],
      };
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
      const merchants: SummaryLine[] =
        d.merchants.length === 0
          ? [{ label: "Merchants", value: "any allowed payee", kind: "text" }]
          : d.merchants.map((m, i) => addr(d.merchants.length === 1 ? "Merchant" : `Merchant ${i + 1}`, m, ctx));
      return {
        headline: `You are authorising up to ${budget} for this task.`,
        lines: [
          amount("Budget", d.budget, ctx.usdBudget ? `${groupUsd(ctx.usdBudget)} at demo rate ${ctx.rate}` : undefined),
          amount("Hot allowance", d.hotAllowance),
          amount("Max per purchase", d.maxPerPurchase, ctx.usdMaxPerPurchase ? `${groupUsd(ctx.usdMaxPerPurchase)}` : undefined),
          { label: "Task expires", value: utc(d.expiry), kind: "time" },
          addr("Session key", d.sessionKey, ctx),
          ...merchants,
          { label: "Task ID", value: d.taskId, kind: "text" },
          { label: "Constraints hash", value: d.constraintsHash, kind: "text" },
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
      return { headline: `You are approving payment request #${d.id}.`, lines: [] };
    case "reject":
      return { headline: `You are rejecting payment request #${d.id}.`, lines: [] };
    case "confirmOrder":
      return { headline: "You are confirming delivery of an order.", lines: [{ label: "Order key", value: d.orderKey, kind: "text" }] };
    case "disputeOrder":
      return { headline: "You are disputing an order.", lines: [{ label: "Order key", value: d.orderKey, kind: "text" }] };
  }
}

/** What the user is about to sign, built only from the verified calldata. */
export function describeOp(d: DecodedOp, ctx: DescribeContext = {}): OpSummary {
  const { headline, lines } = body(d, ctx);
  if (ctx.deadline !== undefined && ctx.now !== undefined) {
    const secs = Number(ctx.deadline - BigInt(Math.floor(ctx.now)));
    lines.push({ label: "Signature expires", value: secs <= 0 ? "expired" : `in ${Math.max(1, Math.round(secs / 60))} min`, kind: "time" });
  }
  if (ctx.vaultUnverified) {
    lines.push({ label: "Vault", value: "could not independently verify the vault address", kind: "text" });
  }
  const text = [headline, ...lines.map((l) => `${l.label}: ${l.value}${l.note ? ` (${l.note})` : ""}.`), SUMMARY_FOOTER].join(" ");
  return { headline, lines, footer: SUMMARY_FOOTER, text };
}
