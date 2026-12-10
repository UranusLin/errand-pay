import type { Metadata } from "next";
import Link from "next/link";
import { ThemeToggle } from "@/components/ThemeToggle";
import { Wordmark } from "@/components/Wordmark";
import { ExternalLink, StatusPill } from "@/components/ui";
import { formatToken } from "@/lib/amount";
import { explorerAddress, explorerTx } from "@/lib/chain";
import { DEMO_CASES, DEMO_REPO, DEMO_RUN, DEMO_TRAIL, DEMO_VIDEO, type TxHash } from "@/lib/demoRun";
import { DemoReplay } from "./DemoReplay";

export const metadata: Metadata = {
  title: "Watch a real errand",
  description: "Replay of a real Errand run on the QDAY Aevum testnet, with every transaction linked to the explorer. No wallet needed.",
};

const short = (h: string) => `${h.slice(0, 10)}…${h.slice(-6)}`;

function Tx({ hash, label }: { hash: TxHash; label?: string }) {
  return (
    <ExternalLink href={explorerTx(hash)} title={hash} className="num text-xs text-ink-2">
      {label ? <span className="font-sans font-medium text-ink">{label} </span> : null}
      {short(hash)}
    </ExternalLink>
  );
}

function SectionHead({ n, title, lede }: { n: string; title: string; lede?: string }) {
  return (
    <div className="grid gap-2 md:grid-cols-[5rem_1fr] md:gap-8">
      <span className="num pt-2 text-sm text-ink-2">{n}</span>
      <div>
        <h2 className="font-display text-4xl text-ink sm:text-5xl">{title}</h2>
        {lede ? <p className="mt-3 max-w-2xl text-ink-2">{lede}</p> : null}
      </div>
    </div>
  );
}

const LIMITS = [
  ["Vault daily limit", formatToken(DEMO_RUN.limits.dailyLimit)],
  ["Auto-approve up to", formatToken(DEMO_RUN.limits.autoApprove)],
  ["Task budget", formatToken(DEMO_RUN.limits.taskBudget)],
  ["Demo rate", "$100 = 1 tUSD8"],
] as const;

