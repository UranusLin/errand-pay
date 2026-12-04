import { readFileSync } from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";

/** WCAG AA contrast of the design tokens in globals.css, both themes (computed, not eyeballed). */

const css = readFileSync(path.join(import.meta.dirname, "..", "app", "globals.css"), "utf8");

function block(selector: string): Record<string, [number, number, number]> {
  const start = css.indexOf(`${selector} {`);
  if (start < 0) throw new Error(`no block ${selector}`);
  const body = css.slice(start, css.indexOf("}", start));
  const out: Record<string, [number, number, number]> = {};
  for (const m of body.matchAll(/--([a-z0-9-]+):\s*oklch\(([\d.]+)\s+([\d.]+)\s+([\d.]+)\)/g)) {
    out[m[1]!] = [Number(m[2]), Number(m[3]), Number(m[4])];
  }
  return out;
}

function luminance([L, C, h]: [number, number, number]): number {
  const a = C * Math.cos((h * Math.PI) / 180);
  const b = C * Math.sin((h * Math.PI) / 180);
  const l = (L + 0.3963377774 * a + 0.2158037573 * b) ** 3;
  const m = (L - 0.1055613458 * a - 0.0638541728 * b) ** 3;
  const s = (L - 0.0894841775 * a - 1.291485548 * b) ** 3;
  const clamp = (x: number) => Math.min(1, Math.max(0, x));
  const R = clamp(4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s);
  const G = clamp(-1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s);
  const B = clamp(-0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s);
  return 0.2126 * R + 0.7152 * G + 0.0722 * B;
}

function ratio(x: [number, number, number], y: [number, number, number]): number {
  const [a, b] = [luminance(x), luminance(y)].sort((p, q) => q - p) as [number, number];
  return (a + 0.05) / (b + 0.05);
}

const PAIRS: [fg: string, bg: string, min: number][] = [
  ["ink", "paper", 7],
  ["ink", "sheet", 7],
  ["ink-2", "paper", 4.5],
  ["ink-2", "sheet", 4.5],
  ["ink-2", "sunk", 4.5],
  ["ink-3", "paper", 4.5],
  ["ink-3", "sheet", 4.5],
  ["leash", "paper", 4.5],
  ["leash", "sheet", 4.5],
  ["leash-ink", "leash", 4.5],
  ["leash", "leash-soft", 4.5],
  ["ink", "leash-soft", 4.5],
  ["pending", "pending-soft", 4.5],
  ["pending", "sheet", 4.5],
  // The solid "Needs your approval" pill and the Approvals nav badge: paper text on pending.
  ["paper", "pending", 4.5],
  ["mined", "mined-soft", 4.5],
  ["mined", "sheet", 4.5],
  ["fail", "fail-soft", 4.5],
  ["fail", "sheet", 4.5],
  ["fail", "paper", 4.5],
  ["rule-strong", "sheet", 1.9],
  // WCAG 1.4.11 non-text contrast: input, switch, button and meter borders.
  ["control", "sheet", 3],
  ["control", "paper", 3],
  ["control", "sunk", 3],
];

describe.each([
  ["light", ":root"],
  ["dark", ':root[data-theme="dark"]'],
])("%s theme", (_name, selector) => {
  const t = block(selector);
  it.each(PAIRS)("%s on %s ≥ %d:1", (fg, bg, min) => {
    expect(t[fg]).toBeDefined();
    expect(t[bg]).toBeDefined();
    expect(ratio(t[fg]!, t[bg]!)).toBeGreaterThanOrEqual(min);
  });
});

it("the OS-dark and explicit-dark token blocks are identical", () => {
  expect(block(':root:not([data-theme="light"])')).toEqual(block(':root[data-theme="dark"]'));
});
