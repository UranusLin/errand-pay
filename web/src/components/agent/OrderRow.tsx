"use client";

import { useEffect, useRef, useState } from "react";
import { OpStatus } from "../OpStatus";
import { Button, CopyButton, ExternalLink, StatusPill, cx } from "../ui";
import { ORDERS_KEY, useMerchantOrder, useNow } from "@/lib/agentQueries";
import { amountLine } from "@/lib/approvals";
import { explorerAddress } from "@/lib/chain";
import type { SummaryLine } from "@/lib/describeOp";
import { canConfirmOrDispute, disputeWindowText, escrowTickMs, merchantAwaited, noMerchantRecordNote, orderEscrowLabel, type MerchantView, type Order } from "@/lib/orders";
import { useOwnerOp } from "@/lib/useOwnerOp";

const REFRESH = [ORDERS_KEY] as const;

function useVisible<T extends Element>() {
  const ref = useRef<T>(null);
  const [visible, setVisible] = useState(false);
  useEffect(() => {
    const el = ref.current;
    if (!el || visible) return;
    if (typeof IntersectionObserver === "undefined") {
      const t = setTimeout(() => setVisible(true), 0);
      return () => clearTimeout(t);
    }
    const io = new IntersectionObserver((es) => {
      if (es.some((e) => e.isIntersecting)) setVisible(true);
    });
    io.observe(el);
    return () => io.disconnect();
  }, [visible]);
  return { ref, visible };
}

function MerchantStatus({ v, order, nowS }: { v: MerchantView | undefined; order: Order; nowS: number }) {
  const awaited = merchantAwaited(v, order, nowS);
  if (!v) return <span className="text-sm text-ink-2">{awaited ? "Waiting for the merchant…" : "Checking with the merchant…"}</span>;
  switch (v.kind) {
    case "missing": {
      if (awaited) return <span className="text-sm text-ink-2">Waiting for the merchant to register the order…</span>;
      const note = noMerchantRecordNote(order, nowS);
      return (
        <span className="block text-sm">
          <span className="text-ink-2">No merchant record</span>
          {note ? <span className="block text-xs text-ink-2">{note}</span> : null}
        </span>
      );
    }
    case "unreachable":
      return <span className="text-sm text-ink-2">Merchant unreachable</span>;
    case "error":
      return <span className="text-sm text-ink-2">Merchant status unavailable</span>;
    case "ok":
      return (
        <span className="block text-sm">
          <span className="text-ink">{v.label}</span>
          {v.rebooked ? <span className="block text-xs text-ink-2">Rebooked on the identical flight from a fresh offer.</span> : null}
          {v.failure ? <span className="block text-xs text-ink-2">{v.failure}</span> : null}
          {awaited ? <span className="block text-xs text-ink-2">The booking reference appears here when the merchant books.</span> : null}
        </span>
      );
  }
}

function settledPredicate(orderKey: string) {
  return (b: unknown) => {
    const items = (b as { items?: { orderKey?: string; status?: string }[] } | null)?.items ?? [];
    const row = items.find((o) => o.orderKey?.toLowerCase() === orderKey.toLowerCase());
    return !!row && row.status !== "fulfilled";
  };
}

