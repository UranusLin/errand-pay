"use client";

import { useId, useState } from "react";
import { EXAMPLE_PROMPTS, PROMPT_MAX } from "@/lib/agent";
import { Button, cx } from "../ui";

/** One sentence in, a draft out. Example chips fill the box (they never submit by themselves). */
export function TaskComposer({
  onSubmit,
  busy,
  error,
  initial = "",
}: {
  onSubmit: (prompt: string) => void;
  busy: boolean;
  error?: string | null;
  initial?: string;
}) {
  const id = useId();
  const [prompt, setPrompt] = useState(initial);
  const n = [...prompt].length;
  const tooLong = n > PROMPT_MAX;
  const empty = prompt.trim() === "";
  return (
    <form
      noValidate
      onSubmit={(e) => {
        e.preventDefault();
        if (!empty && !tooLong && !busy) onSubmit(prompt.trim());
      }}
      className="rounded-md border border-rule bg-sheet p-4 sm:p-6"
    >
      <label htmlFor={id} className="block font-medium text-ink">
        What should the agent do?
      </label>
      <p id={`${id}-hint`} className="mt-0.5 text-sm text-ink-2">
        One sentence. The agent drafts the trip; you check every detail and the budget before anything is signed.
      </p>
      <textarea
        id={id}
        data-testid="prompt-input"
        value={prompt}
        onChange={(e) => setPrompt(e.target.value)}
        rows={3}
        disabled={busy}
        aria-describedby={`${id}-hint ${id}-count${error ? ` ${id}-err` : ""}`}
        aria-invalid={tooLong || !!error || undefined}
        placeholder="Book an economy flight TPE→NRT on 12/20, budget 300"
        className={cx(
          "mt-3 block w-full resize-y rounded-sm border bg-sheet px-3 py-2.5 text-base text-ink placeholder:text-ink-2/70 focus:outline-2 focus:outline-offset-2 focus:outline-leash disabled:opacity-60",
          tooLong || error ? "border-fail" : "border-control",
        )}
      />
      <div className="mt-2 flex flex-wrap items-start justify-between gap-3">
        <fieldset className="m-0 flex min-w-0 flex-wrap gap-2 border-0 p-0">
          <legend className="sr-only">Examples</legend>
          {EXAMPLE_PROMPTS.map((ex) => (
            <button
              key={ex}
              type="button"
              disabled={busy}
              onClick={() => setPrompt(ex)}
              className="rounded-sm border border-control bg-paper px-2.5 py-1 text-left text-xs text-ink-2 hover:border-ink-2 hover:text-ink disabled:opacity-45 pointer-coarse:min-h-9"
            >
              {ex}
            </button>
          ))}
        </fieldset>
        <span id={`${id}-count`} className={cx("num shrink-0 text-xs", tooLong ? "text-fail" : "text-ink-2")} aria-live="polite">
          {n} / {PROMPT_MAX}
        </span>
      </div>
      {error ? (
        <p id={`${id}-err`} className="mt-2 text-sm text-fail">
          {error}
        </p>
      ) : null}
      <div className="mt-5 flex flex-wrap items-center gap-3">
        <Button type="submit" variant="primary" busy={busy} disabled={empty || tooLong} data-testid="draft-submit">
          {busy ? "Drafting" : "Draft the task"}
        </Button>
        {busy ? <span className="text-sm text-ink-2">The AI is reading your sentence. This can take up to a minute.</span> : null}
      </div>
    </form>
  );
}
