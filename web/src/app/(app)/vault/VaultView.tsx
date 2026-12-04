"use client";

import { CreateVault } from "@/components/vault/CreateVault";
import { FundPanel } from "@/components/vault/FundPanel";
import { Payees } from "@/components/vault/Payees";
import { PauseControl } from "@/components/vault/PauseControl";
import { RulesForm } from "@/components/vault/RulesForm";
import { VaultCard } from "@/components/vault/VaultCard";
import { VaultPill } from "@/components/AppShell";
import { ErrorPanel, Skeleton } from "@/components/ui";
import { useVault } from "@/lib/queries";

function VaultSkeleton() {
  return (
    <div aria-busy aria-label="Loading your vault" className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_22rem]">
      <div className="space-y-6">
        <Skeleton className="h-[19rem] w-full rounded-md" />
        <Skeleton className="h-[15rem] w-full rounded-md" />
      </div>
      <div className="space-y-6">
        <Skeleton className="h-[17rem] w-full rounded-md" />
        <Skeleton className="h-[9rem] w-full rounded-md" />
      </div>
    </div>
  );
}

export function VaultView() {
  const vault = useVault();
  return (
    <div>
      <div className="mb-8 flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="flex items-center gap-3 font-display text-4xl text-ink sm:text-5xl">
            Vault
            <span className="font-sans sm:hidden">
              <VaultPill />
            </span>
          </h1>
          <p className="mt-2 max-w-xl text-ink-2">The money your agents may spend, and the leash the contract holds them to.</p>
        </div>
      </div>
      {vault.isPending ? (
        <VaultSkeleton />
      ) : vault.isError ? (
        <ErrorPanel error={vault.error} onRetry={() => vault.refetch()} />
      ) : vault.data === null ? (
        <CreateVault />
      ) : (
        // Mobile: one column in task order (card, fund, rules, pause, payees). Desktop: two columns.
        <div className="flex flex-col gap-6 lg:grid lg:grid-cols-[minmax(0,1fr)_22rem] lg:items-start">
          <div className="contents min-w-0 lg:block lg:space-y-6">
            <div className="order-1">
              <VaultCard vault={vault.data} />
            </div>
            <div className="order-3">
              <RulesForm vault={vault.data} />
            </div>
            <div className="order-5">
              <Payees />
            </div>
          </div>
          <div className="contents min-w-0 lg:block lg:space-y-6">
            <div className="order-2">
              <FundPanel vault={vault.data.vault} />
            </div>
            <div className="order-4">
              <PauseControl vault={vault.data} />
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
