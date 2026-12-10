"use client";

import Link from "next/link";
import { useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore, type ReactNode } from "react";
import { formatDual, formatToken, formatUnits } from "@/lib/amount";
import { explorerTx } from "@/lib/chain";
import { blockedCopy } from "@/lib/revertCopy";
import { offerTimes, offersDate, stepErrorCopy, toolErrorCopy, type PaymentItem, type StatusLine, type TimelineItem, type ToolItem } from "@/lib/timeline";
import { merchantStatusLabel } from "@/lib/orders";
import { lookupCopy } from "@/lib/copy";
import { approvalMatchesPayment, type Approval } from "@/lib/approvals";
import { approvalTxs, paidTxLinks } from "@/lib/approvalTxs";
import { ApprovalDecision } from "./ApprovalDecision";
import { ExternalLink, StatusPill, Tick, cx } from "../ui";

/* ------------------------------------------------------------------ helpers */

export function dual(usd: string, base: string, rate: string | null): string {
  if (!usd && !base) return "";
  if (rate && usd && base) return formatDual(usd, base, rate);
  if (usd && base) return `$${usd} → ${formatUnits(base)} tUSD8`;
  return base ? formatToken(base) : `$${usd}`;
}

type Route = { origin: string; destination: string } | null;

/** A fixed locale and time zone for clock times (server-rendered pages); default: the device's. */
export type Clock = { locale: string; timeZone: string } | null;

function clockTime(iso: string, clock: Clock): string {
  const opts: Intl.DateTimeFormatOptions = { hour: "2-digit", minute: "2-digit" };
  return clock
    ? new Date(iso).toLocaleTimeString(clock.locale, { ...opts, timeZone: clock.timeZone, timeZoneName: "short" })
    : new Date(iso).toLocaleTimeString(undefined, opts);
}

/** The timeline's left rail: seq number in mono, hairline down the page. */
function Rail({ seq, children, tone = "quiet", className, id }: { seq: number; children: ReactNode; tone?: "quiet" | "loud"; className?: string; id?: string }) {
  return (
    <li id={id} className={cx("relative grid grid-cols-[2.25rem_minmax(0,1fr)] gap-x-3 sm:grid-cols-[2.75rem_minmax(0,1fr)]", className)} data-seq={seq}>
      <span aria-hidden className={cx("num pt-0.5 text-right text-[0.6875rem] text-ink-3", tone === "loud" && "font-medium text-ink-2")}>
        {String(seq).padStart(2, "0")}
      </span>
      <div className="min-w-0 border-l border-rule pb-4 pl-4">{children}</div>
    </li>
  );
}

/* ------------------------------------------------------------------ items */

const LINE_TONE: Record<StatusLine["tone"], string> = {
  neutral: "text-ink-2",
  pending: "text-pending font-medium",
  ok: "text-leash font-medium",
  fail: "text-fail font-medium",
  notice: "text-ink font-medium",
};

function StatusGroup({ lines }: { lines: StatusLine[] }) {
  const [open, setOpen] = useState(false);
  const many = lines.length > 4;
  const shown = many && !open ? [lines[0]!, ...lines.slice(-2)] : lines;
  return (
    <Rail seq={lines[0]!.seq}>
      <ul className="space-y-0.5" data-testid="status-group">
        {shown.map((l, i) => (
          <li key={l.seq} className={cx("flex items-baseline gap-2 text-xs", LINE_TONE[l.tone])}>
            <span aria-hidden className="inline-block size-1 shrink-0 translate-y-[-2px] rounded-full bg-current opacity-60" />
            {l.text}
            {many && !open && i === 0 ? (
              <button type="button" onClick={() => setOpen(true)} className="ml-1 text-ink-2 underline underline-offset-2 hover:text-ink">
                {lines.length - 3} more
              </button>
            ) : null}
          </li>
        ))}
      </ul>
    </Rail>
  );
}

function Thought({ seq, text }: { seq: number; text: string }) {
  const [open, setOpen] = useState(false);
  const long = text.length > 280;
  return (
    <Rail seq={seq}>
      <p className={cx("max-w-prose text-sm leading-relaxed text-ink-2 italic", long && !open && "line-clamp-3")} data-testid="thought">
        {text}
      </p>
      {long ? (
        <button type="button" onClick={() => setOpen((o) => !o)} className="mt-1 text-xs font-medium text-ink-2 underline underline-offset-2 hover:text-ink">
          {open ? "Show less" : "Show more"}
        </button>
      ) : null}
    </Rail>
  );
}

