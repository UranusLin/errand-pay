"use client";

import Link from "next/link";
import { useEffect, useMemo, useState, useSyncExternalStore } from "react";
import { useQuery } from "@tanstack/react-query";
import { useQueryClient } from "@tanstack/react-query";
import { ListError, PrimaryLink, TaskStatusPill, formatWhen } from "@/components/agent/bits";
import { StepTimeline } from "@/components/agent/StepTimeline";
import { TaskMeter } from "@/components/agent/TaskMeter";
import { OpStatus } from "@/components/OpStatus";
import { Button, Card, CopyButton, ErrorPanel, ExternalLink, Skeleton, Tick, cx } from "@/components/ui";
import { confirmAndPrepare, consoleMode, signedStateOf, constraintsLine, countdown, demoRateOf, effectiveStatus, failureRefs, isTaskUuid, isTerminal, type AgentTask } from "@/lib/agent";
import {
  AGENT_TASKS_KEY,
  agentTaskKey,
  chainTaskKey,
  useAgentTask,
  useChainTask,
  useNow,
  usePendingApprovals,
  useTaskSteps,
} from "@/lib/agentQueries";
import { apiFetch, errorMessage } from "@/lib/api";
import { baseToUsd, formatDual, formatToken, formatUsd } from "@/lib/amount";
import { explorerTx } from "@/lib/chain";
import type { SummaryLine } from "@/lib/describeOp";
import { useKnownMerchants } from "@/lib/queries";
import type { Approval } from "@/lib/approvals";
import { buildTimeline, finalPaymentRef, pendingApprovals } from "@/lib/timeline";
import { signedTasks } from "@/lib/signedTasks";
import { useOwnerOp } from "@/lib/useOwnerOp";

/** The stream client reports "retrying" only after 3 failed attempts and ≥ 10 s without data. */
function ReconnectNotice({ status }: { status: string }) {
  return status === "retrying" ? (
    <p className="mt-3 text-xs text-ink-2" data-testid="reconnecting">
      Reconnecting to the live stream…
    </p>
  ) : null;
}

function ConsoleSkeleton() {
  return (
    <div aria-busy aria-label="Loading the task" className="space-y-6">
      <Skeleton className="h-24 w-full max-w-3xl" />
      <Skeleton className="h-44 w-full rounded-md" />
      <Skeleton className="h-72 w-full rounded-md" />
    </div>
  );
}

function ResultCard({ t, rate }: { t: AgentTask; rate: string | null }) {
  const r = t.result;
  if (!r) {
    return (
      <Card className="border-leash/50">
        <p className="font-medium text-ink">Booked. The result is being written…</p>
      </Card>
    );
  }
  const price = r.priceUsd && r.amount ? (rate ? formatDual(r.priceUsd, r.amount, rate) : `$${r.priceUsd} → ${formatToken(r.amount)}`) : "";
  return (
    <section data-testid="task-result" aria-label="Booking" className="relative overflow-hidden rounded-md border border-leash/60 bg-sheet shadow-lift">
      <span aria-hidden className="absolute inset-y-0 left-0 w-1.5 bg-leash" />
      <div className="grid gap-6 p-5 pl-7 sm:grid-cols-[minmax(0,1fr)_auto] sm:p-6 sm:pl-8">
        <div className="min-w-0">
          <p className="label">Booking reference</p>
          <p className="mt-1 flex flex-wrap items-center gap-3">
            <span className="num text-4xl font-medium tracking-[0.12em] text-ink sm:text-5xl" data-testid="booking-reference">
              {r.bookingReference || "—"}
            </span>
            {r.bookingReference ? <CopyButton value={r.bookingReference} /> : null}
          </p>
          <p className="mt-3 text-ink">
            {r.flight ? <span className="num">{r.flight}</span> : null}
            {r.flight && r.merchant ? " with " : null}
            {r.merchant ? <span className="font-medium">{r.merchant}</span> : null}
          </p>
          {price ? <p className="num mt-1 text-sm text-ink-2">{price}</p> : null}
        </div>
        <div className="flex flex-col items-start gap-2 text-sm sm:items-end">
          {r.orderKey ? (
            <Link href={`/orders#order-${r.orderKey}`} className="font-semibold text-ink underline underline-offset-4">
              View the order
            </Link>
          ) : null}
          {r.txHash ? (
            <span className="inline-flex items-center gap-2">
              <ExternalLink href={explorerTx(r.txHash)} className="num text-xs text-ink-2" title={r.txHash}>
                Payment tx {r.txHash.slice(0, 10)}…
              </ExternalLink>
              <CopyButton value={r.txHash} />
            </span>
          ) : null}
        </div>
      </div>
    </section>
  );
}

