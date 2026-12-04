# Errand dashboard — design direction

Established with the `frontend-design` and `teach-impeccable` skills (product framing supplied by the
project lead in place of the interview). Every later web task follows this file; change it here first.

## Design context

### Users
Hackathon judges and crypto-native builders evaluating an agent-payments product, usually in the
first two minutes after opening the link. They know wallets, signatures and testnets; they do not
know Errand. Later, the same screens are used by an owner who lets an AI agent spend from a vault.
The job: understand "my agent can pay, but only inside limits I set on chain", set those limits,
and trust that the screen tells the truth about what the chain did.

### Brand personality
**Calm, exact, accountable.** Financial tooling, not a casino. The voice is plain and specific
("Confirmed on chain. Waiting for the indexer…"), never hype. Emotional goal: the owner feels in
control of a powerful thing.

### Aesthetic direction: "instrument panel on paper"
An engineering drawing / ledger feel: warm paper and graphite ink in light mode, a dim drafting
table in dark mode; hairline rules, tick marks, tabular figures, a single deep "leash green".
The one distinctive idea is **the leash**: every limit is drawn as a physical, graduated track
(a ruler with a slack/taut cord) so the owner *sees* how much rope the agent has left. It is the
visual anchor of the vault page and the hero of the landing page.

References (for feel, not copying): Swiss rail timetables, engineering rulers, the restraint of
Stripe's docs typography, an analog gauge cluster. Anti-references: neon crypto casino, generic SaaS
template, purple-gradient-on-dark, glassmorphism, emoji icons, stock illustrations, fake metrics.

### Design principles
1. **Limits are tangible.** A money limit is always drawn as a track with a fill and a marker,
   never only as a number.
2. **Truth over optimism.** No success state before the indexer confirms; every on-chain state
   (pending, confirmed on chain, indexed, failed, blocked) has its own visual language.
3. **Every amount carries its unit.** `2.68 tUSD8`, never `2.68`. Figures are tabular and aligned.
4. **Quiet surface, one loud thing.** Ink and paper everywhere; colour is reserved for state and
   for the leash.
5. **Feedback lives where the action was.** Operation progress renders inline beside the control.

## Tokens

All colours are OKLCH custom properties on `:root` (light) and `[data-theme="dark"]` /
`prefers-color-scheme: dark` (dark). Tailwind v4 reads them through `@theme inline`.

### Colour roles

| Role | Light | Dark | Use |
|---|---|---|---|
| `--paper` | `oklch(0.972 0.008 85)` | `oklch(0.185 0.008 250)` | page background |
| `--sheet` | `oklch(0.993 0.004 85)` | `oklch(0.225 0.01 250)` | cards, inputs |
| `--sunk` | `oklch(0.945 0.01 85)` | `oklch(0.16 0.008 250)` | wells, track background, skeletons |
| `--ink` | `oklch(0.235 0.02 255)` | `oklch(0.94 0.01 85)` | primary text |
| `--ink-2` | `oklch(0.44 0.018 255)` | `oklch(0.76 0.012 85)` | secondary text (AA on paper and sheet) |
| `--ink-3` | `oklch(0.53 0.015 255)` | `oklch(0.66 0.012 85)` | captions, tick labels (AA for ≥ 14 px bold / large; used sparingly) |
| `--rule` | `oklch(0.86 0.012 85)` | `oklch(0.34 0.012 250)` | hairlines, borders |
| `--rule-strong` | `oklch(0.72 0.015 85)` | `oklch(0.48 0.012 250)` | ticks, hatches, dashed empty-state frames (decorative) |
| `--control` | `oklch(0.6 0.015 85)` | `oklch(0.58 0.012 250)` | borders of inputs, switches, buttons, copy chips and the meter track: ≥ 3:1 on sheet, paper and sunk (WCAG 1.4.11) |
| `--leash` | `oklch(0.47 0.085 168)` | `oklch(0.79 0.1 168)` | primary action, leash fill, focus ring |
| `--leash-ink` | `oklch(0.985 0.01 168)` | `oklch(0.2 0.03 168)` | text on `--leash` |
| `--leash-soft` | `oklch(0.93 0.03 168)` | `oklch(0.3 0.045 168)` | selected / allowed backgrounds |
| `--pending` | `oklch(0.52 0.11 70)` | `oklch(0.82 0.12 80)` | waiting for signature / relayer |
| `--pending-soft` | `oklch(0.95 0.04 80)` | `oklch(0.3 0.05 75)` | |
| `--mined` | `oklch(0.49 0.12 250)` | `oklch(0.78 0.1 250)` | confirmed on chain, not indexed yet |
| `--mined-soft` | `oklch(0.94 0.03 250)` | `oklch(0.29 0.05 250)` | |
| `--ok` | `= --leash` | `= --leash` | indexed (final success) |
| `--fail` | `oklch(0.5 0.17 28)` | `oklch(0.75 0.14 28)` | failed, rejected, errors |
| `--fail-soft` | `oklch(0.95 0.03 28)` | `oklch(0.3 0.06 28)` | |
| `--blocked` | `--ink` text; 45° hatch of `--rule-strong` on tracks and glyphs only | same | contract blocked a payment / paused vault |

