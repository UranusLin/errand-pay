/**
 * Saving rules must never undo a pause. `setRules` carries the paused flag, so a Save that reads
 * a stale `vault.paused` (the pause is on chain but not indexed yet) would resume the vault. The
 * pause control records its change here once it is relayed; the rules form reads it:
 *   - not indexed yet, within the hold → Save disabled ("Waiting for your pause change…");
 *   - the read shows it                  → settled (cleared), Save sends the read;
 *   - past the hold                      → Save works again but sends the flag the owner asked
 *                                          for; the signing summary says loudly if it differs
 *                                          from the page ("This will PAUSE your vault").
 * A relayed change the relayer reports failed is dropped. Memory only: one page lifetime.
 */
import type { OwnerOpState } from "./ownerOp";

export const PAUSE_HOLD_MS = 120_000;

export interface PauseIntent {
  vault: string;
  target: boolean;
  since: number;
}

export interface RulesPauseGuard {
  saveDisabled: boolean;
  note: string | null;
  /** The paused flag a Save would sign. */
  sendPaused: boolean;
  /** The read shows the change: the intent can be cleared. */
  settled: boolean;
}

export const PAUSE_WAIT_NOTE = "Waiting for your pause change to be indexed";
export const PAUSE_LATE_NOTE = "Your pause change is not indexed yet. Saving rules keeps it; check the summary before you sign.";

export function rulesPauseGuard(intent: PauseIntent | null, vault: { vault: string; paused: boolean }, now: number): RulesPauseGuard {
  if (!intent || intent.vault.toLowerCase() !== vault.vault.toLowerCase()) {
    return { saveDisabled: false, note: null, sendPaused: vault.paused, settled: false };
  }
  if (vault.paused === intent.target) return { saveDisabled: false, note: null, sendPaused: vault.paused, settled: true };
  if (now - intent.since < PAUSE_HOLD_MS) return { saveDisabled: true, note: PAUSE_WAIT_NOTE, sendPaused: intent.target, settled: false };
  return { saveDisabled: false, note: PAUSE_LATE_NOTE, sendPaused: intent.target, settled: false };
}

/** The intent after the pause op emits `state` (see the file comment). */
export function pauseIntentOnState(prev: PauseIntent | null, vault: string, target: boolean, state: OwnerOpState["state"], now: number): PauseIntent | null {
  switch (state) {
    case "relaying":
    case "mined":
    case "mined-not-indexed":
    case "indexed":
      return prev && prev.vault === vault && prev.target === target ? prev : { vault, target, since: now };
    case "failed":
      return null;
    default:
      return prev;
  }
}

export function createPauseIntentStore() {
  let value: PauseIntent | null = null;
  const subs = new Set<() => void>();
  const set = (v: PauseIntent | null) => {
    if (v === value) return;
    value = v;
    for (const f of subs) f();
  };
  return {
    get: () => value,
    set,
    clear: () => set(null),
    subscribe: (f: () => void) => {
      subs.add(f);
      return () => void subs.delete(f);
    },
  };
}

export const pauseIntent = createPauseIntentStore();