function FailureCard({ t, status, paymentOrderKey }: { t: AgentTask; status: string; paymentOrderKey: string | null }) {
  const refs = failureRefs(t.failure);
  const orderKey = paymentOrderKey ?? refs.orderKey ?? null;
  const title = status === "failed" ? "The run failed" : status === "cancelled" ? "The run was cancelled" : "The task expired";
  return (
    <section data-testid="task-failure" className="rounded-md border border-rule bg-sheet p-5">
      <p className="font-medium text-ink">{title}</p>
      {t.failure ? <p className="mt-1 max-w-prose text-sm break-words text-ink-2">{t.failure}</p> : null}
      {orderKey ? (
        <p className="mt-2 text-sm">
          A payment was made.{" "}
          <Link href={`/orders#order-${orderKey}`} className="font-semibold text-ink underline underline-offset-4">
            Check the order
          </Link>
        </p>
      ) : refs.relayTxId || refs.approvalId ? (
        <p className="mt-2 text-sm text-ink-2">
          A payment may still be pending.{" "}
          <Link href={refs.approvalId ? "/approvals" : "/orders"} className="font-semibold text-ink underline underline-offset-4">
            {refs.approvalId ? "Check approvals" : "Check orders"}
          </Link>
        </p>
      ) : null}
    </section>
  );
}

/**
 * This tab KNOWS the createTask did not go out (declined, refused, failed or dropped): the only
 * place that says "Nothing is on chain". Sign again re-runs confirm → sign with the same values
 * when this tab still has them; Discard (cancel: deletes the session key) needs a confirm step.
 */
function DeclinedBox({ id }: { id: string }) {
  const qc = useQueryClient();
  const again = signedTasks.input(id);
  const op = useOwnerOp(useMemo(() => [agentTaskKey(id), AGENT_TASKS_KEY] as const, [id]));
  const [confirming, setConfirming] = useState(false);
  const [discard, setDiscard] = useState<"idle" | "busy" | "error">("idle");
  useEffect(() => {
    const known = signedStateOf(op.state);
    if (known) signedTasks.mark(id, known, "txId" in op.state ? (op.state.txId ?? null) : null);
    if (op.state.state === "indexed" || op.state.state === "mined-not-indexed") void qc.invalidateQueries({ queryKey: agentTaskKey(id) });
  }, [op.state, id, qc]);
  const signAgain = () =>
    again &&
    op.run({
      op: "createTask",
      prepare: confirmAndPrepare(id, again.input, again.rate),
      confirm: { path: "/api/v1/tasks", predicate: () => false },
      display: { usdBudget: again.input.budgetUsd, usdMaxPerPurchase: again.input.maxPerPurchaseUsd, rate: again.rate },
      names: again.names,
      allowlist: again.allowlist,
    });
  return (
    <div className="mb-8 rounded-md border border-dashed border-rule-strong bg-sheet p-5" data-testid="task-declined">
      <p className="font-medium text-ink">Not signed.</p>
      <p className="mt-1 text-sm text-ink-2">Nothing is on chain and no budget is reserved.</p>
      <div className="mt-4 flex flex-wrap items-center gap-3">
        {again ? (
          <Button variant="primary" busy={op.busy} onClick={() => void signAgain()}>
            Sign again
          </Button>
        ) : (
          <PrimaryLink href="/tasks/new">New task</PrimaryLink>
        )}
        {confirming ? (
          <span className="inline-flex flex-wrap items-center gap-2 text-sm">
            Discard this task? Its session key is deleted.
            <Button
              variant="danger"
              busy={discard === "busy"}
              onClick={async () => {
                setDiscard("busy");
                try {
                  await apiFetch(`/api/v1/agent/tasks/${encodeURIComponent(id)}/cancel`, { method: "POST" });
                  await qc.invalidateQueries({ queryKey: agentTaskKey(id) });
                  await qc.invalidateQueries({ queryKey: AGENT_TASKS_KEY });
                  setDiscard("idle");
                  setConfirming(false);
                } catch {
                  setDiscard("error");
                }
              }}
            >
              Discard
            </Button>
            <Button variant="quiet" onClick={() => setConfirming(false)}>
              Keep it
            </Button>
          </span>
        ) : (
          <Button variant="secondary" disabled={op.busy} onClick={() => setConfirming(true)}>
            Discard task
          </Button>
        )}
      </div>
      {discard === "error" ? <p className="mt-2 text-sm text-fail">Could not discard it. Try again.</p> : null}
      <OpStatus state={op.state} success="Signed and on chain. Starting…" onRetry={() => void signAgain()} focusSummary />
    </div>
  );
}

