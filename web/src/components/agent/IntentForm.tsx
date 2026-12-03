"use client";

import { useId, useState, type ReactNode } from "react";
import {
  CABINS,
  CABIN_LABEL,
  EXPIRY_MAX,
  EXPIRY_MIN,
  selectable,
  setBlockedDemo,
  validateForm,
  type Draft,
  type FormErrors,
  type IntentFormValues,
} from "@/lib/agent";
import { canonicalUsd, formatDual, tryParseUnits, usdToBase } from "@/lib/amount";
import { cx } from "../ui";

function localToday(): string {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

/** "= 3.00 tUSD8 at demo rate 1:100" under a USD field, when it parses. */
function dualHint(usd: string, rate: string | null): string | null {
  if (!rate || !/^\d+(\.\d{1,2})?$/.test(usd) || !tryParseUnits(usd, 2).ok) return null;
  try {
    return formatDual(usd, usdToBase(usd, rate), rate);
  } catch {
    return null;
  }
}

function Field({
  label,
  error,
  hint,
  children,
  id,
  className,
}: {
  label: string;
  error?: string;
  hint?: ReactNode;
  children: ReactNode;
  id: string;
  className?: string;
}) {
  return (
    <div className={className}>
      <label htmlFor={id} className="block text-sm font-medium text-ink">
        {label}
      </label>
      <div className="mt-1.5">{children}</div>
      {hint ? (
        <p id={`${id}-hint`} className="mt-1 text-xs text-ink-2">
          {hint}
        </p>
      ) : null}
      {error ? (
        <p id={`${id}-err`} className="mt-1 text-sm text-fail" data-testid={`err-${id}`}>
          {error}
        </p>
      ) : null}
    </div>
  );
}

const inputCls = (err?: string, extra?: string) =>
  cx(
    "min-h-10 w-full min-w-0 rounded-sm border bg-sheet px-3 text-sm text-ink focus:outline-2 focus:outline-offset-2 focus:outline-leash disabled:opacity-60",
    err ? "border-fail" : "border-control",
    extra,
  );

const describedBy = (id: string, hint: boolean, err?: string) => [hint ? `${id}-hint` : "", err ? `${id}-err` : ""].filter(Boolean).join(" ") || undefined;

/**
 * The AI's draft as an editable form. The budget is the anchor (largest figure); every USD
 * figure shows its tUSD8 equivalent at the demo rate. Validation mirrors the backend and runs
 * live once a field was touched (or after a submit attempt).
 */
export function IntentForm({
  draft,
  values,
  onChange,
  rate,
  serverErrors,
  showAll,
  locked,
}: {
  draft: Draft;
  values: IntentFormValues;
  onChange: (v: IntentFormValues) => void;
  rate: string | null;
  serverErrors: FormErrors;
  /** Show every error (after a confirm attempt). */
  showAll: boolean;
  /** Read-only while signing / after it is on chain. */
  locked: boolean;
}) {
  const base = useId().replace(/:/g, "");
  const ids = (k: string) => `${base}-${k}`;
  const [touched, setTouched] = useState<Partial<Record<keyof IntentFormValues, boolean>>>({});
  const all = validateForm(values, draft.merchants, localToday(), rate);
  const err = (k: keyof IntentFormValues) => (showAll || touched[k] ? (all[k] ?? serverErrors[k]) : serverErrors[k]);
  const set = <K extends keyof IntentFormValues>(k: K, v: IntentFormValues[K]) => {
    setTouched((t) => ({ ...t, [k]: true }));
    onChange({ ...values, [k]: v });
  };
  // "300" → "300.00" when the field is left (only for a valid amount; errors stay as typed).
  const normalizeUsd = (k: "budgetUsd" | "maxPerPurchaseUsd") => {
    const v = values[k];
    if (/^\d{1,9}(\.\d{1,2})?$/.test(v) && tryParseUnits(v, 2).ok) {
      const c = canonicalUsd(v);
      if (c !== v) onChange({ ...values, [k]: c });
    }
  };
  const budgetHint = dualHint(values.budgetUsd, rate);
  const maxHint = dualHint(values.maxPerPurchaseUsd, rate);

  return (
    <fieldset disabled={locked} className="m-0 min-w-0 border-0 p-0" data-testid="intent-form">
      <legend className="sr-only">Review the task</legend>

      {/* The anchor: the budget. */}
      <div className="grid gap-x-8 gap-y-5 border-b border-rule pb-6 sm:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)]">
        <Field
          id={ids("budget")}
          label="Budget for this task"
          error={err("budgetUsd")}
          hint={budgetHint ?? "US dollars, converted to tUSD8 at the demo rate."}
        >
          <div className={cx("flex items-baseline rounded-sm border bg-sheet focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-leash", err("budgetUsd") ? "border-fail" : "border-control")}>
            <span aria-hidden className="pl-3 font-display text-4xl text-ink-2">
              $
            </span>
            <input
              id={ids("budget")}
              data-testid="budget-input"
              inputMode="decimal"
              autoComplete="off"
              value={values.budgetUsd}
              onChange={(e) => set("budgetUsd", e.target.value.trim())}
              onBlur={() => normalizeUsd("budgetUsd")}
              aria-invalid={!!err("budgetUsd") || undefined}
              aria-describedby={describedBy(ids("budget"), true, err("budgetUsd"))}
              className="num min-h-16 w-full min-w-0 bg-transparent px-2 text-4xl font-medium text-ink outline-none"
            />
          </div>
        </Field>
        <Field
          id={ids("max")}
          label="Max per purchase"
          error={err("maxPerPurchaseUsd")}
          hint={maxHint ?? "No single payment may be above this."}
        >
          <div className={cx("flex items-center rounded-sm border bg-sheet focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-leash", err("maxPerPurchaseUsd") ? "border-fail" : "border-control")}>
            <span aria-hidden className="pl-3 text-ink-2">
              $
            </span>
            <input
              id={ids("max")}
              data-testid="max-input"
              inputMode="decimal"
              autoComplete="off"
              value={values.maxPerPurchaseUsd}
              onChange={(e) => set("maxPerPurchaseUsd", e.target.value.trim())}
              onBlur={() => normalizeUsd("maxPerPurchaseUsd")}
              aria-invalid={!!err("maxPerPurchaseUsd") || undefined}
              aria-describedby={describedBy(ids("max"), true, err("maxPerPurchaseUsd"))}
              className="num min-h-10 w-full min-w-0 bg-transparent px-2 text-lg text-ink outline-none"
            />
          </div>
        </Field>
      </div>

      {/* The trip. */}
      <div className="grid grid-cols-2 gap-x-4 gap-y-5 py-6 sm:grid-cols-4">
        <Field id={ids("origin")} label="From" error={err("origin")}>
          <input
            id={ids("origin")}
            data-testid="origin-input"
            value={values.origin}
            maxLength={3}
            autoComplete="off"
            spellCheck={false}
            onChange={(e) => set("origin", e.target.value.toUpperCase().replace(/[^A-Z]/g, ""))}
            aria-invalid={!!err("origin") || undefined}
            aria-describedby={describedBy(ids("origin"), false, err("origin"))}
            className={inputCls(err("origin"), "num uppercase tracking-[0.2em]")}
          />
        </Field>
        <Field id={ids("dest")} label="To" error={err("destination")}>
          <input
            id={ids("dest")}
            data-testid="destination-input"
            value={values.destination}
            maxLength={3}
            autoComplete="off"
            spellCheck={false}
            onChange={(e) => set("destination", e.target.value.toUpperCase().replace(/[^A-Z]/g, ""))}
            aria-invalid={!!err("destination") || undefined}
            aria-describedby={describedBy(ids("dest"), false, err("destination"))}
            className={inputCls(err("destination"), "num uppercase tracking-[0.2em]")}
          />
        </Field>
        <Field id={ids("date")} label="Date" error={err("date")} className="col-span-2 sm:col-span-1">
          <input
            id={ids("date")}
            data-testid="date-input"
            type="date"
            value={values.date}
            min={localToday()}
            onChange={(e) => set("date", e.target.value)}
            aria-invalid={!!err("date") || undefined}
            aria-describedby={describedBy(ids("date"), false, err("date"))}
            className={inputCls(err("date"), "num")}
          />
        </Field>
        <Field id={ids("cabin")} label="Cabin" error={err("cabin")} className="col-span-2 sm:col-span-1">
          <select id={ids("cabin")} value={values.cabin} onChange={(e) => set("cabin", e.target.value)} className={inputCls(err("cabin"))}>
            {CABINS.map((c) => (
              <option key={c} value={c}>
                {CABIN_LABEL[c]}
              </option>
            ))}
          </select>
        </Field>
        <Field id={ids("adults")} label="Adults" error={err("adults")}>
          <select id={ids("adults")} value={values.adults} onChange={(e) => set("adults", e.target.value)} className={inputCls(err("adults"), "num")}>
            {["1", "2", "3", "4"].map((n) => (
              <option key={n} value={n}>
                {n}
              </option>
            ))}
          </select>
        </Field>
        <Field id={ids("stops")} label="Max stops" error={err("maxStops")}>
          <select id={ids("stops")} value={values.maxStops} onChange={(e) => set("maxStops", e.target.value)} className={inputCls(err("maxStops"))}>
            <option value="0">Nonstop</option>
            <option value="1">Up to 1</option>
            <option value="2">Up to 2</option>
          </select>
        </Field>
        <Field id={ids("expiry")} label="Expires after" error={err("expiryMinutes")} hint={`${EXPIRY_MIN}–${EXPIRY_MAX} minutes`} className="col-span-2">
          <div className={cx("flex items-center rounded-sm border bg-sheet focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-leash", err("expiryMinutes") ? "border-fail" : "border-control")}>
            <input
              id={ids("expiry")}
              data-testid="expiry-input"
              inputMode="numeric"
              value={values.expiryMinutes}
              onChange={(e) => set("expiryMinutes", e.target.value.replace(/[^\d]/g, "").slice(0, 3))}
              aria-invalid={!!err("expiryMinutes") || undefined}
              aria-describedby={describedBy(ids("expiry"), true, err("expiryMinutes"))}
              className="num min-h-10 w-full min-w-0 bg-transparent px-3 text-sm text-ink outline-none"
            />
            <span className="pr-3 text-sm text-ink-2">min</span>
          </div>
        </Field>
        <Field id={ids("note")} label="Note for the agent (optional)" error={err("note")} className="col-span-2 sm:col-span-4">
          <input
            id={ids("note")}
            value={values.note}
            maxLength={280}
            onChange={(e) => set("note", e.target.value)}
            aria-invalid={!!err("note") || undefined}
            aria-describedby={describedBy(ids("note"), false, err("note"))}
            className={inputCls(err("note"))}
          />
        </Field>
      </div>

      {/* Merchants. */}
      <div className="border-t border-rule pt-6">
        <p className="text-sm font-medium text-ink" id={ids("merchants")}>
          Merchants the agent may pay
        </p>
        <p className="mt-0.5 text-xs text-ink-2">The vault only pays addresses on your allowlist, and only the ones you tick for this task.</p>
        <ul className="mt-3 grid gap-2" aria-labelledby={ids("merchants")}>
          {draft.merchants.map((m) => {
            const can = selectable(m, values.allowBlockedDemo);
            const checked = values.merchants.some((a) => a.toLowerCase() === m.merchant.toLowerCase());
            return (
              <li key={m.merchant}>
                <label
                  className={cx(
                    "flex cursor-pointer items-start gap-3 rounded-sm border px-3 py-3",
                    checked ? (m.allowlisted ? "border-ink bg-leash-soft/40" : "border-ink bg-sunk") : "border-rule bg-sheet",
                    !can && "cursor-not-allowed opacity-60",
                    !m.allowlisted && can && "border-dashed",
                  )}
                >
                  <input
                    type="checkbox"
                    data-testid={`merchant-${m.name}`}
                    checked={checked}
                    disabled={!can}
                    onChange={(e) =>
                      set(
                        "merchants",
                        e.target.checked ? [...values.merchants, m.merchant] : values.merchants.filter((a) => a.toLowerCase() !== m.merchant.toLowerCase()),
                      )
                    }
                    className="mt-1 size-4 shrink-0 accent-[var(--leash)]"
                  />
                  <span className="min-w-0 flex-1">
                    <span className="flex flex-wrap items-center gap-2">
                      <span className="font-medium text-ink">{m.name}</span>
                      {m.allowlisted ? (
                        <span className="rounded-sm bg-leash-soft px-1.5 py-0.5 text-xs font-medium text-leash">allowlisted</span>
                      ) : (
                        <span className="inline-flex items-center gap-1.5 rounded-sm bg-sunk px-1.5 py-0.5 text-xs font-medium text-ink ring-1 ring-control ring-inset">
                          <span aria-hidden className="hatch inline-block size-2 rounded-[1px] ring-1 ring-current" />
                          not on your allowlist
                        </span>
                      )}
                    </span>
                    <span className="num mt-1 block text-xs break-all text-ink-2">{m.merchant}</span>
                    {m.rateMismatch ? (
                      <span className="mt-1 block text-xs text-pending">This merchant uses a different demo rate ({m.rate}); its prices will not match. Leave it unticked.</span>
                    ) : null}
                    {!m.allowlisted && values.allowBlockedDemo ? (
                      <span className="mt-1 block text-xs text-ink-2">Nothing can be paid to it: your vault will refuse on chain.</span>
                    ) : null}
                  </span>
                </label>
              </li>
            );
          })}
        </ul>
        {err("merchants") ? (
          <p className="mt-2 text-sm text-fail" data-testid="err-merchants">
            {err("merchants")}
          </p>
        ) : null}

        {draft.merchants.some((m) => !m.allowlisted) ? (
          <label className="mt-4 flex cursor-pointer items-start gap-3 rounded-sm border border-dashed border-rule-strong bg-paper px-3 py-3">
            <input
              type="checkbox"
              aria-label="Blocked-purchase demo"
              data-testid="blocked-demo"
              checked={values.allowBlockedDemo}
              onChange={(e) => onChange(setBlockedDemo(values, draft.merchants, e.target.checked))}
              className="mt-1 size-4 shrink-0 accent-[var(--leash)]"
            />
            <span>
              <span className="block text-sm font-medium text-ink">Blocked-purchase demo</span>
              <span className="block text-sm text-ink-2">
                Also let the agent try a merchant that is NOT on your allowlist — your vault will block the payment on chain.
              </span>
            </span>
          </label>
        ) : null}
      </div>
    </fieldset>
  );
}
