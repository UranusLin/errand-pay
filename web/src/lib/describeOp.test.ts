import { describe, expect, it } from "vitest";
import { ID_ONLY_LINE, SUBJECT_HEADING, describeOp, type SummaryLine } from "./describeOp";
import type { DecodedOp } from "./verifyPrepared";

const A = "0x3C44CdDdB6a900fa2b585dd299e03d12FA4293BC" as const;
const A_LOWER = A.toLowerCase() as `0x${string}`;
const B = "0x70997970C51812dc3A010C7d01b50e0d17dc79C8" as const;
const H = `0x${"ab".repeat(32)}` as const;
const ctx = { deadline: 1_000_600n, now: 1_000_000 };
const expiry: SummaryLine = { label: "Signature expires", value: "in 10 min", kind: "time" };

describe("describeOp", () => {
  const cases: [DecodedOp, string, SummaryLine[]][] = [
    [
      { op: "setRules", dailyLimit: 50_000_000n, autoApproveThreshold: 5_500_000n, paused: false },
      "You are signing new rules for your vault.",
      [
        { label: "Daily limit", value: "50.00 tUSD8", kind: "amount" },
        { label: "Auto-approve up to", value: "5.50 tUSD8", kind: "amount" },
        { label: "Paused", value: "No", kind: "text" },
      ],
    ],
    [{ op: "setPayee", payee: A_LOWER, allowed: true }, "You are allowing your agents to pay this address.", [{ label: "Payee", value: A, kind: "address" }]],
    [{ op: "setPayee", payee: A, allowed: false }, "You are removing this address from your payees.", [{ label: "Payee", value: A, kind: "address" }]],
    [{ op: "setPaused", paused: true }, "You are pausing your vault: every payment stops.", []],
    [{ op: "setPaused", paused: false }, "You are resuming your vault.", []],
    [
      { op: "withdraw", to: A, amount: 1_234_560_000n },
      "You are withdrawing 1,234.56 tUSD8 from your vault.",
      [
        { label: "Amount", value: "1,234.56 tUSD8", kind: "amount" },
        { label: "To", value: A, kind: "address" },
      ],
    ],
    [{ op: "revokeTask", taskId: H }, "You are revoking a task. Its session key stops working.", [{ label: "Task ID", value: H, kind: "text" }, ID_ONLY_LINE]],
    [{ op: "closeTask", taskId: H }, "You are closing a task.", [{ label: "Task ID", value: H, kind: "text" }, ID_ONLY_LINE]],
    [
      { op: "requestCloseChannel", channelId: H },
      "You are closing a payment channel.",
      [{ label: "Channel ID", value: H, kind: "text" }, ID_ONLY_LINE],
    ],
    [{ op: "approve", id: 7n }, "You are approving payment request #7.", [{ label: "Approval ID", value: "7", kind: "text" }, ID_ONLY_LINE]],
    [{ op: "reject", id: 7n }, "You are rejecting payment request #7.", [{ label: "Approval ID", value: "7", kind: "text" }, ID_ONLY_LINE]],
    [{ op: "confirmOrder", orderKey: H }, "You are confirming delivery of an order.", [{ label: "Order key", value: H, kind: "text" }, ID_ONLY_LINE]],
    [{ op: "disputeOrder", orderKey: H }, "You are disputing an order.", [{ label: "Order key", value: H, kind: "text" }, ID_ONLY_LINE]],
  ];
  it.each(cases.map(([d, headline, lines], i) => ({ name: `${i} ${d.op}`, d, headline, lines })))("$name", ({ d, headline, lines }) => {
    const s = describeOp(d, ctx);
    expect(s.headline).toBe(headline);
    expect(s.lines).toEqual([...lines, expiry]);
    expect(s.footer).toBe("This sends nothing from your wallet.");
  });

  it("addresses are full and checksummed; an untrusted name comes after, as a note", () => {
    const s = describeOp({ op: "setPayee", payee: A_LOWER, allowed: true }, { names: { [A_LOWER]: "Aevum Air" } });
    expect(s.lines).toEqual([{ label: "Payee", value: A, kind: "address", note: 'labelled "Aevum Air" by the directory' }]);
    expect(s.text).toBe(
      `You are allowing your agents to pay this address. Payee: ${A} (labelled "Aevum Air" by the directory). This sends nothing from your wallet.`,
    );
  });

  const task: DecodedOp = {
    op: "createTask",
    taskId: H,
    sessionKey: B,
    budget: 2_680_000n,
    hotAllowance: 500_000n,
    expiry: 1_893_456_000n,
    merchants: [A, B],
    maxPerPurchase: 1_000_000n,
    constraintsHash: H,
  };

  it("createTask leads with the budget and lists every merchant and the session key in full", () => {
    const now = 1_893_456_000 - 30 * 60;
    const s = describeOp(task, {
      deadline: BigInt(now + 600),
      now,
      usdBudget: "268.00",
      usdMaxPerPurchase: "100.00",
      rate: "0.01",
      names: { [A.toLowerCase()]: "Aevum Air" },
      timeZone: "Asia/Taipei",
    });
    expect(s.headline).toBe("You are authorising up to $268.00 (= 2.68 tUSD8) for this task.");
    // Budget first, then max per purchase, expiry (absolute + relative), merchants, session key.
    expect(s.lines).toEqual([
      { label: "Budget", value: "2.68 tUSD8", kind: "amount", note: "$268.00 at 1 USD = 0.01 tUSD8 (demo rate 1:100)" },
      { label: "Max per purchase", value: "1.00 tUSD8", kind: "amount", note: "$100.00" },
      // Local time first (the device's zone; pinned here), the UTC value under Details.
      { label: "Task expires", value: "2030-01-01 08:00 GMT+8 (in 30 min)", kind: "time" },
      { label: "Merchant 1", value: A, kind: "address", note: 'labelled "Aevum Air" by the directory' },
      { label: "Merchant 2", value: B, kind: "address" },
      // Technical lines go under the collapsed "Details" (still part of the text version).
      { label: "Session key", value: B, kind: "address", detail: true },
      { label: "Hot allowance", value: "0.50 tUSD8", kind: "amount", detail: true },
      { label: "Task ID", value: H, kind: "text", detail: true },
      { label: "Constraints hash", value: H, kind: "text", detail: true },
      { label: "Task expires (UTC)", value: "2030-01-01 00:00 UTC", kind: "time", detail: true },
      expiry,
    ]);
  });

  it("createTask expiry in other zones, and the rate wording is the same everywhere (W10)", () => {
    const now = 1_893_456_000 - 30 * 60;
    const at = (timeZone: string) => describeOp(task, { now, timeZone }).lines.find((l) => l.label === "Task expires")!.value;
    expect(at("UTC")).toBe("2030-01-01 00:00 UTC (in 30 min)");
    expect(at("America/New_York")).toBe("2029-12-31 19:00 EST (in 30 min)");
    const s = describeOp(task, { now, timeZone: "UTC", usdBudget: "268.00", rate: "0.02" });
    expect(s.lines[0]!.note).toBe("$268.00 at 1 USD = 0.02 tUSD8 (demo rate 1:50)");
    expect(s.text).toContain("Task expires (UTC): 2030-01-01 00:00 UTC.");
  });

  it("createTask states each merchant's allowlist state and leads with a demo line when one is off-list", () => {
    const s = describeOp(task, {
      ...ctx,
      usdBudget: "268.00",
      rate: "0.01",
      names: { [A.toLowerCase()]: "Aevum Air", [B.toLowerCase()]: "ShadyFly" },
      allowlist: { [A.toLowerCase()]: true, [B.toLowerCase()]: false },
    });
    expect(s.lines[0]).toEqual({ label: "Demo", value: "this task names a merchant your vault does not allow. Nothing can be paid to it.", kind: "sentence" });
    expect(s.lines.find((l) => l.label === "Merchant 1")!.note).toBe('labelled "Aevum Air" by the directory; on your allowlist');
    expect(s.lines.find((l) => l.label === "Merchant 2")!.note).toBe('labelled "ShadyFly" by the directory; NOT on your allowlist: your vault will block payments to it');
    expect(s.text).toContain("Demo: this task names a merchant your vault does not allow. Nothing can be paid to it.");
    const allOn = describeOp(task, { allowlist: { [A.toLowerCase()]: true, [B.toLowerCase()]: true } });
    expect(allOn.lines.some((l) => l.label === "Demo")).toBe(false);
  });

  it("createTask without USD context shows tUSD8 only; no merchants means any allowed payee", () => {
    const s = describeOp({ ...task, merchants: [] } as DecodedOp);
    expect(s.headline).toBe("You are authorising up to 2.68 tUSD8 for this task.");
    expect(s.lines).toContainEqual({ label: "Merchants", value: "any allowed payee", kind: "text" });
  });

  it("setRules states the paused flag prominently when it differs from what the page shows (W9)", () => {
    const rules = (paused: boolean): DecodedOp => ({ op: "setRules", dailyLimit: 50_000_000n, autoApproveThreshold: 5_500_000n, paused });
    const unpause = describeOp(rules(false), { shownPaused: true });
    expect(unpause.headline).toBe("You are signing new rules for your vault. This will UNPAUSE your vault.");
    expect(unpause.lines).toContainEqual({ label: "Paused", value: "No", kind: "text" });
    const pause = describeOp(rules(true), { shownPaused: false });
    expect(pause.headline).toBe("You are signing new rules for your vault. This will PAUSE your vault.");
    const keep = describeOp(rules(true), { shownPaused: true });
    expect(keep.headline).toBe("You are signing new rules for your vault.");
    expect(keep.lines).toContainEqual({ label: "Paused", value: "Yes (keeps your vault paused)", kind: "text" });
    const same = describeOp(rules(false), { shownPaused: false });
    expect(same.headline).toBe("You are signing new rules for your vault.");
    expect(same.lines).toContainEqual({ label: "Paused", value: "No", kind: "text" });
    // The flag always comes from the calldata, never from the page.
    expect(describeOp(rules(true), {}).lines).toContainEqual({ label: "Paused", value: "Yes", kind: "text" });
  });

  it("notes an unverified vault address", () => {
    expect(describeOp({ op: "setPaused", paused: true }, { vaultUnverified: true }).lines).toEqual([
      { label: "Vault", value: "could not independently verify the vault address", kind: "text" },
    ]);
  });
});

