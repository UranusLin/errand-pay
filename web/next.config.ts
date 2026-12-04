import { readFileSync } from "node:fs";
import path from "node:path";
import type { NextConfig } from "next";

/** Backend base URL for the same-origin /api proxy (resolved when the config loads: build and start). */
const apiUrl = (process.env.ERRAND_API_URL ?? "http://127.0.0.1:8080").replace(/\/+$/, "");

/**
 * Contract addresses for the landing page, read once from the committed deployment file and
 * inlined at build time (public data). ERRAND_WEB_DEPLOYMENTS overrides the path (e2e stack).
 */
const deploymentsPath =
  process.env.ERRAND_WEB_DEPLOYMENTS ?? path.join(import.meta.dirname, "..", "contracts", "script", "deployments", "44005.json");
const deployments = JSON.parse(readFileSync(deploymentsPath, "utf8")) as Record<string, unknown>;

/** Security headers for every response. The CSP itself is per request (nonce) in src/proxy.ts. */
const securityHeaders = [
  { key: "X-Content-Type-Options", value: "nosniff" },
  { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
  { key: "X-Frame-Options", value: "DENY" },
  { key: "Cross-Origin-Opener-Policy", value: "same-origin-allow-popups" },
  { key: "Permissions-Policy", value: "camera=(), microphone=(), geolocation=(), payment=(), usb=(), browsing-topics=()" },
];
// HSTS only for production builds (never pin a dev host to https).
if (process.env.NODE_ENV === "production") {
  securityHeaders.push({ key: "Strict-Transport-Security", value: "max-age=31536000; includeSubDomains" });
}

const nextConfig: NextConfig = {
  // Nonce-based CSP needs every page rendered per request, so no static shells / PPR.
  poweredByHeader: false,
  // No gzip from `next start`: its compression buffers proxied text/event-stream responses (the
  // agent's live step stream through the /api rewrite arrived as 0 bytes for seconds). The
  // dashboard is deployed behind a proxy/CDN that compresses static assets and pages anyway.
  compress: false,
  // The e2e stack builds into its own directory so it never clobbers a developer's .next.
  distDir: process.env.ERRAND_WEB_DIST ?? ".next",
  reactStrictMode: true,
  env: {
    // Independent vault check (factory.vaultOf over a public RPC). Defaults: Aevum and the
    // committed factory; the e2e stack points both at its anvil chain.
    NEXT_PUBLIC_ERRAND_RPC_URL: process.env.ERRAND_WEB_RPC_URL ?? "https://rpc-test.qday.info",
    NEXT_PUBLIC_ERRAND_FACTORY: process.env.ERRAND_WEB_FACTORY ?? String(deployments.factory ?? ""),
    NEXT_PUBLIC_ERRAND_DEPLOYMENTS: JSON.stringify({
      chainId: deployments.chainId,
      token: deployments.token,
      factory: deployments.factory,
      escrow: deployments.escrow,
      paymentChannel: deployments.paymentChannel,
    }),
  },
  async rewrites() {
    return {
      beforeFiles: [{ source: "/api/:path*", destination: `${apiUrl}/:path*` }],
    };
  },
  async headers() {
    return [{ source: "/:path*", headers: securityHeaders }];
  },
  turbopack: {
    rules: {
      "*.css": { loaders: ["@tailwindcss/turbopack"], as: "*.css" },
    },
  },
};

export default nextConfig;
