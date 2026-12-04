"use client";

import { useEffect, useRef, type ReactNode } from "react";
import { problemMessage } from "@/lib/api";
import { explorerTx } from "@/lib/chain";
import { breaksAnywhere, type OpSummary } from "@/lib/describeOp";
import type { OwnerOpState } from "@/lib/ownerOp";
import { revertCopy } from "@/lib/revertCopy";
import { CopyButton, ExternalLink, StatusPill, Tick, cx, type Tone } from "./ui";

/** The label → value list of a summary (values in full; untrusted labels as notes after them). */
function SummaryLines({ lines }: { lines: OpSummary["lines"] }) {
  return (
    <dl className="mt-2 grid gap-x-4 gap-y-1.5 text-sm sm:grid-cols-[max-content_minmax(0,1fr)]">
      {lines.map((l, i) => (
        <div key={`${l.label}-${i}`} className="contents">
          <dt className="text-xs text-ink-2 sm:pt-0.5">{l.label}</dt>
          <dd className="min-w-0">
            <span className={cx("text-ink", l.kind === "address" || l.kind === "amount" || l.kind === "text" ? "num" : "", breaksAnywhere(l) ? "break-all" : "break-words")}>
              {l.value}
            </span>
            {l.note ? <span className="block text-xs text-ink-2">{l.note}</span> : null}
          </dd>
        </div>
      ))}
    </dl>
  );
}

/**
 * What the user is about to sign, built only from the verified calldata: one sentence, then
 * every authorised value in full (addresses complete and checksummed). Technical lines sit under
 * a collapsed "Details" (still in the DOM and in the plain-text version). Untrusted labels are
 * secondary notes after the value. This visible summary is the only copy: screen readers read
 * it as rendered (no separate sr-only text). `focus` scrolls it into view and moves focus to its
 * heading, a real heading element, when it appears.
 */
export function SigningSummary({ summary, focus = false }: { summary: OpSummary; focus?: boolean }) {
  const headingRef = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    if (!focus) return;
    const el = headingRef.current;
    if (!el) return;
    const reduce = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    el.scrollIntoView({ block: "center", behavior: reduce ? "auto" : "smooth" });
    el.focus({ preventScroll: true });
  }, [focus]);
  const main = summary.lines.filter((l) => !l.detail);
  const details = summary.lines.filter((l) => l.detail);
  return (
    <div data-testid="op-summary" className="basis-full rounded-sm border border-control bg-sunk p-3">
      <div>
        <h3 ref={headingRef} tabIndex={-1} className="font-medium text-ink" data-testid="op-summary-heading">
          {summary.headline}
        </h3>
        {main.length ? <SummaryLines lines={main} /> : null}
        {details.length ? (
          <details className="mt-2" data-testid="op-summary-details">
            <summary className="cursor-pointer text-xs font-semibold text-ink-2 hover:text-ink">Details: session key, hot allowance, IDs, UTC expiry</summary>
            <SummaryLines lines={details} />
          </details>
        ) : null}
        {summary.subject ? (
          <div className="mt-3 border-t border-dashed border-rule-strong pt-2" data-testid="op-summary-subject">
            <p className="label">{summary.subject.heading}</p>
            <dl className="mt-1.5 grid gap-x-4 gap-y-1.5 text-sm text-ink-2 sm:grid-cols-[max-content_minmax(0,1fr)]">
              {summary.subject.lines.map((l, i) => (
                <div key={`${l.label}-${i}`} className="contents">
                  <dt className="text-xs sm:pt-0.5">{l.label}</dt>
                  <dd className="min-w-0">
                    <span className={cx(l.kind === "time" || l.kind === "sentence" ? "" : "num", breaksAnywhere(l) ? "break-all" : "break-words")}>{l.value}</span>
                    {l.note ? <span className="block text-xs">{l.note}</span> : null}
                  </dd>
                </div>
              ))}
            </dl>
          </div>
        ) : null}
        <p className="mt-2 text-xs text-ink-2">{summary.footer}</p>
      </div>
    </div>
  );
}

