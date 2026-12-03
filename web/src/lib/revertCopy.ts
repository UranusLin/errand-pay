import { hasCopy, lookupCopy } from "./copy";

const INSUFFICIENT_BALANCE = "Your vault does not hold enough tUSD8. No money moved.";

/**
 * Plain-language copy for the contracts' custom errors. One table for owner operations (the op
 * status strip) and for agent payments the vault refused (the "Blocked by your vault" row).
 * Unknown names are shown as is, as text.
 */
export const REVERT_COPY: Record<string, string> = {
  // owner operations
  ThresholdAboveLimit: "The auto-approve threshold can't be above the daily limit.",
  NotOwner: "This wallet is not the vault's owner.",
  NonceUsed: "This signed operation was already used. Try again to sign a fresh one.",
  Expired: "The signature expired before it was relayed. Try again.",
  InvalidSignature: "The signature didn't match the vault owner.",
  ZeroAddress: "The zero address can't be used here.",
  GasLimitTooHigh: "The operation needs more gas than the demo relayer sponsors.",
  NonceConsumed: "The relayer's transaction was replaced. Nothing changed; try again.",
  TaskExists: "A task with this id already exists. Start a new task.",
  TaskNotFound: "The vault has no such task.",
  ApprovalExpired: "The approval request expired. Reject it to release the reserved budget.",
  BadApprovalStatus: "This approval was already decided.",
  // escrow (confirm / dispute an order)
  BadStatus: "The order is not waiting for your confirmation any more.",
  NotBuyer: "Only the vault that paid can do this.",
  WindowClosed: "The dispute window has closed; the order is settling to the merchant.",
  WindowOpen: "The dispute window is still open.",
  // payments the vault blocks (agent session ops)
  NotAllowedPayee: "This merchant is not on your vault's payee allowlist, or not in this task.",
  OverIntentMax: "The price is above the most this task may pay for one purchase.",
  BudgetExceeded: "The payment would go over this task's budget.",
  DailyLimitExceeded: "The payment would go over your vault's daily limit.",
  VaultPaused: "Your vault is paused, so every payment stops.",
  TaskExpired: "The task's time ran out.",
  TaskIsClosed: "The task is closed or revoked.",
  CartExpired: "The merchant's quote had expired.",
  CartUsed: "This quote was already paid once.",
  IntentMismatch: "The cart does not belong to the intent you signed.",
  HotAllowanceExceeded: "The payment would go over the task's hot allowance.",
  // the token itself (OpenZeppelin v5 ERC20, as the test token): the vault holds too little
  ERC20InsufficientBalance: INSUFFICIENT_BALANCE,
};

/** The OpenZeppelin v4 ERC20 revert reason (Error(string)) for the same case. */
const INSUFFICIENT_BALANCE_REASON = "ERC20: transfer amount exceeds balance";

const NAME = /^[A-Za-z][A-Za-z0-9_]{0,63}$/;

/** A contract error name safe to show (identifier characters only), else null. */
export function safeErrorName(n: unknown): string | null {
  return typeof n === "string" && NAME.test(n) ? n : null;
}

export function revertCopy(errorName?: string, reason?: string): string {
  if (hasCopy(REVERT_COPY, errorName)) return REVERT_COPY[errorName]!;
  if (errorName === "Error" && reason === INSUFFICIENT_BALANCE_REASON) return INSUFFICIENT_BALANCE;
  if (reason) return `The contract rejected it: ${reason}`;
  if (errorName) return `The contract rejected it: ${errorName}`;
  return "The transaction failed on chain.";
}

/** One line for a blocked agent payment; never echoes the payload's free text. */
export function blockedCopy(errorName: string | null): string {
  return lookupCopy(REVERT_COPY, errorName, "The vault's rules refused this payment.");
}
