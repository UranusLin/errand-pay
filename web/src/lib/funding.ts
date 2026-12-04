/**
 * Before the owner signs a task: does the vault hold the budget, and is that much left of today's
 * limit? Warnings only (the vault enforces both on chain at payment time). BigInt throughout.
 * GET /v1/vault has no day-window start, so the daily warning cannot name the reset time.
 */
import { formatToken } from "./amount";

const DIGITS = /^\d{1,40}$/;
const base = (v: string): bigint | null => (DIGITS.test(v) ? BigInt(v) : null);

export function fundingWarnings(vault: { balance: string; remainingToday: string }, budget: bigint | null): { balance?: string; daily?: string } {
  if (budget === null || budget <= 0n) return {};
  const out: { balance?: string; daily?: string } = {};
  const balance = base(vault.balance);
  const left = base(vault.remainingToday);
  if (balance !== null && balance < budget) {
    out.balance = `Your vault holds ${formatToken(balance)}; this task could spend up to ${formatToken(budget)}.`;
  }
  if (left !== null && left < budget) {
    out.daily = `Your daily limit has ${formatToken(left)} left today; this task could spend up to ${formatToken(budget)}. The vault refuses payments past it until the 24-hour window resets.`;
  }
  return out;
}
