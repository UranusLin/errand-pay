import { formatToken, formatUnits } from "./amount";
import { shortAddress } from "./chain";
import type { DecodedOp } from "./verifyPrepared";

/** Display-only extras. Token amounts always come from the decoded calldata, never from here. */
export interface DescribeContext {
  /** Unix seconds when the signature expires (prepare deadline). */
  deadline?: bigint;
  /** Current unix seconds (for "Expires in N min"). */
  now?: number;
  /** createTask: the budget in USD as the user entered it, e.g. "268.00", and the demo rate. */
  usdBudget?: string;
  rate?: string;
  /** Labels for addresses (e.g. merchant names), lower-case address → name. */
  names?: Record<string, string>;
}

const short = (h: string) => (h.length > 14 ? `${h.slice(0, 8)}…${h.slice(-4)}` : h);

function who(addr: string, ctx: DescribeContext) {
  const name = ctx.names?.[addr.toLowerCase()];
  return name ? `${name} (${shortAddress(addr)})` : shortAddress(addr);
}

function groupUsd(usd: string) {
  const [w, f] = usd.split(".");
  return `${(w ?? "").replace(/\B(?=(\d{3})+(?!\d))/g, ",")}${f !== undefined ? `.${f}` : ""}`;
}

function utc(seconds: bigint) {
  // Display only: seconds → ISO-like UTC minute. Safe: expiry is a uint64 timestamp.
  const d = new Date(Number(seconds) * 1000);
  return Number.isNaN(d.getTime()) ? `${seconds}` : `${d.toISOString().slice(0, 16).replace("T", " ")} UTC`;
}

function expires(ctx: DescribeContext): string {
  if (ctx.deadline === undefined || ctx.now === undefined) return "";
  const secs = Number(ctx.deadline - BigInt(Math.floor(ctx.now)));
  if (secs <= 0) return " The signature has expired.";
  const min = Math.max(1, Math.round(secs / 60));
  return ` Expires in ${min} min.`;
}

/** What the operation does, from the verified calldata. */
export function describeAction(d: DecodedOp, ctx: DescribeContext = {}): string {
  switch (d.op) {
    case "setRules":
      return `set rules: daily limit ${formatToken(d.dailyLimit)}, auto-approve up to ${formatToken(d.autoApproveThreshold)}, ${d.paused ? "paused" : "not paused"}`;
    case "setPayee":
      return d.allowed ? `allow payee ${who(d.payee, ctx)}` : `remove payee ${who(d.payee, ctx)}`;
    case "setPaused":
      return d.paused ? "pause the vault (all payments stop)" : "resume the vault";
    case "withdraw":
      return `withdraw ${formatToken(d.amount)} to ${who(d.to, ctx)}`;
    case "createTask": {
      const m = d.merchants.length;
      return [
        `hot allowance ${formatToken(d.hotAllowance)}`,
        `at most ${formatToken(d.maxPerPurchase)} per purchase`,
        m === 0 ? "any allowed payee" : `${m} merchant${m === 1 ? "" : "s"}`,
        `until ${utc(d.expiry)}`,
        `session key ${shortAddress(d.sessionKey)}`,
      ].join(", ");
    }
    case "revokeTask":
      return `revoke task ${short(d.taskId)}`;
    case "closeTask":
      return `close task ${short(d.taskId)}`;
    case "requestCloseChannel":
      return `close payment channel ${short(d.channelId)}`;
    case "approve":
      return `approve payment request #${d.id}`;
    case "reject":
      return `reject payment request #${d.id}`;
    case "confirmOrder":
      return `confirm delivery of order ${short(d.orderKey)}`;
    case "disputeOrder":
      return `dispute order ${short(d.orderKey)}`;
  }
}

/**
 * The sentence shown next to the control while the wallet is asked to sign. createTask leads
 * with the budget ("You are authorising up to $X (= Y tUSD8) for this task"); everything else
 * reads "You are signing: …".
 */
export function describeOp(d: DecodedOp, ctx: DescribeContext = {}): string {
  const tail = `${expires(ctx)} This sends nothing from your wallet.`;
  if (d.op === "createTask") {
    const amount = ctx.usdBudget
      ? `$${groupUsd(ctx.usdBudget)} (= ${formatUnits(d.budget, { group: true })} tUSD8)`
      : formatToken(d.budget);
    return `You are authorising up to ${amount} for this task: ${describeAction(d, ctx)}.${tail}`;
  }
  return `You are signing: ${describeAction(d, ctx)}.${tail}`;
}
