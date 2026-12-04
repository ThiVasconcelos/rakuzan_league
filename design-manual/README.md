# Design manual

The visual language of Rakuzan League. It comes from the lo-fi prototype:
what worked was kept, what failed contrast, touch size or responsiveness
was fixed (each fix is noted).

| File | Holds |
|---|---|
| `tokens.css` | Every token value — the only place values live |
| `fonts.css` + `fonts/` | Self-hosted Barlow (SIL OFL 1.1) |
| `components.css` | Reference component styles, built only on tokens |
| `index.html` | Living manual: renders tokens and components |
| `manual.css`, `manual.js` | The manual page itself — not part of the system |

**View it:** open `index.html` in a browser (works from `file://`), or
serve the folder: `npx serve design-manual`.

Build UI from these tokens only. A value that is not in `tokens.css` gets
added there first, then used. This README holds rules, never values.

## Principles

1. **Dark, sporty, condensed.** Dark theme only. Barlow Condensed italic
   for display text, never for body.
2. **Mobile first.** Design every screen at 360px wide, then widen.
3. **Status is never color-only.** Always a text label (or icon + label).
4. **Tokens, not literals.** No hex, font, spacing or radius hardcoded in a
   component.

## Color

| Token | Use |
|---|---|
| `--color-bg` | Page |
| `--color-surface-1` | Cards, dialogs |
| `--color-surface-2` | Nested panels, hover, progress track, notices |
| `--color-line` | Dividers, decorative borders |
| `--color-border-control` | Input and outline-button borders |
| `--color-text` | Primary text |
| `--color-text-soft` | Long-form paragraphs (hero, rules) |
| `--color-text-muted` | Labels, captions, table headers |
| `--color-hero-tint` | Hero gradient start |
| `--color-accent` / `-hover` | Primary action, brand second word, semifinal |
| `--color-on-accent` | Text on accent |
| `--color-gold` | Final / champion, scheduled, focus ring, rule headings |
| `--color-success` | Win, finished |
| `--color-warning` | Walkover, overdue |
| `--color-danger` | Destructive actions, errors |
| `--color-ball` / `-seam` | The basketball marker only (body / seams) |

Tints mix a color over a surface (`color-mix(in srgb, …)`) at one of three
steps:

| Token | Use |
|---|---|
| `--tint-subtle` | Round scheduling days, the current timeline card |
| `--tint-strength` | Chip backgrounds, round weekends, playoff scheduling days |
| `--tint-bold` | Playoff weekends |

`--pattern-hatch` marks break days (calendar day and timeline marker): a
pattern, so a break never rests on color.

### Contrast rules

- Text ≥ 4.5:1 against the surface it sits on; control borders and
  meaningful graphics ≥ 3:1. `index.html` computes every pair live and
  flags failures in red.
- `--color-text-muted` is the weakest text token — never put it on
  anything lighter than `--color-surface-2`.
- The ball is a meaningful graphic: ≥ 3:1 against every surface and
  calendar tint it sits on, and its seams ≥ 3:1 against the ball.

### Fixed from the prototype

- `--red` held a light blue → renamed `--color-accent`.
- Three near-identical paragraph grays → one `--color-text-soft`.
- Control borders measured 2.0–2.7:1 (fail) → `--color-border-control`.
- Walkover status and destructive actions shared one orange → added
  `--color-danger`.

### Team colors

A team color is **data** (set in the admin panel), not a token. It is used
only for the team tag, the team card top border and chart series — never
to convey status.

- The tag text color is derived: whichever of white / `--color-bg` has the
  higher contrast against the team color (`teamForeground` in
  `manual.js` is the reference implementation).
- The admin panel rejects a team color when that best text color is below
  4.5:1, or the team color is below 3:1 against `--color-bg`.
- Prototype bug this prevents: white on MDP's yellow measured 1.96:1.

## Typography

Barlow Condensed for display, Barlow for everything else. Each `--font-*`
token is a full `font` shorthand; the matching `.t-*` class adds uppercase
and tracking where the style needs it.

