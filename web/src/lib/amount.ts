/**
 * Money helpers. Everything is decimal strings and BigInt: no Number, no float parsing.
 * tUSD8 has 6 decimals; amounts on the wire are decimal strings of base units (0..2^128-1).
 */

export const TOKEN_SYMBOL = "tUSD8";
export const TOKEN_DECIMALS = 6;
export const MAX_UINT128 = (1n << 128n) - 1n;

export class AmountError extends Error {
  override name = "AmountError";
}

const DECIMAL = /^(\d+)(?:\.(\d+))?$/;
const INTEGER = /^\d+$/;

/** Parses a human decimal ("12.5") into base units. Throws AmountError on anything else. */
export function parseUnits(input: string, decimals: number = TOKEN_DECIMALS): bigint {
  if (typeof input !== "string" || input === "") throw new AmountError("Enter an amount.");
  if (input.length > 80) throw new AmountError("That amount is too long.");
  const m = DECIMAL.exec(input);
  if (!m) throw new AmountError("Use digits and an optional decimal point, like 12.50.");
  const whole = m[1]!;
  const frac = m[2] ?? "";
  if (frac.length > decimals) {
    throw new AmountError(decimals === 0 ? "Use a whole number." : `Use at most ${decimals} decimal places.`);
  }
  const v = BigInt(whole + frac.padEnd(decimals, "0"));
  if (v > MAX_UINT128) throw new AmountError("That amount is too large.");
  return v;
}

export type ParseResult = { ok: true; value: bigint } | { ok: false; error: string };

export function tryParseUnits(input: string, decimals: number = TOKEN_DECIMALS): ParseResult {
  try {
    return { ok: true, value: parseUnits(input, decimals) };
  } catch (e) {
    return { ok: false, error: e instanceof AmountError ? e.message : "Invalid amount." };
  }
}

function toBase(base: string | bigint): bigint {
  if (typeof base === "bigint") {
    if (base < 0n) throw new AmountError("negative amount");
    return base;
  }
  if (!INTEGER.test(base)) throw new AmountError(`not a base-unit decimal string: ${JSON.stringify(base)}`);
  return BigInt(base);
}

function group(whole: string): string {
  return whole.replace(/\B(?=(\d{3})+(?!\d))/g, ",");
}

export interface FormatOptions {
  decimals?: number;
  /** Thousands separators in the whole part (the backend's formatDual does not group tokens). */
  group?: boolean;
}

/**
 * Base units → decimal string with 2..decimals fractional digits; trailing zeros beyond 2 are
 * trimmed ("2680000" → "2.68", "1" → "0.000001"). Matches core/commerce formatBase.
 */
export function formatUnits(base: string | bigint, opts: FormatOptions = {}): string {
  const decimals = opts.decimals ?? TOKEN_DECIMALS;
  const s = toBase(base).toString().padStart(decimals + 1, "0");
  const whole = s.slice(0, s.length - decimals);
  let frac = s.slice(s.length - decimals).replace(/0+$/, "");
  frac = frac.padEnd(Math.min(2, decimals), "0");
  const w = opts.group ? group(whole) : whole;
  return frac ? `${w}.${frac}` : w;
}

/** "1,000.00 tUSD8" — the default way to show a token amount in the UI. */
export function formatToken(base: string | bigint): string {
  return `${formatUnits(base, { group: true })} ${TOKEN_SYMBOL}`;
}

function groupUSD(usd: string): string {
  const [whole, frac] = usd.split(".", 2) as [string, string | undefined];
  if (!INTEGER.test(whole)) return usd;
  return frac === undefined ? group(whole) : `${group(whole)}.${frac}`;
}

/** rate in millionths, or null when it is not a positive decimal with ≤ 6 fractional digits. */
function rateMicro(rate: string): bigint | null {
  try {
    const v = parseUnits(rate, 6);
    return v > 0n ? v : null;
  } catch {
    return null;
  }
}

