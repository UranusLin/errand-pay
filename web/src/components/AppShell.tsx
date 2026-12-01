"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState, type ReactNode } from "react";
import { useConnection } from "wagmi";
import { shortAddress } from "@/lib/chain";
import { useVault } from "@/lib/queries";
import { useSession, useSessionOwner, useSignOut } from "@/lib/session";
import { signerMismatch } from "@/lib/signer";
import { PendingTxsIndicator } from "./PendingTxs";
import { ThemeToggle } from "./ThemeToggle";
import { ConnectButton, NetworkBadge, SignInPanel } from "./wallet";
import { Wordmark } from "./Wordmark";
import { ErrorPanel, Skeleton, StatusPill, cx } from "./ui";

const NAV = [
  { href: "/vault", label: "Vault" },
  { href: "/tasks", label: "Tasks" },
  { href: "/approvals", label: "Approvals" },
  { href: "/orders", label: "Orders" },
] as const;

function VaultPill() {
  const { data, isPending, isError } = useVault();
  if (isPending) return <Skeleton className="h-5 w-20" />;
  if (isError) return <StatusPill tone="fail">Vault unknown</StatusPill>;
  if (!data) return <StatusPill tone="neutral">No vault</StatusPill>;
  if (data.paused) return <StatusPill tone="blocked">Paused</StatusPill>;
  return <StatusPill tone="ok">Vault active</StatusPill>;
}

function AccountChip() {
  const { address, isConnected, isReconnecting } = useConnection();
  if (isReconnecting) return <Skeleton className="h-7 w-28" />;
  if (!isConnected || !address) return <ConnectButton label="Connect" className="[&_button]:min-h-9" />;
  return <AddressChip address={address} />;
}

/** The connected address; the whole chip copies it (no separate button, so it fits 360 px). */
function AddressChip({ address }: { address: string }) {
  const [copied, setCopied] = useState(false);
  useEffect(() => {
    if (!copied) return;
    const t = setTimeout(() => setCopied(false), 1600);
    return () => clearTimeout(t);
  }, [copied]);
  return (
    <button
      type="button"
      title={address}
      onClick={async () => {
        try {
          await navigator.clipboard.writeText(address);
          setCopied(true);
        } catch {
          /* clipboard blocked */
        }
      }}
      className="inline-flex min-h-9 items-center gap-2 rounded-md border border-control bg-sheet px-2.5 hover:border-ink-2"
    >
      <span className="num text-xs whitespace-nowrap text-ink">{shortAddress(address)}</span>
      <span aria-live="polite" className="hidden text-xs font-medium text-ink-2 sm:inline">
        {copied ? "Copied" : "Copy"}
      </span>
      <span className="sr-only">{copied ? "Address copied" : `Copy address ${address}`}</span>
    </button>
  );
}

/**
 * Shown as soon as the wallet's account differs from the session owner (wagmi follows the
 * wallet's accountsChanged event). Owner ops refuse to ask the wallet to sign in that state.
 */
function OwnerMismatch() {
  const { address } = useConnection();
  const owner = useSessionOwner();
  const signOut = useSignOut();
  const message = signerMismatch(address, owner);
  if (!message) return null;
  return (
    <div aria-live="polite" data-testid="owner-mismatch" className="border-b border-pending/40 bg-pending-soft">
      <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-3 px-4 py-2.5 text-sm sm:px-8">
        <p>{message}</p>
        <button type="button" onClick={() => signOut.mutate()} className="font-semibold underline underline-offset-4">
          Sign out
        </button>
      </div>
    </div>
  );
}

export function AppShell({ children }: { children: ReactNode }) {
  const session = useSession();
  const signOut = useSignOut();
  const pathname = usePathname();

  if (session.isPending) {
    return (
      <div className="mx-auto max-w-6xl px-4 py-6 sm:px-8" aria-busy>
        <Skeleton className="h-9 w-full" />
        <Skeleton className="mt-10 h-64 w-full" />
      </div>
    );
  }

  if (session.isError) {
    return (
      <div className="mx-auto max-w-lg px-4 py-16">
        <Wordmark />
        <ErrorPanel className="mt-8" error={session.error} onRetry={() => session.refetch()} />
      </div>
    );
  }

  if (session.data === "signed-out") {
    return (
      <div className="flex min-h-dvh flex-col">
        <header className="mx-auto flex w-full max-w-6xl items-center justify-between px-4 py-5 sm:px-8">
          <Wordmark />
          <div className="flex items-center gap-2">
            <NetworkBadge />
            <ThemeToggle />
          </div>
        </header>
        <main className="graph-paper flex flex-1 items-start border-t border-rule px-4 py-12 sm:py-20">
          <SignInPanel />
        </main>
      </div>
    );
  }

  return (
    <div className="flex min-h-dvh flex-col">
      <header className="border-b border-rule bg-paper">
        <div className="mx-auto flex max-w-6xl items-center justify-between gap-3 px-4 pt-4 sm:px-8">
          <div className="flex items-center gap-3">
            <Wordmark href="/vault" />
            <span className="hidden sm:inline">
              <VaultPill />
            </span>

          </div>
          <div className="flex min-w-0 items-center gap-1.5 sm:gap-2">
            <span className="hidden sm:contents">
              <NetworkBadge />
            </span>
            <AccountChip />
            <ThemeToggle />
            <button
              type="button"
              onClick={() => signOut.mutate()}
              disabled={signOut.isPending}
              className="inline-flex min-h-9 items-center rounded-md px-1.5 text-xs font-semibold whitespace-nowrap text-ink-2 hover:text-ink disabled:opacity-45"
            >
              Sign out
            </button>
          </div>
        </div>
        <nav aria-label="Main" className="mx-auto mt-3 flex max-w-6xl items-end gap-1 overflow-x-auto px-2 sm:px-6">
          {NAV.map((item) => {
            const active = pathname === item.href || pathname.startsWith(`${item.href}/`);
            return (
              <Link
                key={item.href}
                href={item.href}
                aria-current={active ? "page" : undefined}
                className={cx(
                  "relative inline-flex min-h-11 items-center px-3 text-sm font-medium whitespace-nowrap",
                  active ? "text-ink" : "text-ink-2 hover:text-ink",
                )}
              >
                {item.label}
                {active ? <span aria-hidden className="absolute inset-x-3 bottom-0 h-0.5 bg-leash" /> : null}
              </Link>
            );
          })}
          <span className="ml-auto flex shrink-0 items-center gap-1.5 pb-3">
            <PendingTxsIndicator />
            <span className="contents sm:hidden">
              <NetworkBadge />
              <VaultPill />
            </span>
          </span>
        </nav>
      </header>
      <OwnerMismatch />
      <main className="mx-auto w-full max-w-6xl flex-1 px-4 py-8 sm:px-8 sm:py-10">{children}</main>
      <footer className="border-t border-rule">
        <p className="mx-auto max-w-6xl px-4 py-6 text-xs text-ink-2 sm:px-8">
          Testnet demo on QDAY Aevum (chain <span className="num">44005</span>). Test tokens only.
        </p>
      </footer>
    </div>
  );
}
