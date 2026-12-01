import { NextResponse, type NextRequest } from "next/server";

/**
 * Per-request nonce Content-Security-Policy (Next's documented strict CSP). A static policy in
 * next.config headers() would need 'unsafe-inline' for Next's inline bootstrap scripts.
 *
 * - script-src: nonce + 'strict-dynamic' only (dev adds 'unsafe-eval' for React's debug stacks).
 * - style-src: nonce + self in production; dev uses 'unsafe-inline' for the dev overlay's styles.
 *   Wallet extensions inject their EIP-1193 provider from content scripts, which page CSP does not
 *   govern, so injected wallets keep working.
 * - connect-src: same origin (the /api proxy), the Aevum RPC, and WalletConnect's relay/RPC only
 *   when NEXT_PUBLIC_WC_PROJECT_ID is set.
 * - style-src-attr 'unsafe-inline': React renders width/position style attributes (meters);
 *   <style>/<link> stay nonce/self only.
 */
export function buildCsp(nonce: string, opts: { dev: boolean; walletConnect: boolean; rpcOrigin?: string }): string {
  const wcConnect = opts.walletConnect
    ? " https://rpc.walletconnect.org https://rpc.walletconnect.com wss://relay.walletconnect.org wss://relay.walletconnect.com https://pulse.walletconnect.org https://api.web3modal.org"
    : "";
  const wcFrame = opts.walletConnect ? " https://verify.walletconnect.org https://verify.walletconnect.com" : "";
  const wcImg = opts.walletConnect ? " https://explorer-api.walletconnect.com https://api.web3modal.org" : "";
  return [
    "default-src 'self'",
    `script-src 'self' 'nonce-${nonce}' 'strict-dynamic'${opts.dev ? " 'unsafe-eval'" : ""}`,
    // Dev only: Next's overlay/HMR inject <style> without a nonce (a nonce would void 'unsafe-inline').
    opts.dev ? "style-src 'self' 'unsafe-inline'" : `style-src 'self' 'nonce-${nonce}'`,
    "style-src-attr 'unsafe-inline'",
    `img-src 'self' data: blob:${wcImg}`,
    "font-src 'self'",
    `connect-src 'self' https://rpc-test.qday.info${opts.rpcOrigin ? ` ${opts.rpcOrigin}` : ""}${wcConnect}${opts.dev ? " ws: wss:" : ""}`,
    `frame-src${wcFrame || " 'none'"}`,
    "object-src 'none'",
    "base-uri 'self'",
    "form-action 'self'",
    "frame-ancestors 'none'",
  ].join("; ");
}

/** Origin of the RPC used by the independent vault check, if it is not the default one. */
function rpcOrigin(url: string | undefined): string | undefined {
  try {
    const o = url ? new URL(url).origin : undefined;
    return o && o !== "https://rpc-test.qday.info" ? o : undefined;
  } catch {
    return undefined;
  }
}

export function proxy(request: NextRequest) {
  const nonce = btoa(crypto.randomUUID());
  const csp = buildCsp(nonce, {
    dev: process.env.NODE_ENV === "development",
    walletConnect: !!process.env.NEXT_PUBLIC_WC_PROJECT_ID,
    rpcOrigin: rpcOrigin(process.env.NEXT_PUBLIC_ERRAND_RPC_URL),
  });
  const requestHeaders = new Headers(request.headers);
  requestHeaders.set("x-nonce", nonce);
  requestHeaders.set("Content-Security-Policy", csp);
  const response = NextResponse.next({ request: { headers: requestHeaders } });
  response.headers.set("Content-Security-Policy", csp);
  return response;
}

export const config = {
  matcher: [
    {
      source: "/((?!api/|_next/static|_next/image|favicon.ico|theme-init.js).*)",
      missing: [
        { type: "header", key: "next-router-prefetch" },
        { type: "header", key: "purpose", value: "prefetch" },
      ],
    },
  ],
};
