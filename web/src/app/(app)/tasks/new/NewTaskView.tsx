"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { AgentOff, PageHeader } from "@/components/agent/bits";
import { IntentForm } from "@/components/agent/IntentForm";
import { TaskComposer } from "@/components/agent/TaskComposer";
import { OpStatus } from "@/components/OpStatus";
import { Button, ErrorPanel, Skeleton } from "@/components/ui";
import {
  confirmAndPrepare,
  draftRate,
  draftToForm,
  fieldErrorsFromProblem,
  merchantsInProblem,
  parseDraftResponse,
  splitDraftNotes,
  toConfirmInput,
  validateForm,
  type Draft,
  type FormErrors,
  type IntentFormValues,
} from "@/lib/agent";
import { AGENT_TASKS_KEY, isAgentUnavailable } from "@/lib/agentQueries";
import { ApiError, apiFetch, problemKind } from "@/lib/api";
import { formatDual, usdToBase } from "@/lib/amount";
import { fundingWarnings } from "@/lib/funding";
import { usePayees, useVault } from "@/lib/queries";
import { newAttemptId, signedTasks, signingTap } from "@/lib/signedTasks";
import { useSessionOwner } from "@/lib/session";
import { useOwnerOp } from "@/lib/useOwnerOp";

const REFRESH = [AGENT_TASKS_KEY] as const;

