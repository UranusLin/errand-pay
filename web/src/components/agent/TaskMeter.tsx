import { baseToUsd, formatToken, formatUnits, perMille } from "@/lib/amount";
import { cx } from "@/lib/cx";

const pct = (pm: number) => `${pm / 10}%`;

/**
 * The task's own leash, in the vault meter's visual language: the budget is the track, what the
 * task has committed on chain is ink (paid carts incl. those awaiting approval), what is left is
 * leash green. "Committed", never "Spent": a refund does not lower it, a rejected approval does.
 */
export function TaskMeter({
  budget,
  committed,
  rate,
  closed,
  maxPerPurchase,
}: {
  budget: bigint;
  committed: bigint;
  rate: string | null;
  /** Closed / revoked on chain, or past expiry: nothing more can be paid. */
  closed: boolean;
  maxPerPurchase?: bigint;
}) {
  const used = committed > budget ? budget : committed;
  const remaining = budget - used;
  const usedPm = perMille(used, budget);
  const maxPm = maxPerPurchase !== undefined ? perMille(maxPerPurchase, budget) : 0;
  const usd = (b: bigint) => (rate ? baseToUsd(b, rate) : null);
  const summary = closed
    ? `Task closed. ${formatToken(used)} committed of ${formatToken(budget)}.`
    : `${formatToken(remaining)} of ${formatToken(budget)} left for this task; ${formatToken(used)} committed.`;
  const figure = (label: string, b: bigint, swatch: string) => (
    <div>
      <dt className="flex items-center gap-1.5 text-xs text-ink-2">
        <span aria-hidden className={cx("inline-block size-2 shrink-0 rounded-[2px]", swatch)} />
        {label}
      </dt>
      <dd className="num text-sm text-ink">
        {formatToken(b)}
        {usd(b) ? <span className="ml-1.5 text-xs text-ink-2">${usd(b)}</span> : null}
      </dd>
    </div>
  );
  return (
    <figure className="m-0" data-testid="task-meter">
      <figcaption className="flex flex-wrap items-end justify-between gap-x-6 gap-y-1">
        <span>
          <span className="label block">{closed ? "Left when it closed" : "Left for this task"}</span>
          <span className="num mt-1 block text-3xl font-medium text-ink">
            {formatUnits(remaining, { group: true })}
            <span className="ml-1.5 text-base font-normal text-ink-2">tUSD8</span>
          </span>
        </span>
        <span className="num text-sm text-ink-2">
          of {formatToken(budget)} <span className="font-sans">budget</span>
          {usd(budget) ? <span className="ml-1">(${usd(budget)})</span> : null}
        </span>
      </figcaption>
      <meter className="sr-only" min={0} max={1000} value={1000 - usedPm} aria-label="Task budget left" aria-valuetext={summary}>
        {summary}
      </meter>
      <div aria-hidden className="relative mt-4 mb-3">
        <div className="relative h-3 overflow-hidden rounded-sm bg-sunk ring-1 ring-control ring-inset">
          <div className="absolute inset-y-0 left-0 bg-ink" style={{ width: pct(usedPm) }} />
          <div
            className={cx("leash-fill absolute inset-y-0", closed ? "hatch-ink bg-sunk" : "bg-leash")}
            style={{ left: pct(usedPm), width: pct(1000 - usedPm) }}
          />
          {Array.from({ length: 9 }, (_, i) => (
            <span key={i} className="absolute inset-y-0 w-px bg-sheet/60" style={{ left: `${(i + 1) * 10}%` }} />
          ))}
        </div>
        {maxPm > 0 && maxPm < 1000 ? <span className="absolute -top-1.5 h-6 w-0.5 bg-pending" style={{ left: pct(maxPm) }} /> : null}
      </div>
      <dl className="grid grid-cols-2 gap-x-6 gap-y-2 sm:grid-cols-3">
        {figure("Committed", used, "bg-ink")}
        {figure("Remaining", remaining, closed ? "hatch-ink bg-sunk ring-1 ring-ink" : "bg-leash")}
        {maxPerPurchase !== undefined ? (
          <div>
            <dt className="flex items-center gap-1.5 text-xs whitespace-nowrap text-ink-2">
              <span aria-hidden className="inline-block h-3 w-0.5 shrink-0 bg-pending" />
              Max per purchase
            </dt>
            <dd className="num text-sm text-ink">{formatToken(maxPerPurchase)}</dd>
          </div>
        ) : null}
      </dl>
    </figure>
  );
}