Contrast is verified by computation in `src/lib/contrast.test.ts`
(text roles ≥ 4.5:1 on `--paper` and `--sheet` in both themes; `--leash-ink` on `--leash` ≥ 4.5:1;
`--control` ≥ 3:1 on `--sheet`, `--paper` and `--sunk`).

### Typography
Self-hosted at build with `next/font/google` (no runtime third-party requests).

- **Display:** *Instrument Serif* 400 (+ italic) — page titles and the landing headline only.
  The serif signals "ledger", not "startup".
- **UI / body:** *IBM Plex Sans* 400/500/600 — engineered, legible at small sizes.
- **Figures and addresses:** *IBM Plex Mono* 400/500 with `font-variant-numeric: tabular-nums`.
  Every amount and every address uses mono.

Scale (rem, 16 px root): `xs .75 / sm .875 / base 1 / lg 1.125 / xl 1.375 / 2xl 1.75 / 3xl 2.5 /
display clamp(2.75rem, 6vw, 4.75rem)`. Line height 1.5 body, 1.1 display. Labels are `xs`,
uppercase, `letter-spacing: .08em`, `--ink-2`.

### Space, radius, elevation
- Spacing on a 4 px grid: `1 2 3 4 6 8 12 16 24` (Tailwind units).
- Radius: `--r-sm 4px` (pills, inputs), `--r-md 8px` (buttons, cards). Nothing rounder; this is
  drafting, not bubbles.
- Elevation: none by default. Cards are separated by a 1 px `--rule` border on `--sheet`. One
  elevation token, `--lift: 0 1px 0 var(--rule), 0 8px 24px -16px oklch(0.2 0.02 255 / .25)`,
  for the vault card and the landing leash only.
- Texture: a faint 24 px graph-paper grid (`--rule` at 35 % opacity) on the page background behind
  the hero and the vault card; never behind body text.

### Motion
- Durations 120 ms (hover / press), 240 ms (state change), 600 ms (leash fill on first paint).
- Easing `cubic-bezier(.2,.7,.2,1)`. No bounce, no parallax, no infinite decorative loops.
- The only loop allowed is the pending indicator (a 1.2 s tick that walks along a 3-dot track).
- `prefers-reduced-motion: reduce` → all transitions ≤ 1 ms, the leash renders filled, the
  pending tick becomes static text.

## Components

- **Buttons.** Primary: `--leash` fill, `--leash-ink` text, `r-md`, 40 px tall (44 px on touch),
  600 weight. Secondary: `--sheet` with `--control` border. Quiet: text-only with underline on
  hover. Destructive actions are secondary buttons whose confirm step turns `--fail`. Disabled:
  45 % opacity and `cursor: not-allowed`; a busy button keeps its width and shows the pending tick.
- **Inputs.** `--sheet`, 1 px `--control`, `r-sm`, mono for amounts/addresses with the unit as
  a fixed suffix inside the field (`tUSD8`). Error text sits below in `--fail` with an icon-free
  sentence. Labels always visible above the field (no placeholder-as-label).
- **Focus.** 2 px `--leash` outline with 2 px offset on every interactive element
  (`:focus-visible`).
- **Cards.** `--sheet`, 1 px `--rule`, `r-md`, 24 px padding (16 px under 480 px). A card header is
  an `xs` uppercase label plus an optional right-aligned action.
- **Tables.** No zebra. Hairline row separators, mono cells for addresses/amounts, right-aligned
  numbers, actions in the last column. Below 640 px rows become stacked definition lists.
- **Status pills.** `r-sm`, `xs`, 500 weight, a 6 px leading glyph drawn in CSS (not emoji):
  - pending/signing/relaying → `--pending` on `--pending-soft`, hollow ring glyph;
  - mined (confirmed on chain, not indexed) → `--mined` on `--mined-soft`, half-filled glyph;
  - indexed / active / allowed → `--leash` on `--leash-soft`, filled glyph;
  - failed / rejected → `--fail` on `--fail-soft`, cross glyph;
  - blocked / paused → `--ink` on `--sunk` with a `--rule-strong` ring and a hatched square glyph (text never sits on the hatch).
- **The leash meter.** A horizontal track (`--sunk`, 12 px tall, `r-sm`) with ticks every 10 % of
  the daily limit (`--rule-strong`, labelled at 0, 50 %, 100 % in `xs` mono). The used part is a
  solid `--ink` fill; remaining is `--leash`; the auto-approve threshold is a vertical marker
  labelled "auto-approve ≤ X tUSD8". When paused, the remaining part turns grey with an ink hatch:
  paused must never read as green. A daily limit of 0 draws an empty track labelled "No daily
  allowance set". Every scale figure carries its unit; a legend line explains the collar. Text alternative:
  `role="meter"` with `aria-valuenow/min/max` and a sentence ("4.20 of 5.00 tUSD8 left today").
