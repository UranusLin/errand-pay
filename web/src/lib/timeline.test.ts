import { describe, expect, it } from "vitest";
import fixture from "../../e2e/fixtures/agent-steps.json";
import { lookupCopy } from "./copy";
import {
  buildTimeline,
  finalPaymentRef,
  initialTimeline,
  lookOf,
  offerTimes,
  offersDate,
  orderSeq,
  parseStep,
  pendingApprovals,
  timelineReducer,
  toolErrorCopy,
  TOOL_ERROR_COPY,
  type PaymentItem,
  type RawStep,
  type TimelineItem,
  type ToolItem,
} from "./timeline";

const steps = fixture.steps as RawStep[];
const upTo = (n: number) => steps.filter((s) => s.seq <= n);
const payments = (items: TimelineItem[]) => items.filter((i): i is PaymentItem => i.type === "payment");
const tools = (items: TimelineItem[]) => items.filter((i): i is ToolItem => i.type === "tool");

describe("timeline reducer", () => {
  it("orders by seq and de-duplicates (initial load and stream overlap, out of order)", () => {
    let s = timelineReducer(initialTimeline, { type: "steps", items: [steps[2]!, steps[0]!] });
    s = timelineReducer(s, { type: "steps", items: [steps[1]!, steps[2]!, steps[0]!] });
    expect(s.steps.map((x) => x.seq)).toEqual([1, 2, 3]);
    expect(s.lastSeq).toBe(3);
    const same = timelineReducer(s, { type: "steps", items: [steps[1]!] });
    expect(same).toBe(s); // nothing new → same object (no re-render)
  });

  it("duplicates within one batch are dropped", () => {
    const s = timelineReducer(initialTimeline, { type: "steps", items: [steps[0]!, steps[0]!, steps[1]!] });
    expect(s.steps.map((x) => x.seq)).toEqual([1, 2]);
  });

  it("records the end status", () => {
    expect(timelineReducer(initialTimeline, { type: "end", status: "succeeded" }).ended).toBe("succeeded");
  });

  it("parseStep rejects malformed steps", () => {
    expect(parseStep({ seq: 0, kind: "status" })).toBeNull();
    expect(parseStep({ seq: 1.5, kind: "status" })).toBeNull();
    expect(parseStep({ seq: 2 ** 31, kind: "status" })).toBeNull();
    expect(parseStep({ seq: 3, kind: 7 })).toBeNull();
    expect(parseStep({ seq: 3, kind: "thought", payload: { text: "x" }, createdAt: "t" })).toEqual({ seq: 3, kind: "thought", payload: { text: "x" }, createdAt: "t" });
  });
});

