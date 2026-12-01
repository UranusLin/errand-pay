import { getAddress, isAddress } from "viem";
import { tryParseUnits } from "./amount";

export type RulesInput = { dailyLimit: string; autoApproveThreshold: string };
export type RulesCheck =
  | { ok: true; dailyLimit: bigint; autoApproveThreshold: bigint }
  | { ok: false; errors: Partial<Record<keyof RulesInput, string>> };

/** Validates the rules form like the contract does (threshold ≤ limit, see ThresholdAboveLimit). */
export function checkRules(input: RulesInput): RulesCheck {
  const errors: Partial<Record<keyof RulesInput, string>> = {};
  const limit = tryParseUnits(input.dailyLimit);
  const threshold = tryParseUnits(input.autoApproveThreshold);
  if (!limit.ok) errors.dailyLimit = limit.error;
  if (!threshold.ok) errors.autoApproveThreshold = threshold.error;
  if (limit.ok && threshold.ok && threshold.value > limit.value) {
    errors.autoApproveThreshold = "Must not be above the daily limit.";
  }
  if (!limit.ok || !threshold.ok || errors.autoApproveThreshold) return { ok: false, errors };
  return { ok: true, dailyLimit: limit.value, autoApproveThreshold: threshold.value };
}

export type AddressCheck = { ok: true; address: `0x${string}` } | { ok: false; error: string };

/** Accepts a checksummed or all-lowercase/uppercase address; a wrong checksum is an error. */
export function checkAddress(raw: string): AddressCheck {
  const v = raw.trim();
  if (!v) return { ok: false, error: "Enter an address." };
  if (!/^0x[0-9a-fA-F]{40}$/.test(v)) return { ok: false, error: "An address is 0x followed by 40 hex characters." };
  const body = v.slice(2);
  const singleCase = body === body.toLowerCase() || body === body.toUpperCase();
  if (!singleCase && !isAddress(v, { strict: true })) {
    return { ok: false, error: "The checksum doesn't match. Check for a typo." };
  }
  const address = getAddress(v.toLowerCase());
  if (address === "0x0000000000000000000000000000000000000000") return { ok: false, error: "The zero address can't be a payee." };
  return { ok: true, address };
}
