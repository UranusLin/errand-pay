"use client";

import { createWalletClient, custom, type EIP1193Provider, type Hex } from "viem";
import { getConnection } from "wagmi/actions";
import { CHAIN_ID } from "./chain";
import { SignError, isUserRejection } from "./ownerOp";
import { signerMismatch } from "./signer";
import { isVerified, type VerifiedPrepared } from "./verifyPrepared";
import { wagmiConfig } from "./wagmi";

/**
 * Signs through the connected connector's EIP-1193 provider with a chainless viem client.
 * wagmi's own sign actions resolve a client for the wallet's current chain and throw
 * ChainNotConfiguredError when it is not 44005; Errand's signatures carry the chain id inside
 * the message, so a wallet on another network must still be able to sign (informational only).
 */
async function client() {
  const c = getConnection(wagmiConfig);
  if (!c.address || !c.connector) throw new SignError("Connect your wallet to sign.");
  const provider = (await c.connector.getProvider()) as EIP1193Provider;
  return { account: c.address, chainId: c.chainId, wallet: createWalletClient({ account: c.address, transport: custom(provider) }) };
}

function explain(e: unknown, chainId: number | undefined): never {
  if (isUserRejection(e) || e instanceof SignError) throw e;
  if (chainId !== undefined && chainId !== CHAIN_ID) {
    throw new SignError(
      `Your wallet is on chain ${chainId} and would not sign for QDAY Aevum (44005). Switch the wallet to QDAY Aevum and try again.`,
    );
  }
  throw e;
}

/**
 * Signs a verified owner operation. Accepts only what verifyPrepared produced (brand + runtime
 * registry), and refuses to ask the wallet at all when its account is not the session owner.
 */
export async function signTypedDataWithWallet(verified: VerifiedPrepared, sessionOwner?: string | null): Promise<Hex> {
  if (!isVerified(verified)) throw new SignError("Refusing to sign data that was not verified.");
  const td = verified.typed;
  const { account, chainId, wallet } = await client();
  const mismatch = signerMismatch(account, sessionOwner);
  if (mismatch) throw new SignError(mismatch);
  try {
    return await wallet.signTypedData({ account, ...td } as Parameters<typeof wallet.signTypedData>[0]);
  } catch (e) {
    return explain(e, chainId);
  }
}

export async function signMessageWithWallet(message: string): Promise<Hex> {
  const { account, chainId, wallet } = await client();
  try {
    return await wallet.signMessage({ account, message });
  } catch (e) {
    return explain(e, chainId);
  }
}
