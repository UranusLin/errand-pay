"use client";

import Link from "next/link";
import type { ReactNode } from "react";
import { STATUS_LABEL, type AgentStatus } from "@/lib/agent";
import { isAgentUnavailable } from "@/lib/agentQueries";
import { ErrorPanel, Skeleton, StatusPill, cx } from "../ui";

export function TaskStatusPill({ status, className }: { status: AgentStatus; className?: string }) {
  const s = STATUS_LABEL[status];
  if (status === "waiting_approval") {
    // The one status that asks the owner to act: louder than the rest.
    return (
      <span
        data-status={status}
        className={cx(
          "inline-flex items-center gap-1.5 rounded-sm bg-pending px-2 py-0.5 text-xs font-semibold whitespace-nowrap text-paper",
          className,
        )}
      >
        <span aria-hidden className="inline-block size-1.5 animate-none rounded-full bg-paper" />
        {s.label}
      </span>
    );
  }
  return (
    <span data-status={status} className="contents">
      <StatusPill tone={s.tone} className={className}>
        {s.label}
      </StatusPill>
    </span>
  );
}

export function PageHeader({ title, lede, action }: { title: string; lede?: ReactNode; action?: ReactNode }) {
  return (
    <div className="mb-8 flex flex-wrap items-end justify-between gap-4">
      <div className="min-w-0">
        <h1 className="font-display text-4xl text-ink sm:text-5xl">{title}</h1>
        {lede ? <p className="mt-2 max-w-xl text-ink-2">{lede}</p> : null}
      </div>
      {action}
    </div>
  );
}

/** One sentence of what appears here, one of how to get there, one action. */
export function EmptyState({ title, body, action, testId }: { title: string; body: ReactNode; action?: ReactNode; testId?: string }) {
  return (
    <div data-testid={testId} className="rounded-md border border-dashed border-rule-strong bg-sheet p-6">
      <p className="font-medium text-ink">{title}</p>
      <p className="mt-1 max-w-xl text-sm text-ink-2">{body}</p>
      {action ? <div className="mt-5">{action}</div> : null}
    </div>
  );
}

/** The agent is switched off on this server: calm, no technical detail (detail names env vars). */
export function AgentOff({ what }: { what?: string }) {
  return (
    <div data-testid="agent-unavailable" className="rounded-md border border-rule bg-sunk px-5 py-4">
      <p className="font-medium text-ink">The agent is not configured on this server.</p>
      <p className="mt-1 text-sm text-ink-2">
        {what ?? "Your vault, approvals and orders still work; agent tasks need the server's agent to be enabled."}
      </p>
    </div>
  );
}

/** Error region for any list: agent-off gets its own calm state; everything else the panel. */
export function ListError({ error, onRetry, what }: { error: unknown; onRetry: () => void; what?: string }) {
  if (isAgentUnavailable(error)) return <AgentOff what={what} />;
  return <ErrorPanel error={error} onRetry={onRetry} />;
}

export function RowsSkeleton({ rows = 3, height = "h-20", label }: { rows?: number; height?: string; label: string }) {
  return (
    <div aria-busy aria-label={label} className="space-y-3">
      {Array.from({ length: rows }, (_, i) => (
        <Skeleton key={i} className={cx(height, "w-full rounded-md")} />
      ))}
    </div>
  );
}

export function PrimaryLink({ href, children, testId }: { href: string; children: ReactNode; testId?: string }) {
  return (
    <Link
      href={href}
      data-testid={testId}
      className="inline-flex min-h-10 items-center justify-center gap-2 rounded-md border border-transparent bg-leash px-4 text-sm font-semibold whitespace-nowrap text-leash-ink hover:brightness-110 pointer-coarse:min-h-11"
    >
      {children}
    </Link>
  );
}

/** Small mono label + value pair. */
export function Fact({ label, children, className }: { label: string; children: ReactNode; className?: string }) {
  return (
    <div className={cx("min-w-0", className)}>
      <dt className="label">{label}</dt>
      <dd className="mt-1 text-sm text-ink">{children}</dd>
    </div>
  );
}

export function formatWhen(iso: string): string {
  const t = Date.parse(iso);
  if (!Number.isFinite(t)) return "";
  return new Date(t).toLocaleString(undefined, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
}
