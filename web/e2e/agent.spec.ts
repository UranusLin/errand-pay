import { readFileSync } from "node:fs";
import path from "node:path";
import { expect, test, type Locator, type Page, type Route } from "@playwright/test";
import { encodeFunctionData, keccak256, type Hex } from "viem";
import { generatePrivateKey } from "viem/accounts";
import { constraintsHash, intentStructHash } from "../src/lib/agent";
import { usdToBase } from "../src/lib/amount";
import { VAULT_OWNER_ABI } from "../src/lib/vaultAbi";
import { installTestWallet, type TestWallet } from "./wallet";

/**
 * Agent pages. The e2e stack runs with the agent disabled (no LLM, no merchant), so:
 *  1. against the real stack: empty states and the 503 agent-unavailable copy;
 *  2. FIXTURE MODE: a real sign-in and a real vault (so the signing checks run for real), with
 *     Playwright route interception serving recorded agent JSON (web/e2e/fixtures/, shaped
 *     exactly like docs/api.md) and a scripted step stream: search → blocked at ShadyFly →
 *     quote at Aevum Air → needs approval → approved (in the UI, signed by the test wallet) →
 *     paid → order fulfilled → succeeded.
 */

const SHOTS = path.join(import.meta.dirname, "screenshots");
const WRITE_SHOTS = process.env.E2E_SCREENSHOTS === "1";
const FX = JSON.parse(readFileSync(path.join(import.meta.dirname, "fixtures", "agent-fixtures.json"), "utf8"));
const STEPS = JSON.parse(readFileSync(path.join(import.meta.dirname, "fixtures", "agent-steps.json"), "utf8")) as {
  scenes: Record<"running" | "blocked" | "approval" | "succeeded", number>;
  steps: { seq: number; kind: string; payload: unknown; createdAt: string }[];
};

const SIZES = [
  ["desktop", 1440, 900],
  ["mobile", 390, 844],
] as const;
/** Signing summaries are also checked at 1920 and 1280 (word wrapping in narrow columns). */
const SUMMARY_SIZES = [...SIZES, ["wide", 1920, 1080], ["laptop", 1280, 800]] as const;

async function shoot(page: Page, name: string, opts: { fullPage?: boolean; focus?: Locator; sizes?: readonly (readonly [string, number, number])[] } = {}) {
  if (!WRITE_SHOTS) return;
  for (const scheme of ["light", "dark"] as const) {
    for (const [label, width, height] of opts.sizes ?? SIZES) {
      await page.setViewportSize({ width, height });
      await page.emulateMedia({ colorScheme: scheme, reducedMotion: "reduce" });
      await page.waitForTimeout(200);
      if (opts.focus) await opts.focus.evaluate((el) => el.scrollIntoView({ block: "center" }));
      await page.screenshot({ path: path.join(SHOTS, `${name}-${scheme}-${label}.png`), fullPage: opts.fullPage ?? true, animations: "disabled" });
    }
  }
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.emulateMedia({ colorScheme: "light", reducedMotion: "no-preference" });
}

async function noHorizontalScroll(page: Page, width = 360) {
  await page.setViewportSize({ width, height: 780 });
  await page.waitForTimeout(150);
  const { scroll, client, culprits } = await page.evaluate(() => {
    const cw = document.documentElement.clientWidth;
    const wide = [...document.querySelectorAll("body *")]
      .filter((el) => el.getBoundingClientRect().right > cw + 1 && el.children.length === 0)
      .slice(0, 5)
      .map((el) => `${el.tagName.toLowerCase()}.${String(el.className).slice(0, 60)} "${(el.textContent ?? "").slice(0, 40)}"`);
    return { scroll: document.documentElement.scrollWidth, client: cw, culprits: wide };
  });
  expect(scroll, `horizontal overflow at ${width}px: ${culprits.join(" | ")}`).toBeLessThanOrEqual(client);
  await page.setViewportSize({ width: 1440, height: 900 });
}

async function signIn(page: Page, wallet: TestWallet, createVault: boolean): Promise<Hex | null> {
  await page.goto("/vault");
  await page.getByRole("button", { name: "Connect wallet" }).click();
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  if (!createVault) {
    await expect(page.getByRole("button", { name: "Create vault" })).toBeVisible();
    return null;
  }
  await page.getByRole("button", { name: "Create vault" }).click();
  await expect(page.getByTestId("vault-balance")).toBeVisible({ timeout: 90_000 });
  void wallet;
  return (await page.getByTestId("fund-address").textContent())!.trim() as Hex;
}

