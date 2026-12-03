"use client";

import Link from "next/link";
import { useMemo } from "react";
import { ApprovalDecision } from "@/components/agent/ApprovalDecision";
import { EmptyState, ListError, PageHeader, RowsSkeleton } from "@/components/agent/bits";
import { CopyButton, StatusPill, cx } from "@/components/ui";
import { demoRateOf, type AgentTask } from "@/lib/agent";
import { useAgentTasks, useAllApprovals, useApprovalCreatedAt, useNow, usePendingApprovals } from "@/lib/agentQueries";
import { age, amountLine, approvalTimes, type Approval } from "@/lib/approvals";
import { baseToUsd, formatToken } from "@/lib/amount";
import { useKnownMerchants } from "@/lib/queries";

function untilText(deadlineS: number, nowMs: number): string {
  const s = Math.max(0, Math.floor(deadlineS - nowMs / 1000));
  if (s < 3600) return `${Math.max(1, Math.ceil(s / 60))} min`;
  return `${Math.floor(s / 3600)} h ${Math.floor((s % 3600) / 60)} min`;
}

function PendingCard({
  a,
  task,
  name,
  rate,
  pendingIds,
  now,
}: {
  a: Approval;
  task: AgentTask | undefined;
  name: string | undefined;
  rate: string | null;
  pendingIds: Set<string> | undefined;
  now: number;
}) {
  const fromSteps = useApprovalCreatedAt(a.createdAt === undefined ? (task?.id ?? null) : null, a.id).data ?? null;
  const { created, deadline } = approvalTimes(a, fromSteps);
  const expired = deadline !== null && now / 1000 >= deadline;
  return (
    <li
      data-testid="approval-card"
      className={cx("rounded-md border bg-sheet p-4 sm:p-6", expired ? "border-rule" : "border-pending")}
    >
      <div className="flex flex-wrap items-start justify-between gap-x-4 gap-y-2">
        <div className="min-w-0">
          <p className="label">Request #{a.id}</p>
          <p className="num mt-1 text-2xl font-medium text-ink sm:text-3xl">{formatToken(a.amount)}</p>
          {rate && baseToUsd(a.amount, rate) ? <p className="num text-sm text-ink-2">${baseToUsd(a.amount, rate)} at the demo rate</p> : null}
        </div>
        <div className="text-xs text-ink-2 sm:text-right">
          <p>{created ? age(created, now) : "Age unknown"}</p>
          {deadline && !expired ? <p className="text-ink">expires in {untilText(deadline, now)}</p> : null}
          {!deadline ? <p>Expires within 24 h of the request</p> : null}
        </div>
      </div>

      <dl className="mt-4 grid gap-3 text-sm">
        <div>
          <dt className="label">Merchant</dt>
          <dd className="mt-1">
            {name ? <span className="block font-medium text-ink">{name}</span> : null}
            <span className="flex flex-wrap items-center gap-2">
              <span className="num text-xs break-all text-ink">{a.merchant}</span>
              <CopyButton value={a.merchant} />
            </span>
          </dd>
        </div>
        <div>
          <dt className="label">Task</dt>
          <dd className="mt-1 text-ink">
            {task ? (
              <Link href={`/tasks/${task.id}`} className="underline decoration-rule-strong underline-offset-4 hover:decoration-current">
                {task.prompt || "Untitled task"}
              </Link>
            ) : (
              <span className="num text-xs break-all text-ink-2">{a.taskId}</span>
            )}
          </dd>
        </div>
      </dl>

      {expired ? (
        <p className="mt-4 rounded-sm bg-sunk px-3 py-2 text-sm text-ink" data-testid="approval-expired">
          Expired. Reject it to release the reserved budget.
        </p>
      ) : (
        <p className="mt-4 text-sm text-ink-2">Reserved until you decide (counted as committed). Nothing reaches the merchant until you approve.</p>
      )}
      <div className="mt-4">
        <ApprovalDecision
          approval={a}
          stillPending={pendingIds ? pendingIds.has(a.id) : undefined}
          merchantName={name}
          rate={rate}
          prompt={task?.prompt}
          expired={expired}
          size="lg"
        />
      </div>
    </li>
  );
}