function formatRate(rate: string): string {
  const micro = rateMicro(rate);
  if (micro !== null && 1_000_000n % micro === 0n) return `1:${1_000_000n / micro}`;
  return rate;
}

/** "1 USD = 0.01 tUSD8 (demo rate 1:100)" — the one way the signing summary states the rate. */
export function rateLine(rate: string): string {
  const micro = rateMicro(rate);
  const perUsd = micro === null ? rate : formatUnits(micro, { decimals: 6 });
  return `1 USD = ${perUsd} ${TOKEN_SYMBOL} (demo rate ${formatRate(rate)})`;
}

/** "$268.00 → 2.68 tUSD8 (demo rate 1:100)" — identical to core/commerce FormatDual. */
export function formatDual(usd: string, base: string | bigint, rate: string): string {
  let token: string;
  try {
    token = formatUnits(base);
  } catch {
    token = "?";
  }
  return `$${groupUSD(usd)} → ${token} ${TOKEN_SYMBOL} (demo rate ${formatRate(rate)})`;
}

/** Fraction of `part` in `whole` as a per-mille integer 0..1000, for meters (BigInt only). */
export function perMille(part: bigint, whole: bigint): number {
  if (whole <= 0n) return 0;
  const p = part < 0n ? 0n : part > whole ? whole : part;
  return Number((p * 1000n) / whole);
}

/**
 * USD decimal (≤ 2 fractional digits) × demo rate (tUSD8 per USD, ≤ 6 fractional digits, > 0)
 * → tUSD8 base units, rounded half up: exactly core/commerce ToBaseUnits
 * (cents × rateMicros × 10^6 / (100 × 10^6), i.e. floor((2·cents·micros + 100) / 200)).
 */
export function usdToBase(usd: string, rate: string): bigint {
  const cents = parseUnits(usd, 2);
  const micros = parseUnits(rate, 6);
  if (micros <= 0n) throw new AmountError("The rate must be positive.");
  const out = (2n * cents * micros + 100n) / 200n;
  if (out > MAX_UINT128) throw new AmountError("That amount is too large.");
  return out;
}

/**
 * tUSD8 base units → USD at the demo rate ("1050000", "0.01" → "105.00"), rounded half up to
 * cents. Display only (the reverse of usdToBase); null when the rate is unusable.
 */
export function baseToUsd(base: string | bigint, rate: string): string | null {
  const micros = rateMicro(rate);
  if (micros === null) return null;
  let b: bigint;
  try {
    b = toBase(base);
  } catch {
    return null;
  }
  const cents = (2n * b * 100n + micros) / (2n * micros);
  return `${cents / 100n}.${(cents % 100n).toString().padStart(2, "0")}`;
}

/** "$105.00 → 1.05 tUSD8 (demo rate 1:100)" from base units, or "1.05 tUSD8" without a rate. */
export function formatDualFromBase(base: string | bigint, rate: string | null | undefined): string {
  const usd = rate ? baseToUsd(base, rate) : null;
  if (usd === null || !rate) {
    try {
      return formatToken(base);
    } catch {
      return "? tUSD8";
    }
  }
  return formatDual(usd, base, rate);
}

/** Canonical USD for the API: "300" → "300.00", "12.5" → "12.50" (input already validated). */
export function canonicalUsd(usd: string): string {
  const cents = parseUnits(usd, 2);
  return `${cents / 100n}.${(cents % 100n).toString().padStart(2, "0")}`;
}

/** "$2,000.00" from a USD decimal string (display only). */
export function formatUsd(usd: string): string {
  return `$${groupUSD(usd)}`;
}

/** "≈ $5,000.00" for a tUSD8 amount at the demo rate (display only), or null without a usable rate. */
export function approxUsd(base: string | bigint, rate: string | null | undefined): string | null {
  const usd = rate ? baseToUsd(base, rate) : null;
  return usd === null ? null : `≈ ${formatUsd(usd)}`;
}
