"use client";

import { FAUCET_URL, TUSD8, explorerAddress } from "@/lib/chain";
import { Card, CopyButton, ExternalLink } from "../ui";

/** Funding is a plain tUSD8 transfer the owner makes from their own wallet; we only show how. */
export function FundPanel({ vault }: { vault: string }) {
  return (
    <Card id="fund" label="Fund your vault">
      <p className="text-sm text-ink-2">
        Send tUSD8 to this address from your own wallet, like any token transfer. Errand never moves your tokens for
        you. This is the one transaction you send yourself, so your wallet needs a little tQDAY for its gas.
      </p>
      <div className="mt-4 rounded-sm border border-rule bg-sunk p-3">
        <p className="label">Vault address</p>
        <p className="num mt-1.5 text-sm break-all text-ink" data-testid="fund-address">
          {vault}
        </p>
        <div className="mt-2.5 flex flex-wrap items-center gap-3">
          <CopyButton value={vault} label="Copy address" />
          {explorerAddress(vault) ? (
            <ExternalLink href={explorerAddress(vault)} className="text-xs text-ink-2">
              View on explorer
            </ExternalLink>
          ) : null}
        </div>
      </div>
      <ul className="mt-4 space-y-2 text-sm text-ink-2">
        <li>
          Need test tokens? Get tUSD8 and tQDAY from the <ExternalLink href={FAUCET_URL}>QDay faucet</ExternalLink>.
        </li>
        <li>
          Token: <ExternalLink href={explorerAddress(TUSD8)} className="num text-xs">{`tUSD8 ${TUSD8.slice(0, 8)}…`}</ExternalLink>{" "}
          (6 decimals)
        </li>
        <li>The balance updates here a few seconds after the transfer is confirmed.</li>
      </ul>
    </Card>
  );
}