test("agent disabled on the stack: empty states and the agent-unavailable copy", async ({ page }) => {
  const wallet = await installTestWallet(page, generatePrivateKey());
  await signIn(page, wallet, false);

  await page.getByRole("link", { name: "Tasks", exact: true }).click();
  await expect(page.getByTestId("agent-unavailable")).toContainText("The agent is not configured on this server.");
  await expect(page.getByText(/ANTHROPIC|ERRAND_AGENT/)).toHaveCount(0); // detail (env var names) is never shown

  // Without a vault there is no draft request: the page explains and links to the vault.
  await page.getByTestId("new-task").first().click();
  await page.waitForURL("**/tasks/new");
  await expect(page.getByTestId("vault-required")).toContainText("Create your vault first.");
  await expect(page.getByTestId("draft-submit")).toHaveCount(0);
  await page.getByTestId("vault-required").getByRole("link", { name: "Set up your vault" }).click();
  await page.waitForURL("**/vault");

  // With a vault, drafting reaches the server, which says the agent is off.
  await page.getByRole("button", { name: "Create vault" }).click();
  await expect(page.getByTestId("vault-balance")).toBeVisible({ timeout: 90_000 });
  await page.goto("/tasks/new");
  await page.getByRole("button", { name: /Book an economy flight/ }).click();
  await expect(page.getByTestId("prompt-input")).toHaveValue("Book an economy flight TPE→NRT on 12/20, budget 300");
  await page.getByTestId("draft-submit").click();
  await expect(page.getByTestId("draft-error")).toContainText("The agent is not configured on this server.");
  await expect(page.getByText(/ANTHROPIC|ERRAND_AGENT/)).toHaveCount(0);

  await page.goto("/approvals");
  await expect(page.getByTestId("approvals-empty")).toContainText("Nothing waits for you.");
  await noHorizontalScroll(page);

  await page.goto("/orders");
  await expect(page.getByTestId("orders-empty")).toContainText("No orders yet.");
  await noHorizontalScroll(page);
  expect(wallet.sendTransactionCalls).toBe(0);
});

/* ------------------------------------------------------------------ fixture mode */

type Scene = keyof typeof STEPS.scenes;

interface FixtureState {
  /** Set if the console ever asked for steps/stream of the unsigned task (it must not). */
  unsignedStreamed?: boolean;
  /** Serve an empty task list (the /tasks empty state). */
  noTasks: boolean;
  vault: Hex;
  scene: Scene;
  approved: boolean;
  created: boolean;
  relayed: string[];
  /** The cancelled-with-payment task's vault task was closed from the console. */
  closed: boolean;
}

const json = (route: Route, body: unknown, status = 200) =>
  route.fulfill({ status, contentType: status >= 400 ? "application/problem+json" : "application/json", body: JSON.stringify(body) });

function typedFor(vault: Hex, data: Hex, nowS: number) {
  const deadline = String(nowS + 600);
  const nonce = String(nowS);
  return {
    typedData: {
      types: {
        EIP712Domain: [
          { name: "name", type: "string" },
          { name: "version", type: "string" },
          { name: "chainId", type: "uint256" },
          { name: "verifyingContract", type: "address" },
        ],
        OwnerOp: [
          { name: "dataHash", type: "bytes32" },
          { name: "nonce", type: "uint256" },
          { name: "deadline", type: "uint64" },
        ],
      },
      primaryType: "OwnerOp",
      domain: { name: "AgentVault", version: "1", chainId: 44005, verifyingContract: vault },
      message: { dataHash: keccak256(data), nonce, deadline },
    },
    nonce,
    deadline,
    data,
  };
}

function taskView(fx: FixtureState) {
  const now = Date.now();
  const base = { ...FX.task, expiresAt: new Date(now + 25 * 60_000).toISOString(), createdAt: new Date(now - 90_000).toISOString() };
  switch (fx.scene) {
    case "approval":
      return fx.approved ? base : { ...base, status: "waiting_approval", displayStatus: "waiting_approval" };
    case "succeeded":
      return { ...base, status: "succeeded", displayStatus: "succeeded", result: FX.result };
    default:
      return base;
  }
}

function sse(steps: typeof STEPS.steps, end: string | null) {
  const out = steps.map((s) => `id: ${s.seq}\nevent: ${s.kind}\ndata: ${JSON.stringify(s)}\n\n`);
  if (end) out.push(`event: end\ndata: ${JSON.stringify({ status: end })}\n\n`);
  return `: connected\n\n${out.join("")}`;
}

