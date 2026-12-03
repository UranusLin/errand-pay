import { isAddress } from "viem";
import { apiFetch } from "./api";
import { cleanLabel } from "./text";

export interface KnownMerchant {
  name: string;
  merchant: `0x${string}`;
  rate: string;
  allowlisted: boolean;
  /** The merchant's rate differs from the server's demo rate. */
  rateMismatch?: boolean;
}

function isMerchant(v: unknown): v is KnownMerchant {
  if (!v || typeof v !== "object") return false;
  const m = v as Record<string, unknown>;
  return (
    typeof m.name === "string" &&
    m.name.length > 0 &&
    m.name.length <= 80 &&
    typeof m.merchant === "string" &&
    isAddress(m.merchant, { strict: false }) &&
    typeof m.rate === "string" &&
    typeof m.allowlisted === "boolean"
  );
}

/**
 * GET /v1/agent/merchants. The endpoint is optional (built by another task, and absent when the
 * agent feature is off): any failure returns null so the "Known merchants" strip hides silently.
 */
export async function fetchKnownMerchants(fetchImpl: typeof fetch = globalThis.fetch): Promise<KnownMerchant[] | null> {
  try {
    const body = await apiFetch<unknown>("/api/v1/agent/merchants", { fetch: fetchImpl, silent401: true });
    if (!body || typeof body !== "object" || !Array.isArray((body as { items?: unknown }).items)) return null;
    return ((body as { items: unknown[] }).items).filter(isMerchant).map((m) => ({
      name: cleanLabel(m.name),
      merchant: m.merchant,
      rate: m.rate,
      allowlisted: m.allowlisted,
      rateMismatch: (m as { rateMismatch?: unknown }).rateMismatch === true,
    }));
  } catch {
    return null;
  }
}
