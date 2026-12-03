/**
 * Untrusted display labels (directory names, server text shown as a note): removes control and
 * format characters (incl. bidi overrides/isolates and zero-width marks), collapses whitespace,
 * caps the length. Plain text only; never interpreted.
 */
export function cleanLabel(s: string, max = 80): string {
  const out = s
    .replace(/\s+/g, " ")
    .replace(/[\p{Cc}\p{Cf}\p{Zl}\p{Zp}]/gu, "")
    .replace(/ {2,}/g, " ")
    .trim();
  return [...out].slice(0, max).join("");
}