async function installFixtures(page: Page, fx: FixtureState) {
  const visible = () => STEPS.steps.filter((s) => s.seq <= STEPS.scenes[fx.scene]);
  const id = FX.taskUuid as string;

  await page.route("**/api/v1/agent/merchants", (r) => json(r, FX.merchants));
  // The vault's indexed payee list (also the session probe): Aevum Air allowed, ShadyFly not.
  await page.route("**/api/v1/payees", (r) => json(r, { items: [{ payee: FX.merchants.items[0].merchant, allowed: true }] }));
  await page.route(/\/api\/v1\/agent\/tasks(\?.*)?$/, (r) => {
    if (r.request().method() === "POST") return json(r, FX.draft);
    if (fx.noTasks) return json(r, { items: [] });
    return json(r, { items: fx.created ? [taskView(fx), ...FX.otherTasks] : FX.otherTasks });
  });
  await page.route(`**/api/v1/agent/tasks/${id}`, (r) => json(r, taskView(fx)));
  // Ended tasks whose vault task is open on chain:
  //  - cancelledTask: created on chain after it was cancelled here (chainTaskNote: true) → orphan box;
  //  - cancelledPaidTask: cancelled with a payment awaiting approval (chainTaskNote: false) → the
  //    normal Close card and the payment banner; closing it is relayed and then reads closed;
  //  - legacyOrphanTask: an older server (no chainTaskNote) with the chain_task_open step → orphan box.
  const ended: [{ id: string; taskId: string }, unknown[], string][] = [
    [FX.cancelledTask, [], "4000000"],
    [FX.cancelledPaidTask, FX.cancelledPaidSteps, "3000000"],
    [FX.legacyOrphanTask, FX.legacyOrphanSteps, "3500000"],
  ];
  for (const [t, steps, budget] of ended) {
    await page.route(`**/api/v1/agent/tasks/${t.id}`, (r) =>
      json(r, t.id === FX.cancelledPaidTask.id && fx.closed ? { ...t, chainTaskOpen: false } : t),
    );
    await page.route(`**/api/v1/tasks/${t.taskId}`, (r) => {
      const status = t.id === FX.cancelledPaidTask.id && fx.closed ? "closed" : "open";
      return json(r, { taskId: t.taskId, sessionKey: FX.task.sessionAddress, budget, spent: "0", expiry: 1893456000, intentHash: `0x${"ee".repeat(32)}`, status });
    });
    await page.route(new RegExp(`/api/v1/agent/tasks/${t.id}/(steps|stream)`), (r) => json(r, { items: steps, next: steps.length }));
  }
  // A task that was confirmed but never signed (nothing on chain).
  const unsigned = FX.unsignedTask as { id: string; taskId: string };
  await page.route(`**/api/v1/agent/tasks/${unsigned.id}`, (r) =>
    json(r, { ...FX.unsignedTask, expiresAt: new Date(Date.now() + 25 * 60_000).toISOString(), createdAt: new Date(Date.now() - 600_000).toISOString() }),
  );
  await page.route(`**/api/v1/tasks/${unsigned.taskId}`, (r) => json(r, { type: "urn:errand:problem:not-found", title: "Not Found", status: 404, detail: "x" }, 404));
  await page.route(new RegExp(`/api/v1/agent/tasks/${unsigned.id}/(steps|stream)`), (r) => {
    fx.unsignedStreamed = true;
    if (r.request().url().includes("/stream")) {
      return r.fulfill({ status: 200, headers: { "content-type": "text/event-stream" }, body: ": connected\n\n" });
    }
    return json(r, { items: [], next: 0 });
  });
  await page.route(`**/api/v1/agent/tasks/${id}/confirm`, (r) => {
    const body = r.request().postDataJSON() as {
      merchants: string[];
      budgetUsd: string;
      maxPerPurchaseUsd: string;
      expiryMinutes: number;
      constraints: Parameters<typeof constraintsHash>[0];
    };
    const nowS = Math.floor(Date.now() / 1000);
    const expiry = nowS + body.expiryMinutes * 60;
    const intent = {
      taskId: FX.chainTaskId,
      sessionKey: FX.task.sessionAddress,
      budget: usdToBase(body.budgetUsd, "0.01"),
      hotAllowance: 0n,
      expiry: BigInt(expiry),
      merchants: body.merchants,
      maxPerPurchase: usdToBase(body.maxPerPurchaseUsd, "0.01"),
      // What the Go side computes: keccak256 of the canonical constraints JSON.
      constraintsHash: constraintsHash(body.constraints),
    };
    const data = encodeFunctionData({ abi: VAULT_OWNER_ABI, functionName: "createTask", args: [intent] } as Parameters<typeof encodeFunctionData>[0]);
    return json(r, {
      taskId: FX.chainTaskId,
      sessionKey: FX.task.sessionAddress,
      intentHash: intentStructHash({
        ...intent,
        budget: intent.budget.toString(),
        hotAllowance: "0",
        expiry: String(expiry),
        maxPerPurchase: intent.maxPerPurchase.toString(),
      }),
      budget: intent.budget.toString(),
      maxPerPurchase: intent.maxPerPurchase.toString(),
      expiry,
      merchants: body.merchants,
      rate: "0.01",
      prepared: typedFor(fx.vault, data, nowS),
    });
  });
  await page.route(new RegExp(`/api/v1/agent/tasks/${id}/steps`), (r) => {
    const after = Number(new URL(r.request().url()).searchParams.get("after") ?? 0);
    const items = visible().filter((s) => s.seq > after);
    return json(r, { items, next: items.at(-1)?.seq ?? after });
  });
  await page.route(new RegExp(`/api/v1/agent/tasks/${id}/stream`), (r) => {
    const after = Number(new URL(r.request().url()).searchParams.get("after") ?? 0);
    const end = fx.scene === "succeeded" ? "succeeded" : null;
    // Each response closes (route.fulfill cannot hold a stream open). When nothing is new, the
    // last step is sent again: a duplicate the client ignores, but an event, like a live stream's.
    const fresh = visible().filter((s) => s.seq > after);
    const events = fresh.length ? fresh : visible().slice(-1);
    return r.fulfill({ status: 200, headers: { "content-type": "text/event-stream", "cache-control": "no-cache" }, body: sse(events, end) });
  });
  await page.route(/\/api\/v1\/agent\/orders\/0x[0-9a-fA-F]{64}$/, (r) => {
    const key = r.request().url().split("/").pop()!.toLowerCase();
    const m = FX.merchantOrders[key];
    return m ? json(r, m) : json(r, { type: "urn:errand:problem:not-found", title: "Not Found", status: 404, detail: "x" }, 404);
  });
  await page.route(`**/api/v1/tasks/${FX.chainTaskId}`, (r) => {
    const spent = fx.scene === "approval" || fx.scene === "succeeded" ? "2680000" : "0";
    return json(r, { taskId: FX.chainTaskId, sessionKey: FX.task.sessionAddress, budget: "3000000", spent, expiry: 1893456000, intentHash: `0x${"ee".repeat(32)}`, status: "open" });
  });
  await page.route(/\/api\/v1\/approvals(\?.*)?$/, (r) => {
    const pendingNow = fx.scene === "approval" && !fx.approved;
    // The pending one carries the API's times (createdAt / expiresAt); the history one does not.
    const createdAt = Math.floor(Date.now() / 1000) - 300;
    const pending = pendingNow ? [{ ...FX.approvalPending, createdAt, expiresAt: createdAt + 86_400 }] : [];
    const decided = fx.approved ? [{ ...FX.approvalPending, status: "approved" }, ...FX.approvalHistory] : FX.approvalHistory;
    const status = new URL(r.request().url()).searchParams.get("status");
    return json(r, { items: status === "pending" ? pending : [...pending, ...decided] });
  });
  await page.route("**/api/v1/orders", (r) => {
    // The fulfilled order carries the API's times (window still open); the others do not.
    const nowS = Math.floor(Date.now() / 1000);
    const items = (FX.orders.items as { status: string; orderKey: string }[]).map((o) =>
      o.orderKey === FX.windowClosedOrderKey
        ? { ...o, fulfilledAt: nowS - 2 * 86_400, disputeWindowEndsAt: nowS - 86_400 }
        : o.status === "fulfilled"
          ? { ...o, fulfilledAt: nowS - 600, disputeWindowEndsAt: nowS + 50 * 60 }
          : o,
    );
    return json(r, { items: fx.scene === "succeeded" ? items : items.filter((o) => o.orderKey !== FX.orderKey) });
  });
  await page.route("**/api/v1/vault/ops/prepare", (r) => {
    const req = r.request().postDataJSON() as { op: string; params: { id?: string; taskId?: string } };
    if (req.op !== "approve" && req.op !== "reject" && req.op !== "closeTask") return r.continue();
    const args = req.op === "closeTask" ? [req.params.taskId] : [BigInt(req.params.id!)];
    const data = encodeFunctionData({ abi: VAULT_OWNER_ABI, functionName: req.op, args } as Parameters<typeof encodeFunctionData>[0]);
    return json(r, typedFor(fx.vault, data, Math.floor(Date.now() / 1000)));
  });
  await page.route("**/api/v1/vault/ops", (r) => {
    const body = r.request().postDataJSON() as { data: string };
    const sel = body.data.slice(0, 10);
    const approveSel = encodeFunctionData({ abi: VAULT_OWNER_ABI, functionName: "approve", args: [1n] }).slice(0, 10);
    const closeSel = encodeFunctionData({ abi: VAULT_OWNER_ABI, functionName: "closeTask", args: [FX.chainTaskId] }).slice(0, 10);
    const txId = sel === approveSel ? "fx-approve" : sel === closeSel ? "fx-close" : "fx-create";
    if (txId === "fx-approve") fx.approved = true;
    else if (txId === "fx-close") fx.closed = true;
    else fx.created = true;
    fx.relayed.push(txId);
    return json(r, { id: txId, status: "queued", txHash: null });
  });
  await page.route(/\/api\/v1\/txs\/fx-/, (r) => json(r, { id: r.request().url().split("/").pop(), status: "mined", txHash: `0x${"9f".repeat(32)}`, kind: "ownerOp" }));
}

