"use client";

import { VAULT_KEY } from "@/lib/queries";
import { useOwnerOp } from "@/lib/useOwnerOp";
import { OpStatus } from "../OpStatus";
import { Button } from "../ui";

const REFRESH = [VAULT_KEY] as const;

export function CreateVault() {
  const op = useOwnerOp(REFRESH);
  return (
    <section aria-labelledby="create-vault" className="graph-paper rounded-md border border-rule p-1">
      <div className="rounded-[6px] bg-sheet/95 p-6 sm:p-10">
        <p className="label">Step 1 of 3</p>
        <h2 id="create-vault" className="mt-3 font-display text-3xl text-ink sm:text-4xl">
          You don&apos;t have a vault yet.
        </h2>
        <div className="mt-4 grid max-w-3xl gap-4 text-ink-2 sm:grid-cols-2 sm:gap-8">
          <p>
            A vault is a small contract that you own. It holds the tUSD8 your agents may spend, and it checks every
            payment against your rules before any money moves.
          </p>
          <p>
            Creating it costs you nothing: the Errand relayer deploys it and pays the gas. Your wallet doesn&apos;t sign
            anything for this step. It starts with default rules that you can change right after.
          </p>
        </div>
        <ol className="mt-6 flex flex-wrap gap-x-6 gap-y-1 text-sm text-ink-2">
          <li>
            <span className="num mr-1.5 text-ink">1</span>Create the vault
          </li>
          <li>
            <span className="num mr-1.5">2</span>Fund it with tUSD8
          </li>
          <li>
            <span className="num mr-1.5">3</span>Set rules and payees
          </li>
        </ol>
        <div className="mt-8">
          <Button variant="primary" busy={op.busy} onClick={() => op.createVault()}>
            {op.busy ? "Creating vault" : "Create vault"}
          </Button>
          <OpStatus state={op.state} success="Vault created." onRetry={() => op.createVault()} />
        </div>
      </div>
    </section>
  );
}