const TOOL_TITLE: Record<string, (m: string) => string> = {
  search_flights: (m) => (m ? `Searched ${m}` : "Searched flights"),
  get_quote: (m) => (m ? `Quote from ${m}` : "Asked for a quote"),
  check_budget: () => "Checked the budget",
  order_status: () => "Checked the order",
  pay: () => "Tried to pay",
};

function ToolCard({ t, rate, route, clock }: { t: ToolItem; rate: string | null; route: Route; clock: Clock }) {
  const merchant = (t.view.tool === "search_flights" || t.view.tool === "get_quote" ? t.view.merchant : "") || t.merchantArg;
  const title = lookupCopy(TOOL_TITLE, t.name, () => "Used a tool")(merchant);
  return (
    <Rail seq={t.seq}>
      <div className={cx("rounded-sm border bg-sheet", t.ok ? "border-rule" : "border-fail/40")} data-testid={`tool-${t.name}`}>
        <div className="flex flex-wrap items-center justify-between gap-2 px-3 py-2">
          <p className="text-sm font-medium text-ink">{title}</p>
          {t.pending ? (
            <StatusPill tone="pending">
              Working <Tick />
            </StatusPill>
          ) : !t.ok ? (
            <StatusPill tone="fail">Refused</StatusPill>
          ) : null}
        </div>
        {!t.ok && !t.pending ? <p className="border-t border-rule px-3 py-2 text-sm text-ink">{toolErrorCopy(t.code)}</p> : null}
        {t.ok && !t.pending ? <ToolBody t={t} rate={rate} route={route} clock={clock} /> : null}
      </div>
    </Rail>
  );
}

