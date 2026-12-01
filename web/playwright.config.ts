import { defineConfig, devices } from "@playwright/test";

/**
 * Browser smoke against the real backend on anvil. The webServer is scripts/demo-stack.sh
 * (anvil + contracts + Postgres + errand serve + next start on :3100); an already running stack
 * is reused. The origin must be exactly http://localhost:3100 (SIWE domain / ERRAND_PUBLIC_ORIGIN).
 */
export default defineConfig({
  testDir: "./e2e",
  timeout: 240_000,
  expect: { timeout: 30_000 },
  workers: 1,
  reporter: [["list"]],
  use: {
    ...devices["Desktop Chrome"],
    baseURL: "http://localhost:3100",
    trace: "retain-on-failure",
  },
  webServer: {
    command: "../scripts/demo-stack.sh",
    url: "http://localhost:3100",
    reuseExistingServer: true,
    timeout: 600_000,
    stdout: "pipe",
    stderr: "pipe",
    gracefulShutdown: { signal: "SIGTERM", timeout: 15_000 },
  },
});
