import { readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import { expect, test, type Page } from "@playwright/test";
import { createWalletClient, http, parseAbi, type Hex } from "viem";
import { generatePrivateKey } from "viem/accounts";
import { privateKeyToAccount } from "viem/accounts";
import { installTestWallet } from "./wallet";

interface StackInfo {
  rpc: string;
  token: Hex;
  deployerPk: Hex;
}

const stack = JSON.parse(readFileSync(path.join(import.meta.dirname, ".stack.json"), "utf8")) as StackInfo;
const SHOTS = path.join(import.meta.dirname, "screenshots");
const PAYEE = "0x3C44CdDdB6a900fa2b585dd299e03d12FA4293BC"; // anvil #2

/** Funds the vault the way an owner would, but from Node: the browser wallet never sends. */
async function mintTo(to: Hex, amount: bigint) {
  const client = createWalletClient({ account: privateKeyToAccount(stack.deployerPk), transport: http(stack.rpc) });
  await client.writeContract({
    address: stack.token,
    abi: parseAbi(["function mint(address to, uint256 amount)"]),
    functionName: "mint",
    args: [to, amount],
    chain: null,
  });
}

/** Screenshots are committed for design review; write them only when asked (E2E_SCREENSHOTS=1). */
const WRITE_SHOTS = process.env.E2E_SCREENSHOTS === "1";

async function noHorizontalScroll(page: Page, width = 360) {
  await page.setViewportSize({ width, height: 780 });
  await page.waitForTimeout(100);
  const { scroll, client } = await page.evaluate(() => ({
    scroll: document.documentElement.scrollWidth,
    client: document.documentElement.clientWidth,
  }));
  expect(scroll, `horizontal overflow at ${width}px`).toBeLessThanOrEqual(client);
  await page.setViewportSize({ width: 1440, height: 900 });
}

async function shoot(page: Page, name: string) {
  if (!WRITE_SHOTS) return;
  for (const scheme of ["light", "dark"] as const) {
    for (const [label, width, height] of [
      ["desktop", 1440, 900],
      ["mobile", 390, 844],
    ] as const) {
      await page.setViewportSize({ width, height });
      await page.emulateMedia({ colorScheme: scheme, reducedMotion: "reduce" });
      await page.waitForTimeout(150);
      await page.screenshot({ path: path.join(SHOTS, `${name}-${scheme}-${label}.png`), fullPage: true, animations: "disabled" });
    }
  }
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.emulateMedia({ colorScheme: "light", reducedMotion: "no-preference" });
}

test("connect → sign in → create vault → rules → payee → reload, without the wallet ever sending", async ({ page }) => {
  const wallet = await installTestWallet(page, generatePrivateKey());
  const consoleErrors: string[] = [];
  page.on("console", (m) => {
    if (m.type() === "error") consoleErrors.push(m.text());
  });

  // Landing
  await page.goto("/");
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Send your AI on errands");
  await expect(page.getByText("Testnet demo").first()).toBeVisible();
  await noHorizontalScroll(page);
  await shoot(page, "landing");

  // Connect → /vault shows the sign-in gate
  await page.getByRole("button", { name: "Connect wallet" }).click();
  await page.waitForURL("**/vault");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();

  // No vault yet → create it (relayer deploys; the wallet signs nothing)
  const create = page.getByRole("button", { name: "Create vault" });
  await expect(create).toBeVisible();
  await create.click();
  await expect(page.getByTestId("vault-balance")).toBeVisible({ timeout: 90_000 });
  const vaultAddress = (await page.getByTestId("fund-address").textContent())!.trim() as Hex;
  expect(vaultAddress).toMatch(/^0x[0-9a-fA-F]{40}$/);

  // SSE through the production /api rewrite: not gzip-compressed, not buffered (the first event
  // arrives within 3 s; a compressed proxied stream delivered 0 bytes for seconds).
  const sse = await page.evaluate(async () => {
    const ctrl = new AbortController();
    const t0 = performance.now();
    const res = await fetch("/api/v1/stream?after=0:0", { signal: ctrl.signal, headers: { "Accept-Encoding": "gzip" } });
    const reader = res.body!.getReader();
    const dec = new TextDecoder();
    let text = "";
    let firstEventMs = -1;
    const deadline = t0 + 3000;
    while (performance.now() < deadline && firstEventMs < 0) {
      const chunk = await Promise.race([reader.read(), new Promise<null>((r) => setTimeout(() => r(null), Math.max(1, deadline - performance.now())))]);
      if (!chunk || chunk.done) break;
      text += dec.decode(chunk.value, { stream: true });
      if (/\nevent: /.test(`\n${text}`)) firstEventMs = Math.round(performance.now() - t0);
    }
    ctrl.abort();
    return {
      status: res.status,
      contentType: res.headers.get("content-type"),
      contentEncoding: res.headers.get("content-encoding"),
      cacheControl: res.headers.get("cache-control"),
      firstEventMs,
      head: text.slice(0, 160),
    };
  });
  console.log(`[sse-proof] ${JSON.stringify(sse)}`);
  // Manual proof only (never set in CI): hand the throwaway local session to curl.
  if (process.env.E2E_SSE_COOKIE_FILE) {
    const cookies = await page.context().cookies();
    writeFileSync(process.env.E2E_SSE_COOKIE_FILE, cookies.map((c) => `${c.name}=${c.value}`).join("; "));
  }
  expect(sse.status).toBe(200);
  expect(sse.contentType).toMatch(/^text\/event-stream/);
  expect(sse.contentEncoding).toBeNull();
  expect(sse.cacheControl).toContain("no-transform");
  expect(sse.firstEventMs).toBeGreaterThanOrEqual(0);
  expect(sse.firstEventMs).toBeLessThan(3000);

  // Known-merchants endpoint is not there with the agent disabled → strip hidden silently
  await expect(page.getByTestId("known-merchants")).toHaveCount(0);

  // Fund from outside the dashboard
  await mintTo(vaultAddress, 250_000_000n);

  // Rules: threshold above the limit is caught before signing
  const rules = page.locator("#rules");
  await rules.getByTestId("rules-daily-limit").fill("50");
  await rules.getByTestId("rules-threshold").fill("60");
  await rules.getByRole("button", { name: "Save rules" }).click();
  await expect(rules.getByText("Must not be above the daily limit.")).toBeVisible();
  await rules.getByTestId("rules-threshold").fill("1e3");
  await expect(rules.getByText(/Use digits/)).toBeVisible();
  await rules.getByTestId("rules-threshold").fill("5.5");
  wallet.signDelayMs = 1500;
  await rules.getByRole("button", { name: "Save rules" }).click();
  // The summary next to the control comes from the verified calldata (one visible, accessible copy).
  const rulesSummary = rules.getByTestId("op-summary");
  await expect(rulesSummary.getByRole("heading")).toHaveText("You are signing new rules for your vault.");
  await expect(rulesSummary).toContainText(/Daily limit\s*50\.00 tUSD8/);
  await expect(rulesSummary).toContainText(/Auto-approve up to\s*5\.50 tUSD8/);
  await expect(rulesSummary).toContainText(/Paused\s*No/);
  await expect(rulesSummary).toContainText(/Signature expires\s*in \d+ min/);
  await expect(rulesSummary).toContainText("This sends nothing from your wallet.");
  await expect(rules.getByTestId("op-summary-text")).toHaveCount(0);
  wallet.signDelayMs = 0;
  await expect(rules.locator('[data-op-state="indexed"]')).toContainText("Rules saved and indexed.", { timeout: 90_000 });

  // Payee: a bad checksum is refused, then a good one is allowed
  const payees = page.locator("#payees");
  await payees.getByTestId("payee-input").fill("0x3C44CdDdB6a900fa2b585dd299e03d12FA4293Bc");
  await payees.getByRole("button", { name: "Allow payee" }).click();
  await expect(payees.getByText(/checksum doesn't match/)).toBeVisible();
  await payees.getByTestId("payee-input").fill(PAYEE.toLowerCase());
  wallet.signDelayMs = WRITE_SHOTS ? 6000 : 1500;
  await payees.getByRole("button", { name: "Allow payee" }).click();
  // The payee is shown in full and checksummed, even though it was typed in lower case.
  const summary = payees.getByTestId("op-summary");
  await expect(summary).toBeVisible();
  await expect(summary).toContainText(PAYEE);
  await expect(summary.getByRole("heading")).toHaveText("You are allowing your agents to pay this address.");
  if (WRITE_SHOTS) {
    await page.emulateMedia({ colorScheme: "light", reducedMotion: "reduce" });
    await payees.screenshot({ path: path.join(SHOTS, "summary-light-desktop.png"), animations: "disabled" });
    await page.setViewportSize({ width: 390, height: 844 });
    await payees.scrollIntoViewIfNeeded();
    await payees.screenshot({ path: path.join(SHOTS, "summary-light-mobile.png"), animations: "disabled" });
    await page.setViewportSize({ width: 1440, height: 900 });
  }
  wallet.signDelayMs = 0;
  await expect(payees.locator('[data-op-state="indexed"]')).toContainText("Payee allowed.", { timeout: 90_000 });

  // Reload: everything comes back from the API (cookie session + indexer). The demo rate comes
  // from the agent's merchant list, which is off on this stack: serve just the rate.
  await page.route("**/api/v1/agent/merchants", (r) => r.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ items: [], rate: "0.01" }) }));
  await page.reload();
  await expect(page.getByTestId("rules-daily-limit")).toHaveValue("50.00");
  await expect(page.getByTestId("rules-threshold")).toHaveValue("5.50");
  await expect(page.getByTestId("payee-row")).toContainText(PAYEE);
  await expect(page.getByTestId("vault-balance")).toContainText("250.00");
  await expect(page.getByRole("meter")).toHaveAttribute("aria-valuetext", /50\.00 tUSD8 of 50\.00 tUSD8 left today/);
  // Each rule shows its USD value at the demo rate.
  await expect(page.getByTestId("rules-daily-limit-usd")).toHaveText("≈ $5,000.00 at the demo rate");
  await expect(page.getByTestId("rules-threshold-usd")).toHaveText("≈ $550.00 at the demo rate");

  await noHorizontalScroll(page);
  await shoot(page, "vault");

  // The wallet only signed: SIWE (personal_sign) and owner ops (eth_signTypedData_v4).
  expect(wallet.sendTransactionCalls).toBe(0);
  expect(wallet.calls).not.toContain("eth_sendTransaction");
  expect(wallet.calls).toContain("personal_sign");
  expect(wallet.calls.filter((m) => m === "eth_signTypedData_v4")).toHaveLength(2);

  // Strict CSP held: no violations, no console errors.
  const csp = await page.evaluate(() => (window as unknown as { __csp: string[] }).__csp);
  expect(csp).toEqual([]);
  // Expected 401/404 responses (session probe, optional merchants endpoint) log "Failed to load resource".
  expect(consoleErrors.filter((e) => !/Failed to load resource/.test(e))).toEqual([]);
});