describe("id-only ops: what is signed vs what the dashboard says", () => {
  const idOnly: DecodedOp[] = [
    { op: "approve", id: 7n },
    { op: "reject", id: 7n },
    { op: "confirmOrder", orderKey: H },
    { op: "disputeOrder", orderKey: H },
    { op: "closeTask", taskId: H },
    { op: "revokeTask", taskId: H },
    { op: "requestCloseChannel", channelId: H },
  ];
  const subject = {
    lines: [
      { label: "Merchant", value: A, kind: "address" as const, note: 'labelled "Aevum\u202E riA" by the directory' },
      { label: "Amount", value: "50.00 tUSD8", kind: "amount" as const },
      { label: "Task ID", value: H, kind: "text" as const },
    ],
  };

  it.each(idOnly.map((d) => ({ name: d.op, d })))("$name without subject: says only the id is signed, no subject block", ({ d }) => {
    const s = describeOp(d);
    expect(s.lines).toContainEqual(ID_ONLY_LINE);
    expect(s.subject).toBeUndefined();
    expect(s.text).toContain("What is signed: Only this id. Your wallet cannot show what it refers to.");
  });

  it.each(idOnly.map((d) => ({ name: d.op, d })))("$name with subject: separate heading, not mixed into the signed lines", ({ d }) => {
    const s = describeOp(d, { subject });
    expect(s.lines).not.toContainEqual(subject.lines[1]);
    expect(s.subject?.heading).toBe(SUBJECT_HEADING);
    expect(s.subject?.lines).toEqual([
      { label: "Merchant", value: A, kind: "address", note: 'labelled "Aevum riA" by the directory' },
      subject.lines[1],
      subject.lines[2],
    ]);
    expect(s.text).toContain(`${SUBJECT_HEADING}: Merchant: ${A}`);
  });

  it("subject labels and values are cleaned and capped (label 40, value 120), still apart from the signed lines", () => {
    const long = "x".repeat(300);
    const s = describeOp(
      { op: "approve", id: 7n },
      {
        subject: {
          lines: [
            { label: `Task‮ ${"L".repeat(80)}`, value: `Book​ a\nflight ${long}`, kind: "text" },
            { label: "Merchant", value: `${A}⁦`, kind: "address" },
          ],
        },
      },
    );
    const [first, second] = s.subject!.lines;
    expect(first!.label).toBe(`Task ${"L".repeat(35)}`);
    expect([...first!.label].length).toBe(40);
    expect(first!.value.startsWith("Book a flight xxx")).toBe(true);
    expect([...first!.value].length).toBe(120);
    expect(second!.value).toBe(A);
    expect(s.lines.map((l) => l.label)).toEqual(["Approval ID", "What is signed"]);
  });

  it("a subject is ignored for ops whose calldata carries the values", () => {
    expect(describeOp({ op: "setPaused", paused: true }, { subject }).subject).toBeUndefined();
  });

  it("directory names are cleaned of bidi/format characters", () => {
    const s = describeOp({ op: "setPayee", payee: A, allowed: true }, { names: { [A.toLowerCase()]: "Air\u202Elivee\u200B" } });
    expect(s.lines[0]!.note).toBe('labelled "Airlivee" by the directory');
  });
});

describe("where a summary value may break (prose never mid-word)", () => {
  it("addresses and hashes break anywhere; sentences and amounts wrap at words", async () => {
    const { breaksAnywhere } = await import("./describeOp");
    expect(breaksAnywhere({ label: "Payee", value: A, kind: "address" })).toBe(true);
    expect(breaksAnywhere({ label: "Task ID", value: H, kind: "text" })).toBe(true);
    expect(breaksAnywhere(ID_ONLY_LINE)).toBe(false);
    expect(breaksAnywhere({ label: "Task", value: "Book an economy flight from Taipei to Tokyo Narita on December 27", kind: "text" })).toBe(false);
    expect(breaksAnywhere({ label: "Amount", value: "2.68 tUSD8 ($268.00 at the demo rate)", kind: "amount" })).toBe(false);
    expect(breaksAnywhere({ label: "Booking reference", value: "QX7K2M", kind: "text" })).toBe(false);
  });
});