function today(): string {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

type Phase = { kind: "compose" } | { kind: "drafting"; prompt: string } | { kind: "draft"; id: string; prompt: string; draft: Draft };

export function NewTaskView() {
  const router = useRouter();
  const qc = useQueryClient();
  const vault = useVault();
  const payees = usePayees();
  const owner = useSessionOwner();
  const [phase, setPhase] = useState<Phase>({ kind: "compose" });
  const [draftError, setDraftError] = useState<unknown>(null);
  const [promptError, setPromptError] = useState<string | null>(null);
  const [values, setValues] = useState<IntentFormValues | null>(null);
  const [showAll, setShowAll] = useState(false);
  const op = useOwnerOp(REFRESH);

  const draftRaw = phase.kind === "draft" ? phase.draft : null;
  // The allowlist shown and signed comes from the client's own read of the indexed payees, not
  // from the draft's flag; where they disagree the indexed value wins, with a warning.
  const onChain = payees.data ? new Map(payees.data.map((p) => [p.payee.toLowerCase(), p.allowed])) : null;
  const disagreements = draftRaw && onChain ? draftRaw.merchants.filter((m) => (onChain.get(m.merchant.toLowerCase()) ?? false) !== m.allowlisted) : [];
  const draft = draftRaw && onChain ? { ...draftRaw, merchants: draftRaw.merchants.map((m) => ({ ...m, allowlisted: onChain.get(m.merchant.toLowerCase()) ?? false })) } : draftRaw;
  const rate = draft ? draftRate(draft) : null;
  const notes = splitDraftNotes(draft?.questions ?? [], draft?.warnings ?? []);
  const st = op.state.state;
  const locked = op.busy || st === "indexed" || st === "mined-not-indexed";

  // On chain → the console (it shows "starting…" until the indexer has the vault task).
  // On chain → the console. (The signing record is written synchronously by the run's tap.)
  useEffect(() => {
    if (phase.kind === "draft" && (st === "indexed" || st === "mined-not-indexed")) router.push(`/tasks/${phase.id}`);
  }, [st, phase, router]);

  // A refused merchant, named by address in the problem's field data.
  const notAllowed =
    op.state.state === "error" && op.state.problem && ["agent-merchant-not-allowed", "validation-failed"].includes(problemKind(op.state.problem))
      ? merchantsInProblem(op.state.problem.fields)
      : [];
  const merchantNames = new Map((draftRaw?.merchants ?? []).map((m) => [m.merchant.toLowerCase(), m.name]));
  // A validation-failed confirm maps back onto the form.
  const serverErrors: FormErrors =
    op.state.state === "error" && op.state.problem && problemKind(op.state.problem) === "validation-failed" ? fieldErrorsFromProblem(op.state.problem.fields) : {};

  const submitPrompt = async (prompt: string) => {
    setDraftError(null);
    setPromptError(null);
    setPhase({ kind: "drafting", prompt });
    try {
      const raw = await apiFetch<unknown>("/api/v1/agent/tasks", { method: "POST", json: { prompt } });
      const parsed = parseDraftResponse(raw);
      if (!parsed) throw new Error("The draft could not be read.");
      setValues(draftToForm(parsed.draft));
      setShowAll(false);
      op.reset();
      setPhase({ kind: "draft", id: parsed.id, prompt, draft: parsed.draft });
      void qc.invalidateQueries({ queryKey: AGENT_TASKS_KEY });
    } catch (e) {
      setPhase({ kind: "compose" });
      if (e instanceof ApiError && problemKind(e.problem) === "validation-failed") {
        setPromptError("The server could not use that sentence. Write 1 to 500 characters.");
      } else setDraftError(e);
    }
  };

  const confirm = async () => {
    if (phase.kind !== "draft" || !values || !draft || !rate) return;
    setShowAll(true);
    const errors = validateForm(values, draft.merchants, today(), rate);
    if (Object.keys(errors).length) return;
    const input = toConfirmInput(values);
    if (!onChain) return;
    const names = Object.fromEntries(draft.merchants.map((m) => [m.merchant.toLowerCase(), m.name]));
    const allowlist = Object.fromEntries(input.merchants.map((m) => [m.toLowerCase(), onChain.get(m.toLowerCase()) ?? false]));
    // What this tab knows about this signing attempt is recorded synchronously at every emitted
    // state (sessionStorage), before the runner issues the relay POST: a fast 5xx/429 or a reload
    // can never lose "it may have been sent".
    const record = signingTap(signedTasks, owner, phase.id, newAttemptId());
    await op.run(
      {
      allowlist,
      op: "createTask",
      prepare: confirmAndPrepare(phase.id, input, rate),
      // Replaced by the injected prepare with GET /tasks/{taskId} once the task id is known.
      confirm: { path: "/api/v1/tasks", predicate: () => false },
      // The USD the owner saw, cross-checked by verifyPrepared against the signed tUSD8.
      display: { usdBudget: input.budgetUsd, usdMaxPerPurchase: input.maxPerPurchaseUsd, rate },
      names,
      },
      { onState: record },
    );
  };

  if (vault.isPending) return <Skeleton className="h-64 w-full rounded-md" />;
  if (vault.isError) return <ErrorPanel error={vault.error} onRetry={() => vault.refetch()} />;

  const errorsNow = values && draft ? validateForm(values, draft.merchants, today(), rate) : {};
  const budgetBase = values && rate && !errorsNow.budgetUsd ? usdToBase(values.budgetUsd, rate) : null;
  const budgetDual = values && rate && budgetBase !== null ? formatDual(values.budgetUsd, budgetBase, rate) : null;
  // The vault enforces both at payment time; this only warns before the owner signs.
  const funding = vault.data ? fundingWarnings(vault.data, budgetBase) : {};

  return (
    <div className="max-w-4xl">
      <p className="mb-3 text-sm">
        <Link href="/tasks" className="text-ink-2 underline-offset-4 hover:text-ink hover:underline">
          ← All tasks
        </Link>
      </p>
      <PageHeader title="New task" lede="Say what you need. You set the leash; the vault holds the agent to it on chain." />

      {vault.data === null ? (
        // No draft request without a vault: the agent would draft a task nothing can pay for.
        <div className="rounded-md border border-pending/40 bg-pending-soft px-4 py-3 text-sm" data-testid="vault-required">
          <p className="font-medium text-ink">Create your vault first.</p>
          <p className="mt-1 text-ink-2">
            Tasks spend from your vault, within the limits you set there, so the agent drafts nothing until it exists.{" "}
            <Link href="/vault" className="font-semibold text-ink underline underline-offset-4">
              Set up your vault
            </Link>
          </p>
        </div>
      ) : phase.kind !== "draft" ? (
        <>
          <TaskComposer onSubmit={(p) => void submitPrompt(p)} busy={phase.kind === "drafting"} error={promptError} initial={phase.kind === "drafting" ? phase.prompt : ""} />
          {draftError ? (
            <div className="mt-4" data-testid="draft-error">
              {isAgentUnavailable(draftError) ? (
                <AgentOff what="Drafting needs the server's agent. Your vault, approvals and orders still work." />
              ) : (
                <ErrorPanel error={draftError} />
              )}
            </div>
          ) : null}
        </>
      ) : (
        <div className="space-y-6">
          <div className="rounded-md border border-rule bg-sunk px-4 py-3">
            <p className="label">You asked</p>
            <p className="mt-1 text-ink">{phase.prompt}</p>
            {!locked ? (
              <button type="button" className="mt-2 text-xs font-semibold text-ink-2 underline underline-offset-4 hover:text-ink" onClick={() => setPhase({ kind: "compose" })}>
                Start over
              </button>
            ) : null}
          </div>

          {notes.assumptions.length ? (
            <div className="rounded-md border border-rule bg-sheet px-4 py-3" data-testid="draft-assumptions">
              <p className="text-sm font-medium text-ink">Assumptions the AI made</p>
              <ul className="mt-1.5 list-disc space-y-0.5 pl-5 text-sm text-ink-2">
                {notes.assumptions.map((a) => (
                  <li key={a}>{a}</li>
                ))}
              </ul>
            </div>
          ) : null}
          {notes.questions.length ? (
            <div className="rounded-md border border-pending/40 bg-pending-soft px-4 py-3" data-testid="draft-questions">
              <p className="font-medium text-ink">The AI could not determine:</p>
              <ul className="mt-2 space-y-1">
                {notes.questions.map((q) => (
                  <li key={q} className="flex gap-2 text-sm text-ink">
                    <span aria-hidden className="mt-1 inline-block size-3 shrink-0 rounded-[2px] border border-pending" />
                    {q}
                  </li>
                ))}
              </ul>
              <p className="mt-2 text-xs text-ink-2">Fill these in below before you sign.</p>
            </div>
          ) : null}
          {notes.warnings.length ? (
            <ul className="space-y-1" data-testid="draft-warnings">
              {notes.warnings.map((w) => (
                <li key={w} className="flex gap-2 text-sm text-ink-2">
                  <span aria-hidden className="text-ink-3">
                    Note
                  </span>
                  {w}
                </li>
              ))}
            </ul>
          ) : null}
          {!rate ? (
            <p className="rounded-md border border-pending/40 bg-pending-soft px-4 py-3 text-sm text-ink" data-testid="no-rate">
              The demo rate is unknown (every merchant disagrees with the server), so the USD amounts could not be checked against what you
              would sign. Signing is disabled for this draft.
            </p>
          ) : null}

          <div className="rounded-md border border-rule bg-sheet p-4 sm:p-6">
            {disagreements.length ? (
              <p className="mb-5 rounded-md border border-pending/40 bg-pending-soft px-4 py-3 text-sm text-ink" data-testid="allowlist-disagree">
                Your vault&apos;s payee list differs from what the agent was told for {disagreements.map((m) => m.name).join(", ")}. Showing your
                vault&apos;s list.
              </p>
            ) : null}
            <IntentForm draft={draft!} values={values!} onChange={setValues} rate={rate} serverErrors={serverErrors} showAll={showAll} locked={locked} />
            <div className="mt-6 border-t border-rule pt-5">
              {funding.balance && !locked ? (
                <div className="mb-4 rounded-md border-2 border-pending bg-pending-soft px-4 py-3 text-sm" data-testid="funding-balance">
                  <p className="font-semibold text-ink">Your vault cannot cover this task yet.</p>
                  <p className="mt-1 text-ink">{funding.balance}</p>
                  <p className="mt-1 text-ink-2">
                    You can still sign; the vault refuses any payment it cannot cover.{" "}
                    <Link href="/vault#fund" className="font-semibold text-ink underline underline-offset-4">
                      Fund your vault
                    </Link>
                  </p>
                </div>
              ) : null}
              {funding.daily && !locked ? (
                <p className="mb-4 rounded-md border border-pending/40 bg-pending-soft px-4 py-3 text-sm text-ink" data-testid="funding-daily">
                  {funding.daily}{" "}
                  <Link href="/vault#rules" className="font-semibold underline underline-offset-4">
                    Check your rules
                  </Link>
                </p>
              ) : null}
              <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
                <Button variant="primary" busy={op.busy} onClick={() => void confirm()} disabled={vault.data === null || locked || !rate || !onChain} data-testid="confirm-task" className="min-h-11">
                  Review and sign
                </Button>
                {payees.isPending ? (
                  <p className="text-sm text-ink-2" data-testid="allowlist-checking">
                    Checking your vault&apos;s allowlist…
                  </p>
                ) : payees.isError ? (
                  <p className="text-sm text-fail" data-testid="allowlist-error">
                    Could not read your vault&apos;s allowlist.{" "}
                    <button type="button" className="font-semibold underline underline-offset-4" onClick={() => void payees.refetch()}>
                      Retry
                    </button>
                  </p>
                ) : null}
                <p className="text-sm text-ink-2">
                  {budgetDual ? (
                    <>
                      Authorises up to <span className="num text-ink">{budgetDual}</span>. Your wallet only signs; it sends nothing.
                    </>
                  ) : (
                    "Your wallet only signs; it sends nothing."
                  )}
                </p>
              </div>
              {notAllowed.length ? (
                <p className="mt-2 text-sm text-ink" data-testid="not-allowed-merchants">
                  Not on your vault&apos;s allowlist:{" "}
                  {notAllowed.map((a, i) => (
                    <span key={a}>
                      {i ? ", " : ""}
                      {merchantNames.get(a.toLowerCase()) ?? "merchant"} <span className="num text-xs break-all">{a}</span>
                    </span>
                  ))}
                </p>
              ) : null}
              <OpStatus state={op.state} success="Task created on chain. Opening the console…" onRetry={() => void confirm()} focusSummary />
              {showAll && Object.keys(errorsNow).length ? <p className="mt-2 text-sm text-fail">Fix the highlighted fields first.</p> : null}
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
