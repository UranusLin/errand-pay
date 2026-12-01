import { defineChain } from "viem";

export const CHAIN_ID = 44005;
export const EXPLORER = "https://explorer-test.qday.info";
export const FAUCET_URL = "https://faucet.qday.info";

export const aevum = defineChain({
  id: CHAIN_ID,
  name: "QDAY Aevum Testnet",
  nativeCurrency: { name: "tQDAY", symbol: "tQDAY", decimals: 18 },
  rpcUrls: { default: { http: ["https://rpc-test.qday.info"] } },
  blockExplorers: { default: { name: "Aevum explorer", url: EXPLORER } },
  testnet: true,
});

export const TUSD8 = "0x456569838f1d43009A91ebA4263147Afd7233483" as const;

export interface Deployments {
  chainId?: number;
  token?: string;
  factory?: string;
  escrow?: string;
  paymentChannel?: string;
}

/** contracts/script/deployments/44005.json, inlined at build time by next.config.ts. */
export function deployments(): Deployments {
  try {
    return JSON.parse(process.env.NEXT_PUBLIC_ERRAND_DEPLOYMENTS ?? "{}") as Deployments;
  } catch {
    return {};
  }
}

export const ADDRESS_RE = /^0x[0-9a-fA-F]{40}$/;
export const TX_HASH_RE = /^0x[0-9a-fA-F]{64}$/;

/** Explorer links only for strictly valid values; anything else is rendered as plain text. */
export const explorerAddress = (a: string): string | null => (ADDRESS_RE.test(a) ? `${EXPLORER}/address/${a}` : null);
export const explorerTx = (h: string): string | null => (TX_HASH_RE.test(h) ? `${EXPLORER}/tx/${h}` : null);

export function shortAddress(a: string): string {
  return a.length > 12 ? `${a.slice(0, 6)}…${a.slice(-4)}` : a;
}
