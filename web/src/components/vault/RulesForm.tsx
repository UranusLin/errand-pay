"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useId, useReducer, useState, useSyncExternalStore } from "react";
import { NOTICE_COPY, initSync, syncReducer } from "@/lib/formSync";
import { approxUsd, formatUnits, tryParseUnits } from "@/lib/amount";
import { useNow } from "@/lib/agentQueries";
import { pauseIntent, rulesPauseGuard } from "@/lib/pauseIntent";
import { VAULT_KEY, useDemoRate, type Vault } from "@/lib/queries";
import { checkRules } from "@/lib/rules";
import { useOwnerOp } from "@/lib/useOwnerOp";
import { OpStatus } from "../OpStatus";
import { Button, Card, cx } from "../ui";

const REFRESH = [VAULT_KEY] as const;

function AmountField({
  label,
  hint,
  value,
  usd,
  onChange,
  error,
  disabled,
  readOnly,
  testId,
}: {
  label: string;
  hint: string;
  value: string;
  /** "≈ $X" at the demo rate, when the value parses and the rate is known. */
  usd: string | null;
  onChange: (v: string) => void;
  error?: string;
  disabled?: boolean;
  readOnly?: boolean;
  testId: string;
}) {
  const id = useId();
  return (
    <div>
      <label htmlFor={id} className="block text-sm font-medium text-ink">
        {label}
      </label>
      <p id={`${id}-hint`} className="mt-0.5 text-xs text-ink-2">
        {hint}
      </p>
      <div
        className={cx(
          "mt-2 flex items-center rounded-sm border bg-sheet focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-leash",
          error ? "border-fail" : "border-control",
        )}
      >
        <input
          id={id}
          data-testid={testId}
          inputMode="decimal"
          autoComplete="off"
          spellCheck={false}
          value={value}
          disabled={disabled}
          readOnly={readOnly}
          onChange={(e) => onChange(e.target.value)}
          aria-invalid={!!error || undefined}
          aria-describedby={`${id}-hint${error ? ` ${id}-err` : ""}`}
          className="num min-h-10 w-full min-w-0 bg-transparent px-3 text-base text-ink outline-none disabled:opacity-60"
        />
        <span className="num shrink-0 pr-3 text-sm text-ink-2">tUSD8</span>
      </div>
      {usd ? (
        <p className="num mt-1 text-xs text-ink-2" data-testid={`${testId}-usd`}>
          {usd} at the demo rate
        </p>
      ) : null}
      {error ? (
        <p id={`${id}-err`} className="mt-1.5 text-sm text-fail">
          {error}
        </p>
      ) : null}
    </div>
  );
}

type Draft = { dailyLimit: string; autoApproveThreshold: string };
const sameRules = (a: Draft, b: Draft) => {
  const x = checkRules(a);
  const y = checkRules(b);
  return x.ok && y.ok ? x.dailyLimit === y.dailyLimit && x.autoApproveThreshold === y.autoApproveThreshold : a === b;
};
const reduce = syncReducer<Draft>(sameRules);

/**
 * Daily limit and auto-approve threshold. setRules also carries the paused flag: it is the one
 * shown, except while this session's own pause change is not indexed yet (lib/pauseIntent).
 */