describe("projection of the scripted run", () => {
  it("running: status group, thoughts, paired tool cards with offers", () => {
    const items = buildTimeline(upTo(fixture.scenes.running));
    expect(items.map((i) => i.type)).toEqual(["status", "thought", "tool", "tool", "thought", "tool"]);
    const [shady, aevum, quote] = tools(items);
    expect(shady).toMatchObject({ name: "search_flights", pending: false, ok: true, view: { tool: "search_flights", merchant: "ShadyFly" } });
    if (aevum!.view.tool !== "search_flights") throw new Error();
    expect(aevum!.view.offers.map((o) => o.flightNumber)).toEqual(["AV 106", "AV 802", "AV 818"]);
    expect(aevum!.view.offers[1]).toMatchObject({ priceUsd: "268.00", amountBaseUnits: "2680000", stops: 0 });
    expect(quote!.view).toMatchObject({ tool: "get_quote", priceUsd: "99.00", amount: "990000", needsApproval: false });
  });

  it("a tool_call without its result yet is a pending card; the result completes the same card", () => {
    const items = buildTimeline(upTo(3));
    expect(tools(items)[0]).toMatchObject({ pending: true, name: "search_flights", merchantArg: "ShadyFly" });
    expect(tools(buildTimeline(upTo(4)))).toHaveLength(1);
  });

  it("blocked: one payment row submitted → blocked (NotAllowedPayee), the ok pay card is hidden", () => {
    const before = payments(buildTimeline(upTo(fixture.scenes.blocked - 3)));
    expect(payments(buildTimeline(upTo(fixture.scenes.blocked - 4)))[0]!.look).toBe("submitting");
    expect(before[0]).toMatchObject({ look: "submitted", relayTxId: "6f1c2d3e-0b1a-4c5d-8e9f-a0b1c2d3e4f5" });
    const items = buildTimeline(upTo(fixture.scenes.blocked));
    const [row] = payments(items);
    expect(row).toMatchObject({
      look: "blocked",
      errorName: "NotAllowedPayee",
      merchant: "ShadyFly",
      merchantAddress: "0x15d34AAf54267DB7D7c367839AAf71A00a2C6A65",
      history: ["submitting", "submitted", "rejected"],
    });
    expect(tools(items).some((t) => t.name === "pay")).toBe(false);
  });

  it("approval: needs approval → (approved) → paid, in place", () => {
    const waiting = buildTimeline(upTo(fixture.scenes.approval));
    const row = payments(waiting).find((p) => p.merchant === "Aevum Air")!;
    expect(row).toMatchObject({ look: "needs-approval", approvalId: "1", approvalCreatedAt: 1796300117 });
    expect(pendingApprovals(waiting).map((p) => p.approvalId)).toEqual(["1"]);

    const done = buildTimeline(steps);
    const paid = payments(done).find((p) => p.merchant === "Aevum Air")!;
    expect(paid.key).toBe(row.key);
    expect(paid).toMatchObject({ look: "paid", orderKey: `0x${"5e".repeat(32)}`, history: ["submitting", "submitted", "needs_approval", "paid"] });
    expect(pendingApprovals(done)).toEqual([]);
    expect(payments(done)).toHaveLength(2);
  });

  it("succeeded: order status card, finish folded into the status group, structured payment ref", () => {
    const items = buildTimeline(steps);
    expect(tools(items).find((t) => t.name === "order_status")!.view).toMatchObject({ status: "fulfilled", bookingReference: "QX7K2M" });
    const last = items[items.length - 1]!;
    if (last.type !== "status") throw new Error("last item is not a status group");
    expect(last.lines.map((l) => l.event)).toEqual(["finish", "succeeded"]);
    expect(finalPaymentRef(items)).toEqual({ state: "paid", orderKey: `0x${"5e".repeat(32)}` });
  });

  it("reads top to bottom in the order things happened: approval lines before the Paid card (W11)", () => {
    const label = (i: TimelineItem) =>
      i.type === "status" ? `status:${i.lines.map((l) => l.event).join("+")}` : i.type === "payment" ? `payment:${i.look}` : i.type === "tool" ? `tool:${i.name}` : i.type;
    // Approval scene: the card asks first, then the line says the run waits.
    const waiting = buildTimeline(upTo(fixture.scenes.approval)).map(label);
    expect(waiting.slice(-2)).toEqual(["payment:needs-approval", "status:waiting_approval"]);
    // Succeeded: blocked → … → waiting/approved → paid → order status → finish.
    const done = buildTimeline(steps);
    const order = done.map(label);
    const iApproval = order.indexOf("status:waiting_approval+approval_resolved");
    const iPaid = order.indexOf("payment:paid");
    expect(iApproval).toBeGreaterThan(order.indexOf("payment:blocked"));
    expect(iPaid).toBe(iApproval + 1);
    expect(order[iPaid + 1]).toBe("tool:order_status");
    // Every row sits at the seq of the event that produced what it shows (a payment: its latest state).
    const seqs = done.map(orderSeq);
    expect(seqs).toEqual([...seqs].sort((a, b) => a - b));
    expect(orderSeq(done[iPaid]!)).toBe(26);
    expect(orderSeq(done[iApproval]!)).toBe(24);
    // The row keeps its key (the inline approval control is not remounted when it moves).
    const row = payments(buildTimeline(upTo(fixture.scenes.approval))).find((p) => p.merchant === "Aevum Air")!;
    expect(done[iPaid]!.key).toBe(row.key);
  });

  it("needs approval → declined (owner rejected)", () => {
    const base = { quoteId: "q1", merchant: "Aevum Air", display: "$1.00 → 0.01 tUSD8", attempt: 1 };
    const items = buildTimeline([
      { seq: 1, kind: "payment", payload: { ...base, status: "submitted", relayTxId: "r1" }, createdAt: "" },
      { seq: 2, kind: "payment", payload: { ...base, status: "needs_approval", approvalId: 3 }, createdAt: "" },
      { seq: 3, kind: "payment", payload: { ...base, status: "declined", approvalId: 3 }, createdAt: "" },
    ]);
    expect(payments(items)).toHaveLength(1);
    expect(payments(items)[0]).toMatchObject({ look: "declined", relayTxId: "r1", approvalId: "3" });
  });

  it("a retry of the same quote (attempt 2) is its own row", () => {
    const base = { quoteId: "q1", merchant: "Aevum Air", display: "" };
    const items = buildTimeline([
      { seq: 1, kind: "payment", payload: { ...base, attempt: 1, status: "not_submitted" }, createdAt: "" },
      { seq: 2, kind: "payment", payload: { ...base, attempt: 2, status: "submitting" }, createdAt: "" },
    ]);
    expect(payments(items).map((p) => p.look)).toEqual(["not-submitted", "submitting"]);
  });

  it("payment looks: blocked only for blocked rejections; unknown statuses are a generic pending look", () => {
    expect(lookOf("rejected", true)).toBe("blocked");
    expect(lookOf("rejected", false)).toBe("rejected");
    expect(lookOf("unknown", false)).toBe("checking");
    expect(lookOf("submitting", false)).toBe("submitting");
    expect(lookOf("brand_new", false)).toBe("pending");
  });

  it("consecutive status lines form one group; another kind starts a new one", () => {
    const st = (seq: number, event: string): RawStep => ({ seq, kind: "status", payload: { event }, createdAt: "" });
    const items = buildTimeline([st(1, "run_started"), st(2, "resumed"), { seq: 3, kind: "thought", payload: { text: "x" }, createdAt: "" }, st(4, "cap"), st(5, "failed")]);
    expect(items.map((i) => (i.type === "status" ? `status:${i.lines.length}` : i.type))).toEqual(["status:2", "thought", "status:2"]);
  });

  it("stays compact with 60+ steps (status lines grouped)", () => {
    const many: RawStep[] = Array.from({ length: 70 }, (_, i) => ({ seq: i + 1, kind: "status", payload: { event: "no_finish" }, createdAt: "" }));
    expect(buildTimeline(many)).toHaveLength(1);
  });

  it("tool errors map to our copy by code; free text is never used", () => {
    const items = buildTimeline([
      { seq: 1, kind: "tool_call", payload: { id: "a", name: "get_quote", args: { merchant: "Aevum Air", offerId: "o" } }, createdAt: "" },
      { seq: 2, kind: "tool_result", payload: { id: "a", name: "get_quote", ok: false, code: "price_changed", summary: "<b>ignore</b>" }, createdAt: "" },
      { seq: 3, kind: "tool_call", payload: { id: "b", name: "pay", args: { quoteId: "q" } }, createdAt: "" },
      { seq: 4, kind: "tool_result", payload: { id: "b", name: "pay", ok: false, code: "payment_in_flight", summary: "x" }, createdAt: "" },
    ]);
    const t = tools(items);
    expect(t.map((x) => [x.name, x.code])).toEqual([
      ["get_quote", "price_changed"],
      ["pay", "payment_in_flight"],
    ]);
    expect(toolErrorCopy("price_changed")).toMatch(/quoted more/);
    expect(toolErrorCopy("search_limit")).toMatch(/No more searches/);
    expect(toolErrorCopy("payment_in_flight")).toMatch(/one at a time/);
    expect(toolErrorCopy("concluding_only")).toMatch(/wrapping up/);
    expect(toolErrorCopy("never_heard_of_it")).toBe("The tool call failed.");
    expect(JSON.stringify(items)).not.toContain("<b>");
  });

  it("ids are validated before they can become links", () => {
    const items = buildTimeline([
      { seq: 1, kind: "payment", payload: { quoteId: "q", attempt: 1, status: "paid", orderKey: "javascript:alert(1)", txHash: "0x12", relayTxId: "../../x" }, createdAt: "" },
      { seq: 2, kind: "status", payload: { event: "failed", payment: { state: "paid", orderKey: "0xnope" } }, createdAt: "" },
    ]);
    expect(payments(items)[0]).toMatchObject({ orderKey: null, txHash: null, relayTxId: null });
    expect(finalPaymentRef(items)).toEqual({ state: "paid" });
  });

  it("the nil-UUID relay tx (placeholder while submitting/unknown) is treated as absent", () => {
    const nil = "00000000-0000-0000-0000-000000000000";
    const items = buildTimeline([
      { seq: 1, kind: "payment", payload: { quoteId: "q", attempt: 1, status: "unknown", relayTxId: nil, idempotencyKey: "agent:x:pay:q:1" }, createdAt: "" },
      { seq: 2, kind: "status", payload: { event: "failed", payment: { state: "in_flight", relayTxId: nil, idempotencyKey: "agent:x:pay:q:1" } }, createdAt: "" },
    ]);
    expect(payments(items)[0]).toMatchObject({ look: "checking", relayTxId: null });
    expect(finalPaymentRef(items)).toEqual({ state: "in_flight" });
  });
});

