"use client";

import { useEffect, useState, type ComponentProps, type ReactNode } from "react";
import { ApiError, NetworkError, isRateLimited, problemMessage, type ApiProblem } from "@/lib/api";
import { explorerAddress, shortAddress } from "@/lib/chain";

import { cx } from "@/lib/cx";

export { cx };

/* ------------------------------------------------------------------ buttons */

type Variant = "primary" | "secondary" | "quiet" | "danger";

const VARIANTS: Record<Variant, string> = {
  primary: "bg-leash text-leash-ink hover:brightness-110 active:brightness-95 border border-transparent",
  secondary: "bg-sheet text-ink border border-control hover:bg-sunk",
  quiet: "bg-transparent text-ink border border-transparent underline-offset-4 hover:underline px-1!",
  danger: "bg-fail text-paper border border-transparent hover:brightness-110",
};

export function Button({
  variant = "secondary",
  busy = false,
  className,
  children,
  disabled,
  ...rest
}: ComponentProps<"button"> & { variant?: Variant; busy?: boolean }) {
  return (
    <button
      type="button"
      {...rest}
      disabled={disabled || busy}
      aria-busy={busy || undefined}
      className={cx(
        "inline-flex min-h-10 items-center justify-center gap-2 rounded-md px-4 text-sm font-semibold whitespace-nowrap",
        "transition-[filter,background-color] duration-[120ms] ease-out-quiet select-none",
        "disabled:cursor-not-allowed disabled:opacity-45 pointer-coarse:min-h-11",
        VARIANTS[variant],
        className,
      )}
    >
      {busy ? <Tick /> : null}
      {children}
    </button>
  );
}

/** The pending indicator: a dot walking along a 3-dot track (static under reduced motion). */
export function Tick({ label }: { label?: string }) {
  return (
    <span className="tick-track" aria-hidden={label ? undefined : true} role={label ? "img" : undefined} aria-label={label}>
      <i />
      <i />
      <i />
    </span>
  );
}

/* ------------------------------------------------------------------ status */

export type Tone = "pending" | "mined" | "ok" | "fail" | "blocked" | "neutral";

const TONES: Record<Tone, string> = {
  pending: "text-pending bg-pending-soft",
  mined: "text-mined bg-mined-soft",
  ok: "text-leash bg-leash-soft",
  fail: "text-fail bg-fail-soft",
  blocked: "text-ink bg-sunk ring-1 ring-inset ring-control",
  neutral: "text-ink-2 bg-sunk",
};

/** 6 px glyphs drawn in CSS: hollow ring, half disc, disc, cross, bar. */
function Glyph({ tone }: { tone: Tone }) {
  const base = "inline-block size-1.5 shrink-0";
  switch (tone) {
    case "pending":
      return <span aria-hidden className={cx(base, "rounded-full border border-current")} />;
    case "mined":
      return (
        <span
          aria-hidden
          className={cx(base, "rounded-full border border-current")}
          style={{ background: "linear-gradient(90deg, currentColor 50%, transparent 50%)" }}
        />
      );
    case "ok":
      return <span aria-hidden className={cx(base, "rounded-full bg-current")} />;
    case "fail":
      return (
        <span aria-hidden className={cx(base, "relative")}>
          <span className="absolute inset-x-0 top-1/2 h-px -translate-y-1/2 rotate-45 bg-current" />
          <span className="absolute inset-x-0 top-1/2 h-px -translate-y-1/2 -rotate-45 bg-current" />
        </span>
      );
    case "blocked":
      return <span aria-hidden className="hatch inline-block size-2.5 shrink-0 rounded-[2px] ring-1 ring-current" />;
    default:
      return <span aria-hidden className={cx(base, "rounded-full bg-current opacity-60")} />;
  }
}

export function StatusPill({ tone, children, className }: { tone: Tone; children: ReactNode; className?: string }) {
  return (
    <span
      className={cx(
        "inline-flex items-center gap-1.5 rounded-sm px-2 py-0.5 text-xs font-medium whitespace-nowrap",
        TONES[tone],
        className,
      )}
    >
      <Glyph tone={tone} />
      {children}
    </span>
  );
}

/* ------------------------------------------------------------------ layout */

export function Card({
  label,
  action,
  children,
  className,
  id,
}: {
  label?: ReactNode;
  action?: ReactNode;
  children: ReactNode;
  className?: string;
  id?: string;
}) {
  return (
    <section id={id} aria-labelledby={id && label ? `${id}-label` : undefined} className={cx("rounded-md border border-rule bg-sheet p-4 sm:p-6", className)}>
      {label || action ? (
        <header className="mb-4 flex items-center justify-between gap-3">
          {label ? (
            <h2 id={id ? `${id}-label` : undefined} className="label">
              {label}
            </h2>
          ) : (
            <span />
          )}
          {action}
        </header>
      ) : null}
      {children}
    </section>
  );
}

