import { cookieStorage, createConfig, createStorage, http, injected } from "wagmi";
import { walletConnect } from "wagmi/connectors";
import { aevum } from "./chain";

const wcProjectId = process.env.NEXT_PUBLIC_WC_PROJECT_ID;

/**
 * Wallet connection only: the dashboard never sends transactions from the wallet, it asks for
 * personal_sign (SIWE) and eth_signTypedData_v4 (owner ops). wagmi's reconnect state lives in a
 * non-auth cookie (not localStorage, which is reserved for the theme preference).
 */
export const wagmiConfig = createConfig({
  chains: [aevum],
  connectors: [
    injected({ shimDisconnect: true }),
    ...(wcProjectId
      ? [
          walletConnect({
            projectId: wcProjectId,
            showQrModal: true,
            metadata: {
              name: "Errand",
              description: "Send your AI on errands — not with your wallet.",
              url: typeof window === "undefined" ? "http://localhost:3000" : window.location.origin,
              icons: [],
            },
          }),
        ]
      : []),
  ],
  transports: { [aevum.id]: http() },
  ssr: true,
  // EIP-6963: wallets that only announce themselves (no window.ethereum) are offered too.
  multiInjectedProviderDiscovery: true,
  storage: createStorage({ storage: cookieStorage, key: "errand.wagmi" }),
});

declare module "wagmi" {
  interface Register {
    config: typeof wagmiConfig;
  }
}