export default function DemoPage() {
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
        {/* Title and the honest label */}
        <section className="graph-paper border-y border-rule">
          <div className="mx-auto max-w-6xl px-4 py-12 sm:px-8 sm:py-16">
            <div className="rise max-w-3xl">
              <p className="label">Replay · QDAY Aevum testnet · chain 44005</p>
              <h1 className="mt-4 font-display text-display text-ink">
                Watch a real errand. <em className="text-leash">No wallet needed.</em>
              </h1>
              <p className="mt-6 border-l-2 border-ink pl-4 text-lg text-ink" data-testid="honest-label">
                This is a replay of a real run, recorded on {DEMO_RUN.recordedOn} on the Aevum testnet. The steps play back a little
                faster than they happened. Every transaction links to the explorer.
              </p>
            </div>
          </div>
        </section>

        {/* The errand */}
        <section className="mx-auto max-w-6xl px-4 py-14 sm:px-8 sm:py-16">
          <SectionHead n="01" title="The errand" />
          <div className="mt-8 grid gap-8 md:grid-cols-[5rem_1fr] md:gap-8">
            <span aria-hidden className="hidden md:block" />
            <div className="grid gap-8 lg:grid-cols-[1.1fr_1fr] lg:gap-12">
              <figure className="m-0">
                <figcaption className="label">The owner asked</figcaption>
                <blockquote className="mt-3 font-display text-3xl leading-snug text-ink italic sm:text-4xl" data-testid="demo-request">
                  “{DEMO_RUN.request}”
                </blockquote>
              </figure>
              <div className="rounded-md border border-rule bg-sheet p-4 sm:p-6">
                <h3 className="label">Limits in force</h3>
                <dl className="mt-3 divide-y divide-rule border-y border-rule">
                  {LIMITS.map(([k, v]) => (
                    <div key={k} className="flex items-baseline justify-between gap-4 py-2.5">
                      <dt className="text-sm text-ink-2">{k}</dt>
                      <dd className="num text-sm text-ink">{v}</dd>
                    </div>
                  ))}
                  <div className="py-2.5">
                    <dt className="text-sm text-ink-2">The only allowlisted merchant</dt>
                    <dd className="mt-1 text-sm text-ink">
                      <span className="font-medium">{DEMO_RUN.merchant.name}</span>{" "}
                      <ExternalLink href={explorerAddress(DEMO_RUN.merchant.address)} className="num text-xs break-all text-ink-2">
                        {DEMO_RUN.merchant.address}
                      </ExternalLink>
                    </dd>
                  </div>
                  <div className="py-2.5">
                    <dt className="text-sm text-ink-2">Vault</dt>
                    <dd className="mt-1">
                      <ExternalLink href={explorerAddress(DEMO_RUN.vault)} className="num text-xs break-all text-ink-2">
                        {DEMO_RUN.vault}
                      </ExternalLink>
                    </dd>
                  </div>
                </dl>
                <p className="mt-3 text-xs text-ink-2">The vault contract enforces these. The agent cannot change them.</p>
              </div>
            </div>
          </div>
        </section>

        {/* The replay */}
        <section className="border-t border-rule bg-sheet/40">
          <div className="mx-auto max-w-6xl px-4 py-14 sm:px-8 sm:py-16">
            <SectionHead
              n="02"
              title="What the agent did"
              lede="The recorded steps of the run, drawn by the same timeline the owner watches in the task console."
            />
            <div className="mt-8 md:pl-[7rem]">
              <DemoReplay />
            </div>
          </div>
        </section>

        {/* On-chain trail */}
        <section className="border-t border-rule">
          <div className="mx-auto max-w-6xl px-4 py-14 sm:px-8 sm:py-16">
            <SectionHead n="03" title="On-chain trail of this run" lede="Five transactions, from the task's creation to the merchant getting paid." />
            <ol className="mt-8 border-t border-ink md:ml-[7rem]" data-testid="demo-trail">
              {DEMO_TRAIL.map((t, i) => (
                <li key={t.hash} className="grid gap-1 border-b border-rule py-4 sm:grid-cols-[2.5rem_1fr_auto] sm:items-baseline sm:gap-6">
                  <span className="num text-xs text-ink-3">{String(i + 1).padStart(2, "0")}</span>
                  <div>
                    <p className="font-semibold text-ink">{t.title}</p>
                    <p className="text-sm text-ink-2">{t.detail}</p>
                  </div>
                  <Tx hash={t.hash} />
                </li>
              ))}
            </ol>
          </div>
        </section>

        {/* Guardrails */}
        <section className="border-t-2 border-ink bg-sheet">
          <div className="mx-auto max-w-6xl px-4 py-14 sm:px-8 sm:py-20">
            <SectionHead
              n="04"
              title="When the vault said wait, or no"
              lede="The point of Errand is what happens when a payment is not routine. Three other real cases from the same vault."
            />
            <ul className="mt-10 space-y-4 md:ml-[7rem]" data-testid="demo-cases">
              {DEMO_CASES.map((c) => (
                <li
                  key={c.id}
                  className={
                    c.tone === "pending"
                      ? "rounded-md border border-pending bg-pending-soft px-4 py-4 sm:px-6"
                      : c.tone === "fail"
                        ? "rounded-md border border-fail/40 bg-fail-soft px-4 py-4 sm:px-6"
                        : "rounded-md border border-rule bg-paper px-4 py-4 sm:px-6"
                  }
                >
                  <div className="grid gap-3 md:grid-cols-[1fr_auto] md:gap-8">
                    <div>
                      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                        <p className="text-lg font-semibold text-ink">{c.title}</p>
                        <StatusPill tone={c.tone === "pending" ? "ok" : c.tone}>{c.pill}</StatusPill>
                      </div>
                      <p className="num mt-1 text-base font-medium text-ink">{c.amount}</p>
                      <p className="mt-1 text-sm text-ink">{c.outcome}</p>
                    </div>
                    <ul className="flex flex-col gap-1.5 md:items-end md:pt-1">
                      {c.txs.map((t) => (
                        <li key={t.hash}>
                          <Tx hash={t.hash} label={t.label} />
                        </li>
                      ))}
                    </ul>
                  </div>
                </li>
              ))}
              <li className="relative overflow-hidden rounded-md border border-ink bg-sheet">
                <span aria-hidden className="hatch absolute inset-y-0 left-0 w-3 border-r border-ink" />
                <div className="py-4 pr-4 pl-7 sm:pr-6">
                  <p className="font-display text-2xl leading-tight text-ink">Blocked by your vault</p>
                  <p className="mt-1 max-w-3xl text-sm text-ink">
                    A payment that breaks a hard rule (a merchant not on the allowlist, over the task budget or over the daily limit)
                    reverts before any transaction exists, so there is no hash to link here.{" "}
                    <ExternalLink href={DEMO_VIDEO} className="font-semibold text-ink">
                      The demo video shows it
                    </ExternalLink>
                    .
                  </p>
                </div>
              </li>
            </ul>
          </div>
        </section>

        {/* Next steps */}
        <section className="border-t border-rule">
          <div className="mx-auto max-w-6xl px-4 py-14 sm:px-8 sm:py-16">
            <SectionHead n="05" title="Next steps" />
            <ul className="mt-8 flex flex-col gap-4 sm:flex-row sm:flex-wrap sm:items-center sm:gap-6 md:ml-[7rem]">
              <li>
                <Link
                  href="/"
                  className="inline-flex min-h-11 items-center rounded-md bg-leash px-5 text-sm font-semibold text-leash-ink hover:brightness-110"
                >
                  Connect a wallet and run your own errand
                </Link>
              </li>
              <li>
                <ExternalLink href={DEMO_VIDEO} className="text-sm font-semibold text-ink">
                  Watch the demo video (3 min 20 s)
                </ExternalLink>
              </li>
              <li>
                <ExternalLink href={DEMO_REPO} className="text-sm font-semibold text-ink">
                  Read the code on GitHub
                </ExternalLink>
              </li>
            </ul>
          </div>
        </section>
      </main>

      <footer className="border-t border-rule">
        <div className="mx-auto flex max-w-6xl flex-col gap-3 px-4 py-8 text-sm text-ink-2 sm:flex-row sm:items-center sm:justify-between sm:px-8">
          <p>Testnet demo. tUSD8 and tQDAY are test tokens with no value.</p>
          <p>Built for the Aevum Builder Challenge.</p>
        </div>
      </footer>
    </div>
  );
}