test("fixture mode: draft → sign → live console (blocked, approval, booked) → approvals → orders", async ({ page }) => {
  test.setTimeout(420_000);
  const wallet = await installTestWallet(page, generatePrivateKey());
  const consoleErrors: string[] = [];
  page.on("console", (m) => {
    if (m.type() === "error") consoleErrors.push(m.text());
  });
  const vault = (await signIn(page, wallet, true))!;
  const fx: FixtureState = { noTasks: true, vault, scene: "running", approved: false, created: false, relayed: [], closed: false };
  await installFixtures(page, fx);

  // Tasks list: the empty state, then earlier tasks.
  await page.goto("/tasks");
  await expect(page.getByTestId("tasks-empty")).toContainText("No tasks yet.");
  fx.noTasks = false;
  await page.reload();
  await expect(page.getByTestId("task-row")).toHaveCount(2);

  // A confirmed task with no signature seen from this browser (maybe signed elsewhere): it must
  // not claim "nothing is on chain" and must not offer Discard; no stream, no meter, no "Working".
  await page.goto(`/tasks/${FX.unsignedTask.id}`);
  await expect(page.getByTestId("task-unknown")).toContainText("No signature seen from this browser.");
  await expect(page.getByTestId("task-unknown")).toContainText("If you just signed, this page updates when the transaction is indexed.");
  await expect(page.getByTestId("task-unknown")).toContainText("Otherwise this task expires on its own at");
  await expect(page.locator('[data-status="awaiting_signature"]')).toContainText("Waiting for your signature");
  await expect(page.getByText("Nothing is on chain")).toHaveCount(0);
  await expect(page.getByRole("button", { name: /Discard/ })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Cancel run" })).toHaveCount(0);
  await expect(page.getByText("Working")).toHaveCount(0);
  await expect(page.getByTestId("task-meter")).toHaveCount(0);
  expect(fx.unsignedStreamed ?? false).toBe(false);

  // Every other awaiting_signature mode this tab can be in: honest copy, never a Discard control
  // and never "Nothing is on chain" (an unsigned task expires on its own).
  const seed = async (attempts: Record<string, { txId: string | null; stage: string }>) => {
    await page.evaluate(
      ([k, v]) => sessionStorage.setItem("errand.signedTasks.v2", JSON.stringify({ [k]: { at: Date.now(), attempts: v } })),
      [`${wallet.address.toLowerCase()}|${FX.unsignedTask.id}`, attempts] as const,
    );
    await page.reload();
  };
  for (const [attempts, testId, text] of [
    [{ a1: { txId: null, stage: "stopped" } }, "task-not-signed-here", "You did not sign this task in this browser."],
    [{ a1: { txId: null, stage: "in-flight" } }, "task-starting-box", "Your signature may have been sent."],
    [{ a1: { txId: null, stage: "in-flight" }, a2: { txId: null, stage: "stopped" } }, "task-starting-box", "Your signature may have been sent."],
    [{ a1: { txId: "fx-unsigned", stage: "failed" } }, "task-not-started", "If you did not sign elsewhere, nothing was created."],
  ] as const) {
    await seed(attempts);
    await expect(page.getByTestId(testId)).toContainText(text);
    await expect(page.getByRole("button", { name: /Discard|Sign again/ })).toHaveCount(0);
    await expect(page.getByText("Nothing is on chain")).toHaveCount(0);
  }
  await page.evaluate(() => sessionStorage.removeItem("errand.signedTasks.v2"));
  await page.goto("/tasks");

  // Cancelled here, created on chain anyway (chainTaskNote): a prominent box with Close task.
  await page.goto(`/tasks/${FX.cancelledTask.id}`);
  await expect(page.getByTestId("chain-task-open")).toContainText("This task exists on chain. Close it to reclaim its budget.");
  await expect(page.getByTestId("chain-task-open")).toContainText("It was created on chain after it ended here");
  await expect(page.getByTestId("chain-task-open").getByRole("button", { name: "Close task" })).toBeVisible();
  await shoot(page, "task-console-orphan", { fullPage: false });

  // An older server (no chainTaskNote): the chain_task_open step is the evidence.
  await page.goto(`/tasks/${FX.legacyOrphanTask.id}`);
  await expect(page.getByTestId("chain-task-open")).toContainText("This task exists on chain. Close it to reclaim its budget.");

  // Cancelled with a payment awaiting approval, its vault task open but no orphan note: the normal
  // Close card (no "created after it ended" wording) and the payment banner, as for a failed run.
  await page.goto(`/tasks/${FX.cancelledPaidTask.id}`);
  await expect(page.getByTestId("task-failure")).toContainText("The run was cancelled");
  await expect(page.getByTestId("failure-payment")).toContainText("A payment may still be pending.");
  await expect(page.getByTestId("failure-payment").getByRole("link", { name: "Check approvals" })).toHaveAttribute("href", "/approvals");
  await expect(page.getByTestId("chain-task-open")).toHaveCount(0);
  await expect(page.getByText("created on chain after it ended here")).toHaveCount(0);
  const closeCard = page.getByTestId("close-task");
  await expect(closeCard).toContainText("Its vault task is still open on chain. Close it to reclaim the unspent budget.");
  await shoot(page, "task-console-cancelled", { fullPage: false });
  // Close it: one click, then the chain read says closed and the affordance is gone.
  wallet.signDelayMs = WRITE_SHOTS ? 40_000 : 800;
  // The run is over: an undecided request is decided on the Approvals page.
  await expect(page.getByTestId("approval-ended")).toContainText("This run has ended. Decide this request on the Approvals page.");
  await expect(closeCard.getByRole("button", { name: "Close task" })).toBeEnabled(); // after the vault read
  await closeCard.getByRole("button", { name: "Close task" }).click();
  await expect(closeCard.getByRole("button", { name: "Close task" })).toBeDisabled();
  // The summary is too long for the narrow card: it is shown full-width in the main column.
  await expect(page.getByTestId("close-summary").getByRole("heading")).toHaveText("You are closing a task.");
  await expect(closeCard.getByTestId("op-summary")).toHaveCount(0);
  await shoot(page, "task-console-close-summary", { fullPage: false, focus: page.getByTestId("close-summary"), sizes: SUMMARY_SIZES });
  wallet.signDelayMs = 0;
  await expect(closeCard.locator('[data-op-state="indexed"]')).toContainText("Task closed. Its unspent budget is free again.", { timeout: 90_000 });
  await expect(closeCard.getByRole("button", { name: "Close task" })).toHaveCount(0);
  await expect(page.getByText("The vault task is closed on chain.")).toBeVisible();
  expect(fx.relayed).toContain("fx-close");
  await page.goto("/tasks");

  // Compose → draft.
  await page.getByTestId("new-task").first().click();
  await page.getByRole("button", { name: /Book an economy flight/ }).click();
  await page.getByTestId("draft-submit").click();
  const form = page.getByTestId("intent-form");
  await expect(form).toBeVisible();
  await expect(page.getByTestId("budget-input")).toHaveValue("300.00");
  // The AI's assumptions read as a calm list, not as unanswered questions.
  await expect(page.getByTestId("draft-assumptions")).toContainText("Assumptions the AI made");
  await expect(page.getByTestId("draft-assumptions")).toContainText("Up to 1 stop — change if needed");
  await expect(page.getByTestId("draft-assumptions")).toContainText("Economy, 1 adult - change if needed");
  await expect(page.getByTestId("draft-questions")).toHaveCount(0);
  await expect(page.getByTestId("expiry-input")).toHaveValue("60");
  await expect(page.getByTestId("origin-input")).toHaveValue("TPE");
  await expect(form.getByText("$300.00 → 3.00 tUSD8 (demo rate 1:100)").first()).toBeVisible();
  await expect(page.getByTestId("merchant-ShadyFly")).toBeDisabled();

  // Live validation.
  await page.getByTestId("max-input").fill("301");
  await expect(form.getByText("Can't be more than the budget.")).toBeVisible();
  await page.getByTestId("max-input").fill("300");

  // The blocked-purchase demo makes ShadyFly selectable and pre-selects it.
  await page.getByTestId("blocked-demo").check();
  await expect(page.getByTestId("merchant-ShadyFly")).toBeChecked();
  await expect(form.getByText("Nothing can be paid to it: your vault will refuse on chain.")).toBeVisible();
  await expect(page.getByTestId("funding-balance")).toContainText("Your vault holds 0.00 tUSD8; this task could spend up to 3.00 tUSD8.");
  await expect(page.getByTestId("funding-balance").getByRole("link", { name: "Fund your vault" })).toHaveAttribute("href", "/vault#fund");
  await noHorizontalScroll(page);
  await shoot(page, "task-new-draft");

  // Sign: the summary leads with the budget and lists both merchants in full; technical lines
  // sit under the collapsed Details.
  await expect(page.getByTestId("allowlist-checking")).toHaveCount(0);
  wallet.signDelayMs = WRITE_SHOTS ? 40_000 : 2500;
  await page.getByTestId("confirm-task").click();
  const summary = page.getByTestId("op-summary");
  await expect(page.getByRole("heading", { name: "You are authorising up to $300.00 (= 3.00 tUSD8) for this task." })).toBeFocused();
  await expect(summary).toContainText("0x15d34AAf54267DB7D7c367839AAf71A00a2C6A65");
  await expect(summary).toContainText("0x90F79bf6EB2c4f870365E785982E1f101E93b906");
  await expect(summary).toContainText("This sends nothing from your wallet.");
  await expect(summary).toContainText("this task names a merchant your vault does not allow. Nothing can be paid to it.");
  await expect(summary).toContainText('labelled "ShadyFly" by the directory; NOT on your allowlist: your vault will block payments to it');
  await expect(summary).toContainText('labelled "Aevum Air" by the directory; on your allowlist');
  await expect(summary).toContainText("$300.00 at 1 USD = 0.01 tUSD8 (demo rate 1:100)");
  // The task's expiry in local time (the test browser's zone), the UTC value under Details.
  await expect(summary).toContainText(/Task expires\s*\d{4}-\d{2}-\d{2} \d{2}:\d{2} \S+ \(in 60 min\)/);
  await expect(page.getByTestId("op-summary-details").locator("summary")).toHaveText("Details: session key, hot allowance, IDs, UTC expiry");
  await expect(page.getByTestId("op-summary-details")).toContainText(/Task expires \(UTC\)\s*\d{4}-\d{2}-\d{2} \d{2}:\d{2} UTC/);
  await expect(page.getByTestId("op-summary-text")).toHaveCount(0);
  await shoot(page, "task-new-summary");
  wallet.signDelayMs = 0;

  // On chain → the console.
  await page.waitForURL(`**/tasks/${FX.taskUuid}`, { timeout: 60_000 });
  expect(fx.relayed).toContain("fx-create");
  await expect(page.getByTestId("task-prompt")).toHaveText(FX.prompt);
  await expect(page.getByTestId("tool-search_flights")).toHaveCount(2);
  await expect(page.getByTestId("tool-search_flights").nth(1)).toContainText("AV 802");
  await expect(page.getByTestId("task-meter")).toContainText("3.00 tUSD8");
  await shoot(page, "task-console-running");

  // Blocked by the vault.
  fx.scene = "blocked";
  const blocked = page.getByTestId("payment-blocked");
  await expect(blocked).toBeVisible({ timeout: 20_000 });
  await expect(blocked).toContainText("Blocked by your vault");
  await expect(blocked).toContainText("NotAllowedPayee");
  await expect(blocked).toContainText("No money moved.");
  await expect(blocked).toContainText("0x15d34AAf54267DB7D7c367839AAf71A00a2C6A65");
  await shoot(page, "task-console-blocked", { fullPage: false, focus: blocked });

  // Needs approval → approve inline.
  fx.scene = "approval";
  const ask = page.getByTestId("payment-needs-approval");
  await expect(ask).toBeVisible({ timeout: 20_000 });
  await expect(ask.getByRole("button", { name: "Approve" })).toBeEnabled({ timeout: 20_000 });
  await expect(page.getByTestId("approval-banner")).toContainText("The agent is waiting for you.");
  await shoot(page, "task-console-approval", { fullPage: false, focus: ask });
  await expect(page.getByTestId("reconnecting")).toHaveCount(0);

  // The Approvals page (the "approve on your phone" moment) shows the same request.
  await page.goto("/approvals");
  await expect(page.getByTestId("approvals-badge")).toHaveText(/1/);
  const card = page.getByTestId("approval-card");
  await expect(card).toContainText("2.68 tUSD8");
  await expect(card).toContainText("$268.00");
  await expect(card).toContainText(FX.prompt);
  await expect(card).toContainText("5 min ago"); // the API's createdAt
  await expect(card).toContainText(/expires in 23 h/);
  await expect(card).toContainText("0x90F79bf6EB2c4f870365E785982E1f101E93b906");
  await noHorizontalScroll(page);
  await shoot(page, "approvals");

  // Approve inline in the console (the same control as on the Approvals page).
  await page.goto(`/tasks/${FX.taskUuid}`);
  const row = page.getByTestId("payment-needs-approval");
  await expect(row.getByRole("button", { name: "Approve" })).toBeEnabled({ timeout: 20_000 });
  wallet.signDelayMs = WRITE_SHOTS ? 40_000 : 1500;
  await row.getByRole("button", { name: "Approve" }).click();
  await expect(row.getByRole("button", { name: "Reject" })).toBeDisabled();
  const sum = row.getByTestId("op-summary");
  await expect(sum.getByRole("heading")).toHaveText("You are approving payment request #1.");
  const subject = sum.getByTestId("op-summary-subject");
  await expect(subject).toContainText("From the dashboard (not part of the signature)");
  await expect(subject).toContainText("0x90F79bf6EB2c4f870365E785982E1f101E93b906");
  await expect(subject).toContainText("2.68 tUSD8 ($268.00 at the demo rate)");
  await expect(subject).toContainText(FX.prompt);
  await shoot(page, "task-console-approve-summary", { fullPage: false, focus: sum, sizes: SUMMARY_SIZES });
  wallet.signDelayMs = 0;
  // Indexed: the request left the pending list, the agent has not written `paid` yet.
  await expect(row.getByTestId("approval-decided")).toContainText("Approved. Waiting for the agent to continue…", { timeout: 90_000 });
  await expect(row.locator('[data-op-state="indexed"]')).toContainText("Approved. The agent continues.");
  await expect(page.getByTestId("approval-banner")).toHaveCount(0);
  await expect(page.getByText("Paused until you decide on the purchase above")).toHaveCount(0);
  expect(fx.relayed).toContain("fx-approve");

  await page.goto("/approvals");
  await expect(page.getByTestId("approvals-empty")).toBeVisible();
  await expect(page.getByTestId("approvals-badge")).toHaveCount(0);
  await expect(page.getByTestId("approvals-history")).toContainText("Approved");

  // Back to the console: paid, booked.
  fx.scene = "succeeded";
  await page.goto(`/tasks/${FX.taskUuid}`);
  await expect(page.getByTestId("booking-reference")).toHaveText("QX7K2M");
  // The price is always on the result card (base units in the result, dual format).
  await expect(page.getByTestId("result-price")).toHaveText("$268.00 → 2.68 tUSD8 (demo rate 1:100)");
  // Approval path: the result has no payment tx hash (only the request tx was known).
  await expect(page.getByTestId("task-result").getByText(/Payment tx/)).toHaveCount(0);
  await expect(page.getByTestId("payment-paid")).toContainText("Aevum Air");
  // Approval path: the step's tx is the request, never labelled as the payment.
  await expect(page.getByTestId("payment-paid")).toContainText("Approval request tx");
  await expect(page.getByTestId("payment-paid")).not.toContainText("Payment tx");
  // Search tables show airports and local times, the date once.
  await expect(page.getByTestId("tool-search_flights").nth(1)).toContainText("TPE 08:30 → NRT 12:45");
  await expect(page.getByTestId("offers-caption").first()).toContainText("Departing 2026-12-20");
  await expect(page.getByTestId("payment-blocked")).toBeVisible();
  // Read top to bottom in the order it happened: blocked → waiting/approved → Paid.
  const rail = page.locator("[data-seq]");
  const seqs = (await rail.evaluateAll((els) => els.map((e) => Number(e.getAttribute("data-seq"))))) as number[];
  expect(seqs).toEqual([...seqs].sort((a, b) => a - b));
  const seqOf = async (l: Locator) => Number(await rail.filter({ has: l }).last().getAttribute("data-seq"));
  const blockedSeq = await seqOf(page.getByTestId("payment-blocked"));
  const approvedSeq = await seqOf(page.getByText("You approved request #1"));
  const paidSeq = await seqOf(page.getByTestId("payment-paid"));
  expect(blockedSeq).toBeLessThan(approvedSeq);
  expect(approvedSeq).toBeLessThan(paidSeq);
  await expect(page.getByTestId("close-task")).toContainText("Reclaim the unspent budget");
  await noHorizontalScroll(page);
  await shoot(page, "task-console-succeeded");

  // "View the order" lands on the order's row, highlighted.
  await page.getByTestId("task-result").getByRole("link", { name: "View the order" }).click();
  await page.waitForURL(`**/orders#order-${FX.orderKey}`);
  const target = page.locator(`[id="order-${FX.orderKey}"]`);
  await expect(target).toBeInViewport();
  await expect(target).toHaveAttribute("data-highlighted", "true");
  await expect(target).toContainText("QX7K2M");
  await page.goto(`/tasks/${FX.taskUuid}`);
  await expect(page.getByTestId("booking-reference")).toHaveText("QX7K2M");

  // A healthy run never shows the reconnect note.
  await expect(page.getByTestId("reconnecting")).toHaveCount(0);

  // Tasks list with the new task.
  await page.goto("/tasks");
  await expect(page.getByTestId("task-row")).toHaveCount(3);
  await shoot(page, "tasks-list");

  // Orders: escrow + merchant status joined; confirm/dispute while fulfilled.
  await page.goto("/orders");
  const rows = page.getByTestId("order-row");
  await expect(rows).toHaveCount(4);
  // The dispute window has closed on this one: the pill says Delivered, no confirm-or-dispute.
  const closedRow = page.locator(`[id="order-${FX.windowClosedOrderKey}"]`);
  await expect(closedRow.getByText("Delivered", { exact: true })).toBeVisible();
  await expect(closedRow).not.toContainText("confirm or dispute");
  await expect(closedRow.getByTestId("dispute-window")).toHaveText("The dispute window has closed. The payment settles to the merchant.");
  await expect(page.getByTestId("order-booking-ref").first()).toBeVisible();
  await expect(page.getByText("The airline did not accept the booking; the merchant refunds your vault.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Confirm receipt" })).toHaveCount(1);
  await expect(page.locator(`[id="order-${FX.orderKey}"]`).getByTestId("dispute-window")).toContainText("Dispute window ends in 50 min");
  await noHorizontalScroll(page);
  await shoot(page, "orders");

  expect(wallet.sendTransactionCalls).toBe(0);
  const csp = await page.evaluate(() => (window as unknown as { __csp: string[] }).__csp);
  expect(csp).toEqual([]);
  expect(consoleErrors.filter((e) => !/Failed to load resource/.test(e))).toEqual([]);
});
