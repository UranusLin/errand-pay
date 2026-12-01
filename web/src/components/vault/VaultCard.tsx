"use client";

import { formatUnits } from "@/lib/amount";
import type { Vault } from "@/lib/queries";
import { LeashMeter } from "../LeashMeter";
import { Address, StatusPill } from "../ui";

/** The anchor of the page: balance and the leash (remaining today against the daily limit). */
export function VaultCard({ vault }: { vault: Vault }) {
  const balance = BigInt(vault.balance);
  return (
    <section aria-labelledby="vault-card" className="graph-paper rounded-md border border-rule p-1 shadow-lift">
      <div className="rounded-[6px] bg-sheet/95 p-5 sm:p-7">
        <header className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0">
            <h2 id="vault-card" className="label">
              Your vault
            </h2>
            <div className="mt-1.5">
              <Address value={vault.vault} />
            </div>
          </div>
          {vault.paused ? <StatusPill tone="blocked">Paused</StatusPill> : <StatusPill tone="ok">Active</StatusPill>}
        </header>

        <div className="mt-6 grid gap-8 md:grid-cols-[minmax(0,12rem)_1fr] md:gap-10">
          <div className="border-rule md:border-r md:pr-8">
            <p className="label">Balance</p>
            <p className="num mt-1 text-3xl font-medium text-ink sm:text-4xl" data-testid="vault-balance">
              {formatUnits(balance, { group: true })}
              <span className="ml-1.5 text-base font-normal text-ink-2">tUSD8</span>
            </p>
            <p className="mt-2 text-sm text-ink-2">{balance === 0n ? "Empty. Fund it to let agents pay." : "Held by the vault contract."}</p>
          </div>
          <LeashMeter
            dailyLimit={BigInt(vault.dailyLimit)}
            remainingToday={BigInt(vault.remainingToday)}
            autoApproveThreshold={BigInt(vault.autoApproveThreshold)}
            paused={vault.paused}
            balance={balance}
          />
        </div>
      </div>
    </section>
  );
}
