"use client";

import { useState, useSyncExternalStore } from "react";
import { useConnect, useConnection, useConnectors } from "wagmi";
import { CHAIN_ID, shortAddress } from "@/lib/chain";
import { isUserRejection } from "@/lib/ownerOp";
import { useSignIn } from "@/lib/session";
import { ApiError, errorMessage } from "@/lib/api";
import { Address, Button, ErrorPanel, StatusPill, cx } from "./ui";

const noopSubscribe = () => () => {};

/** Connects with the first available connector (injected), or offers each when there are several. */
export function ConnectButton({ className, label = "Connect wallet", onConnected }: { className?: string; label?: string; onConnected?: () => void }) {
  const connectors = useConnectors();
  const { connectAsync, isPending } = useConnect();
  const [error, setError] = useState<string | null>(null);
  const hasInjected = useSyncExternalStore(
    noopSubscribe,
    () => "ethereum" in window,
    () => true,
  );
  // A phone has no extension wallets: without WalletConnect (NEXT_PUBLIC_WC_PROJECT_ID) the way
  // in is the wallet app's own in-app browser.
  const touch = useSyncExternalStore(
    noopSubscribe,
    () => window.matchMedia("(pointer: coarse)").matches,
    () => false,
  );

  // EIP-6963 wallets appear as their own connectors (with an rdns); the generic "injected"
  // connector (window.ethereum) is offered only when window.ethereum exists and no announced
  // wallet already covers it.
  const announced = connectors.filter((c) => c.type === "injected" && c.id !== "injected");
  const usable = connectors.filter((c) => (c.id === "injected" ? hasInjected && announced.length === 0 : true));
  const connect = async (id: string) => {
    setError(null);
    const connector = connectors.find((c) => c.uid === id);
    if (!connector) return;
    try {
      await connectAsync({ connector });
      onConnected?.();
    } catch (e) {
      setError(isUserRejection(e) ? "You declined the connection request." : "Couldn't connect to the wallet.");
    }
  };

  return (
    <div className={cx("flex flex-col items-start gap-2", className)}>
      <div className="flex flex-wrap gap-2">
        {usable.length === 0 ? (
          <Button variant="primary" disabled>
            {label}
          </Button>
        ) : usable.length === 1 ? (
          <Button variant="primary" busy={isPending} onClick={() => connect(usable[0]!.uid)}>
            {label}
          </Button>
        ) : (
          usable.map((c, i) => (
            <Button key={c.uid} variant={i === 0 ? "primary" : "secondary"} busy={isPending} onClick={() => connect(c.uid)}>
              {c.id === "injected" ? "Browser wallet" : c.name}
            </Button>
          ))
        )}
      </div>
      {usable.length === 0 ? (
        <p className="text-sm text-ink-2" data-testid="no-wallet">
          {touch
            ? "No browser wallet found. Open this page in your wallet's in-app browser."
            : "No browser wallet found. Install one (for example MetaMask or Rabby) and reload, or open this page in your wallet's in-app browser on a phone."}
        </p>
      ) : null}
      {error ? (
        <p role="alert" className="text-sm text-fail">
          {error}
        </p>
      ) : null}
    </div>
  );
}

/** Informational only: signatures carry the chain id in the typed data, so we never block on it. */
export function NetworkBadge() {
  const { chainId, isConnected } = useConnection();
  if (!isConnected) return null;
  if (chainId === CHAIN_ID)
    return (
      <span className="hidden md:inline-flex">
        <StatusPill tone="neutral">
          QDAY Aevum · <span className="num">44005</span>
        </StatusPill>
      </span>
    );
  return (
    <span title="Your wallet is on another network. That's fine: Errand only asks for signatures, and each one names chain 44005.">
      <StatusPill tone="pending">
        Wallet on chain <span className="num">{chainId ?? "?"}</span>
      </StatusPill>
    </span>
  );
}

/** Two explicit steps: connect, then sign the SIWE message. */
export function SignInPanel() {
  const { address, isConnected } = useConnection();
  const signIn = useSignIn();
  const rejected = signIn.isError && isUserRejection(signIn.error);
  return (
    <div className="mx-auto w-full max-w-lg rise">
      <p className="label">Owner sign-in</p>
      <h1 className="mt-2 font-display text-4xl leading-tight text-ink sm:text-5xl">Take the leash.</h1>
      <p className="mt-3 text-ink-2">
        Sign in with the wallet that will own your vault. Signing in and every vault operation only take a signature; the
        relayer sends them and pays the gas. The one transaction you send yourself is the tUSD8 that funds your vault, a normal
        token transfer that needs a little tQDAY for gas.
      </p>
      <ol className="mt-8 divide-y divide-rule rounded-md border border-rule bg-sheet">
        <li className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between sm:p-5">
          <div>
            <p className="font-semibold">
              <span className="num mr-2 text-ink-2">01</span>Connect a wallet
            </p>
            {isConnected && address ? (
              <p className="mt-1 text-sm text-ink-2">
                Connected as <span className="num text-ink">{shortAddress(address)}</span>
              </p>
            ) : (
              <p className="mt-1 text-sm text-ink-2">Any EVM wallet. Signing needs no tQDAY; funding your vault later does.</p>
            )}
          </div>
          {isConnected ? <StatusPill tone="ok">Connected</StatusPill> : <ConnectButton />}
        </li>
        <li className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between sm:p-5">
          <div>
            <p className={cx("font-semibold", !isConnected && "text-ink-2")}>
              <span className="num mr-2 text-ink-2">02</span>Sign in
            </p>
            <p className="mt-1 text-sm text-ink-2">A free signature (Sign-In with Ethereum) that proves you own the address.</p>
          </div>
          <Button variant="primary" disabled={!isConnected} busy={signIn.isPending} onClick={() => signIn.mutate()}>
            {signIn.isPending ? "Check your wallet" : "Sign in"}
          </Button>
        </li>
      </ol>
      <div aria-live="polite" className="mt-4">
        {rejected ? <p className="text-sm text-ink-2">You declined the signature. Nothing was sent; sign in when you&apos;re ready.</p> : null}
        {signIn.isError && !rejected ? (
          signIn.error instanceof ApiError ? (
            <ErrorPanel error={signIn.error} />
          ) : (
            <p role="alert" className="text-sm text-fail">
              {errorMessage(signIn.error)}
            </p>
          )
        ) : null}
      </div>
      {isConnected && address ? (
        <p className="mt-6 text-xs text-ink-2">
          Wallet <Address value={address} />
        </p>
      ) : null}
    </div>
  );
}