const HISTORY_TONE = { approved: "ok", rejected: "neutral", expired: "neutral", pending: "pending" } as const;

export function ApprovalsView() {
  const pending = usePendingApprovals();
  const all = useAllApprovals();
  const tasks = useAgentTasks();
  const merchants = useKnownMerchants();
  const now = useNow(15_000);
  const rate = demoRateOf((merchants.data ?? []).map((m) => ({ rate: m.rate, rateMismatch: m.rateMismatch ?? false })));
  const names = useMemo(() => new Map((merchants.data ?? []).map((m) => [m.merchant.toLowerCase(), m.name])), [merchants.data]);
  const byTask = useMemo(() => new Map((tasks.data ?? []).filter((t) => t.taskId).map((t) => [t.taskId!.toLowerCase(), t])), [tasks.data]);
  const pendingIds = useMemo(() => (pending.data ? new Set(pending.data.map((a) => a.id)) : undefined), [pending.data]);
  const history = (all.data ?? []).filter((a) => a.status !== "pending").sort((x, y) => Number(y.id) - Number(x.id)).slice(0, 10);

  return (
    <div className="max-w-3xl">
      <PageHeader title="Approvals" lede="Purchases above your auto-approve limit wait here for you. Approving pays from the task's reserved budget." />
      {pending.isPending ? (
        <RowsSkeleton rows={2} height="h-64" label="Loading approvals" />
      ) : pending.isError ? (
        <ListError error={pending.error} onRetry={() => pending.refetch()} />
      ) : pending.data.length === 0 ? (
        <EmptyState
          testId="approvals-empty"
          title="Nothing waits for you."
          body="When an agent wants to pay more than your auto-approve limit, the purchase is reserved on chain and shows up here for one tap."
        />
      ) : (
        <ul className="space-y-4" aria-label="Waiting for your approval">
          {pending.data.map((a) => (
            <PendingCard
              key={a.id}
              a={a}
              task={byTask.get(a.taskId.toLowerCase())}
              name={names.get(a.merchant.toLowerCase())}
              rate={rate}
              pendingIds={pendingIds}
              now={now}
            />
          ))}
        </ul>
      )}

      <section className="mt-12" aria-labelledby="approvals-history">
        <h2 id="approvals-history" className="label mb-3">
          Decided
        </h2>
        {all.isPending ? (
          <RowsSkeleton rows={2} height="h-12" label="Loading history" />
        ) : all.isError ? (
          <ListError error={all.error} onRetry={() => all.refetch()} />
        ) : history.length === 0 ? (
          <p className="text-sm text-ink-2">No decided requests yet.</p>
        ) : (
          <ul className="divide-y divide-rule rounded-md border border-rule bg-sheet" data-testid="approvals-history">
            {history.map((a) => (
              <li key={a.id} className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 px-4 py-3 text-sm">
                <span className="min-w-0">
                  <span className="num text-ink-2">#{a.id}</span>{" "}
                  <span className="text-ink">{names.get(a.merchant.toLowerCase()) ?? <span className="num text-xs">{a.merchant}</span>}</span>
                  {byTask.get(a.taskId.toLowerCase()) ? <span className="block truncate text-xs text-ink-2">{byTask.get(a.taskId.toLowerCase())!.prompt}</span> : null}
                </span>
                <span className="flex items-center gap-3">
                  <span className="num text-ink">{amountLine(a.amount, rate)}</span>
                  <StatusPill tone={HISTORY_TONE[a.status]}>{a.status[0]!.toUpperCase() + a.status.slice(1)}</StatusPill>
                </span>
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  );
}