function CancelRun({ id, label = "Cancel run" }: { id: string; label?: string }) {
  const qc = useQueryClient();
  const [state, setState] = useState<"idle" | "busy" | "error">("idle");
  const [msg, setMsg] = useState("");
  return (
    <div>
      <Button
        variant="secondary"
        busy={state === "busy"}
        onClick={async () => {
          setState("busy");
          try {
            await apiFetch(`/api/v1/agent/tasks/${encodeURIComponent(id)}/cancel`, { method: "POST" });
            await qc.invalidateQueries({ queryKey: agentTaskKey(id) });
            await qc.invalidateQueries({ queryKey: AGENT_TASKS_KEY });
            setState("idle");
          } catch (e) {
            setMsg(errorMessage(e));
            setState("error");
          }
        }}
      >
        {label}
      </Button>
      {state === "error" ? <p className="mt-2 text-sm text-fail">{msg}</p> : null}
    </div>
  );
}

function CloseTask({ t, budgetBase, rate }: { t: AgentTask; budgetBase: string | null; rate: string | null }) {
  const op = useOwnerOp(useMemo(() => [chainTaskKey(t.taskId!), AGENT_TASKS_KEY] as const, [t.taskId]));
  const subject: SummaryLine[] = [{ label: "Task", value: t.prompt || "Untitled task", kind: "text" }];
  if (budgetBase) {
    const usd = rate ? baseToUsd(budgetBase, rate) : null;
    subject.push({ label: "Budget", value: `${formatToken(budgetBase)}${usd ? ` ($${usd})` : ""}`, kind: "amount" });
  }
  const run = () =>
    op.run({
      op: "closeTask",
      params: { taskId: t.taskId },
      confirm: {
        path: `/api/v1/tasks/${encodeURIComponent(t.taskId!)}`,
        predicate: (b) => !!b && typeof b === "object" && (b as { status?: unknown }).status !== "open",
      },
      subject: { lines: subject },
    });
  return (
    <div data-testid="close-task">
      <p className="text-sm text-ink">Reclaim the unspent budget</p>
      <p className="mt-0.5 text-xs text-ink-2">Closing the task on chain ends its session key and frees what it did not commit.</p>
      <Button variant="secondary" className="mt-3" busy={op.busy} onClick={() => void run()}>
        Close task
      </Button>
      <OpStatus state={op.state} success="Task closed. Its unspent budget is free again." onRetry={() => void run()} />
    </div>
  );
}

export function TaskConsole({ id }: { id: string }) {
  if (!isTaskUuid(id)) {
    return <ErrorPanel error={new Error("bad id")} />;
  }
  return <Console id={id} />;
}

