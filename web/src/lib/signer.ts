import { shortAddress } from "./chain";

/**
 * The account that would sign vs the owner of this session. Returns the user-facing message
 * when they differ (the wallet must not be asked to sign), or null when they match or the
 * owner is unknown (then the backend's ErrBadSigner decides).
 */
export function signerMismatch(connected: string | undefined | null, owner: string | undefined | null): string | null {
  if (!connected || !owner) return null;
  if (connected.toLowerCase() === owner.toLowerCase()) return null;
  return `Your wallet is on account ${shortAddress(connected)}; you signed in as ${shortAddress(owner)}. Switch account in your wallet or sign out.`;
}