| Token | Use |
|---|---|
| `--font-display-xl` | Hero title |
| `--font-display-lg` | Section titles |
| `--font-display-md` | Dialog titles |
| `--font-brand` | Brand mark ("LEAGUE" in accent) |
| `--font-title` | Card, round and team headers |
| `--font-title-sm` | Playoff stage, rule card headings |
| `--font-score` | Series score (always tabular nums) |
| `--font-tag` / `--font-tag-lg` | Team tags |
| `--font-body-lg` | Hero lead |
| `--font-body` | Default |
| `--font-button` | Buttons |
| `--font-label` | Nav links, small buttons |
| `--font-small` | Footer, secondary lines |
| `--font-caption` | Form labels, table headers, hints |
| `--font-chip` | Chips |

Every number in a table or score uses `font-variant-numeric:
tabular-nums` (the prototype's columns jittered).

## Spacing, radius, elevation

- Spacing follows a 4px grid (`--space-*`).
- Radius: `sm` inputs, `md` cards / series rows / notices, `lg` dialogs,
  `pill` buttons / chips / nav links / progress. Team tags are circles.
- No shadows. Surfaces are separated by surface steps and lines. The only
  overlays are the dialog backdrop and the blurred sticky nav.

## Layout

- Container `--container-max`, side gutter `--gutter`.
- Breakpoints `md` 768px and `lg` 1024px, mobile first (`min-width`).
- Card grids: `repeat(auto-fill, minmax(min(280px, 100%), 1fr))`.
- **No horizontal page scroll at any width ≥ 320px.** Wide content adapts;
  it never pushes the page. Playwright asserts this on every page.

## Components

Reference styles live in `components.css`; `index.html` shows each one.

### Nav

Sticky, blurred background, brand on the left. Inline pill links from
`lg`; below `lg` they collapse into a menu button that opens a sheet. Brand
and the auth button always stay visible. Current page:
`aria-current="page"`.

The breakpoint is `lg`, not `md`: five links plus brand and auth button
don't fit 768px once translated. Fixed from the prototype: the link row
scrolled sideways on mobile, hiding items.

### Button

Variants `primary`, `ghost`, `danger`; sizes default (44px) and `sm`
(36px, 44px on touch screens). Primary scales up slightly on hover.
Disabled: 40% opacity. Loading: `aria-busy="true"` shows a spinner and
keeps the width.

Fixed from the prototype: small buttons were ~30px tall — too small to tap.

### Sign-in

The nav's account control, in the calendar's segmented look: the same
track (`.signin` shares `.segmented`'s rules) holding one item.

- **Signed out:** the chosen-option pill (accent) with the Discord mark and
  "Sign in with Discord". The mark is Discord's logo, unaltered, in the
  pill's text color — allowed for sign-in buttons; never recolor or
  redraw it.
- **Signed in:** the unchosen-option style with the avatar flush left and
  the name, which ellipsizes.
- Same height as the nav's small buttons; below `md` a circle (mark or
  avatar) with the label kept for screen readers.

### Chip

The state → color mapping lives here and only here:

| Context | State | Variant |
|---|---|---|
| Series | Awaiting schedule / mandatory weekend | neutral |
| Series | Scheduled (shows date and time) | `gold` |
| Series | Awaiting result | `accent` |
| Series | Finished | `success` |
| Series | Walkover / walkover overdue | `warning` |
| Standings | Final spot | `gold` |
| Standings | Semifinal spot | `accent` |
| Standings | Eliminated | neutral |
| Calendar | Past | neutral |
| Calendar | This week (a break: now; the reserve day, a phase: today) | `gold` |
| Calendar | Up next | `accent` |

### Team tag

Circle in the team color with the derived text color. Sizes: default
(36px) and `lg` (56px, team header). Shown without the full name, it
carries the name as its accessible name.

### Card

Variants: team (top border in the team color, roster list), image (media
on top, owned art only), rule (gold heading, soft text).

### Standings table

Columns: #, Team, P, W, L, GD, Pts, Status. Semantic table with caption
and scoped headers. Below `md`: team shows the tag only (name kept for
screen readers), the P column is hidden, status chips use short labels.

### Series card

Team A | center (score, or BO3 / BO5 before the result) | team B |
status. Winner keeps full weight; the loser's name and score digit go
muted, and a screen-reader sentence states the winner. Below `md`, tags
stack above names (long names keep whole words) and the status moves to
its own line.

Editing (schedule, result, walkover) lives in the admin panel, never inline
on public pages. Fixed from the prototype: the loser was only faded with
opacity.

### Player card

A collectible card that flips. Width up to 340px; both faces share one
grid cell, so the card takes the taller face's height.

- **Front:** position, team tag, champion art (main champion's loading
  art), nickname, Riot ID, solo/duo rank as Riot reports it, three season
  stats, flip button. Background glows in the team color.
- **Back:** radar of performance attributes (ranked vs league games),
  top champions (icon, games, win rate, KDA), positive highlights, flip
  button.
- **Motion:** 3D flip (`--duration-flip`); on pointer devices the card
  tilts toward the pointer with a foil sheen; the radar series grow from
  the center (`--duration-draw`), one after the other. All off under
  reduced motion.
- **Accessibility:** the hidden face is `inert`; focus moves to the other
  face's flip button.
- **Policy:** stats are shown as measured; there is no overall rating
  (Riot forbids MMR/ELO-style alternatives) and highlights are positive
  only (no shaming).

### Data viz

Charts follow the dataviz method: color by job, validated palette, thin
marks, recessive grid.

- Categorical series use `--color-series-1` (ranked) and
  `--color-series-2` (league games) in that fixed order. Brand colors
  failed the chart checks (accent reads gray, both too light), so series
  get their own validated tokens.
- Identity is never color alone: series 1 has circle markers, series 2
  squares, and the legend repeats the shapes.
- Grid and spokes are solid hairlines in `--color-line`. Labels use text
  tokens, never series colors.
- Hover or focus on an axis shows every series' value in a tooltip; an
  sr-only table carries all values. Tooltips enhance, never gate.

### Segmented control

Switches between views of the same content (the calendar's list and
month views). A `role="group"` with an `aria-label`, holding buttons with
`aria-pressed`; icon + label, never icon only. The pressed option takes
the accent fill. The choice is remembered per browser; storage access is
wrapped in try/catch, and blocked storage falls back to the default view.

### Basketball

The league's theme marker: our own inline SVG (orange body, dark seams),
never anime art. Always `aria-hidden` — the element it sits in carries the
text. Sizes: `sm` (inside a ring), default, `lg` (timeline marker). One
meaning per form:

| Form | Means |
|---|---|
| Ball | Mandatory weekend |
| Ball in a gold ring | A series with an agreed time (gold = scheduled, as in chips) |
| Large ball on the timeline rail | This week's stage |

### Fixture

One series in a line: small tags, "×", then the agreed time (ball in a
ring), the result or the status. An undecided playoff side shows its slot
in italics. Tags and "×" are decorative; an sr-only "A versus B" ("A
contra B") names the teams, in a word because screen readers read "×" as
"times". Too narrow for one line, the meta wraps below the teams — so the
radius is `lg`, not `pill`. Used in the timeline and the calendar tooltip;
the full series card stays in the schedule.

### Season timeline

The calendar's list view: every stretch of the season in date order —
stages, breaks, the reserve day — on a vertical rail. State is relative to
today in the season's timezone:

| State | Marker | Card |
|---|---|---|
| Past | Check on a gray disc | Outlined, muted, dates only |
| This week | Large ball | Gold border and tint; phases and fixtures |
| Up next | Ring with a dot | Phases, fixtures, "starts in…" |
| Later | Empty ring | Phases |

- A stage shows its two phases, icon + label: clock "agree on a time"
  (Mon–Fri) and ball "mandatory weekend" (Sat–Sun). The phase holding
  today gets a gold "today" chip.
- Fixtures list agreed times first, earliest first.
- Breaks use a hatched square marker, the reserve day a dashed one — the
  same shapes as their calendar days.
- When today falls outside every item (before the season, between items,
  after it), a "today is…" row sits on the rail before the next item.
- From `md`, each card is one row: head on the left, dates on the right.

### Month calendar

The calendar's month view: one table per month the season touches,
derived from the data (never hardcoded). Weeks start on Monday; weekday
names come from `Intl` in the active locale (short shown, long for screen
readers). Each week opens with a band naming what it holds ("Round 3",
"Break"). Seven columns fit from 320px; months sit side by side when there
is room.

Day markers are shape + label, never color alone:

| Day | Marker |
|---|---|
| Agree on a time | Light tint of its stage: rounds neutral, semifinal accent, final gold |
| Mandatory weekend | One tint step stronger, plus a ball |
| Series with an agreed time | Ball in a gold ring, plus a count above one |
| Break | `--pattern-hatch` |
| Reserve day | Dashed outline |
| Today | Number on a light disc, `aria-current="date"` |

- Every marked day carries an sr-only label. A day with agreed series is
  a button whose label lists them; hover, focus or tap shows the teams in
  a tooltip, centered on the day and clamped inside the month. The tooltip
  repeats the label, so it is `aria-hidden`.
- One tooltip for the whole calendar: another day, in any month, replaces
  it. Following WCAG 1.4.13, it sits flush under the day and takes the
  pointer, so the mouse can move onto it; it stays while the mouse is on
  the day or the tooltip, or while the day has focus. Escape closes it
  from anywhere, and so does a tap outside the days and the tooltip.
- The legend sits above the months, one key per marker. Keys reuse the
  day classes, so the legend always matches the grid.

### Progress, notice, form controls, dialog, hero, footer

- **Progress:** native `<progress>`, always paired with a text label.
- **Notice:** gold left border; calendar breaks and announcements.
- **Form controls:** 44px tall, label above, error below linked with
  `aria-describedby`. Dates are entered and shown in `America/Sao_Paulo`,
  formatted with `Intl` for the active locale.
- **Dialog:** native `<dialog>`, title in `--font-display-md`.
- **Hero:** gradient from `--color-hero-tint`; art on the right, masked
  and faded. A CTA leads to something the viewer can do (the prototype's
  public "Marcar jogos" led to an admin-only action).
- **Footer:** must carry Riot's legal notice (Riot developer policies).

## Motion

Hover and press use `--duration-fast`; the progress fill uses
`--duration-slow`. Nothing else animates. `prefers-reduced-motion: reduce`
turns off transforms, transitions and smooth scroll.

## Accessibility

- Focus: 2px gold outline, 2px offset, on `:focus-visible` only.
- Touch targets ≥ 44×44px on coarse pointers.
- `lang` follows the active locale.

## i18n

All UI text comes from locale keys (`pt-BR`, `en`). Plan for ~30% length
variance between locales: no fixed widths on text, no text baked into
images.

## Imagery

- No hotlinking. Assets live in the repo (or our storage) with a known
  license.
- The prototype's Kuroko no Basket art (hero and the three stage cards)
  is kept for this private league site, self-hosted in `web/public/art/`
  — never hotlinked. It is not ours: replace it before the site goes
  public beyond the league. A missing file hides its `<img>` and the
  design's gradient shows instead.
- Champion images come from Data Dragon, pinned to one version and served
  through the app's cache: square icons
  (`/cdn/{v}/img/champion/{Id}.png`) in lists, loading art
  (`/cdn/img/champion/loading/{Id}_0.jpg`, portrait) on player cards.
  `{Id}` is the internal ID from `champion.json` (Wukong is `MonkeyKing`).
- Data Dragon has no position icons; positions are text.
- Riot's game art is allowed; Riot's logos are not.

## Not designed yet

MVP poll, admin panel, player profile (champion detail, maps), game
detail. Spec each one here, and add it to `index.html`, before building
it.
