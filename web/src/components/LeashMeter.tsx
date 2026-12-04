import { formatToken, formatUnits, perMille } from "@/lib/amount";
import { cx } from "@/lib/cx";

interface Props {
  dailyLimit: bigint;
  remainingToday: bigint;
  autoApproveThreshold: bigint;
  paused: boolean;
  balance?: bigint;
  /** Smaller variant for illustrations. */
  compact?: boolean;
  /** Text above the figure; the landing illustration says "Example". */
  caption?: string;
}

const pct = (pm: number) => `${pm / 10}%`;

/**
 * The guardrail made visible: the daily limit is a graduated track; what the agent has used today
 * is ink, what is left is leash green, the collar marks where the agent is, and the auto-approve
 * threshold is a marker. When paused the whole track is hatched.
 */
export function LeashMeter({ dailyLimit, remainingToday, autoApproveThreshold, paused, balance, compact, caption }: Props) {
  const remaining = remainingToday > dailyLimit ? dailyLimit : remainingToday;
  const used = dailyLimit - remaining;
  const usedPm = perMille(used, dailyLimit);
  const thresholdPm = perMille(autoApproveThreshold, dailyLimit);
  const spendable = balance !== undefined && balance < remaining ? balance : remaining;
  const balanceCaps = balance !== undefined && balance < remaining;
  const noLimit = dailyLimit === 0n;
  const summary = noLimit
    ? "No daily allowance set: agents cannot spend from this vault."
    : paused
      ? `Vault paused. ${formatToken(remaining)} of ${formatToken(dailyLimit)} would be left today.`
      : `${formatToken(remaining)} of ${formatToken(dailyLimit)} left today.`;

  return (
    <figure className="m-0">
      <figcaption className="flex flex-wrap items-end justify-between gap-x-6 gap-y-1">
        <span>
          <span className="label block">{caption ?? "Remaining today"}</span>
          <span className={cx("num mt-1 block font-medium text-ink", compact ? "text-2xl" : "text-3xl sm:text-4xl")}>
            {formatUnits(remaining, { group: true })}
            <span className="ml-1.5 text-base font-normal text-ink-2">tUSD8</span>
          </span>
        </span>
        <span className="num text-sm text-ink-2">
          {noLimit ? (
            <span className="font-sans font-medium text-ink">No daily allowance set</span>
          ) : (
            <>
              of {formatToken(dailyLimit)} <span className="font-sans">daily limit</span>
            </>
          )}
        </span>
      </figcaption>

      <meter className="sr-only" min={0} max={1000} value={noLimit ? 0 : 1000 - usedPm} aria-label="Remaining daily allowance" aria-valuetext={summary}>
        {summary}
      </meter>
      <div aria-hidden className={cx("relative mt-5", compact ? "mb-9" : "mb-10")} data-paused={paused || undefined}>
        {/* track: used = ink, left = leash green; paused = grey with an ink hatch (never green) */}
        <div className="relative h-3 overflow-hidden rounded-sm bg-sunk ring-1 ring-control ring-inset">
          {noLimit ? null : (
            <>
              <div className="absolute inset-y-0 left-0 bg-ink" style={{ width: pct(usedPm) }} />
              <div
                className={cx("leash-fill absolute inset-y-0", paused ? "hatch-ink bg-sunk" : "bg-leash")}
                style={{ left: pct(usedPm), width: pct(1000 - usedPm) }}
              />
            </>
          )}
          {/* ticks every 10 % */}
          {Array.from({ length: 9 }, (_, i) => (
            <span key={i} aria-hidden className="absolute inset-y-0 w-px bg-sheet/60" style={{ left: `${(i + 1) * 10}%` }} />
          ))}
        </div>

        {noLimit ? null : (
          <>
            {/* collar: where the agent is on its leash */}
            <span
              aria-hidden
              className="absolute size-4 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-ink bg-sheet shadow-[0_0_0_3px_var(--sheet)]"
              style={{ left: pct(usedPm), top: "6px" }}
            />
            {/* auto-approve threshold marker */}
            {thresholdPm > 0 && thresholdPm < 1000 ? (
              <span aria-hidden className="absolute -top-1.5 h-[calc(0.75rem+0.75rem)] w-0.5 bg-pending" style={{ left: pct(thresholdPm) }} />
            ) : null}
          </>
        )}

        {/* scale, every figure with its unit */}
        <div aria-hidden className="num absolute inset-x-0 top-5 text-[0.6875rem] text-ink-2">
          <span className="absolute left-0">0 tUSD8</span>
          {noLimit ? null : (
            <span className="absolute -translate-x-1/2 whitespace-nowrap" style={{ left: "50%" }}>
              {formatToken(dailyLimit / 2n)}
            </span>
          )}
          <span className="absolute right-0 whitespace-nowrap">{formatToken(dailyLimit)}</span>
        </div>
      </div>

      <dl className={cx("grid gap-x-6 gap-y-2 text-sm", compact ? "grid-cols-2" : "grid-cols-2 sm:grid-cols-3")}>
        <div>
          <dt className="flex items-center gap-1.5 text-ink-2">
            <span aria-hidden className="inline-block size-2 shrink-0 rounded-[2px] bg-ink" />
            Used today
          </dt>
          <dd className="num text-ink">{formatToken(used)}</dd>
        </div>
        <div>
          <dt className="flex items-center gap-1.5 whitespace-nowrap text-ink-2">
            <span aria-hidden className="inline-block h-3 w-0.5 shrink-0 bg-pending" />
            Auto-approve
          </dt>
          <dd className="num text-ink">{formatToken(autoApproveThreshold)}</dd>
        </div>
        {balance !== undefined ? (
          <div className="col-span-2 sm:col-span-1">
            <dt className="flex items-center gap-1.5 text-ink-2">
            <span aria-hidden className={cx("inline-block size-2 shrink-0 rounded-[2px]", paused ? "hatch-ink bg-sunk ring-1 ring-ink" : "bg-leash")} />
            Spendable now
          </dt>
            <dd className="num text-ink">
              {formatToken(paused ? 0n : spendable)}
              {balanceCaps && !paused ? <span className="block font-sans text-xs text-ink-2">capped by the vault balance</span> : null}
              {paused ? <span className="block font-sans text-xs text-ink-2">paused: no payments</span> : null}
            </dd>
          </div>
        ) : null}
      </dl>
      {noLimit ? null : (
        <p className="mt-3 flex items-center gap-1.5 text-xs text-ink-2">
          <span aria-hidden className="inline-block size-3 shrink-0 rounded-full border-2 border-ink bg-sheet" />
          The collar marks how much of today&apos;s limit is used.
        </p>
      )}
    </figure>
  );
}