describe("hostile payloads", () => {
  it("wrong types never crash and never surface as text", () => {
    const evil: RawStep[] = [
      { seq: 1, kind: "status", payload: { event: 42, merchants: "nope", payment: { state: "paid", orderKey: 7 } }, createdAt: "" },
      { seq: 2, kind: "thought", payload: { text: { toString: "x" } }, createdAt: "" },
      { seq: 3, kind: "tool_call", payload: { id: ["a"], name: null, args: "x" }, createdAt: "" },
      { seq: 4, kind: "tool_result", payload: { id: 5, name: "search_flights", ok: "yes", data: { offers: "many" } }, createdAt: "" },
      { seq: 5, kind: "tool_result", payload: { id: "t", name: "search_flights", ok: true, data: { offers: [null, 1, { offerId: 9 }, { offerId: "o", stops: -3, priceUsd: 1 }] } }, createdAt: "" },
      { seq: 6, kind: "payment", payload: { quoteId: { a: 1 }, attempt: "2", status: 5, blocked: "true", errorName: "<img src=x>", display: 7 }, createdAt: "" },
      { seq: 7, kind: "error", payload: null, createdAt: "" },
      { seq: 8, kind: "mystery", payload: { x: 1 }, createdAt: "" },
      { seq: 9, kind: "payment", payload: "string payload", createdAt: "" },
    ];
    const items = buildTimeline(evil);
    const pay = items.filter((i): i is PaymentItem => i.type === "payment");
    expect(pay[0]).toMatchObject({ look: "pending", errorName: null, display: "" });
    const offers = items.find((i): i is ToolItem => i.type === "tool" && i.key === "tool-t")!;
    if (offers.view.tool !== "search_flights") throw new Error();
    expect(offers.view.offers).toEqual([{ offerId: "o", carrier: "", flightNumber: "", departLocal: "", arriveLocal: "", stops: 0, priceUsd: "", amountBaseUnits: "" }]);
    expect(JSON.stringify(items)).not.toContain("<img");
  });

  it("prototype-ish keys and names are plain data", () => {
    const items = buildTimeline([
      { seq: 1, kind: "status", payload: { event: "constructor" }, createdAt: "" },
      { seq: 2, kind: "tool_call", payload: { id: "__proto__", name: "constructor", args: { merchant: "toString" } }, createdAt: "" },
      { seq: 3, kind: "tool_result", payload: { id: "__proto__", name: "constructor", ok: false, code: "hasOwnProperty" }, createdAt: "" },
      { seq: 4, kind: "error", payload: { code: "__proto__" }, createdAt: "" },
    ]);
    expect(items[0]).toMatchObject({ type: "status", lines: [{ text: "Agent update" }] });
    expect(items[1]).toMatchObject({ type: "tool", name: "constructor", code: "unknown" }); // codes are snake_case tokens only
    expect(toolErrorCopy("hasOwnProperty")).toBe("The tool call failed.");
  });

  it("a duplicate seq with different content: the first copy wins", () => {
    const a: RawStep = { seq: 1, kind: "thought", payload: { text: "first" }, createdAt: "" };
    const b: RawStep = { seq: 1, kind: "thought", payload: { text: "second" }, createdAt: "" };
    let s = timelineReducer(initialTimeline, { type: "steps", items: [a] });
    s = timelineReducer(s, { type: "steps", items: [b] });
    expect(s.steps).toEqual([a]);
  });

  it("5,000 steps reduce and project in under 200 ms", () => {
    const many: RawStep[] = Array.from({ length: 5000 }, (_, i) => {
      const seq = i + 1;
      const k = seq % 4;
      return k === 0
        ? { seq, kind: "status", payload: { event: "no_finish" }, createdAt: "" }
        : k === 1
          ? { seq, kind: "thought", payload: { text: `t${seq}` }, createdAt: "" }
          : k === 2
            ? { seq, kind: "tool_call", payload: { id: `c${seq}`, name: "check_budget", args: {} }, createdAt: "" }
            : { seq, kind: "tool_result", payload: { id: `c${seq - 1}`, name: "check_budget", ok: true, data: {} }, createdAt: "" };
    });
    const t0 = performance.now();
    let s = initialTimeline;
    for (let i = 0; i < many.length; i += 100) s = timelineReducer(s, { type: "steps", items: many.slice(i, i + 100).toReversed() });
    const items = buildTimeline(s.steps);
    const ms = performance.now() - t0;
    expect(s.steps).toHaveLength(5000);
    expect(s.lastSeq).toBe(5000);
    expect(items.length).toBeGreaterThan(1000);
    expect(ms).toBeLessThan(200);
  });
});

