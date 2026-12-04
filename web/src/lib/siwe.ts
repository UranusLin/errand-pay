import type { Address } from "viem";
import { createSiweMessage } from "viem/siwe";
import { CHAIN_ID } from "./chain";

export interface SiweInput {
  address: Address;
  nonce: string;
  /** window.location: the backend checks domain = host and uri = origin of ERRAND_PUBLIC_ORIGIN. */
  location: { host: string; origin: string };
  issuedAt?: Date;
}

/**
 * EIP-4361 message built with viem's own SIWE helper (no extra dependency: `siwe` pulls in
 * ethers). The statement is fixed; the nonce comes from GET /api/v1/auth/nonce.
 */
export function buildSiweMessage({ address, nonce, location, issuedAt = new Date() }: SiweInput): string {
  return createSiweMessage({
    domain: location.host,
    address,
    statement: "Sign in to Errand",
    uri: location.origin,
    version: "1",
    chainId: CHAIN_ID,
    nonce,
    issuedAt,
  });
}
