"use client";

import Link from "next/link";
import { useEffect, useMemo, useRef, useState, useSyncExternalStore } from "react";
import { useQueries } from "@tanstack/react-query";
import { useQueryClient } from "@tanstack/react-query";
import { ListError, PrimaryLink, TaskStatusPill, formatWhen } from "@/components/agent/bits";
import { StepTimeline } from "@/components/agent/StepTimeline";
import { TaskMeter } from "@/components/agent/TaskMeter";
import { OpStatus, SigningSummary } from "@/components/OpStatus";
import { Button, Card, CopyButton, ErrorPanel, ExternalLink, Skeleton, Tick, cx } from "@/components/ui";
import { consoleMode, constraintsLine, countdown, effectiveStatus, isTaskUuid, isTerminal, type AgentTask } from "@/lib/agent";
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
import { baseToUsd, formatToken, formatUsd } from "@/lib/amount";
import { explorerTx } from "@/lib/chain";
import type { SummaryLine } from "@/lib/describeOp";
import { useDemoRate, useVault } from "@/lib/queries";
import type { Approval } from "@/lib/approvals";
import { buildTimeline, finalPaymentRef, pendingApprovals, type PaymentItem } from "@/lib/timeline";
import { chainTaskCard, failurePayment, resultPrice, revealResult, type ChainTaskCard, type FailurePayment } from "@/lib/taskCards";
import { vaultGate } from "@/lib/vaultGate";
import { signedTasks } from "@/lib/signedTasks";
import { useSessionOwner } from "@/lib/session";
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

