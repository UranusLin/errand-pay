"use client";

import Link from "next/link";
import { PageHeader, EmptyState, ListError, PrimaryLink, RowsSkeleton, TaskStatusPill, formatWhen } from "@/components/agent/bits";
import { formatUsd } from "@/lib/amount";
import { constraintsLine, effectiveStatus, type AgentTask } from "@/lib/agent";
import { useAgentTasks, useNow } from "@/lib/agentQueries";
import { cx } from "@/components/ui";

function budgetText(t: AgentTask): string {
  if (!t.budgetUsd) return "—";
  return formatUsd(t.budgetUsd);
}

function TaskRow({ t, now }: { t: AgentTask; now: number }) {
  const status = effectiveStatus(t, now);
  const needs = status === "waiting_approval";
  return (
    <li>
      <Link
        href={`/tasks/${t.id}`}
        data-testid="task-row"
        className={cx(
          "group grid gap-x-6 gap-y-1.5 px-4 py-4 hover:bg-sunk sm:grid-cols-[minmax(0,1fr)_auto_7rem] sm:items-center sm:px-5",
          needs && "bg-pending-soft hover:bg-pending-soft",
        )}
      >
        <span className="min-w-0">
          <span className="line-clamp-2 font-medium text-ink group-hover:underline group-hover:underline-offset-4">{t.prompt || "Untitled task"}</span>
          <span className="mt-0.5 block truncate text-xs text-ink-2">
            {constraintsLine(t.constraints) || "Draft: not reviewed yet"} · {formatWhen(t.createdAt)}
          </span>
        </span>
        <span className="sm:justify-self-end">
          <TaskStatusPill status={status} />
        </span>
        <span className="num text-sm text-ink sm:text-right">{budgetText(t)}</span>
      </Link>
    </li>
  );
}

export function TasksView() {
  const tasks = useAgentTasks();
  const now = useNow(5000);
  const action = <PrimaryLink href="/tasks/new" testId="new-task">New task</PrimaryLink>;
  return (
    <div>
      <PageHeader title="Tasks" lede="Errands you gave the agent: each has its own budget, a throwaway key and an expiry the vault enforces." action={action} />
      {tasks.isPending ? (
        <RowsSkeleton label="Loading tasks" height="h-[4.5rem]" />
      ) : tasks.isError ? (
        <ListError error={tasks.error} onRetry={() => tasks.refetch()} what="Your vault still works; agent tasks need the server's agent to be enabled." />
      ) : tasks.data.length === 0 ? (
        <EmptyState
          testId="tasks-empty"
          title="No tasks yet."
          body="Describe an errand in one sentence; the agent drafts it, you set the budget and sign once, and it pays only inside that leash."
          action={action}
        />
      ) : (
        <div className="overflow-hidden rounded-md border border-rule bg-sheet">
          <div aria-hidden className="hidden grid-cols-[minmax(0,1fr)_auto_7rem] gap-x-6 border-b border-rule px-5 py-2 sm:grid">
            <span className="label">Errand</span>
            <span className="label justify-self-end">Status</span>
            <span className="label text-right">Budget</span>
          </div>
          <ul className="divide-y divide-rule">
            {tasks.data.map((t) => (
              <TaskRow key={t.id} t={t} now={now} />
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}
