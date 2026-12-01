import Link from "next/link";

/** Empty state for sections that arrive in the next build step. */
export function ComingNext({ title, what, next }: { title: string; what: string; next: string }) {
  return (
    <div className="max-w-2xl">
      <h1 className="font-display text-4xl text-ink sm:text-5xl">{title}</h1>
      <div className="mt-8 rounded-md border border-dashed border-rule-strong bg-sheet p-6">
        <p className="label">Coming next</p>
        <p className="mt-3 text-ink">{what}</p>
        <p className="mt-2 text-sm text-ink-2">{next}</p>
        <Link href="/vault" className="mt-5 inline-block text-sm font-semibold text-ink underline underline-offset-4">
          Back to your vault
        </Link>
      </div>
    </div>
  );
}
