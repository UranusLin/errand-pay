import { createPublicClient, http, parseAbi, type Address } from "viem";
import { deployments } from "./chain";

export type VaultCheck = "match" | "mismatch" | "unverified";

const FACTORY_ABI = parseAbi(["function vaultOf(address owner) view returns (address)"]);

/** The one RPC call the check needs (injectable for tests). */
export interface VaultReader {
  vaultOf(factory: Address, owner: Address): Promise<Address>;
}

/**
 * Defence in depth: the vault the backend reports must equal AgentVaultFactory.vaultOf(owner)
 * read independently from the public RPC. Unreachable RPC → "unverified" (do not block).
 */
export async function checkVaultAddress(owner: string, backendVault: string, factory: string | undefined, reader: VaultReader): Promise<VaultCheck> {
  if (!factory) return "unverified";
  try {
    const onChain = await reader.vaultOf(factory as Address, owner as Address);
    return onChain.toLowerCase() === backendVault.toLowerCase() ? "match" : "mismatch";
  } catch {
    return "unverified";
  }
}

/** Per-session cache of confirmed matches (owner|vault). Mismatch and unverified are re-checked. */
export function createVaultChecker(reader: VaultReader, factory: string | undefined) {
  const confirmed = new Set<string>();
  return async (owner: string, vault: string): Promise<VaultCheck> => {
    const key = `${owner.toLowerCase()}|${vault.toLowerCase()}`;
    if (confirmed.has(key)) return "match";
    const r = await checkVaultAddress(owner, vault, factory, reader);
    if (r === "match") confirmed.add(key);
    return r;
  };
}

export const RPC_URL = process.env.NEXT_PUBLIC_ERRAND_RPC_URL || "https://rpc-test.qday.info";
export const FACTORY = process.env.NEXT_PUBLIC_ERRAND_FACTORY || deployments().factory;

function rpcReader(): VaultReader {
  const client = createPublicClient({ transport: http(RPC_URL, { timeout: 6_000, retryCount: 1 }) });
  return { vaultOf: (factory, owner) => client.readContract({ address: factory, abi: FACTORY_ABI, functionName: "vaultOf", args: [owner] }) };
}

/** The browser's shared checker (one cache per page session). */
export const checkVault = createVaultChecker(rpcReader(), FACTORY);
