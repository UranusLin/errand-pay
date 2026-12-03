"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { EmptyState, ListError, PageHeader, RowsSkeleton } from "@/components/agent/bits";
import { OrderRow } from "@/components/agent/OrderRow";
import { demoRateOf } from "@/lib/agent";
import { useOrders } from "@/lib/agentQueries";
import { useKnownMerchants } from "@/lib/queries";

export function OrdersView() {
  const orders = useOrders();
  const merchants = useKnownMerchants();
  const rate = demoRateOf((merchants.data ?? []).map((m) => ({ rate: m.rate, rateMismatch: m.rateMismatch ?? false })));
  const names = useMemo(() => new Map((merchants.data ?? []).map((m) => [m.merchant.toLowerCase(), m.name])), [merchants.data]);
  const [hash, setHash] = useState("");
  useEffect(() => {
    const read = () => setHash(window.location.hash.slice(1).toLowerCase());
    const t = setTimeout(read, 0);
    window.addEventListener("hashchange", read);
    return () => {
      clearTimeout(t);
      window.removeEventListener("hashchange", read);
    };
  }, []);
  // "View the order" lands on the row: scroll once per hash, highlight it briefly.
  const scrolledFor = useRef("");
  const [faded, setFaded] = useState("");
  const hasData = !!orders.data;
  useEffect(() => {
    if (!hash || !hasData || scrolledFor.current === hash) return;
    scrolledFor.current = hash;
    const reduce = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    document.getElementById(hash)?.scrollIntoView({ block: "center", behavior: reduce ? "auto" : "smooth" });
    const t = setTimeout(() => setFaded(hash), 2500);
    return () => clearTimeout(t);
  }, [hash, hasData]);
  const rows = (orders.data ?? []).toReversed();
  return (
    <div>
      <PageHeader title="Orders" lede="What your agents bought, held in escrow until the merchant delivers and you (or the window) release it." />
      {orders.isPending ? (
        <RowsSkeleton rows={2} height="h-36" label="Loading orders" />
      ) : orders.isError ? (
        <ListError error={orders.error} onRetry={() => orders.refetch()} />
      ) : rows.length === 0 ? (
        <EmptyState
          testId="orders-empty"
          title="No orders yet."
          body="When an agent pays a merchant, the money goes into escrow and the order appears here with the merchant's booking status."
        />
      ) : (
        <ul className="divide-y divide-rule rounded-md border border-rule bg-sheet" aria-label="Orders">
          {rows.map((o) => (
            <OrderRow key={o.orderKey} order={o} name={names.get(o.merchant.toLowerCase())} rate={rate} highlighted={hash === `order-${o.orderKey.toLowerCase()}` && faded !== hash} />
          ))}
        </ul>
      )}
    </div>
  );
}
