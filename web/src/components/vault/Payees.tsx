"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useId, useState } from "react";
import { NOTICE_COPY, payeeRows, payeeStatus, prunePending, type PendingPayee, type SyncNotice } from "@/lib/formSync";
import { explorerAddress, shortAddress } from "@/lib/chain";
import type { KnownMerchant } from "@/lib/merchants";
import { MERCHANTS_KEY, PAYEES_KEY, useKnownMerchants, usePayees, type Payee } from "@/lib/queries";
import { checkAddress } from "@/lib/rules";
import { useOwnerOp } from "@/lib/useOwnerOp";
import { OpStatus } from "../OpStatus";
import { Button, Card, CopyButton, ErrorPanel, ExternalLink, Skeleton, StatusPill, cx } from "../ui";

const REFRESH = [PAYEES_KEY, MERCHANTS_KEY] as const;

function payeePredicate(address: string, allowed: boolean) {
  return (b: unknown) => {
    const items = (b as { items?: Payee[] } | null)?.items ?? [];
    const row = items.find((p) => p.payee.toLowerCase() === address.toLowerCase());
    return allowed ? row?.allowed === true : !row || row.allowed === false;
  };
}

/** Called when a change is confirmed on chain but the indexer has not shown it yet. */
type OnChain = (payee: string, allowed: boolean) => void;

function useSetPayee(onChain: OnChain, names?: Record<string, string>) {
  const op = useOwnerOp(REFRESH);
  const set = async (payee: string, allowed: boolean) => {
    const out = await op.run({
      op: "setPayee",
      params: { payee, allowed },
      confirm: { path: "/api/v1/payees", predicate: payeePredicate(payee, allowed) },
      names,
    });
    if (out.state === "mined-not-indexed") onChain(payee, allowed);
    return out;
  };
  return { ...op, set };
}

function PayeeRow({
  payee,
  name,
  pending,
  onChain,
}: {
  payee: string;
  name?: string;
  pending: "adding" | "removing" | null;
  onChain: OnChain;
}) {
  const op = useSetPayee(onChain, name ? { [payee.toLowerCase()]: name } : undefined);
  return (
    <li className="py-3" data-testid="payee-row">
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
        <div className="min-w-0">
          {name ? <p className="text-sm font-medium text-ink">{name}</p> : null}
          <p className="flex flex-wrap items-center gap-2">
            <span className="num text-sm break-all text-ink" title={payee}>
              <span className="hidden md:inline">{payee}</span>
              <span className="md:hidden">{shortAddress(payee)}</span>
            </span>
            <CopyButton value={payee} />
            {explorerAddress(payee) ? (
              <ExternalLink href={explorerAddress(payee)} className="text-xs text-ink-2">
                Explorer
              </ExternalLink>
            ) : null}
          </p>
        </div>
        <div className="flex items-center gap-3">
          {pending === "adding" ? (
            <StatusPill tone="mined">On chain, waiting for the indexer</StatusPill>
          ) : pending === "removing" ? (
            <StatusPill tone="mined">Removal on chain, waiting for the indexer</StatusPill>
          ) : (
            <StatusPill tone="ok">Allowed</StatusPill>
          )}
          {pending ? null : (
            <Button
            variant="secondary"
            className="min-h-8! px-3! text-xs"
            busy={op.busy}
            onClick={() => void op.set(payee, false)}
            aria-label={`Remove ${name ?? payee} from payees`}
          >
            Remove
            </Button>
          )}
        </div>
      </div>
      <OpStatus state={op.state} success="Removed from the allowlist." onRetry={() => void op.set(payee, false)} />
    </li>
  );
}

function MerchantChip({ m, onChain }: { m: KnownMerchant; onChain: OnChain }) {
  const op = useSetPayee(onChain, { [m.merchant.toLowerCase()]: m.name });
  return (
    <li className="min-w-0 rounded-sm border border-rule bg-sheet p-3">
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <p className="truncate text-sm font-semibold text-ink">{m.name}</p>
          <p className="num text-xs text-ink-2">{shortAddress(m.merchant)}</p>
        </div>
        {m.allowlisted ? (
          <StatusPill tone="ok">Allowed</StatusPill>
        ) : (
          <Button variant="secondary" className="min-h-8! px-3! text-xs" busy={op.busy} onClick={() => void op.set(m.merchant, true)}>
            Allow
          </Button>
        )}
      </div>
      <OpStatus state={op.state} success={`${m.name} can now be paid.`} onRetry={() => void op.set(m.merchant, true)} className="text-xs" />
    </li>
  );
}

/** Merchants the agent knows. Hidden silently when the endpoint is missing or failing. */
function KnownMerchants({ onChain }: { onChain: OnChain }) {
  const { data } = useKnownMerchants();
  if (!data || data.length === 0) return null;
  return (
    <div className="mb-6" data-testid="known-merchants">
      <p className="text-sm font-medium text-ink">Known merchants</p>
      <p className="mt-0.5 text-xs text-ink-2">Demo services the agent can buy from. Allow one in a click.</p>
      <ul className="mt-3 grid gap-2 sm:grid-cols-2">
        {data.map((m) => (
          <MerchantChip key={m.merchant} m={m} onChain={onChain} />
        ))}
      </ul>
    </div>
  );
}

