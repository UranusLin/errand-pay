"use client";

import { useSyncExternalStore } from "react";

type Theme = "system" | "light" | "dark";
const KEY = "errand-theme";
const NEXT: Record<Theme, Theme> = { system: "light", light: "dark", dark: "system" };
const LABEL: Record<Theme, string> = { system: "Auto", light: "Light", dark: "Dark" };

function read(): Theme {
  try {
    const v = window.localStorage.getItem(KEY);
    return v === "light" || v === "dark" ? v : "system";
  } catch {
    return "system";
  }
}

function apply(t: Theme) {
  const el = document.documentElement;
  if (t === "system") el.removeAttribute("data-theme");
  else el.setAttribute("data-theme", t);
  try {
    if (t === "system") window.localStorage.removeItem(KEY);
    else window.localStorage.setItem(KEY, t);
  } catch {
    /* storage blocked: the choice lasts for this page only */
  }
}

/** Theme preference (the only thing Errand keeps in localStorage). */
const EVENT = "errand-theme-change";
function subscribe(cb: () => void) {
  window.addEventListener("storage", cb);
  window.addEventListener(EVENT, cb);
  return () => {
    window.removeEventListener("storage", cb);
    window.removeEventListener(EVENT, cb);
  };
}

export function ThemeToggle() {
  const current = useSyncExternalStore<Theme>(subscribe, read, () => "system");
  return (
    <button
      type="button"
      onClick={() => {
        const t = NEXT[current];
        apply(t);
        window.dispatchEvent(new Event(EVENT));
      }}
      className="inline-flex min-h-9 min-w-9 items-center justify-center gap-2 rounded-md border border-rule px-2.5 text-xs font-medium text-ink-2 hover:border-rule-strong hover:text-ink"
      aria-label={`Theme: ${LABEL[current]}. Switch to ${LABEL[NEXT[current]]}.`}
    >
      <span aria-hidden className="relative inline-block size-3 overflow-hidden rounded-full border border-current">
        <span
          className="absolute inset-y-0 right-0 bg-current"
          style={{ width: current === "dark" ? "100%" : current === "light" ? "0%" : "50%" }}
        />
      </span>
      <span className="hidden sm:inline">{LABEL[current]}</span>
    </button>
  );
}
