import Link from "next/link";
import { LeashMeter } from "@/components/LeashMeter";
import { ThemeToggle } from "@/components/ThemeToggle";
import { Wordmark } from "@/components/Wordmark";
import { ExternalLink, StatusPill } from "@/components/ui";
import { deployments, explorerAddress, FAUCET_URL } from "@/lib/chain";
import { LandingConnect } from "./LandingConnect";

const IDEAS = [
  {
    n: "01",
    title: "Guardrails live on chain",
    body: "Your vault contract checks every payment against the rules you set: a daily limit, an auto-approve threshold, a payee allowlist and a pause switch. The agent cannot talk its way past a revert.",
    spec: "setRules(dailyLimit, autoApproveThreshold, paused)",
  },
  {
    n: "02",
    title: "Each errand gets a budget and a throwaway key",
    body: "A task carries its own budget, expiry and merchant list, signed by a session key that exists only for that errand. Revoke the task and the key is worthless.",
    spec: "createTask(budget, sessionKey, expiry, merchants)",
  },
  {
    n: "03",
    title: "Agents pay ordinary HTTP paywalls",
    body: "When a service answers 402 Payment Required, the agent pays from its task budget and retries, so it can buy from any merchant that speaks the standard, not only Errand's.",
    spec: "HTTP 402 → pay → retry",
  },
] as const;

const CONTRACTS = [
  ["AgentVaultFactory", "factory"],
  ["Escrow", "escrow"],
  ["PaymentChannel", "paymentChannel"],
  ["tUSD8 (test stablecoin)", "token"],
] as const;

export default function Landing() {
  const dep = deployments();
  return (
    <div className="flex min-h-dvh flex-col">
      <header className="mx-auto flex w-full max-w-6xl items-center justify-between gap-4 px-4 py-5 sm:px-8">
        <Wordmark />
        <div className="flex items-center gap-2 sm:gap-3">
          <StatusPill tone="pending">Testnet demo</StatusPill>
          <ThemeToggle />
        </div>
      </header>

      <main className="flex-1">
        {/* Hero */}
        <section className="graph-paper border-y border-rule">
          <div className="mx-auto grid max-w-6xl gap-10 px-4 py-14 sm:px-8 sm:py-20 lg:grid-cols-[1.15fr_1fr] lg:items-center lg:gap-16">
            <div className="rise">
              <p className="label">Agent payments on QDAY Aevum</p>
              <h1 className="mt-4 font-display text-display text-ink">
                Send your AI on errands, <em className="text-leash">not with your wallet.</em>
              </h1>
              <p className="mt-6 max-w-xl text-lg text-ink-2">
                Errand gives an AI agent a budget in a vault you own, instead of your keys. The vault contract enforces your
                limits on every payment the agent makes, and you can watch, approve or pull the leash at any time.
              </p>
              <div className="mt-8 flex flex-wrap items-center gap-4">
                <LandingConnect />
                <Link
                  href="/demo"
                  className="inline-flex min-h-11 items-center rounded-md border border-control bg-sheet px-5 text-sm font-semibold text-ink hover:bg-sunk"
                  data-testid="landing-demo"
                >
                  Watch a real run, no wallet needed
                </Link>
                <Link href="#how" className="text-sm font-semibold text-ink underline underline-offset-4">
                  How it works
                </Link>
              </div>
              <p className="mt-4 text-sm text-ink-2">
                Vault operations only need your signature: a relayer sends them and pays the gas. Funding the vault is a normal token
                transfer from your wallet.
              </p>
            </div>

            <div className="rise rounded-md border border-rule bg-sheet p-5 shadow-lift sm:p-7" style={{ animationDelay: "120ms" }}>
              <div className="mb-5 flex items-center justify-between">
                <span className="label">Illustration</span>
                <span className="text-xs text-ink-2">example values</span>
              </div>
              <LeashMeter
                caption="Left on the leash today"
                dailyLimit={50_000_000n}
                remainingToday={31_600_000n}
                autoApproveThreshold={5_000_000n}
                paused={false}
                compact
              />
              <p className="mt-5 border-t border-rule pt-4 text-sm text-ink-2">
                Payments up to the marker go through on their own. Larger ones wait for you. Nothing passes the end of the
                track.
              </p>
            </div>
          </div>
        </section>

        {/* Three ideas, as a ledger */}
        <section id="how" className="mx-auto max-w-6xl scroll-mt-8 px-4 py-16 sm:px-8 sm:py-20">
          <h2 className="font-display text-4xl text-ink sm:text-5xl">Three ideas</h2>
          <ol className="mt-10 border-t border-ink">
            {IDEAS.map((idea) => (
              <li key={idea.n} className="grid gap-3 border-b border-rule py-7 md:grid-cols-[5rem_1fr_1.1fr] md:gap-8">
                <span className="num text-sm text-ink-2">{idea.n}</span>
                <h3 className="text-xl font-semibold text-ink">{idea.title}</h3>
                <div>
                  <p className="text-ink-2">{idea.body}</p>
                  <code className="num mt-3 inline-block rounded-sm bg-sunk px-2 py-1 text-xs text-ink">{idea.spec}</code>
                </div>
              </li>
            ))}
          </ol>
        </section>

        {/* Contracts */}
        <section className="border-t border-rule bg-sheet">
          <div className="mx-auto max-w-6xl px-4 py-14 sm:px-8">
            <div className="flex flex-wrap items-baseline justify-between gap-3">
              <h2 className="font-display text-3xl text-ink sm:text-4xl">The contracts</h2>
              <p className="text-sm text-ink-2">
                QDAY Aevum Testnet · chain <span className="num">{dep.chainId ?? 44005}</span>
              </p>
            </div>
            <dl className="mt-8 divide-y divide-rule border-y border-rule">
              {CONTRACTS.map(([name, key]) => {
                const addr = dep[key];
                return (
                  <div key={key} className="flex flex-col gap-1 py-4 sm:flex-row sm:items-center sm:justify-between sm:gap-6">
                    <dt className="font-medium text-ink">{name}</dt>
                    <dd className="min-w-0">
                      {addr ? (
                        <ExternalLink href={explorerAddress(addr)} className="num text-sm break-all text-ink-2">
                          {addr}
                        </ExternalLink>
                      ) : (
                        <span className="text-sm text-ink-2">not deployed</span>
                      )}
                    </dd>
                  </div>
                );
              })}
            </dl>
          </div>
        </section>
      </main>

      <footer className="border-t border-rule">
        <div className="mx-auto flex max-w-6xl flex-col gap-3 px-4 py-8 text-sm text-ink-2 sm:flex-row sm:items-center sm:justify-between sm:px-8">
          <p>
            Testnet demo. tUSD8 and tQDAY are test tokens with no value. Get some at the{" "}
            <ExternalLink href={FAUCET_URL}>QDay faucet</ExternalLink>.
          </p>
          <p>Built for the Aevum Builder Challenge.</p>
        </div>
      </footer>
    </div>
  );
}