- **Empty states.** One sentence of what will appear here, one sentence of how to get there,
  and the single action. No illustrations.
- **Loading.** Skeleton blocks in `--sunk` with exactly the dimensions of the loaded content
  (no layout shift); a slow 1.6 s opacity pulse (static under reduced motion).
- **Errors.** Inline panel in `--fail-soft` with the problem title, the plain-text detail and, when
  present, `Request ID <mono>` with a copy button. Never render server text as HTML.
- **Rate limited.** Same panel in `--pending-soft`: which limit, and "Try again in N s" counting
  down.
- **Operation status (inline).** A one-line strip under the triggering control: state pill + copy
  + tx link when there is a hash. Success copy appears only at `indexed`. While the wallet is
  asked to sign, the strip shows the human summary built from the verified calldata
  ("You are signing: …"). After "Confirmed on chain. Waiting for the indexer…" a form keeps the
  submitted values (read-only) and a list keeps a pending row until the read reflects them.

- **Task console (the run as a ledger).** One numbered line per stored step on a hairline rail
  (seq in mono, `--ink-3`); quiet steps (status lines, the agent's thoughts in italic `--ink-2`)
  stay small, tool calls are compact `--sheet` cards, offers a hairline table (stacked below 640 px).
  The loud rows are payments, each with its own look: pending (`--pending` pill, relay tx id),
  paid (`--leash-soft`, order + explorer links), needs approval (`--pending-soft`, amber border,
  inline Approve / Reject), and **blocked by your vault** — the guardrail moment: `--ink` border,
  a 45° hatched left edge, the display serif headline "Blocked by your vault", the contract error
  name, one plain sentence, "No money moved." It is calm and unmistakable, never error red.
  The task meter reuses the leash track: committed (`--ink`, never "spent") and remaining (`--leash`).
- **Owner-action pill.** "Needs your approval" is the one solid pill: `--paper` text on `--pending`
  (checked in `contrast.test.ts`), also used for the Approvals nav count.
- **Result.** The booking reference is the anchor of a finished task: mono, large, tracked, copyable.

## What we avoid
- Purple/blue gradients, neon on black, glass, glow, blobs, 3D coins, rockets.
- Emoji as icons; stock or AI illustrations; avatars of fake users; testimonials; fake metrics.
- Any amount without its unit; floats in money paths; "Success!" before the indexer agrees.
- Toasts as the only feedback; spinners without words; modals for routine actions.
- More than one accent colour on a screen beyond the state colours.
- Centered-everything SaaS hero with three identical feature cards and icons in circles.

## Signing

The wallet only ever signs, and the user must be able to check what. Rules for every owner
operation (binding for later tasks):

- **Verify before showing.** `verifyPrepared(request, prepared, vault, now)` must pass before
  anything is shown or signed. It checks the chain, the AgentVault v1 domain of the owner's own
  vault, the OwnerOp type, `keccak256(data) = dataHash`, nonce and deadline, the canonical encoding,
  and every argument of the decoded calldata against the request. The wallet signer accepts only
  its branded result. An independent `factory.vaultOf(owner)` read over the public RPC must agree
  with the backend's vault (unreachable RPC: proceed, and say so in the summary).
- **Summary from calldata, never from the form.** `describeOp` gives one plain sentence plus a
  details list. Every address the user authorises (payee, withdraw destination, session key, each
  merchant) is shown **in full, checksummed**, in mono, wrapping on small screens; never shortened.
  Directory names are untrusted: they appear only after the full address, as a secondary note
  ("labelled "Aevum Air" by the directory").
- **USD is checked, not trusted.** `createTask` leads with "You are authorising up to $X (= Y tUSD8)
  for this task". When a USD figure is shown, pass it with the rate in `display`;
  `verifyPrepared` recomputes it with the backend's half-up rule (`usdToBase`) and refuses any
  difference. Without a USD figure, show tUSD8 only.
- **`createTask.merchants` must be sorted bytewise ascending** (the backend's canonical order):
  `verifyPrepared` compares the array in order, so an unsorted request is refused as a mismatch.
- **Errors.** A payload mismatch: "The server prepared something different from what you asked
  for. Nothing was signed." A deadline that is off for the device: "The request's expiry looks
  wrong for your device clock…". The backend's `deadline-expired`: "That took too long to sign.
  Start again." Each retry starts from prepare (a new nonce).
- **Indexer lag.** After "Confirmed on chain. Waiting for the indexer…", forms hold the submitted
  values read-only for at most 2 minutes. The hold is released when the read shows them, when it
  shows something else ("Changed elsewhere"), or on timeout ("Still waiting for the indexer.
  Showing the last confirmed values — reload to check again.").