function ResultCard({ t, rate, paidBase }: { t: AgentTask; rate: string | null; paidBase: string | null }) {
  const r = t.result;
  if (!r) {
    return (
      <Card className="border-leash/50">
        <p className="font-medium text-ink">Booked. The result is being written…</p>
      </Card>
    );
  }
  const price = resultPrice(r, rate, paidBase);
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
          {price ? (
            <p className="num mt-1 text-sm text-ink-2" data-testid="result-price">
              {price}
            </p>
          ) : null}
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

function FailureCard({ t, status, payment }: { t: AgentTask; status: string; payment: FailurePayment | null }) {
  const title = status === "failed" ? "The run failed" : status === "cancelled" ? "The run was cancelled" : "The task expired";
  return (
    <section data-testid="task-failure" className="rounded-md border border-rule bg-sheet p-5">
      <p className="font-medium text-ink">{title}</p>
      {t.failure ? <p className="mt-1 max-w-prose text-sm break-words text-ink-2">{t.failure}</p> : null}
      {payment?.kind === "paid" ? (
        <p className="mt-2 text-sm" data-testid="failure-payment">
          A payment was made.{" "}
          <Link href={payment.orderKey ? `/orders#order-${payment.orderKey}` : "/orders"} className="font-semibold text-ink underline underline-offset-4">
            Check the order
          </Link>
        </p>
      ) : payment?.kind === "pending" ? (
        <p className="mt-2 text-sm text-ink-2" data-testid="failure-payment">
          A payment may still be pending.{" "}
          <Link href={payment.to === "approvals" ? "/approvals" : "/orders"} className="font-semibold text-ink underline underline-offset-4">
            {payment.to === "approvals" ? "Check approvals" : "Check orders"}
          </Link>
        </p>
      ) : null}
    </section>
  );
}

/** " at <absolute time> (in N min)" for an expiry, or nothing when unknown. */
function ExpiresAt({ at, left }: { at: string | null; left: string | null }) {
  if (!at) return null;
  return (
    <>
      {" "}
      at <span className="num text-ink">{formatWhen(at)}</span>
      {left && left !== "Expired" ? ` (${left})` : ""}
    </>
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

type CloseOp = ReturnType<typeof useOwnerOp>;

/**
 * Close the vault task. The op lives in the console (not here) so its outcome stays on screen
 * after the chain read reports the task closed and the button itself is gone.
 */
function CloseTask({
  op,
  run,
  kind,
  gate,
  summaryBelow = false,
}: {
  op: CloseOp;
  run: () => void;
  kind: ChainTaskCard;
  gate: { ready: boolean; note: string | null };
  summaryBelow?: boolean;
}) {
  const st = op.state.state;
  // One click: disabled while signing/relaying, and once it is on chain (until the read catches up).
  const done = st === "mined-not-indexed" || st === "indexed";
  return (
    <div data-testid="close-task">
      {kind === "close-succeeded" ? (
        <>
          <p className="text-sm text-ink">Reclaim the unspent budget</p>
          <p className="mt-0.5 text-xs text-ink-2">Closing the task on chain ends its session key and frees what it did not commit.</p>
        </>
      ) : kind === "close-ended" ? (
        <>
          <p className="text-sm text-ink">Its vault task is still open on chain. Close it to reclaim the unspent budget.</p>
          <p className="mt-0.5 text-xs text-ink-2">Closing the task on chain ends its session key and frees what it did not commit.</p>
        </>
      ) : null}
      {kind ? (
        <>
          <Button variant="secondary" className="mt-3" busy={op.busy} disabled={done || !gate.ready} onClick={run}>
            Close task
          </Button>
          {!gate.ready && gate.note ? (
            <p className="mt-1.5 text-xs text-ink-2" data-testid="close-vault-gate">
              {gate.note}
            </p>
          ) : null}
        </>
      ) : null}
      <OpStatus state={op.state} success="Task closed. Its unspent budget is free again." onRetry={run} summaryBelow={summaryBelow} />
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
  const owner = useSessionOwner();
  const signing = useSyncExternalStore(signedTasks.subscribe, () => signedTasks.get(owner, id), () => null);
  const mode = t ? consoleMode(t, now, { signing: signing?.kind ?? null, chainTaskIndexed: !!chain.data }) : null;
  // While starting from this tab's own attempts, watch each relayed tx: the relayer's terminal
  // failed / dropped for one of them is recorded (not-started only when none may still land).
  const watched = mode === "starting" && !chain.data && signing?.kind === "in-flight" ? signing.txIds : [];
  const txs = useQueries({
    queries: watched.map((txId) => ({
      queryKey: ["create-tx", txId],
      queryFn: ({ signal }: { signal: AbortSignal }) => apiFetch<{ status?: string }>(`/api/v1/txs/${encodeURIComponent(txId)}`, { signal }),
      refetchInterval: 3000,
      retry: false,
    })),
  });
  const failedTx = watched.find((txId, i) => txs[i]?.data?.status === "failed" || txs[i]?.data?.status === "dropped") ?? null;
  useEffect(() => {
    if (failedTx) signedTasks.relayerFailed(owner, id, failedTx);
  }, [failedTx, owner, id]);
  // Stream only for a run that exists (or is starting); never for a draft or an unconfirmed task.
  const live = mode === "live" || mode === "starting";
  const steps = useTaskSteps(id, live, mode === "live" || mode === "starting" || mode === "terminal");
  const rate = useDemoRate();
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

  // Close task: one op for the console, refreshing the chain task, the lists and this task.
  const closeOp = useOwnerOp(useMemo(() => [chainTaskKey(t?.taskId ?? "none"), AGENT_TASKS_KEY, agentTaskKey(id)] as const, [t?.taskId, id]));
  const card = t && status ? chainTaskCard(t, status, chain.data, items) : null;
  // Keep the card (and its outcome strip) after the read reports the task closed.
  const [lastCard, setLastCard] = useState<ChainTaskCard>(null);
  if (card && card !== lastCard) setLastCard(card);
  const shownCard = card ?? (closeOp.state.state !== "idle" ? lastCard : null);
  // A page opened directly may not have read the vault yet: Close waits for it.
  const gate = vaultGate(useVault());

  // Following the live tail when the run is booked → bring the result card into view.
  const resultRef = useRef<HTMLDivElement>(null);
  const followingTail = useRef(false);
  useEffect(() => {
    const onScroll = () => {
      const d = document.documentElement;
      followingTail.current = window.scrollY + window.innerHeight >= d.scrollHeight - 320;
    };
    onScroll();
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => window.removeEventListener("scroll", onScroll);
  }, []);
  const prevStatus = useRef(status);
  useEffect(() => {
    const prev = prevStatus.current;
    prevStatus.current = status;
    if (!status || !revealResult({ prev, status, followingTail: followingTail.current })) return;
    const reduce = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    resultRef.current?.scrollIntoView({ block: "start", behavior: reduce ? "auto" : "smooth" });
  }, [status]);

  if (task.isPending) return <ConsoleSkeleton />;
  if (task.isError || !t || !status) return <ListError error={task.error} onRetry={() => task.refetch()} />;

  const terminal = isTerminal(status);
  const c = chain.data;
  const left = countdown(t.expiresAt, now);
  const chainOpen = c?.status === "open";
  const budgetBase = c?.budget ?? null;
  const runClose = () => {
    const subject: SummaryLine[] = [{ label: "Task", value: t.prompt || "Untitled task", kind: "text" }];
    if (budgetBase) {
      const usd = rate ? baseToUsd(budgetBase, rate) : null;
      subject.push({ label: "Budget", value: `${formatToken(budgetBase)}${usd ? ` ($${usd})` : ""}`, kind: "amount" });
    }
    void closeOp.run({
      op: "closeTask",
      params: { taskId: t.taskId },
      confirm: {
        path: `/api/v1/tasks/${encodeURIComponent(t.taskId!)}`,
        predicate: (b) => !!b && typeof b === "object" && (b as { status?: unknown }).status !== "open",
      },
      subject: { lines: subject },
    });
  };
  const paid = items.find((i): i is PaymentItem => i.type === "payment" && i.look === "paid");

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

      {shownCard === "orphan" ? (
        <section className="mb-8 rounded-md border-2 border-pending bg-pending-soft p-5" data-testid="chain-task-open" aria-labelledby="chain-task-open-title">
          <p id="chain-task-open-title" className="text-lg font-semibold text-ink">
            This task exists on chain. Close it to reclaim its budget.
          </p>
          <p className="mt-1 text-sm text-ink-2">It was created on chain after it ended here, so no agent will run it and its budget stays reserved until you close it.</p>
          <div className="mt-4">
            <CloseTask op={closeOp} run={runClose} kind={card} gate={gate} />
          </div>
        </section>
      ) : null}

      {mode === "starting" && !c ? (
        <div className="mb-8 rounded-md border border-rule bg-sheet p-5" data-testid="task-starting-box" aria-live="polite">
          {signing?.kind === "in-flight" && signing.ambiguous ? (
            <>
              <p className="flex items-center gap-2 font-medium text-ink">
                <Tick /> Your signature may have been sent.
              </p>
              <p className="mt-1 text-sm text-ink-2">
                This page updates when the transaction is indexed; otherwise the task expires
                <ExpiresAt at={t.expiresAt} left={left} />.
              </p>
            </>
          ) : (
            <>
              <p className="flex items-center gap-2 font-medium text-ink">
                <Tick /> Starting… your signature was sent; waiting for the chain.
              </p>
              <p className="mt-1 text-sm text-ink-2">The console fills in as soon as the vault task is indexed.</p>
            </>
          )}
        </div>
      ) : null}

      {mode === "not-started" ? (
        <div className="mb-8 rounded-md border border-dashed border-rule-strong bg-sheet p-5" data-testid="task-not-started">
          <p className="font-medium text-ink">The transaction sent from this browser did not go through.</p>
          <p className="mt-1 text-sm text-ink-2">If you did not sign elsewhere, nothing was created. Start a new task.</p>
          <div className="mt-4">
            <PrimaryLink href="/tasks/new">New task</PrimaryLink>
          </div>
        </div>
      ) : null}

      {mode === "not-signed-here" ? (
        <div className="mb-8 rounded-md border border-dashed border-rule-strong bg-sheet p-5" data-testid="task-not-signed-here">
          <p className="font-medium text-ink">You did not sign this task in this browser.</p>
          <p className="mt-1 text-sm text-ink-2">
            It expires on its own
            <ExpiresAt at={t.expiresAt} left={left} />. Start a new task when you are ready.
          </p>
          <div className="mt-4">
            <PrimaryLink href="/tasks/new">New task</PrimaryLink>
          </div>
        </div>
      ) : null}

      {mode === "unknown" ? (
        <div className="mb-8 rounded-md border border-dashed border-rule-strong bg-sheet p-5" data-testid="task-unknown" aria-live="polite">
          <p className="font-medium text-ink">No signature seen from this browser.</p>
          <p className="mt-1 text-sm text-ink-2">
            If you just signed, this page updates when the transaction is indexed. Otherwise this task expires on its own
            <ExpiresAt at={t.expiresAt} left={left} />.
          </p>
        </div>
      ) : null}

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

      {/* Mobile order: outcome (result / failure / close summary), then the aside, then the
          timeline. Desktop: outcome and timeline in the left column, the aside on the right. */}
      <div className="grid gap-8 lg:grid-cols-[minmax(0,1fr)_20rem] lg:items-start">
        {closeOp.state.state === "signing" && shownCard !== "orphan" || terminal ? (
          <div className="min-w-0 space-y-8 lg:col-start-1 lg:row-start-1">
            {/* The aside is too narrow for a signing summary: the Close card's is shown here. */}
            {closeOp.state.state === "signing" && shownCard !== "orphan" ? (
              <div data-testid="close-summary">
                <SigningSummary summary={closeOp.state.summary} focus />
              </div>
            ) : null}
            {status === "succeeded" ? (
              <div ref={resultRef} className="scroll-mt-6">
                <ResultCard t={t} rate={rate} paidBase={paid?.amountBaseUnits ?? null} />
              </div>
            ) : terminal ? (
              <FailureCard t={t} status={status} payment={failurePayment(ref, t.failure)} />
            ) : null}
          </div>
        ) : null}
        <div className="order-last min-w-0 lg:order-none lg:col-start-1">
          {mode === "unknown" || mode === "not-started" || mode === "not-signed-here" ? null : (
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
              ctx={{
                rate,
                prompt: t.prompt,
                approvals: approvalMap,
                known: seen.map,
                chainTaskId: t.taskId,
                route:
                  t.constraints?.origin && t.constraints.destination
                    ? { origin: t.constraints.origin.toUpperCase(), destination: t.constraints.destination.toUpperCase() }
                    : null,
                ended: terminal,
              }}
            />
          )}
          <ReconnectNotice status={steps.status} />
            </>
          )}
        </div>

        <aside className="space-y-6 lg:sticky lg:top-6 lg:col-start-2 lg:row-span-2 lg:row-start-1">
          {mode === "unknown" || mode === "not-started" || mode === "not-signed-here" ? null : (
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
          {shownCard === "close-ended" || shownCard === "close-succeeded" ? (
            <Card>
              <CloseTask op={closeOp} run={runClose} kind={card} gate={gate} summaryBelow />
            </Card>
          ) : null}
          {c && !chainOpen ? <p className="text-xs text-ink-2">The vault task is {c.status === "revoked" ? "revoked" : "closed"} on chain.</p> : null}
        </aside>
      </div>
    </div>
  );
}