function AddPayee({ existing, onChain }: { existing: string[]; onChain: OnChain }) {
  const id = useId();
  const [value, setValue] = useState("");
  const [touched, setTouched] = useState(false);
  const op = useSetPayee(onChain);
  const check = checkAddress(value);
  const duplicate = check.ok && existing.some((p) => p.toLowerCase() === check.address.toLowerCase());
  const error = touched ? (!check.ok ? check.error : duplicate ? "That address is already allowed." : undefined) : undefined;

  const submit = async () => {
    setTouched(true);
    if (!check.ok || duplicate) return;
    const out = await op.set(check.address, true);
    if (out.state === "indexed" || out.state === "mined-not-indexed") {
      setValue("");
      setTouched(false);
    }
  };

  return (
    <form
      noValidate
      className="mt-6 border-t border-rule pt-5"
      onSubmit={(e) => {
        e.preventDefault();
        void submit();
      }}
    >
      <label htmlFor={id} className="block text-sm font-medium text-ink">
        Allow a payee
      </label>
      <p id={`${id}-hint`} className="mt-0.5 text-xs text-ink-2">
        Agents can only pay addresses on this list.
      </p>
      <div className="mt-2 flex flex-col gap-2 sm:flex-row">
        <input
          id={id}
          data-testid="payee-input"
          value={value}
          onChange={(e) => {
            setValue(e.target.value);
            if (op.state.state !== "idle" && !op.busy) op.reset();
          }}
          onBlur={() => value && setTouched(true)}
          placeholder="0x…"
          autoComplete="off"
          spellCheck={false}
          disabled={op.busy}
          aria-invalid={!!error || undefined}
          aria-describedby={`${id}-hint${error ? ` ${id}-err` : ""}`}
          className={cx(
            "num min-h-10 w-full min-w-0 rounded-sm border bg-sheet px-3 text-sm text-ink placeholder:text-ink-2/70 focus:outline-2 focus:outline-offset-2 focus:outline-leash",
            error ? "border-fail" : "border-control",
          )}
        />
        <Button type="submit" variant="primary" busy={op.busy} className="shrink-0">
          {op.busy ? "Allowing" : "Allow payee"}
        </Button>
      </div>
      {error ? (
        <p id={`${id}-err`} className="mt-1.5 text-sm text-fail">
          {error}
        </p>
      ) : null}
      <OpStatus state={op.state} success="Payee allowed." onRetry={() => void submit()} />
    </form>
  );
}

export function Payees() {
  const qc = useQueryClient();
  const payees = usePayees();
  const merchants = useKnownMerchants();
  const names = new Map((merchants.data ?? []).map((m) => [m.merchant.toLowerCase(), m.name]));
  const allowed = (payees.data ?? []).filter((p) => p.allowed);

  // Changes confirmed on chain but not yet indexed (lower-case address → wanted state, the
  // status before the change, and when). Released when indexed, changed elsewhere, or after 2 min.
  const [pending, setPending] = useState<Record<string, PendingPayee>>({});
  const [notice, setNotice] = useState<SyncNotice>(null);
  const prune = (now: number) => {
    if (!payees.data || Object.keys(pending).length === 0) return;
    const r = prunePending(payees.data, pending, now);
    if (Object.keys(r.pending).length !== Object.keys(pending).length) setPending(r.pending);
    if (r.notice) setNotice(r.notice);
  };
  // "now" only changes in the 2 s interval and in event handlers (never read during render).
  const [now, setNow] = useState(0);
  const hasPending = Object.keys(pending).length > 0;
  useEffect(() => {
    if (!hasPending) return;
    const t = setInterval(() => {
      setNow(Date.now());
      void qc.invalidateQueries({ queryKey: PAYEES_KEY });
    }, 2000);
    return () => clearInterval(t);
  }, [hasPending, qc]);
  const [seen, setSeen] = useState({ data: payees.data, now });
  if (seen.data !== payees.data || seen.now !== now) {
    setSeen({ data: payees.data, now });
    prune(now);
  }
  const onChain: OnChain = (payee, want) => {
    const snapshot = payeeStatus(payees.data ?? [], payee);
    const at = Date.now();
    setNotice(null);
    setNow(at);
    setPending((p) => ({ ...p, [payee.toLowerCase()]: { want, snapshot, since: at } }));
  };
  const rows = payeeRows(payees.data ?? [], pending);

  return (
    <Card id="payees" label="Payees" action={allowed.length ? <span className="num text-xs text-ink-2">{allowed.length} allowed</span> : null}>
      <KnownMerchants onChain={onChain} />
      {payees.isPending ? (
        <div aria-busy className="space-y-3">
          <Skeleton className="h-11 w-full" />
          <Skeleton className="h-11 w-full" />
        </div>
      ) : payees.isError ? (
        <ErrorPanel error={payees.error} onRetry={() => payees.refetch()} />
      ) : rows.length === 0 ? (
        <div className="rounded-sm border border-dashed border-rule-strong p-4">
          <p className="text-sm font-medium text-ink">No payees yet.</p>
          <p className="mt-1 text-sm text-ink-2">
            Until you allow an address, the vault refuses every payment. Add a merchant below.
          </p>
        </div>
      ) : (
        <ul className="divide-y divide-rule border-t border-rule" aria-label="Allowed payees">
          {rows.map((r) => (
            <PayeeRow key={r.payee.toLowerCase()} payee={r.payee} name={names.get(r.payee.toLowerCase())} pending={r.pending} onChain={onChain} />
          ))}
        </ul>
      )}
      {notice ? (
        <p className="mt-3 text-sm text-pending" data-testid="payees-notice" aria-live="polite">
          {NOTICE_COPY[notice]}
        </p>
      ) : null}
      <AddPayee existing={rows.map((r) => r.payee)} onChain={onChain} />
    </Card>
  );
}