function Console({ id }: { id: string }) {
  const task = useAgentTask(id);
  const now = useNow();
  const t = task.data;
  const status = t ? effectiveStatus(t, now) : null;
  const maybeLive = !!t && !isTerminal(t.displayStatus) && t.status !== "draft";
  const chain = useChainTask(t?.taskId ?? null, maybeLive);
  const record = useSyncExternalStore(signedTasks.subscribe, () => signedTasks.get(id), () => null);
  const mode = t ? consoleMode(t, now, { record: record?.state ?? null, chainTaskIndexed: !!chain.data }) : null;
  // While starting from this tab's own op, follow the op: failed / dropped → declined.
  const createTx = useQuery({
    queryKey: ["create-tx", record?.txId ?? ""],
    enabled: mode === "starting" && !chain.data && !!record?.txId,
    queryFn: ({ signal }) => apiFetch<{ status?: string }>(`/api/v1/txs/${encodeURIComponent(record!.txId!)}`, { signal }),
    refetchInterval: 3000,
    retry: false,
  });
  const txStatus = createTx.data?.status;
  useEffect(() => {
    if (record?.txId && (txStatus === "failed" || txStatus === "dropped")) signedTasks.mark(id, "failed", record.txId);
  }, [txStatus, record?.txId, id]);
  // Stream only for a run that exists (or is starting); never for a draft or an unconfirmed task.
  const live = mode === "live" || mode === "starting";
  const steps = useTaskSteps(id, live, mode === "live" || mode === "starting" || mode === "terminal");
  const merchants = useKnownMerchants();
  const rate = demoRateOf((merchants.data ?? []).map((m) => ({ rate: m.rate, rateMismatch: m.rateMismatch ?? false })));
  const items = useMemo(() => buildTimeline(steps.state.steps), [steps.state.steps]);
  const waiting = pendingApprovals(items);
  const approvals = usePendingApprovals(waiting.length ? 4000 : 15_000);
  const approvalMap = useMemo(() => (approvals.data ? new Map(approvals.data.map((a) => [a.id, a])) : undefined), [approvals.data]);
  // Every approval record ever listed: an inline decision keeps its record (and stays mounted,
  // showing its own outcome) after the indexed pending list has dropped it.
  const [seen, setSeen] = useState<{ data: unknown; map: Map<string, Approval> }>({ data: undefined, map: new Map() });
  if (approvals.data && seen.data !== approvals.data) {
    const map = new Map(seen.map);
    for (const a of approvals.data) map.set(a.id, a);
    setSeen({ data: approvals.data, map });
  }
  // Waiting for the owner = a needs-approval row whose request is still pending in the indexed
  // list (or not listed yet). Listed once and gone since = decided; the agent just has not caught up.
  const waitingNow = waiting.filter((p) => !(p.approvalId && seen.map.has(p.approvalId) && approvalMap && !approvalMap.has(p.approvalId)));
  const ref = finalPaymentRef(items);

  if (task.isPending) return <ConsoleSkeleton />;
  if (task.isError || !t || !status) return <ListError error={task.error} onRetry={() => task.refetch()} />;

  const terminal = isTerminal(status);
  const c = chain.data;
  const left = countdown(t.expiresAt, now);
  const chainOpen = c?.status === "open";

  return (
    <div>
      <p className="mb-3 text-sm">
        <Link href="/tasks" className="text-ink-2 underline-offset-4 hover:text-ink hover:underline">
          ← All tasks
        </Link>
      </p>
      <header className="mb-8 grid gap-4 border-b border-rule pb-6 lg:grid-cols-[minmax(0,1fr)_auto] lg:items-end">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-3">
            <TaskStatusPill status={status} />
            {left && !terminal ? (
              <span className={cx("num text-sm", left === "Expired" ? "text-ink-2" : "text-ink")} data-testid="expiry">
                {left === "Expired" ? "Expired" : `Expires ${left}`}
              </span>
            ) : null}
          </div>
          <h1 className="mt-3 max-w-3xl font-display text-3xl leading-tight break-words text-ink sm:text-4xl" data-testid="task-prompt">
            {t.prompt || "Untitled task"}
          </h1>
          <p className="mt-2 text-sm text-ink-2">
            {constraintsLine(t.constraints)}
            {t.budgetUsd ? ` · budget ${formatUsd(t.budgetUsd)}` : ""}
          </p>
        </div>
        <div className="flex flex-wrap gap-3 lg:justify-end">{mode === "live" ? <CancelRun id={id} /> : null}</div>
      </header>

      {waitingNow.length && !terminal ? (
        <div className="mb-8 flex flex-wrap items-center justify-between gap-3 rounded-md border border-pending bg-pending-soft px-4 py-3" data-testid="approval-banner" aria-live="polite">
          <p className="text-sm text-ink">
            <span className="font-semibold">The agent is waiting for you.</span> A purchase of{" "}
            <span className="num">{waitingNow[0]!.display || "this amount"}</span> needs your approval.
          </p>
          <a href={`#${waitingNow[0]!.key}`} className="text-sm font-semibold text-ink underline underline-offset-4">
            Review it
          </a>
        </div>
      ) : null}

      {mode === "starting" && !c ? (
        <div className="mb-8 rounded-md border border-rule bg-sheet p-5" data-testid="task-starting-box" aria-live="polite">
          <p className="flex items-center gap-2 font-medium text-ink">
            <Tick /> Starting… your signature was sent; waiting for the chain.
          </p>
          <p className="mt-1 text-sm text-ink-2">The console fills in as soon as the vault task is indexed.</p>
        </div>
      ) : null}

      {mode === "unknown" ? (
        <div className="mb-8 rounded-md border border-dashed border-rule-strong bg-sheet p-5" data-testid="task-unknown" aria-live="polite">
          <p className="font-medium text-ink">No signature seen from this browser.</p>
          <p className="mt-1 text-sm text-ink-2">
            If you just signed, this page updates when the transaction is indexed. Otherwise this task expires on its own
            {t.expiresAt ? (
              <>
                {" "}
                at <span className="num text-ink">{formatWhen(t.expiresAt)}</span>
                {left && left !== "Expired" ? ` (${left})` : ""}
              </>
            ) : null}
            .
          </p>
        </div>
      ) : null}

      {mode === "declined" ? <DeclinedBox id={id} /> : null}

      {status === "draft" ? (
        <div className="mb-8 rounded-md border border-dashed border-rule-strong bg-sheet p-5">
          <p className="font-medium text-ink">This task is still a draft: it was never signed, so nothing runs.</p>
          <p className="mt-1 text-sm text-ink-2">
            Drafts cannot be resumed.{" "}
            <Link href="/tasks/new" className="font-semibold text-ink underline underline-offset-4">
              Start a new task
            </Link>
          </p>
        </div>
      ) : null}

      <div className="grid gap-8 lg:grid-cols-[minmax(0,1fr)_20rem] lg:items-start">
        <div className="order-2 min-w-0 lg:order-1">
          {status === "succeeded" ? (
            <div className="mb-8">
              <ResultCard t={t} rate={rate} />
            </div>
          ) : terminal ? (
            <div className="mb-8">
              <FailureCard t={t} status={status} paymentOrderKey={ref?.orderKey ?? null} />
            </div>
          ) : null}
          {mode === "unknown" || mode === "declined" ? null : (
            <>
          <h2 className="label mb-4">What the agent did</h2>
          {steps.status === "error" ? (
            <ErrorPanel error={steps.error} onRetry={steps.retry} />
          ) : steps.status === "loading" ? (
            <div aria-busy aria-label="Loading the timeline" className="space-y-3">
              <Skeleton className="h-6 w-2/3" />
              <Skeleton className="h-24 w-full" />
              <Skeleton className="h-16 w-full" />
            </div>
          ) : items.length === 0 ? (
            <p className="text-sm text-ink-2">{live ? "Starting… the agent's first steps appear here." : "No steps were recorded."}</p>
          ) : (
            <StepTimeline
              items={items}
              live={live}
              waitingForOwner={waitingNow.length > 0}
              lastSeq={steps.state.lastSeq}
              ctx={{ rate, prompt: t.prompt, approvals: approvalMap, known: seen.map, chainTaskId: t.taskId }}
            />
          )}
          <ReconnectNotice status={steps.status} />
            </>
          )}
        </div>

        <aside className="order-1 space-y-6 lg:sticky lg:top-6 lg:order-2">
          {mode === "unknown" || mode === "declined" ? null : (
          <Card label="Task budget">
            {!t.taskId ? (
              <p className="text-sm text-ink-2">Not on chain yet: sign the draft to create it.</p>
            ) : chain.isPending ? (
              <Skeleton className="h-36 w-full" />
            ) : chain.isError ? (
              <ErrorPanel error={chain.error} onRetry={() => chain.refetch()} />
            ) : !c ? (
              <p className="text-sm text-ink-2" data-testid="task-starting">
                Not indexed yet: the budget appears once the vault task is on chain and indexed.
              </p>
            ) : (
              <TaskMeter budget={BigInt(c.budget)} committed={BigInt(c.spent)} rate={rate} closed={!chainOpen || status === "expired"} />
            )}
          </Card>
          )}
          {terminal && t.taskId && chainOpen ? (
            <Card>
              <CloseTask t={t} budgetBase={c?.budget ?? null} rate={rate} />
            </Card>
          ) : null}
          {c && !chainOpen ? <p className="text-xs text-ink-2">The vault task is {c.status === "revoked" ? "revoked" : "closed"} on chain.</p> : null}
        </aside>
      </div>
    </div>
  );
}