export function Skeleton({ className }: { className?: string }) {
  return <span aria-hidden className={cx("skeleton block", className)} />;
}

/* ------------------------------------------------------------------ links / copy */

/** External link (new tab, noopener). A null href (an unvalidated value) renders plain text. */
export function ExternalLink({ href, children, className, title }: { href: string | null; children: ReactNode; className?: string; title?: string }) {
  if (!href) return <span className={className} title={title}>{children}</span>;
  return (
    <a
      href={href}
      title={title}
      target="_blank"
      rel="noopener noreferrer"
      className={cx("underline decoration-rule-strong underline-offset-4 hover:decoration-current", className)}
    >
      {children}
      <span aria-hidden className="ml-0.5 inline-block translate-y-[-1px] text-[0.8em]">
        ↗
      </span>
      <span className="sr-only"> (opens in a new tab)</span>
    </a>
  );
}

export function CopyButton({ value, label = "Copy" }: { value: string; label?: string }) {
  const [copied, setCopied] = useState(false);
  useEffect(() => {
    if (!copied) return;
    const t = setTimeout(() => setCopied(false), 1600);
    return () => clearTimeout(t);
  }, [copied]);
  return (
    <button
      type="button"
      onClick={async () => {
        try {
          await navigator.clipboard.writeText(value);
          setCopied(true);
        } catch {
          /* clipboard blocked: the value is visible and selectable */
        }
      }}
      className="inline-flex min-h-7 items-center rounded-sm border border-control px-1.5 text-xs font-medium text-ink-2 transition-colors duration-[120ms] hover:border-ink-2 hover:text-ink pointer-coarse:min-h-9 pointer-coarse:px-2.5"
    >
      <span aria-live="polite">{copied ? "Copied" : label}</span>
      <span className="sr-only"> {value}</span>
    </button>
  );
}

/** Address in mono: truncated or full, with copy and an explorer link. */
export function Address({ value, full = false, explorer = true }: { value: string; full?: boolean; explorer?: boolean }) {
  return (
    <span className="inline-flex max-w-full flex-wrap items-center gap-2">
      <span className={cx("num text-sm", full && "break-all")} title={value}>
        {full ? value : shortAddress(value)}
      </span>
      <CopyButton value={value} />
      {explorer && explorerAddress(value) ? (
        <ExternalLink href={explorerAddress(value)} className="text-xs text-ink-2">
          Explorer
        </ExternalLink>
      ) : null}
    </span>
  );
}

/* ------------------------------------------------------------------ problems */

function useCountdown(seconds: number | undefined) {
  const [left, setLeft] = useState(seconds);
  const [prev, setPrev] = useState(seconds);
  if (prev !== seconds) {
    setPrev(seconds);
    setLeft(seconds);
  }
  useEffect(() => {
    if (!seconds) return;
    const t = setInterval(() => setLeft((s) => (s && s > 0 ? s - 1 : 0)), 1000);
    return () => clearInterval(t);
  }, [seconds]);
  return left;
}

export function ProblemPanel({ problem, onRetry, className }: { problem: ApiProblem; onRetry?: () => void; className?: string }) {
  const limited = isRateLimited(problem);
  const left = useCountdown(limited ? problem.retryAfter : undefined);
  const message = limited ? problemMessage({ ...problem, retryAfter: left }) : problemMessage(problem);
  return (
    <div
      role="alert"
      className={cx(
        "rounded-md border px-4 py-3 text-sm",
        limited ? "border-pending/40 bg-pending-soft text-ink" : "border-fail/40 bg-fail-soft text-ink",
        className,
      )}
    >
      <p className={cx("font-semibold", limited ? "text-pending" : "text-fail")}>{limited ? "Rate limited" : problem.title}</p>
      <p className="mt-1">{message}</p>
      <div className="mt-2 flex flex-wrap items-center gap-3">
        {problem.requestId ? (
          <span className="inline-flex items-center gap-2 text-xs text-ink-2">
            Request ID <span className="num">{problem.requestId}</span>
            <CopyButton value={problem.requestId} />
          </span>
        ) : null}
        {onRetry ? (
          <Button variant="secondary" className="min-h-8! px-3! text-xs" onClick={onRetry} disabled={limited && !!left}>
            Try again
          </Button>
        ) : null}
      </div>
    </div>
  );
}

/** Error panel for any thrown value from a data region. */
export function ErrorPanel({ error, onRetry, className }: { error: unknown; onRetry?: () => void; className?: string }) {
  if (error instanceof ApiError) return <ProblemPanel problem={error.problem} onRetry={onRetry} className={className} />;
  const problem: ApiProblem = {
    type: "about:blank",
    title: error instanceof NetworkError ? "Can't reach the API" : "Something went wrong",
    status: 0,
    detail: error instanceof NetworkError ? "Check your connection, then try again." : "Reload the page and try again.",
  };
  return <ProblemPanel problem={problem} onRetry={onRetry} className={className} />;
}

