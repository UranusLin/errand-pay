"use client";

import { useEffect, useRef, useState } from "react";
import { pauseIntent, pauseIntentOnState } from "@/lib/pauseIntent";
import { VAULT_KEY, type Vault } from "@/lib/queries";
import { useOwnerOp } from "@/lib/useOwnerOp";
import { OpStatus } from "../OpStatus";
import { Button, Card, cx } from "../ui";

const REFRESH = [VAULT_KEY] as const;

/** The emergency brake: setPaused, behind an explicit confirmation step. */
export function PauseControl({ vault }: { vault: Vault }) {
  const [confirming, setConfirming] = useState(false);
  const [lastTarget, setLastTarget] = useState<boolean | null>(null);
  const op = useOwnerOp(REFRESH);
  const confirmRef = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (confirming) confirmRef.current?.focus();
  }, [confirming]);
  const target = !vault.paused;

  const run = async () => {
    setConfirming(false);
    setLastTarget(target);
    await op.run(
      {
        op: "setPaused",
        params: { paused: target },
        confirm: { path: "/api/v1/vault", predicate: (b) => (b as Partial<Vault> | null)?.paused === target },
      },
      // Once relayed, the rules form must not sign a stale paused flag (see lib/pauseIntent).
      { onState: (s) => pauseIntent.set(pauseIntentOnState(pauseIntent.get(), vault.vault, target, s.state, Date.now())) },
    );
  };

  return (
    <Card id="pause" label="Pause">
      <div className="flex items-start justify-between gap-4">
        <div>
          <p id="pause-desc" className="font-medium text-ink">
            {vault.paused ? "Paused: agents can't pay." : "Agents can pay within your rules."}
          </p>
          <p className="mt-1 text-sm text-ink-2">
            {vault.paused
              ? "Resume to let tasks spend again. Their budgets are unchanged."
              : "Pausing stops every payment from this vault at once, on chain."}
          </p>
        </div>
        <button
          type="button"
          role="switch"
          aria-checked={vault.paused}
          aria-label="Vault paused"
          aria-describedby="pause-desc"
          disabled={op.busy || confirming}
          onClick={() => {
            op.reset();
            setConfirming(true);
          }}
          className={cx(
            "relative h-7 w-12 shrink-0 rounded-full border transition-colors duration-[240ms] disabled:opacity-45",
            vault.paused ? "hatch border-ink bg-sheet" : "border-control bg-sheet",
          )}
        >
          <span
            aria-hidden
            className={cx(
              "absolute top-1/2 size-5 -translate-y-1/2 rounded-full border-2 border-ink bg-sheet transition-[left] duration-[240ms] ease-out-quiet",
              vault.paused ? "left-[calc(100%-1.375rem)]" : "left-0.5",
            )}
          />
        </button>
      </div>

      {confirming ? (
        <fieldset className="mt-4 rounded-sm border border-rule bg-sunk p-3 rise">
          <legend className="sr-only">Confirm</legend>
          <p className="text-sm text-ink">
            {target ? "Pause the vault? Payments stop until you resume." : "Resume the vault? Agents can pay again within your rules."}
          </p>
          <div className="mt-3 flex flex-wrap gap-2">
            <Button variant={target ? "danger" : "primary"} onClick={() => void run()} ref={confirmRef}>
              {target ? "Pause vault" : "Resume vault"}
            </Button>
            <Button variant="secondary" onClick={() => setConfirming(false)}>
              Cancel
            </Button>
          </div>
        </fieldset>
      ) : null}
      <OpStatus state={op.state} success={lastTarget ? "Vault paused. No payments until you resume." : "Vault resumed."} onRetry={() => setConfirming(true)} />
    </Card>
  );
}
