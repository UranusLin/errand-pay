"use client";

import type { ReactNode } from "react";
import { problemMessage } from "@/lib/api";
import { explorerTx } from "@/lib/chain";
import type { OpSummary } from "@/lib/describeOp";
import type { OwnerOpState } from "@/lib/ownerOp";
import { CopyButton, ExternalLink, StatusPill, Tick, cx, type Tone } from "./ui";

/** Plain-language names for the vault's custom errors. Unknown names are shown as is. */
const ERROR_COPY: Record<string, string> = {
  ThresholdAboveLimit: "The auto-approve threshold can't be above the daily limit.",
  NotOwner: "This wallet is not the vault's owner.",
  NonceUsed: "This signed operation was already used. Try again to sign a fresh one.",
  Expired: "The signature expired before it was relayed. Try again.",
  InvalidSignature: "The signature didn't match the vault owner.",
  ZeroAddress: "The zero address can't be used here.",
  NotAllowedPayee: "That address is not on the vault's payee list.",
  DailyLimitExceeded: "That would exceed today's limit.",
  VaultPaused: "The vault is paused.",
  GasLimitTooHigh: "The operation needs more gas than the demo relayer sponsors.",
  NonceConsumed: "The relayer's transaction was replaced. Nothing changed; try again.",
};

export function revertCopy(errorName?: string, reason?: string): string {
  if (errorName && ERROR_COPY[errorName]) return ERROR_COPY[errorName]!;
  if (reason) return `The contract rejected it: ${reason}`;
  if (errorName) return `The contract rejected it: ${errorName}`;
  return "The transaction failed on chain.";
}

/**
 * What the user is about to sign, built only from the verified calldata: one sentence, then
 * every authorised value in full (addresses complete and checksummed). Untrusted labels are
 * secondary notes after the value. Screen readers get the same content as one plain sentence.
 */
export function SigningSummary({ summary }: { summary: OpSummary }) {
  return (
    <div data-testid="op-summary" className="basis-full rounded-sm border border-control bg-sunk p-3">
      <p className="sr-only" data-testid="op-summary-text">
        {summary.text}
      </p>
      <div aria-hidden>
        <p className="font-medium text-ink">{summary.headline}</p>
        {summary.lines.length ? (
          <dl className="mt-2 grid gap-x-4 gap-y-1.5 text-sm sm:grid-cols-[max-content_minmax(0,1fr)]">
            {summary.lines.map((l, i) => (
              <div key={`${l.label}-${i}`} className="contents">
                <dt className="text-xs text-ink-2 sm:pt-0.5">{l.label}</dt>
                <dd className="min-w-0">
                  <span className={cx("text-ink", l.kind === "address" || l.kind === "amount" || l.kind === "text" ? "num break-all" : "")}>
                    {l.value}
                  </span>
                  {l.note ? <span className="block text-xs text-ink-2">{l.note}</span> : null}
                </dd>
              </div>
            ))}
          </dl>
        ) : null}
        {summary.subject ? (
          <div className="mt-3 border-t border-dashed border-rule-strong pt-2" data-testid="op-summary-subject">
            <p className="label">{summary.subject.heading}</p>
            <dl className="mt-1.5 grid gap-x-4 gap-y-1.5 text-sm text-ink-2 sm:grid-cols-[max-content_minmax(0,1fr)]">
              {summary.subject.lines.map((l, i) => (
                <div key={`${l.label}-${i}`} className="contents">
                  <dt className="text-xs sm:pt-0.5">{l.label}</dt>
                  <dd className="min-w-0">
                    <span className={cx(l.kind === "time" ? "" : "num break-all")}>{l.value}</span>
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
}

/**
 * The inline status strip under the control that started an owner operation. Success copy is
 * shown only at `indexed`; `mined` and `mined-not-indexed` are explicit.
 */
export function OpStatus({ state, success, className, onRetry }: Props) {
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
      text = "Check your wallet. Compare it with what you are signing:";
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
      if (state.detail) {
        text = (
          <>
            {text} <span className="text-xs text-ink-2">({state.detail})</span>
          </>
        );
      }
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
      {state.state === "signing" ? <SigningSummary summary={state.summary} /> : null}
      {hash ? (
        <ExternalLink href={explorerTx(hash)} className="num text-xs text-ink-2">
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
