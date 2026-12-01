import type { Page } from "@playwright/test";
import type { Hex } from "viem";
import { privateKeyToAccount } from "viem/accounts";
import { toViemTypedData } from "../src/lib/typedData";

/**
 * An injected EIP-1193 test wallet: the page sees window.ethereum, every request is answered in
 * Node by a viem local account. It REFUSES eth_sendTransaction (and records the attempt), which
 * proves the dashboard only ever asks for signatures.
 */
export interface TestWallet {
  address: Hex;
  calls: string[];
  sendTransactionCalls: number;
  /** Chain the wallet reports (default 44005). Mutable during a test. */
  chainId: number;
  /** Behave like wallets that refuse typed data whose domain.chainId differs from the active chain. */
  refuseChainMismatch: boolean;
}

export async function installTestWallet(page: Page, privateKey: Hex, chainId = 44005): Promise<TestWallet> {
  const account = privateKeyToAccount(privateKey);
  const wallet: TestWallet = { address: account.address, calls: [], sendTransactionCalls: 0, chainId, refuseChainMismatch: false };

  await page.exposeFunction("__errandWallet", async (method: string, paramsJson: string) => {
    wallet.calls.push(method);
    const params = (paramsJson ? JSON.parse(paramsJson) : []) as unknown[];
    switch (method) {
      case "eth_requestAccounts":
      case "eth_accounts":
        return { result: [account.address] };
      case "eth_chainId":
        return { result: `0x${wallet.chainId.toString(16)}` };
      case "net_version":
        return { result: String(wallet.chainId) };
      case "wallet_requestPermissions":
      case "wallet_getPermissions":
        return { result: [{ parentCapability: "eth_accounts" }] };
      case "wallet_revokePermissions":
      case "wallet_switchEthereumChain":
        return { result: null };
      case "personal_sign": {
        const [msg, addr] = params as [Hex, string];
        if (addr.toLowerCase() !== account.address.toLowerCase()) return { error: { code: 4100, message: "unknown account" } };
        return { result: await account.signMessage({ message: { raw: msg } }) };
      }
      case "eth_signTypedData_v4": {
        const [addr, json] = params as [string, string];
        if (addr.toLowerCase() !== account.address.toLowerCase()) return { error: { code: 4100, message: "unknown account" } };
        const raw = typeof json === "string" ? JSON.parse(json) : json;
        if (wallet.refuseChainMismatch && Number(raw?.domain?.chainId) !== wallet.chainId) {
          return { error: { code: -32603, message: `Provided chainId "${raw?.domain?.chainId}" must match the active chainId "${wallet.chainId}"` } };
        }
        const td = toViemTypedData(raw);
        return { result: await account.signTypedData(td as Parameters<typeof account.signTypedData>[0]) };
      }
      case "eth_sendTransaction":
        wallet.sendTransactionCalls++;
        return { error: { code: 4200, message: "test wallet refuses eth_sendTransaction" } };
      default:
        return { error: { code: 4200, message: `unsupported method ${method}` } };
    }
  });

  await page.addInitScript(() => {
    type Bridge = (m: string, p: string) => Promise<{ result?: unknown; error?: { code: number; message: string } }>;
    const listeners = new Map<string, Set<(...a: unknown[]) => void>>();
    const provider = {
      isErrandTestWallet: true,
      async request({ method, params }: { method: string; params?: unknown[] }) {
        const bridge = (window as unknown as { __errandWallet: Bridge }).__errandWallet;
        const res = await bridge(method, JSON.stringify(params ?? []));
        if (res.error) throw Object.assign(new Error(res.error.message), { code: res.error.code });
        return res.result;
      },
      on(event: string, fn: (...a: unknown[]) => void) {
        if (!listeners.has(event)) listeners.set(event, new Set());
        listeners.get(event)!.add(fn);
        return provider;
      },
      removeListener(event: string, fn: (...a: unknown[]) => void) {
        listeners.get(event)?.delete(fn);
        return provider;
      },
    };
    Object.defineProperty(window, "ethereum", { value: provider, configurable: true });
    // Collect CSP violations so the spec can assert there are none.
    (window as unknown as { __csp: string[] }).__csp = [];
    document.addEventListener("securitypolicyviolation", (e) => {
      (window as unknown as { __csp: string[] }).__csp.push(`${e.violatedDirective} ${e.blockedURI}`);
    });
  });
  return wallet;
}
