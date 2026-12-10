"use client";

import { useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore } from "react";
import { StepTimeline, type TimelineContext } from "@/components/agent/StepTimeline";
import { TaskMeter } from "@/components/agent/TaskMeter";
import { Button, Card, StatusPill, Tick } from "@/components/ui";
import { DEMO_RUN, DEMO_STEPS } from "@/lib/demoRun";
import { buildTimeline, initialTimeline, parseStep, timelineReducer, type RawStep } from "@/lib/timeline";

/** Play a little faster than the recording (22 s), and never sit still for long. */
const SPEED = 1.4;
const MAX_GAP_MS = 5_000;
const FIRST_GAP_MS = 500;

const STEPS: RawStep[] = DEMO_STEPS.map(parseStep).filter((s): s is RawStep => s !== null);
const T0 = Date.parse(STEPS[0]!.createdAt);
const at = (i: number) => Date.parse(STEPS[i]!.createdAt) - T0;
const TOTAL_S = (at(STEPS.length - 1) / 1000).toFixed(1);

/** Server-rendered clock times must not depend on the server's or the visitor's zone. */
const CTX: TimelineContext = {
  rate: DEMO_RUN.rate,
  prompt: DEMO_RUN.request,
  approvals: new Map(),
  chainTaskId: null,
  route: DEMO_RUN.route,
  ended: true,
  orderLinks: false,
  clock: { locale: "en-GB", timeZone: "UTC" },
};

const subscribeNoop = () => () => {};

/**
 * The recorded steps fed through the task console's own reducer and projection, revealed at the
 * recording's pace. Without JavaScript (and until the replay starts) every step is visible.
 */
export function DemoReplay() {
  const [shown, setShown] = useState(STEPS.length);
  const [playing, setPlaying] = useState(false);
  const [run, setRun] = useState(0);
  const [reserve, setReserve] = useState<number | undefined>(undefined);
  const box = useRef<HTMLDivElement>(null);
  const started = useRef(false);
  const hydrated = useSyncExternalStore(subscribeNoop, () => true, () => false);

  const items = useMemo(() => {
    const state = timelineReducer(initialTimeline, { type: "steps", items: STEPS.slice(0, shown) });
    return buildTimeline(state.steps);
  }, [shown]);

  const play = useCallback(() => {
    started.current = true; // a manual start also counts: scrolling into view later must not restart it
    // Keep the box's full height while it refills, so nothing below it jumps.
    const h = box.current?.offsetHeight;
    setReserve((r) => (h ? Math.max(h, r ?? 0) : r));
    setShown(0);
    setRun((n) => n + 1);
    setPlaying(true);
  }, []);

  const showAll = useCallback(() => {
    setPlaying(false);
    setShown(STEPS.length);
    setReserve(undefined);
  }, []);

  // Start once, when the replay first scrolls into view (never under reduced motion).
  useEffect(() => {
    const el = box.current;
    if (!el || typeof IntersectionObserver === "undefined" || window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    const io = new IntersectionObserver(
      (entries) => {
        if (started.current || !entries.some((e) => e.isIntersecting)) return;
        started.current = true;
        io.disconnect();
        play();
      },
      // The box is taller than a phone screen, so a visible fraction would never be reached there:
      // start when its top edge is 30% of the way up the viewport.
      { threshold: 0, rootMargin: "0px 0px -30% 0px" },
    );
    io.observe(el);
    return () => io.disconnect();
  }, [play]);

  const done = shown >= STEPS.length;
  const active = playing && !done;

  useEffect(() => {
    if (!active) return;
    const gap = shown === 0 ? FIRST_GAP_MS : Math.min(MAX_GAP_MS, (at(shown) - at(shown - 1)) / SPEED);
    const id = window.setTimeout(() => setShown((n) => n + 1), gap);
    return () => window.clearTimeout(id);
  }, [active, shown]);

  const last = shown > 0 ? STEPS[shown - 1]! : null;
  const paid = items.some((i) => i.type === "payment" && i.look === "paid");
  const booked = items.some((i) => i.type === "tool" && i.view.tool === "order_status" && i.view.bookingReference !== "");

  return (
    <div className="grid gap-8 lg:grid-cols-[minmax(0,1fr)_20rem] lg:gap-10">
      <div className="min-w-0">
        <div className="mb-5 flex min-h-14 flex-wrap items-center justify-between gap-3 border-b border-rule pb-4">
          <p className="text-sm text-ink-2">
            {active ? (
              <span className="inline-flex items-center gap-2">
                <StatusPill tone="pending">
                  Replaying <Tick />
                </StatusPill>
                <span className="num">
                  {last ? `+${(at(shown - 1) / 1000).toFixed(1)} s` : "+0.0 s"} of {TOTAL_S} s
                </span>
              </span>
            ) : (
              <span>
                All {STEPS.length} recorded steps · <span className="num">{TOTAL_S} s</span> from start to finish
              </span>
            )}
          </p>
          {hydrated ? (
            <div className="flex items-center gap-2">
              {active ? (
                <Button variant="secondary" onClick={showAll}>
                  Show all
                </Button>
              ) : null}
              <Button variant={active ? "quiet" : "primary"} onClick={play} data-testid="replay-play">
                {run > 0 ? "Replay" : "Play the run"}
              </Button>
            </div>
          ) : null}
        </div>
        <div ref={box} style={active && reserve ? { minHeight: reserve } : undefined} data-testid="demo-replay">
          <StepTimeline key={run} items={items} ctx={CTX} live={active} lastSeq={last?.seq ?? 0} follow={false} />
        </div>
      </div>

      <aside className="space-y-6 lg:sticky lg:top-6 lg:self-start">
        <Card label="Task budget">
          <TaskMeter budget={DEMO_RUN.limits.taskBudget} committed={paid ? DEMO_RUN.paid : 0n} rate={DEMO_RUN.rate} closed={done} />
          <p className="mt-4 border-t border-rule pt-3 text-xs text-ink-2">
            {done ? "The task was closed on chain after the run. Its session key no longer works." : "The budget the agent may spend on this errand."}
          </p>
        </Card>
        <Card label="Result">
          {booked ? (
            <>
              <p className="text-sm text-ink-2">Booking reference</p>
              <p className="num mt-1 text-3xl font-medium tracking-[0.12em] text-ink" data-testid="booking-reference">
                {DEMO_RUN.bookingReference}
              </p>
              <p className="mt-2 text-xs text-ink-2">From the airline sandbox, confirmed by the merchant on chain.</p>
            </>
          ) : (
            <p className="text-sm text-ink-2">The booking reference appears here once the merchant confirms the order.</p>
          )}
        </Card>
      </aside>
    </div>
  );
}
