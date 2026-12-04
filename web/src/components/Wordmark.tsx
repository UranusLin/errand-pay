import Link from "next/link";

/** "Errand" set in the display serif, with a small leash mark: a cord ending in a collar ring. */
export function Wordmark({ href = "/" }: { href?: string }) {
  return (
    <Link href={href} className="group inline-flex items-center gap-2 rounded-sm text-ink" aria-label="Errand home">
      <svg aria-hidden width="26" height="14" viewBox="0 0 26 14" className="text-leash">
        <path d="M1 7 H15" stroke="currentColor" strokeWidth="2" strokeLinecap="round" />
        <path d="M1 3.5 V10.5" stroke="var(--ink)" strokeWidth="2" strokeLinecap="round" />
        <circle cx="20" cy="7" r="4.25" fill="none" stroke="var(--ink)" strokeWidth="2" />
      </svg>
      <span className="font-display text-2xl leading-none tracking-tight">Errand</span>
    </Link>
  );
}