test("wallet on another network: informational badge, sign-in and owner ops still work; pause and resume", async ({ page }) => {
  const wallet = await installTestWallet(page, generatePrivateKey(), 1);

  await page.goto("/vault");
  await page.getByRole("button", { name: "Connect wallet" }).click();
  await expect(page.getByText("Wallet on chain").filter({ visible: true })).toBeVisible();
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await page.getByRole("button", { name: "Create vault" }).click();
  await expect(page.getByTestId("vault-balance")).toBeVisible({ timeout: 90_000 });
  await expect(page.getByText("Wallet on chain").filter({ visible: true })).toBeVisible();
  await noHorizontalScroll(page);

  // Pause, behind a confirmation step.
  const pause = page.locator("#pause");
  await pause.getByRole("switch", { name: "Vault paused" }).click();
  await pause.getByRole("button", { name: "Pause vault" }).click();
  await expect(pause.locator('[data-op-state="indexed"]')).toContainText("Vault paused.", { timeout: 90_000 });
  await expect(pause.getByRole("switch", { name: "Vault paused" })).toHaveAttribute("aria-checked", "true");
  await expect(page.getByRole("meter")).toHaveAttribute("aria-valuetext", /^Vault paused\./);
  await expect(page.locator("section[aria-labelledby=vault-card]").getByText("Paused", { exact: true })).toBeVisible();
  if (WRITE_SHOTS) {
    await page.emulateMedia({ colorScheme: "light", reducedMotion: "reduce" });
    await page.screenshot({ path: path.join(SHOTS, "vault-paused-light-desktop.png"), fullPage: true, animations: "disabled" });
  }

  // Saving rules while paused keeps the vault paused, and the summary says so.
  const rules = page.locator("#rules");
  await rules.getByTestId("rules-daily-limit").fill("10");
  await rules.getByTestId("rules-threshold").fill("1");
  wallet.signDelayMs = 1500;
  await rules.getByRole("button", { name: "Save rules" }).click();
  await expect(rules.getByTestId("op-summary").getByRole("heading")).toHaveText("You are signing new rules for your vault.");
  await expect(rules.getByTestId("op-summary")).toContainText(/Paused\s*Yes \(keeps your vault paused\)/);
  wallet.signDelayMs = 0;
  await expect(rules.locator('[data-op-state="indexed"]')).toContainText("Rules saved and indexed.", { timeout: 90_000 });
  await expect(pause.getByRole("switch", { name: "Vault paused" })).toHaveAttribute("aria-checked", "true");

  // A wallet that refuses typed data for another chain: the user is told what to do.
  wallet.refuseChainMismatch = true;
  await pause.getByRole("switch", { name: "Vault paused" }).click();
  await pause.getByRole("button", { name: "Resume vault" }).click();
  await expect(pause.locator('[data-op-state="error"]')).toContainText("Switch the wallet to QDAY Aevum");

  // Once it signs, resume goes through.
  wallet.refuseChainMismatch = false;
  await pause.getByRole("button", { name: "Try again" }).click();
  await pause.getByRole("button", { name: "Resume vault" }).click();
  await expect(pause.locator('[data-op-state="indexed"]')).toContainText("Vault resumed.", { timeout: 90_000 });

  // Switching to another account in the wallet: banner at once, and no signature is requested.
  await wallet.switchAccount(generatePrivateKey());
  await expect(page.getByTestId("owner-mismatch")).toContainText("Switch account in your wallet or sign out.");
  const typedBefore = wallet.calls.filter((m) => m === "eth_signTypedData_v4").length;
  await pause.getByRole("switch", { name: "Vault paused" }).click();
  await pause.getByRole("button", { name: "Pause vault" }).click();
  await expect(pause.locator('[data-op-state="error"]')).toContainText("you signed in as");
  expect(wallet.calls.filter((m) => m === "eth_signTypedData_v4").length).toBe(typedBefore);

  // Informational only: the dashboard never asked to switch or add a chain, and never sent.
  expect(wallet.calls).not.toContain("wallet_switchEthereumChain");
  expect(wallet.calls).not.toContain("wallet_addEthereumChain");
  expect(wallet.sendTransactionCalls).toBe(0);
});

test("the /api proxy forwards Origin: a foreign Origin on a POST is refused", async ({ request }) => {
  const res = await request.post("/api/v1/auth/verify", {
    headers: { origin: "https://evil.example", "content-type": "application/json" },
    data: { message: "x", signature: "0x00" },
  });
  expect(res.status()).toBe(403);
  expect((await res.json()).type).toBe("urn:errand:problem:bad-origin");
  // Same request with the dashboard's own origin reaches the SIWE check instead (401).
  const ok = await request.post("/api/v1/auth/verify", {
    headers: { origin: "http://localhost:3100", "content-type": "application/json" },
    data: { message: "x", signature: "0x00" },
  });
  expect(ok.status()).toBe(401);
});