export function OrderRow({ order, name, rate, highlighted }: { order: Order; name?: string; rate: string | null; highlighted?: boolean }) {
  const { ref, visible } = useVisible<HTMLLIElement>();
  const merchant = useMerchantOrder(order, visible);
  const op = useOwnerOp(REFRESH);
  const [disputing, setDisputing] = useState(false);
  const [last, setLast] = useState<"confirmOrder" | "disputeOrder" | null>(null);
  const bookingRef = merchant.data?.kind === "ok" ? merchant.data.bookingReference : "";
  const subject: SummaryLine[] = [
    { label: "Merchant", value: order.merchant, kind: "address", ...(name ? { note: `labelled "${name}" by the directory` } : {}) },
    { label: "Amount", value: amountLine(order.amount, rate), kind: "amount" },
  ];
  if (bookingRef) subject.push({ label: "Booking reference", value: bookingRef, kind: "text" });
  const act = async (which: "confirmOrder" | "disputeOrder") => {
    setDisputing(false);
    setLast(which);
    await op.run({
      op: which,
      params: { orderKey: order.orderKey },
      confirm: { path: "/api/v1/orders", predicate: settledPredicate(order.orderKey) },
      subject: { lines: subject },
      names: name ? { [order.merchant.toLowerCase()]: name } : undefined,
    });
  };
  // Re-evaluated every 30 s, and every 5 s in the last 2 minutes of the dispute window.
  const [tick, setTick] = useState(30_000);
  const now = useNow(tick);
  const nextTick = escrowTickMs(order, now / 1000);
  if (nextTick !== tick) setTick(nextTick);
  const escrow = orderEscrowLabel(order, now / 1000);
  const canAct = canConfirmOrDispute(order, now / 1000);
  const windowText = disputeWindowText(order, now / 1000);
  return (
    <li
      ref={ref}
      id={`order-${order.orderKey.toLowerCase()}`}
      data-testid="order-row"
      data-highlighted={highlighted || undefined}
      className={cx("scroll-mt-24 px-4 py-4 transition-colors duration-[600ms] sm:px-5", highlighted && "bg-leash-soft/60")}
    >
      <div className="grid gap-x-6 gap-y-3 md:grid-cols-[minmax(0,1.2fr)_minmax(0,1fr)_minmax(0,1fr)]">
        <div className="min-w-0">
          <p className="font-medium text-ink">{name ?? "Merchant"}</p>
          <p className="mt-0.5 flex flex-wrap items-center gap-2">
            <span className="num text-xs break-all text-ink-2">{order.merchant}</span>
            {explorerAddress(order.merchant) ? (
              <ExternalLink href={explorerAddress(order.merchant)} className="text-xs text-ink-2">
                Explorer
              </ExternalLink>
            ) : null}
          </p>
          <p className="num mt-2 text-sm text-ink">{amountLine(order.amount, rate)}</p>
        </div>
        <div>
          <p className="label">Escrow</p>
          <p className="mt-1">
            <StatusPill tone={escrow.tone}>{escrow.label}</StatusPill>
          </p>
          {order.fulfilledAt ? (
            <p className="mt-1 text-xs text-ink-2">
              Delivered {new Date(order.fulfilledAt * 1000).toLocaleString(undefined, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" })}
            </p>
          ) : null}
        </div>
        <div>
          <p className="label">Merchant</p>
          <div className="mt-1">
            <MerchantStatus v={merchant.data} order={order} nowS={now / 1000} />
          </div>
          {bookingRef ? (
            <p className="mt-2 flex items-center gap-2">
              <span className="num text-lg font-medium tracking-[0.1em] text-ink" data-testid="order-booking-ref">
                {bookingRef}
              </span>
              <CopyButton value={bookingRef} />
            </p>
          ) : null}
        </div>
      </div>
      <p className="mt-3 text-xs text-ink-2">
        Order key <span className="num break-all">{order.orderKey}</span>
      </p>
      {canAct ? (
        <div className="mt-3">
          <p className="text-sm text-ink-2">The merchant says it is delivered. Confirm to release the payment, or dispute it while the window is open.</p>
          {windowText ? (
            <p className="mt-1 text-sm font-medium text-ink" data-testid="dispute-window">
              {windowText}
            </p>
          ) : null}
          <div className="mt-2 flex flex-wrap gap-2">
            <Button variant="primary" busy={op.busy && last === "confirmOrder"} disabled={op.busy} onClick={() => void act("confirmOrder")}>
              Confirm receipt
            </Button>
            {disputing ? (
              <>
                <Button variant="danger" disabled={op.busy} onClick={() => void act("disputeOrder")}>
                  Yes, dispute
                </Button>
                <Button variant="quiet" onClick={() => setDisputing(false)}>
                  Keep it
                </Button>
              </>
            ) : (
              <Button variant="secondary" busy={op.busy && last === "disputeOrder"} disabled={op.busy} onClick={() => setDisputing(true)}>
                Dispute
              </Button>
            )}
          </div>
        </div>
      ) : null}
      {!canAct && windowText ? (
        <p className="mt-3 text-sm text-ink-2" data-testid="dispute-window">
          {windowText}. The payment settles to the merchant.
        </p>
      ) : null}
      <OpStatus state={op.state} success={last === "disputeOrder" ? "Disputed. The arbiter decides." : "Confirmed. The payment is released to the merchant."} />
    </li>
  );
}
