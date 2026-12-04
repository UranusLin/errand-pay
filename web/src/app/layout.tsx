import type { Metadata, Viewport } from "next";
import { IBM_Plex_Mono, IBM_Plex_Sans, Instrument_Serif } from "next/font/google";
import { headers } from "next/headers";
import { cookieToInitialState } from "wagmi";
import { wagmiConfig } from "@/lib/wagmi";
import { Providers } from "./providers";
import "./globals.css";

const plexSans = IBM_Plex_Sans({ subsets: ["latin"], weight: ["400", "500", "600"], variable: "--font-plex-sans" });
const plexMono = IBM_Plex_Mono({ subsets: ["latin"], weight: ["400", "500"], variable: "--font-plex-mono" });
const instrument = Instrument_Serif({ subsets: ["latin"], weight: "400", style: ["normal", "italic"], variable: "--font-instrument" });

export const metadata: Metadata = {
  title: { default: "Errand — agent payments with on-chain guardrails", template: "%s · Errand" },
  description: "Send your AI on errands — not with your wallet. A testnet demo on QDay Aevum.",
};

export const viewport: Viewport = {
  themeColor: [
    { media: "(prefers-color-scheme: light)", color: "#f6f3ec" },
    { media: "(prefers-color-scheme: dark)", color: "#16191d" },
  ],
};

export default async function RootLayout({ children }: { children: React.ReactNode }) {
  const h = await headers();
  const nonce = h.get("x-nonce") ?? undefined;
  const initialState = cookieToInitialState(wagmiConfig, h.get("cookie"));
  return (
    <html lang="en" className={`${plexSans.variable} ${plexMono.variable} ${instrument.variable}`} suppressHydrationWarning>
      <head>
        {/* Must run before first paint to avoid a theme flash; same-origin file, CSP nonce. */}
        {/* oxlint-disable-next-line nextjs/no-sync-scripts */}
        <script src="/theme-init.js" nonce={nonce} />
      </head>
      <body className="antialiased">
        <Providers initialState={initialState}>{children}</Providers>
      </body>
    </html>
  );
}
