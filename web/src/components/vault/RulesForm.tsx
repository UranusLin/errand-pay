"use client";

import { useId, useState } from "react";
import { formatUnits } from "@/lib/amount";
import { VAULT_KEY, type Vault } from "@/lib/queries";
import { checkRules } from "@/lib/rules";
import { useOwnerOp } from "@/lib/useOwnerOp";
import { OpStatus } from "../OpStatus";
import { Button, Card, cx } from "../ui";

const REFRESH = [VAULT_KEY] as const;

function AmountField({
  label,
  hint,
  value,
  onChange,
  error,
  disabled,
  testId,
}: {
  label: string;
  hint: string;
  value: string;
  onChange: (v: string) => void;
  error?: string;
  disabled?: boolean;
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
          error ? "border-fail" : "border-rule-strong",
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
          onChange={(e) => onChange(e.target.value)}
          aria-invalid={!!error || undefined}
          aria-describedby={`${id}-hint${error ? ` ${id}-err` : ""}`}
          className="num min-h-10 w-full min-w-0 bg-transparent px-3 text-base text-ink outline-none disabled:opacity-60"
        />
        <span className="num shrink-0 pr-3 text-sm text-ink-2">tUSD8</span>
      </div>
      {error ? (
        <p id={`${id}-err`} className="mt-1.5 text-sm text-fail">
          {error}
        </p>
      ) : null}
    </div>
  );
}

/** Daily limit and auto-approve threshold, sent with setRules keeping the current paused value. */
export function RulesForm({ vault }: { vault: Vault }) {
  const current = { dailyLimit: formatUnits(vault.dailyLimit), autoApproveThreshold: formatUnits(vault.autoApproveThreshold) };
  const [form, setForm] = useState(current);
  const [touched, setTouched] = useState(false);
  const op = useOwnerOp(REFRESH);

  // Follow the server values until the owner starts editing.
  const serverKey = `${vault.dailyLimit}:${vault.autoApproveThreshold}:${touched}`;
  const [seen, setSeen] = useState(serverKey);
  if (seen !== serverKey) {
    setSeen(serverKey);
    if (!touched) setForm(current);
  }

  const check = checkRules(form);
  const errors = touched && !check.ok ? check.errors : {};
  const unchanged =
    check.ok && check.dailyLimit === BigInt(vault.dailyLimit) && check.autoApproveThreshold === BigInt(vault.autoApproveThreshold);

  const submit = async () => {
    setTouched(true);
    if (!check.ok || unchanged) return;
    const dailyLimit = check.dailyLimit.toString();
    const autoApproveThreshold = check.autoApproveThreshold.toString();
    const out = await op.run({
      op: "setRules",
      params: { dailyLimit, autoApproveThreshold, paused: vault.paused },
      confirm: {
        path: "/api/v1/vault",
        predicate: (b) => {
          const v = b as Partial<Vault> | null;
          return v?.dailyLimit === dailyLimit && v?.autoApproveThreshold === autoApproveThreshold;
        },
      },
    });
    if (out.state === "indexed" || out.state === "mined-not-indexed") setTouched(false);
  };

  const set = (k: keyof typeof form) => (v: string) => {
    setTouched(true);
    setForm((f) => ({ ...f, [k]: v }));
  };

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
            onChange={set("dailyLimit")}
            error={errors.dailyLimit}
            disabled={op.busy}
            testId="rules-daily-limit"
          />
          <AmountField
            label="Auto-approve up to"
            hint="Payments above this wait for your approval."
            value={form.autoApproveThreshold}
            onChange={set("autoApproveThreshold")}
            error={errors.autoApproveThreshold}
            disabled={op.busy}
            testId="rules-threshold"
          />
        </div>
        <div className="mt-5 flex flex-wrap items-center gap-3">
          <Button type="submit" variant={unchanged && !op.busy ? "secondary" : "primary"} busy={op.busy} disabled={unchanged && !op.busy}>
            {op.busy ? "Saving rules" : "Save rules"}
          </Button>
          {touched && !unchanged && !op.busy ? (
            <button
              type="button"
              className="text-sm font-medium text-ink-2 underline underline-offset-4 hover:text-ink"
              onClick={() => {
                setForm(current);
                setTouched(false);
                op.reset();
              }}
            >
              Discard changes
            </button>
          ) : null}
          <span className="text-xs text-ink-2">
            {unchanged && !op.busy ? "These are the rules on chain now." : "You sign once; the relayer submits it."}
          </span>
        </div>
        <OpStatus state={op.state} success="Rules saved and indexed." onRetry={() => void submit()} />
      </form>
    </Card>
  );
}