function ToolBody({ t, rate, route, clock }: { t: ToolItem; rate: string | null; route: Route; clock: Clock }) {
  const v = t.view;
  switch (v.tool) {
    case "search_flights":
      if (v.offers.length === 0) return <p className="border-t border-rule px-3 py-2 text-sm text-ink-2">No offers matched your trip.</p>;
      const day = offersDate(v.offers);
      return (
        <div className="border-t border-rule">
          <table className="w-full text-sm">
            <caption className="px-2 pt-1.5 text-left text-xs text-ink-2 sm:px-3" data-testid="offers-caption">
              <span className="sr-only">Offers from {v.merchant}. </span>
              {day ? (
                <>
                  Departing <span className="num">{day}</span> · times are local to each airport
                </>
              ) : (
                "Times are local to each airport"
              )}
            </caption>
            <thead>
              <tr className="text-left">
                <th scope="col" className="label px-2 py-1.5 font-medium sm:px-3">Flight</th>
                <th scope="col" className="label hidden px-3 py-1.5 font-medium sm:table-cell">Local times</th>
                <th scope="col" className="label hidden px-3 py-1.5 font-medium sm:table-cell">Stops</th>
                <th scope="col" className="label px-2 py-1.5 text-right font-medium sm:px-3">Price</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-rule border-t border-rule">
              {v.offers.map((o) => {
                const times = offerTimes(o, route);
                const stops = o.stops === 0 ? "Nonstop" : `${o.stops} stop${o.stops > 1 ? "s" : ""}`;
                return (
                  <tr key={o.offerId}>
                    <td className="px-2 py-1.5 sm:px-3">
                      <span className="num block whitespace-nowrap text-ink">{o.flightNumber || o.offerId}</span>
                      <span className="num block text-xs text-ink-2 sm:hidden">
                        {times} · {stops}
                      </span>
                    </td>
                    <td className="num hidden px-3 py-1.5 whitespace-nowrap text-ink-2 sm:table-cell">{times}</td>
                    <td className="hidden px-3 py-1.5 text-ink-2 sm:table-cell">{stops}</td>
                    <td className="num px-2 py-1.5 text-right text-ink sm:px-3">
                      <span className="block whitespace-nowrap">${o.priceUsd}</span>
                      <span className="block text-xs whitespace-nowrap text-ink-2">{o.amountBaseUnits ? formatToken(o.amountBaseUnits) : ""}</span>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
          {v.more ? <p className="px-3 py-1.5 text-xs text-ink-2">and {v.more} more</p> : null}
        </div>
      );
    case "get_quote":
      return (
        <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 border-t border-rule px-3 py-2 text-sm">
          <span className="num text-ink">{dual(v.priceUsd, v.amount, rate)}</span>
          <span className="text-xs text-ink-2">
            {v.expiresAt ? `valid until ${clockTime(v.expiresAt, clock)}` : ""}
            {v.needsApproval ? " · above your auto-approve limit: needs your approval" : ""}
          </span>
        </div>
      );
    case "check_budget":
      return (
        <p className="num border-t border-rule px-3 py-2 text-sm text-ink-2">
          {v.remaining ? `${formatToken(v.remaining)} left` : ""}
          {v.committed ? ` · ${formatToken(v.committed)} committed` : ""}
          {v.budget ? ` · of ${formatToken(v.budget)}` : ""}
        </p>
      );
    case "order_status":
      return (
        <p className="flex flex-wrap items-center gap-x-3 gap-y-1 border-t border-rule px-3 py-2 text-sm">
          <span className="text-ink">{merchantStatusLabel(v.status)}</span>
          {v.bookingReference ? (
            <span className="num font-medium text-ink">
              Ref {v.bookingReference}
            </span>
          ) : null}
          {v.rebooked ? <span className="text-xs text-ink-2">rebooked on the identical flight</span> : null}
        </p>
      );
    default:
      return null;
  }
}

/* ------------------------------------------------------------------ payments */

function MerchantLine({ p }: { p: PaymentItem }) {
  return (
    <p className="mt-1 text-sm text-ink-2">
      <span className="font-medium text-ink">{p.merchant || "Merchant"}</span>
      {p.merchantAddress ? (
        <>
          {" "}
          <span className="num text-xs break-all">{p.merchantAddress}</span>
        </>
      ) : null}
    </p>
  );
}

function TxLink({ hash, label = "Transaction" }: { hash: string | null; label?: string }) {
  const href = hash ? explorerTx(hash) : null;
  if (!href || !hash) return null;
  return (
    <ExternalLink href={href} className="num text-xs text-ink-2" title={hash}>
      {label} {hash.slice(0, 10)}…
    </ExternalLink>
  );
}

/** On the approval path the owner's approve tx moved the money; the step's tx is the request. */
function PaidTxLinks({ p, chainTaskId }: { p: PaymentItem; chainTaskId: string | null }) {
  const approveTx = useSyncExternalStore(
    approvalTxs.subscribe,
    () => (chainTaskId && p.approvalId ? approvalTxs.get(chainTaskId, p.approvalId) : null),
    () => null,
  );
  return (
    <>
      {paidTxLinks(p, approveTx).map((l) => (
        <TxLink key={l.label} hash={l.hash} label={l.label} />
      ))}
    </>
  );
}

function PaymentRow({
  p,
  approval,
  stillPending,
  rate,
  prompt,
  chainTaskId,
  ended = false,
  orderLinks = true,
}: {
  ended?: boolean;
  orderLinks?: boolean;
  p: PaymentItem;
  approval: Approval | undefined;
  stillPending: boolean | undefined;
  rate: string | null;
  prompt: string;
  chainTaskId: string | null;
}) {
  const base = "rounded-md border px-4 py-3";
  switch (p.look) {
    case "blocked":
      // The guardrail moment: calm, unmistakable, not an error.
      return (
        <Rail seq={p.updatedSeq} tone="loud">
          <div data-testid="payment-blocked" data-look="blocked" className="relative overflow-hidden rounded-md border border-ink bg-sheet">
            <span aria-hidden className="hatch absolute inset-y-0 left-0 w-3 border-r border-ink" />
            <div className="py-3 pr-4 pl-7">
              <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                <p className="font-display text-2xl leading-tight text-ink">Blocked by your vault</p>
                {p.errorName ? <span className="num rounded-sm bg-sunk px-1.5 py-0.5 text-xs text-ink ring-1 ring-control ring-inset">{p.errorName}</span> : null}
              </div>
              <p className="mt-1 text-sm text-ink">{blockedCopy(p.errorName)}</p>
              <MerchantLine p={p} />
              {p.display ? <p className="num mt-1 text-sm text-ink-2">{p.display}</p> : null}
              <p className="mt-2 text-sm font-semibold text-ink">No money moved.</p>
              <div className="mt-1 flex flex-wrap gap-x-4">
                <TxLink hash={p.txHash} label="Reverted transaction" />
              </div>
            </div>
          </div>
        </Rail>
      );
    case "needs-approval":
      return (
        <Rail seq={p.updatedSeq} tone="loud" id={p.key} className="scroll-mt-24">
          <div data-testid="payment-needs-approval" data-look="needs-approval" className={cx(base, "border-pending bg-pending-soft")}>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <p className="text-lg font-semibold text-ink">Needs your approval</p>
              {p.approvalId ? <span className="num text-xs text-ink-2">request #{p.approvalId}</span> : null}
            </div>
            <p className="mt-0.5 text-sm text-ink">
              The price is above your auto-approve limit. Reserved until you decide (counted as committed); nothing reaches the merchant before you approve.
            </p>
            <MerchantLine p={p} />
            {p.display ? <p className="num mt-1 text-base font-medium text-ink">{p.display}</p> : null}
            <div className="mt-3">
              {ended ? (
                <p className="text-sm text-ink" data-testid="approval-ended">
                  This run has ended.{" "}
                  <Link href="/approvals" className="font-semibold underline underline-offset-4">
                    Decide this request on the Approvals page.
                  </Link>
                </p>
              ) : approval && !chainTaskId ? (
                <p className="text-sm text-ink-2" data-testid="approval-checking">
                  Checking this approval…
                </p>
              ) : approval && !approvalMatchesPayment(approval, { chainTaskId, merchantAddress: p.merchantAddress, display: p.display, amountBaseUnits: p.amountBaseUnits }) ? (
                <p className="text-sm text-ink" data-testid="approval-mismatch">
                  This approval does not match this task.{" "}
                  <Link href="/approvals" className="font-semibold underline underline-offset-4">
                    Review it on the Approvals page.
                  </Link>
                </p>
              ) : approval ? (
                <ApprovalDecision approval={approval} stillPending={stillPending} merchantName={p.merchant} rate={rate} prompt={prompt} />
              ) : (
                <p className="flex items-center gap-2 text-sm text-ink-2" data-testid="approval-preparing">
                  <Tick /> Preparing your approval request…
                </p>
              )}
            </div>
          </div>
        </Rail>
      );
    case "paid":
      return (
        <Rail seq={p.updatedSeq} tone="loud">
          <div data-testid="payment-paid" data-look="paid" className={cx(base, "border-leash/50 bg-leash-soft")}>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <p className="font-semibold text-ink">
                Paid {p.merchant ? `${p.merchant}` : "the merchant"} into escrow
              </p>
              <StatusPill tone="ok">Paid</StatusPill>
            </div>
            {p.display ? <p className="num mt-1 text-sm text-ink">{p.display}</p> : null}
            <p className="mt-1 text-xs text-ink-2">
              {p.history.includes("needs_approval") ? "You approved it. " : ""}The escrow holds it until the booking is confirmed.
            </p>
            <div className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-1 text-xs">
              {p.orderKey && orderLinks ? (
                <Link href={`/orders#order-${p.orderKey}`} className="font-medium text-ink underline underline-offset-4">
                  View the order
                </Link>
              ) : null}
              <PaidTxLinks p={p} chainTaskId={chainTaskId} />
            </div>
          </div>
        </Rail>
      );
    case "submitting":
    case "submitted":
    case "checking":
    case "pending":
      return (
        <Rail seq={p.updatedSeq}>
          <div data-testid="payment-pending" data-look={p.look} className={cx(base, "border-rule bg-sheet")}>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <p className="font-medium text-ink">
                Paying {p.merchant || "the merchant"}
                {p.display ? <span className="num ml-2 text-sm font-normal text-ink-2">{p.display}</span> : null}
              </p>
              <StatusPill tone="pending">
                {p.look === "submitting" ? "Preparing payment" : p.look === "checking" ? "Checking the payment" : "Confirming on chain"}
                <Tick />
              </StatusPill>
            </div>
            {p.relayTxId ? (
              <p className="mt-1 text-xs text-ink-2">
                Relay tx <span className="num">{p.relayTxId}</span>
              </p>
            ) : null}
          </div>
        </Rail>
      );
    case "rejected":
      return (
        <Rail seq={p.updatedSeq}>
          <div data-testid="payment-rejected" data-look="rejected" className={cx(base, "border-fail/40 bg-fail-soft")}>
            <p className="font-medium text-ink">The payment to {p.merchant || "the merchant"} did not go through</p>
            <p className="mt-0.5 text-sm text-ink">{blockedCopy(p.errorName)} No money moved.</p>
            {p.display ? <p className="num mt-1 text-xs text-ink-2">{p.display}</p> : null}
          </div>
        </Rail>
      );
    case "declined":
      return (
        <Rail seq={p.updatedSeq}>
          <div data-testid="payment-declined" data-look="declined" className={cx(base, "border-rule bg-sunk")}>
            <p className="font-medium text-ink">Not approved: {p.merchant || "the merchant"}</p>
            <p className="mt-0.5 text-sm text-ink-2">Rejected by you, or the request expired. The reserved amount is back in the budget.</p>
          </div>
        </Rail>
      );
    case "not-submitted":
      return (
        <Rail seq={p.updatedSeq}>
          <p className="text-xs text-ink-2" data-look="not-submitted">
            A payment to {p.merchant || "the merchant"} was not sent; nothing left the vault.
          </p>
        </Rail>
      );
  }
}

/* ------------------------------------------------------------------ timeline */

export interface TimelineContext {
  rate: string | null;
  prompt: string;
  /** Indexed pending approvals by id (undefined while loading). */
  approvals: Map<string, Approval> | undefined;
  /** Every approval record listed so far (kept after it leaves the pending list). */
  known?: Map<string, Approval>;
  /** This task's on-chain id: an approval is decided here only if it belongs to it. */
  chainTaskId: string | null;
  /** The task's airports (IATA), for the offers' local times. */
  route?: { origin: string; destination: string } | null;
  /** The run is over: an undecided approval is decided on the Approvals page. */
  ended?: boolean;
  /** Link paid rows to the signed-in Orders page (default true; off for the public replay). */
  orderLinks?: boolean;
  /** Fixed locale and time zone for clock times (default: the device's). */
  clock?: Clock;
}

function Item({ it, ctx }: { it: TimelineItem; ctx: TimelineContext }) {
  switch (it.type) {
    case "status":
      return <StatusGroup lines={it.lines} />;
    case "thought":
      return <Thought seq={it.seq} text={it.text} />;
    case "tool":
      return <ToolCard t={it} rate={ctx.rate} route={ctx.route ?? null} clock={ctx.clock ?? null} />;
    case "payment": {
      const approval = it.approvalId ? (ctx.approvals?.get(it.approvalId) ?? ctx.known?.get(it.approvalId)) : undefined;
      const stillPending = ctx.approvals === undefined || !it.approvalId ? undefined : ctx.approvals.has(it.approvalId);
      return <PaymentRow p={it} approval={approval} stillPending={stillPending} rate={ctx.rate} prompt={ctx.prompt} chainTaskId={ctx.chainTaskId} ended={ctx.ended ?? false} orderLinks={ctx.orderLinks ?? true} />;
    }
    case "error":
      return (
        <Rail seq={it.seq}>
          <div className="rounded-sm border border-fail/40 bg-fail-soft px-3 py-2 text-sm text-ink" data-testid="step-error">
            {stepErrorCopy(it.code)}
          </div>
        </Rail>
      );
  }
}

/**
 * The run as a ledger: one numbered line per stored step. Follows new activity unless the
 * owner scrolled up; then a "New activity" pill brings them back. `follow={false}` turns both
 * off (the public replay must not move the page).
 */
export function StepTimeline({
  items,
  ctx,
  live,
  lastSeq,
  waitingForOwner = false,
  follow = true,
}: {
  items: TimelineItem[];
  ctx: TimelineContext;
  live: boolean;
  lastSeq: number;
  waitingForOwner?: boolean;
  follow?: boolean;
}) {
  const endRef = useRef<HTMLDivElement>(null);
  const following = useRef(true);
  const [unseen, setUnseen] = useState(false);
  const seen = useRef(lastSeq);

  useEffect(() => {
    const onScroll = () => {
      const el = endRef.current;
      if (!el) return;
      const near = el.getBoundingClientRect().top - window.innerHeight < 160;
      following.current = near;
      if (near) setUnseen(false);
    };
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => window.removeEventListener("scroll", onScroll);
  }, []);

  useLayoutEffect(() => {
    if (lastSeq <= seen.current) return;
    const first = seen.current === 0;
    seen.current = lastSeq;
    if (first || !live || !follow) return;
    if (following.current) {
      endRef.current?.scrollIntoView({ block: "end", behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth" });
    } else setUnseen(true);
  }, [lastSeq, live, follow]);

  return (
    <div>
      <ol className="relative" aria-label="What the agent did" data-testid="timeline">
        {items.map((it) => (
          <Item key={it.key} it={it} ctx={ctx} />
        ))}
        {live ? (
          <li className="grid grid-cols-[2.25rem_minmax(0,1fr)] gap-x-3 sm:grid-cols-[2.75rem_minmax(0,1fr)]">
            <span />
            <p className="flex items-center gap-2 border-l border-dashed border-rule-strong pb-1 pl-4 text-xs text-ink-2" aria-live="polite">
              {waitingForOwner ? (
                "Paused until you decide on the purchase above"
              ) : (
                <>
                  <Tick /> Working
                </>
              )}
            </p>
          </li>
        ) : null}
      </ol>
      <div ref={endRef} />
      {unseen ? (
        <button
          type="button"
          onClick={() => {
            endRef.current?.scrollIntoView({ block: "end" });
            setUnseen(false);
          }}
          className="fixed bottom-6 left-1/2 z-20 -translate-x-1/2 rounded-full border border-ink bg-ink px-4 py-2 text-sm font-semibold text-paper shadow-lift"
        >
          New activity ↓
        </button>
      ) : null}
    </div>
  );
}