interface Props {
  state: OwnerOpState;
  /** What success means for this control, e.g. "Rules saved." */
  success: string;
  className?: string;
  onRetry?: () => void;
  /** Scroll the signing summary into view and focus its heading (long summaries, e.g. createTask). */
  focusSummary?: boolean;
  /** The caller renders the signing summary elsewhere (a narrow column): say where it is. */
  summaryBelow?: boolean;
}

/**
 * The inline status strip under the control that started an owner operation. Success copy is
 * shown only at `indexed`; `mined` and `mined-not-indexed` are explicit.
 */
export function OpStatus({ state, success, className, onRetry, focusSummary = false, summaryBelow = false }: Props) {
  if (state.state === "idle") return <div aria-live="polite" className={cx("min-h-0", className)} />;
  let tone: Tone = "pending";
  let pill = "";
  let text: ReactNode = null;
  switch (state.state) {
    case "preparing":
      pill = "Preparing";
      text = "Building the operation for you to sign…";
      break;
    case "signing":
      pill = "Sign in wallet";
      text = summaryBelow ? "Check your wallet. Compare it with the signing summary above the timeline." : "Check your wallet. Compare it with what you are signing:";
      break;
    case "relaying":
      pill = "Relaying";
      text = "The relayer is sending the transaction…";
      break;
    case "mined":
      tone = "mined";
      pill = "On chain";
      text = "Confirmed on chain. Updating the dashboard…";
      break;
    case "mined-not-indexed":
      tone = "mined";
      pill = "On chain";
      text = "Confirmed on chain. Waiting for the indexer…";
      break;
    case "indexed":
      tone = "ok";
      pill = "Done";
      text = success;
      break;
    case "failed":
      tone = "fail";
      pill = state.dropped ? "Dropped" : "Failed";
      text = state.dropped
        ? "The transaction was dropped before it was mined. Nothing changed. Try again."
        : revertCopy(state.errorName, state.reason);
      break;
    case "rejected":
      tone = "neutral";
      pill = "Cancelled";
      text = "You declined the signature. Nothing was sent.";
      break;
    case "error":
      tone = "fail";
      pill = state.problem?.status === 429 ? "Rate limited" : "Error";
      text = state.problem ? problemMessage(state.problem) : state.message;
      break;
  }
  const hash = "txHash" in state ? state.txHash : null;
  const requestId = state.state === "error" ? state.problem?.requestId : state.state === "failed" ? state.requestId : undefined;
  const busy = state.state === "preparing" || state.state === "signing" || state.state === "relaying" || state.state === "mined";
  const canRetry = onRetry && (state.state === "failed" || state.state === "rejected" || state.state === "error");
  return (
    <div
      aria-live="polite"
      data-op-state={state.state}
      className={cx("mt-3 flex flex-wrap items-center gap-x-3 gap-y-1.5 text-sm rise", className)}
    >
      <StatusPill tone={tone}>
        {pill}
        {busy ? <Tick /> : null}
      </StatusPill>
      <span className={cx(tone === "fail" ? "text-fail" : "text-ink-2")}>{text}</span>
      {state.state === "signing" && !summaryBelow ? <SigningSummary summary={state.summary} focus={focusSummary} /> : null}
      {state.state === "error" && state.detail ? (
        // What the verification found, for the curious: never in the main error line.
        <details className="basis-full text-xs text-ink-2" data-testid="op-technical-details">
          <summary className="cursor-pointer font-semibold hover:text-ink">Technical details</summary>
          <p className="mt-1 break-words">{state.detail}</p>
        </details>
      ) : null}
      {hash ? (
        <ExternalLink href={explorerTx(hash)} className="num text-xs text-ink-2" title={hash}>
          {`${hash.slice(0, 10)}…`}
        </ExternalLink>
      ) : null}
      {requestId ? (
        <span className="inline-flex items-center gap-1.5 text-xs text-ink-2">
          Request <span className="num">{requestId}</span>
          <CopyButton value={requestId} />
        </span>
      ) : null}
      {canRetry ? (
        <button type="button" onClick={onRetry} className="text-xs font-semibold text-ink underline underline-offset-4">
          Try again
        </button>
      ) : null}
    </div>
  );
}