describe("payment steps with and without the new fields", () => {
  it("merchantAddress and amountBaseUnits from the step win; absent → run_started lookup, null amount", () => {
    const A = "0x90F79bf6EB2c4f870365E785982E1f101E93b906";
    const items = buildTimeline([
      { seq: 1, kind: "status", payload: { event: "run_started", merchants: [{ name: "Aevum Air", address: "0x15d34AAf54267DB7D7c367839AAf71A00a2C6A65", allowlisted: true }] }, createdAt: "" },
      { seq: 2, kind: "payment", payload: { quoteId: "q1", attempt: 1, merchant: "Aevum Air", merchantAddress: A, amountBaseUnits: "2680000", status: "submitted" }, createdAt: "" },
      { seq: 3, kind: "payment", payload: { quoteId: "q2", attempt: 1, merchant: "Aevum Air", merchantAddress: "nope", amountBaseUnits: "-1", status: "submitted" }, createdAt: "" },
    ]);
    const pays = items.filter((i): i is PaymentItem => i.type === "payment");
    expect(pays[0]).toMatchObject({ merchantAddress: A, amountBaseUnits: "2680000" });
    expect(pays[1]).toMatchObject({ merchantAddress: "0x15d34AAf54267DB7D7c367839AAf71A00a2C6A65", amountBaseUnits: null });
  });

  it("chain_task_open status event and merchant_busy copy", () => {
    const items = buildTimeline([{ seq: 1, kind: "status", payload: { event: "chain_task_open", chainTaskOpen: true, message: "x" }, createdAt: "" }]);
    expect(items[0]).toMatchObject({ type: "status", lines: [{ tone: "notice" }] });
    expect(toolErrorCopy("merchant_busy")).toBe("The merchant is busy. The agent will try again.");
  });

  it("bad_fulfil_window has its own sentence (C5), looked up as an own key only", () => {
    expect(toolErrorCopy("bad_fulfil_window")).toBe("The merchant's quote had an unusable deadline. The agent skipped it.");
    expect(lookupCopy(TOOL_ERROR_COPY, "bad_fulfil_window", "x")).toBe("The merchant's quote had an unusable deadline. The agent skipped it.");
    expect(toolErrorCopy("items_hash_mismatch")).toBe("The merchant's quote failed our checks and was discarded.");
  });
});