export function RulesForm({ vault }: { vault: Vault }) {
  const qc = useQueryClient();
  const rate = useDemoRate();
  const clock = useNow(5000);
  const intent = useSyncExternalStore(pauseIntent.subscribe, pauseIntent.get, () => null);
  const guard = rulesPauseGuard(intent, vault, clock);
  useEffect(() => {
    if (guard.settled) pauseIntent.clear();
  }, [guard.settled]);
  const server: Draft = { dailyLimit: formatUnits(vault.dailyLimit), autoApproveThreshold: formatUnits(vault.autoApproveThreshold) };
  const [sync, dispatch] = useReducer(reduce, server, initSync);
  const op = useOwnerOp(REFRESH);

  // Feed server changes into the reducer (it decides whether the draft follows).
  const serverKey = `${vault.dailyLimit}:${vault.autoApproveThreshold}`;
  const [seen, setSeen] = useState(serverKey);
  if (seen !== serverKey) {
    setSeen(serverKey);
    dispatch({ type: "server", value: server });
  }

  // While confirmed-on-chain values wait for the indexer, refresh the vault read every 2 s and
  // let the reducer time the hold out; both stop as soon as the hold ends.
  const holding = sync.awaiting !== null;
  useEffect(() => {
    if (!holding) return;
    const t = setInterval(() => {
      dispatch({ type: "tick", now: Date.now() });
      void qc.invalidateQueries({ queryKey: VAULT_KEY });
    }, 2000);
    return () => clearInterval(t);
  }, [holding, qc]);

  const form = sync.draft;
  const awaiting = sync.awaiting !== null;
  const check = checkRules(form);
  const errors = sync.editing && !check.ok ? check.errors : {};
  const unchanged =
    check.ok && check.dailyLimit === BigInt(vault.dailyLimit) && check.autoApproveThreshold === BigInt(vault.autoApproveThreshold);

  const submit = async () => {
    if (!sync.editing) dispatch({ type: "edit", draft: form });
    if (!check.ok || unchanged || awaiting || guard.saveDisabled) return;
    const submitted = form;
    const snapshot = server;
    const dailyLimit = check.dailyLimit.toString();
    const autoApproveThreshold = check.autoApproveThreshold.toString();
    const out = await op.run({
      op: "setRules",
      params: { dailyLimit, autoApproveThreshold, paused: guard.sendPaused },
      shownPaused: vault.paused,
      confirm: {
        path: "/api/v1/vault",
        predicate: (b) => {
          const v = b as Partial<Vault> | null;
          return v?.dailyLimit === dailyLimit && v?.autoApproveThreshold === autoApproveThreshold;
        },
      },
    });
    const latest = qc.getQueryData<Vault | null>(VAULT_KEY);
    const now: Draft = latest
      ? { dailyLimit: formatUnits(latest.dailyLimit), autoApproveThreshold: formatUnits(latest.autoApproveThreshold) }
      : server;
    dispatch({
      type: "result",
      outcome: out.state === "indexed" || out.state === "mined-not-indexed" ? out.state : "other",
      submitted,
      server: now,
      snapshot,
      now: Date.now(),
    });
  };

  const usdOf = (v: string) => {
    const p = tryParseUnits(v);
    return p.ok ? approxUsd(p.value, rate) : null;
  };
  const set = (k: keyof Draft) => (v: string) => dispatch({ type: "edit", draft: { ...form, [k]: v } });

  return (
    <Card id="rules" label="Rules">
      <form
        noValidate
        onSubmit={(e) => {
          e.preventDefault();
          void submit();
        }}
      >
        <div className="grid gap-5 sm:grid-cols-2">
          <AmountField
            label="Daily limit"
            hint="The most agents can spend from this vault per day."
            value={form.dailyLimit}
            usd={usdOf(form.dailyLimit)}
            onChange={set("dailyLimit")}
            error={errors.dailyLimit}
            disabled={op.busy}
            readOnly={awaiting}
            testId="rules-daily-limit"
          />
          <AmountField
            label="Auto-approve up to"
            hint="Payments above this wait for your approval."
            value={form.autoApproveThreshold}
            usd={usdOf(form.autoApproveThreshold)}
            onChange={set("autoApproveThreshold")}
            error={errors.autoApproveThreshold}
            disabled={op.busy}
            readOnly={awaiting}
            testId="rules-threshold"
          />
        </div>
        <p className="mt-4 text-xs text-ink-2" data-testid="rules-per-task">
          Max per purchase and budget are set per task when you create one.
        </p>
        <div className="mt-5 flex flex-wrap items-center gap-3">
          <Button
            type="submit"
            variant={(unchanged || awaiting || guard.saveDisabled) && !op.busy ? "secondary" : "primary"}
            busy={op.busy}
            disabled={(unchanged || awaiting || guard.saveDisabled) && !op.busy}
          >
            {op.busy ? "Saving rules" : "Save rules"}
          </Button>
          {awaiting && !op.busy ? (
            <button
              type="button"
              className="text-sm font-medium text-ink-2 underline underline-offset-4 hover:text-ink"
              onClick={() => dispatch({ type: "edit", draft: form })}
            >
              Edit again
            </button>
          ) : null}
          {sync.editing && !unchanged && !op.busy ? (
            <button
              type="button"
              className="text-sm font-medium text-ink-2 underline underline-offset-4 hover:text-ink"
              onClick={() => {
                dispatch({ type: "discard" });
                op.reset();
              }}
            >
              Discard changes
            </button>
          ) : null}
          <span className="text-xs text-ink-2" data-testid="rules-note">
            {guard.note && !op.busy
              ? guard.note
              : awaiting
              ? "On chain. Waiting for the indexer to show these values."
              : unchanged && !op.busy
                ? "These are the rules on chain now."
                : "You sign once; the relayer submits it."}
          </span>
        </div>
        {sync.notice ? (
          <p className="mt-3 text-sm text-pending" data-testid="rules-notice" aria-live="polite">
            {NOTICE_COPY[sync.notice]}
          </p>
        ) : null}
        <OpStatus state={op.state} success="Rules saved and indexed." onRetry={() => void submit()} />
      </form>
    </Card>
  );
}