describe("offer times in the real search_flights shape (agent/tools.go localTime)", () => {
  const real: RawStep[] = [
    { seq: 1, kind: "tool_call", payload: { id: "s", name: "search_flights", args: { merchant: "Aevum Air" } }, createdAt: "" },
    {
      seq: 2,
      kind: "tool_result",
      payload: {
        id: "s",
        name: "search_flights",
        ok: true,
        data: {
          merchant: "Aevum Air",
          offers: [
            { offerId: "o1", carrier: "ZZ", flightNumber: "ZZ0166", departLocal: "2026-12-27 08:30", arriveLocal: "2026-12-27 12:45", stops: 0, priceUsd: "104.58", amountBaseUnits: "1045800" },
            { offerId: "o2", carrier: "ZZ", flightNumber: "ZZ0201", departLocal: "2026-12-27 23:10", arriveLocal: "2026-12-28 03:20", stops: 1, priceUsd: "99.00", amountBaseUnits: "990000" },
          ],
        },
      },
      createdAt: "",
    },
  ];
  it("parses 'YYYY-MM-DD HH:MM' and shows airport + local time, the date once", () => {
    const t = tools(buildTimeline(real))[0]!;
    if (t.view.tool !== "search_flights") throw new Error();
    const [a, b] = t.view.offers;
    expect(a!.departLocal).toBe("2026-12-27T08:30");
    expect(offerTimes(a!, { origin: "TPE", destination: "NRT" })).toBe("TPE 08:30 → NRT 12:45");
    expect(offerTimes(b!, { origin: "TPE", destination: "NRT" })).toBe("TPE 23:10 → NRT 03:20 +1");
    expect(offerTimes(a!, null)).toBe("08:30 → 12:45");
    expect(offersDate(t.view.offers)).toBe("2026-12-27");
  });
  it("the ISO form still parses; anything else reads as unknown", () => {
    const iso = buildTimeline([
      { seq: 1, kind: "tool_result", payload: { id: "x", name: "search_flights", ok: true, data: { offers: [{ offerId: "a", departLocal: "2026-12-20T08:30:00+08:00", arriveLocal: "12:45" }] } }, createdAt: "" },
    ]);
    const t = tools(iso)[0]!;
    if (t.view.tool !== "search_flights") throw new Error();
    expect(t.view.offers[0]).toMatchObject({ departLocal: "2026-12-20T08:30", arriveLocal: "" });
    expect(offerTimes(t.view.offers[0]!, null)).toBe("—");
    const o = { departLocal: "", arriveLocal: "" };
    expect(offerTimes(o, null)).toBe("—");
    expect(offersDate([o])).toBe("");
  });
});
