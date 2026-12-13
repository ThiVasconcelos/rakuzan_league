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
| `team-color.js` (+ `.d.ts`) | The team color rule, run by the manual and the app |
| `manual.css`, `manual.js` | The manual page itself — not part of the system |

**View it:** open `index.html` in a browser (works from `file://`), or
serve the folder: `npx serve design-manual`. From `lg` a sticky sidebar
lists every section and component group (built from the headings) and marks
the one being read; each color swatch copies its `var(--token)`; the main
components show a Do / Don't pair.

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
pattern, so a break never rests on color. `--pattern-court` is the
half-court line drawing behind the player card's front — decoration, used
as a mask in a faint text tint.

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
only for the team tag, the team card top border, the winner's edge and tag
ring on a decided series card, and chart series — never to convey status
(the series card states the winner in text too).

- The tag text color is derived: whichever of white / `--color-bg` has the
  higher contrast against the team color. `team-color.js` is the one
  browser implementation of this rule and the check below: the manual's
  checker and the app's forms both load it (the server mirrors it in
  `internal/league/color.go`).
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
| `--font-code` | A tournament code, a match ID (monospace) |
| `--font-jersey` | The player card's overall rating (the big number) |

Every number in a table or score uses `font-variant-numeric:
tabular-nums` (the prototype's columns jittered).

## Spacing, radius, elevation

- Spacing follows a 4px grid (`--space-*`).
- Radius: `sm` inputs, `md` cards / series rows / notices, `lg` dialogs,
  `pill` buttons / chips / nav links / progress. Team tags are circles.
- No shadows. Surfaces are separated by surface steps and lines. The only
  overlays are the dialog backdrop and the blurred sticky nav.

## Layout

- Container `--container-max`, side gutter `--gutter`. A search field
  grows to `--search-max` at most.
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
`aria-current="page"`. Below `md` the brand may wrap its two words, so
brand, language, account and menu share the bar down to 320px.

The breakpoint is `lg`, not `md`: six links plus brand, language and auth
button don't fit 768px once translated; they fit 1024px in both locales,
signed out (the widest button) included. Fixed from the prototype: the link row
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
- **Account dialog** (the signed-in control opens it): avatar and "signed
  in as", then, under a hairline, "Your player": the linked player's
  nickname and Riot ID with a ghost button to their page, or a line saying
  the account has no player yet and a ghost button to the join page; then
  sign out and close.
- **Back where you were:** Discord lands every sign-in on the home page;
  the page the user signed in from comes back on its own (kept in this
  tab's storage for the ten minutes a sign-in may take).

### Key

`.kbd` — a keyboard key or mouse button named in text: `--font-caption`
on `--color-surface-2`, a control border with a thicker bottom edge (a
keycap), `--radius-sm`, no wrap. Several in a row are separated by text
("W A S D" is four, "Shift" one). Used by the arena's controls list.

### Check

A checkbox with its words (`.check`, 2026-12-13): the box first, then what
ticking it says, in label type; the whole label is the click target and
the box keeps the browser's own focus ring. Used for a confirmation an
action waits on — "Confirmo o complete (sem passar o peak elo)" before a
game file with stand-ins can be saved.

### Chip

The state → color (and icon) mapping lives here and only here. Series and
standings chips open with their icon, then the label — never one alone.

| Context | State | Variant | Icon |
|---|---|---|---|
| Series | Awaiting schedule / mandatory weekend | neutral | `calendar` |
| Series | Scheduled (shows date and time) | `gold` | `clock` |
| Series | Awaiting result | `accent` | `hourglass` |
| Series | Finished | `success` | `check` |
| Series | Walkover / walkover overdue (a double walkover's label: both lost) | `warning` | `alert` |
| Standings | Final spot | `gold` | `flag` |
| Standings | Semifinal spot | `accent` | `check` |
| Standings | Eliminated | neutral | `cross` |
| Standings | Withdrawn (the team left the season; shown whatever the progress) | `warning` | `alert` |
| Calendar | Past | neutral | — |
| Calendar | This week (a break: now; the reserve day, a phase: today) | `gold` | — |
| Calendar | Up next | `accent` | — |
| Request | Awaiting admin | `accent` | `hourglass` |
| Request | Approved | `success` | `check` |
| Request | Signed (a free agent a team signed) | `success` | `flag` |
| Request | Rejected (can be sent again) | `warning` | `alert` |
| Request | Cancelled (by the user) | neutral | `cross` |
| Tavern bet | Awaiting result (window closed) | `accent` | `hourglass` |
| Tavern bet | Won (with what came back) | `success` | `check` |
| Tavern bet | Lost (with a late raise refunded, when any) | neutral | `cross` |
| Tavern bet | Refunded (placed after the close, a team that left the series) | neutral | `flag` |
| Tavern series | The player's bet (stake and team) | `accent` | `check` |
| Tavern wallet | Broke | `warning` | — |
| Tavern rich | Baron of Bilgewater (the only richest) | `gold` | `flag` |
| Tavern rich | You (the viewer's row) | `accent` | — |
| Tavern rich | Broke (a balance of zero; the user, 2026-12-06) | `warning` | — |
| Game list | Win | `success` | `check` |
| Game list | Loss | neutral | `cross` |
| Code game | In a series game ("Game 2") | `success` | `check` |
| Code game | Not attached (no result yet, or refused) | `warning` | `alert` |
| Code game | Remake or unfinished; moved by an admin | neutral | `cross` |
| Test game | Match read | `success` | `check` |
| Test game | Code waiting for its game | `accent` | `hourglass` |
| Patch note | Buff | `success` | — |
| Patch note | Nerf | `danger` (new, 2026-12-07) | — |
| Patch note | New hero of the alley | `gold` | — |
| Patch note | Change (neither buff nor nerf) | neutral | — |
| Stand-in | "Complete": a player who filled in for the team in that game, off its roster | neutral | — |

### Patch notes

Gnar Fu's lobby (docs/arena.md, Patch notes): a section titled "Patch
notes" with each patch as a block — "Patch 1.1" in `--font-title-sm` and
the day muted beside it; under it one row per note: the hero's round icon
(28 px; "Todos" a neutral disc for a change to everyone), the kind's chip
(the table above) and the note in `--font-label`. One patch shows at a time, the newest first, with a pager under it: a
ghost small button "Newer" (chevron left) and "Older" (chevron right) at
the ends, disabled at the first and last, and "1 of 3" in caption type
between them (2026-12-08).

### Icon

Our own line set (`web/src/components/Icon.tsx`; the manual's sprite
repeats the drawings): calendar, clock, hourglass, check, alert, flag,
cross, list, chevron left / right. 24-unit grid, 2px round strokes in
`currentColor`, 16px (12px inside a chip). Always `aria-hidden` beside a
visible label; an icon-only control (the picker's month arrows) carries an
`aria-label`.

### Team tag

Circle in the team color with the derived text color. Sizes: default
(36px) and `lg` (56px, team header). Shown without the full name, it
carries the name as its accessible name. A team's image fills it from
the default size up (Team logo).

### Team link

A team's tag and name as one link to its group on the players page
(`/jogadores#<tag in lowercase>`, docs/players.md) — in the standings, the
series cards and the timeline's fixtures. Never inside a calendar day
button or the tooltip. No underline at rest; hover underlines the name and
rings the tag (tag-only links included). The place it sits in sets layout
and color, so a muted loser stays muted.

### Text link

A link inside a sentence ("Still no team? Join as a free agent"):
`.text-link`, the accent color and an underline at rest, since the words
around it give no other cue; hover takes the accent hover color. A link
that stands alone is a button.

### Card

Variants: team (top border in the team color, roster list), image (media
on top, owned art only), rule (gold heading, soft text).

### Standings table

Columns: #, Team, P, W, L, GD, Pts, Status. Semantic table with caption
and scoped headers. Below `md`: team shows the tag only (name kept for
screen readers), the P column is hidden, status chips use short labels.
On coarse pointers the team link fills its cell's height, so the tag-only
link is still a 44px target.

### Series card

Team A | center (score, or BO3 / BO5 before the result) | team B |
status. Winner keeps full weight; the loser's name and score digit go
muted, and a screen-reader sentence states the winner. A double walkover
has no winner: both sides go muted and its status chip says both lost.
Once decided, the winner's team color edges the card on the winner's side
and rings the winner's tag. Each side is a team link. Below `md`, tags stack above names
(long names keep whole words) and the status moves to its own line; from
`lg` the center and status columns are fixed, so scores line up down a
stage.

Editing (schedule, result, walkover) lives in the admin panel, never inline
on public pages. Fixed from the prototype: the loser was only faded with
opacity.

### MVP poll

The community vote for the best player of a series, a round and the season
(docs/league_rules.md, MVP). Results open the polls on their own; the site
only shows them, and only once one exists.

- **Where:** a played series' card ends with its poll strip (a walkover has
  no poll); a round's block ends with the round's poll card once every
  series has its result; the final's block ends with the season's.
- **MVP mark (`.mvp-mark`):** our own crown, drawn on the icons' 24-unit
  grid in gold — outlined while a poll is open or when it ended without
  votes, filled for a winner. Always `aria-hidden`: the words beside it say
  "MVP".
- **Strip (`.mvp-strip`):** the mark, a gold caption naming the poll
  ("Series MVP", "Round 3 MVP", "Season MVP"), one line, one small button:

  | Poll | Line | Button |
  |---|---|---|
  | Open | Clock + "closes in 23 h 12 min" | Vote for MVP (primary) |
  | Open, voted | "Your vote: Pitbull", then the countdown | Change vote (ghost) |
  | Closed | The winner — tag and nickname, a link to their page — and "7 of 12 votes"; a tie names every winner, "each" | See the votes (ghost) |
  | Closed, no votes | "Nobody voted", muted | — |

  The countdown is a `role="timer"` in minute steps on the server's clock,
  the exact closing time in its `title`. On a series card the strip is the
  last row, across every column, under a hairline. The round's and the
  season's (`.mvp-strip--stage`) sit on their own surface after the stage's
  cards and rise in after them; once there is a winner, a gold border and a
  subtle gold tint (gold = champion, as in chips).
- **Ballot (`.ballot`):** a dialog — the poll's name as its title, under it
  the series' fixture and the countdown (or "closed · 12 votes"), and while
  open the reminder that votes show only at the end. That head, the
  sign-in block and the candidates scroll as one (`.ballot__body`) between
  the title and the close button, which never scroll away — so a short
  screen (a phone on its side) still reaches the candidates.
  - **Rows (`.ballot-row`):** team tag, nickname (a link to the player
    page), position and team name; team order, a gap where the team
    changes.
  - **Open, signed in:** each row ends with its vote button, and the list
    (labelled "Candidates") works like a segmented control: `aria-pressed`
    buttons, the pressed one reading "Your vote" with a check, its row
    taking the accent edge and a subtle accent tint. Picking another changes the vote
    at once (`aria-busy` while it saves); a polite status line under the
    list says it was saved, or the error in words.
  - **Signed out:** a sign-in block (why, and the Discord button) above the
    list; the candidates still show, without buttons. The open poll is in
    the URL (`?mvp=<poll id>`), so the dialog opens again after Discord —
    and a shared link opens it too.
  - **Closed:** most voted first; each row ends with its votes, over a thin
    share bar once it has any (decorative: the number is the data). Winners get the filled
    mark, gold numbers and bar, and a gold edge; the viewer's own vote keeps
    a "Your vote" line.
- **States:** loading — skeleton rows, which never scroll (a scroller would
  take the dialog's first focus and drop it when the rows come); a failed
  load — the error and Retry; a poll that ends on screen shows its result
  without a reload, within a tick of the countdowns' clock — or the next
  one, if that read fails.

### Player card

A collectible card with **one face — it does not flip** (the user,
2026-12-05: "bota o eixo na frente e deixa a cartinha sem flip mesmo …
porque em si o cara consegue ver em mais detalhes"). Width up to
`--card-max` (340px) at `--card-ratio` (1 / 2: 340×680), the same size for
every player; narrower than that (a 320px phone) it takes
`--card-narrow-height` instead of the ratio: the radar's labels keep their
size, so the chart needs the room. It **fits without scrolling**
on a phone and on a desktop (the user: "tô achando o scroll ruim no PC"):
nothing inside scrolls, the radar shrinks to the height the body leaves
it. Everything that does not fit lives on the player page beside the card
or in "Mais detalhes".

- **Top:** the champion art (main champion's loading art) as a short band,
  with the **Nota Rakuzan** in its top-left corner, FIFA style: the number
  in `--font-jersey` — the card's one big number, 1–99 (55–99 in
  practice), from championship games only (docs/riot_data.md, "Card
  scoring v2") —, the "Nota Rakuzan" label with its info tip and a
  "Provisional" tag while it rests on 3–5 games. Before enough
  championship games the corner shows a muted "–" whose tip (and
  screen-reader text) says when the rating comes and why it waits. The
  team tag (or the "Free agent" chip) sits in the art's top-right corner
  with the position under it and the main champion's caption under that,
  all one right-aligned column in the flow, so a tall team image never
  sits on the caption (the user, 2026-12-06). No jersey number. Background glows in the team color;
  `--pattern-court` draws faint half-court lines behind the card — the
  Rakuzan identity.
- **Identity line:** nickname (one line, ellipsized), Riot ID, solo/duo
  rank as Riot reports it ("Flex" added when the card fell back to flex).
- **Radar, the card's body:** the series switch (Ranked | Championship,
  only when both exist; otherwise one muted line "no championship games
  yet") above the radar; the radar takes the rest of the card's middle.
  Its head names the focused series' queue and games ("Solo/Duo · 200
  games"); the view's line (which games, how they are aggregated) lives in
  its info tip.
- **Footer:** the three season stats (KDA, CS/min, win rate), each with
  its info tip, and the "Mais detalhes" button.
- **No Riot account:** a silhouette instead of the art and "no Riot
  account linked" instead of the ranked radar; the corner still shows the
  Nota Rakuzan (or "–"); with championship games the radar shows the
  championship series alone.
- **Every role shows all nine axes** (the user, 2026-12-05, reversing the earlier rule: "no caso do sup pode deixar farm, não tira não, só mostra mesmo, tem problema não ser baixo"): a support's farming is drawn like any axis, usually low. Should an axis ever come back `not_applicable`, it is left out of the shape rather than drawn empty; an axis with too few games still shows with its "–" and reason.
- **Series switch:** it picks the **focused** series — the one whose
  numbers the axis labels show, drawn on top — while the other stays faint
  behind it (Data viz). It is the player page's view (Role views → Page
  view): ranked first when it has a value.
- **Radar:** two series on one 1–99 scale (docs/league_rules.md, Player
  cards): the standard axes (Damage, Survival, Farming, Gold, Vision)
  against fixed anchors, the league-referenced ones (Fighting, Early game,
  Precision, Evasion) with a low end from the league's lobbies; each
  axis's tip says which. Each label shows the axis and the focused score on
  one line and, on a standard axis, the headline's real value under them
  ("Farming 74" / "8.3 CS/min"); an axis with no value shows a muted "—"
  and is a gap in the shape, never a 0. Labels never overflow the card:
  they shorten ("Início") before they wrap.
- **Motion:** on pointer devices the card tilts toward the pointer with a
  foil sheen; the radar series grow from the center (`--duration-draw`),
  one after the other; a view or role switch redraws them. All off under
  reduced motion. No flip, so `--duration-flip` is no longer used.
- **Accessibility:** one face, read top to bottom; the radar has a text
  alternative (each axis with its score and real value); the switch is a
  segmented control with `aria-pressed`.
- **Policy:** stats are shown as measured; the Nota Rakuzan comes only
  from the league's own championship games, never from ranked, and its
  tip carries the caption that it is not a Riot ranking or MMR (Riot
  forbids MMR/ELO-style alternatives to its ladder; wording in
  docs/riot_data.md). The ranked axes are never averaged into a number.
  Highlights (on the player page) are positive only (no shaming).
- **In the manual:** real cards of four league players, from
  `data/players.js` — the JSON of `GET /api/players/{id}/card` (v2), and
  one player's `/details` and `/games` for the details panel, generated
  from a copy of the league database, never edited by hand. A classic
  script that sets globals, so `index.html` still opens from `file://`.
  The same file feeds the mini cards, players grid, team teaser, player
  page and details panel below. Regenerate it the same way when the
  card's shape changes, and once the league has championship games (the
  championship series and the Nota Rakuzan then show in the manual too).

### Info tooltip

Explains a number where it is shown (asked by the user, 2026-12-05). A
small focusable "i" button beside the label (`aria-describedby` to the
tip, its accessible name "What is {label}?"); the tip opens on hover and
focus, toggles on tap, closes on Esc, a tap elsewhere or blur; one open
at a time; it never covers the number it explains and never clips at the
viewport (flips above/below, max width ~32ch). Text in `--font-small` on
`--color-surface-2`, a line border, no shadow. The tip holds what the
number measures and how it is computed, in plain words: the formula,
which games (ranked solo/duo median, or championship mean), the scale
(0–99 and what the 99 anchor is), the minimum games. The words come from
locale keys written from docs/riot_data.md ("Card scoring v2") — one
source: when a formula changes, its tip changes with it.

- **Player card and page:** every number has one — the overall rating,
  each radar axis (the radar's labels are the triggers), the front's
  stats, and every stat in "Mais detalhes" (group headings carry one for
  the group).
- **Touch:** the trigger is at least 24px with a 44px hit area; the tip
  is read by screen readers through `aria-describedby`, never only on
  hover.
- **Where it lives:** the tip (`.info-tip`, `role="tooltip"`) is placed
  under `<body>` — or inside the open dialog, whose top layer would hide
  it otherwise —, fixed and positioned by script, so the card's 3D
  transform and its faces' overflow never clip it. It stays in the DOM
  while closed, so `aria-describedby` always has its words.
- **Opening:** hover opens it for a mouse (it stays while the pointer is
  on the trigger or the tip); keyboard focus opens it (a tap's focus does
  not, so the tap itself toggles); Enter or Space toggles it.
- **Placement:** below what it explains, or above when the number sits
  under its label (the front's stats), flipped when the viewport has no
  room; what it avoids is the label and the number together, so it never
  covers the number.
- **Labels as triggers:** a radar axis's label is a button that opens the
  axis's tip itself, with no "i" beside it: the tip names the axis, what
  it measures, its kind and scale, then one line per series (marker,
  score, the metrics' real values and scores, games, "small sample").

### Compare

The players page's comparison (docs/players.md, Compare). **The call**: a
full-width tile under the page title — gold border at 45%, a faint gold
gradient from the left on `--color-surface-1`, two card backs tilted ∓10°
(30 × 40, gold rim, `--color-surface-2`), the title "Comparar cartinhas"
in `--font-display-md` uppercase over a muted `--font-label` line, and a
gold pill "VS" at the right; the whole tile is one button (the global
gold focus ring). **The view**: the title and a ghost "Fechar
comparação"; two **slots** with a gold "VS" between them (surface-1,
radius-lg; the active one ringed in gold; a 56 px thumbnail, the name in
`--font-display-md` as a link, the team muted, a ghost "Trocar"; empty: a
dashed 48 px "+" and "Escolher o jogador 1"; below 600 px the slot stacks,
centred); the **picker** under them (gold-rimmed panel: the gold
uppercase prompt, a search field, the team badges as a filter — 55%
opacity until pressed, gold ring when pressed — and a grid of 84 px
thumbnail buttons: a 44 px champion icon ringed in the team's colour, the
nickname, a gold "1"/"2" badge on the chosen); the **role switch**: seven
equal tiles in a surface-1 frame (★ for main, the role icons, a caption
under each; pressed = a gold tint and a gold icon; four per row below
480 px) beside the Ranked / Championship segmented control; then the radar (with
`--space-6` side padding: two scores per label) and the table side by
side from lg, stacked below it. In the table the higher number of a row
is `--color-text` bold, the other muted; a muted note under both.

### Mini card

The small front of a player card, for lists (docs/players.md): the main
champion's art cropped to the top, the Nota Rakuzan over it in
`--font-display-md` (the same number and muted "–" rule as the big card;
its words, "Rakuzan rating 68", stay in the link's name), the team tag
(or the "Free agent" chip) in the corner, then nickname, position (or
"position to be set"), the rank chip and three stats. A substitute's
position reads "Substitute" — on the big card and the player page too. A player with no
Riot account shows the silhouette and the "no Riot account" line instead.

- The whole card is one link to the player's page; its accessible name is
  the nickname and what follows.
- The team color glows from the bottom and edges the card; hover (pointer
  devices) brings the edge to full team color and tilts the card a little
  — no tilt under reduced motion.
- It carries the same `view-transition-name` as the big card, so opening
  it morphs one into the other (Motion).
- **Mini radar before the nickname**, at its left (2026-12-07: a long
  nickname pushed it out of the card; now the nickname wraps to a second
  line instead, never cut) (the user, 2026-12-05: "só mostra os
  eixos na cartinha quando tá no tamanho real, não na miniatura … na
  miniatura podemos colocar ele pequeno ao lado do nick … deixe a UI/UX
  boa"): the radar's shape alone, about the nickname's height times two
  (no labels, no numbers, no grid rings beyond the outer one), in the
  focused series' color — a glance at the player's style. Hover or focus
  (pointer devices) shows a tip with the three strongest axes and their
  scores and real values; the link's accessible name carries the same
  summary ("forte em Visão 92, Farm 80, Luta 74"). Without enough data:
  no mini radar (never an empty shape). Below 360px wide it hides before
  the nickname loses room. The full radar, with labels and values, lives
  only on the big card.

### Players grid

The players page (`/jogadores`): mini cards in a
`repeat(auto-fill, minmax(…))` grid, two columns on a 360px phone. Every
mini card in a grid has the same size (the rows stretch them; nickname
and stats never grow a card — long text truncates with its full value in
the accessible name).

- **Tabs:** a segmented control, Teams / Free agents / Roles (Role
  views) / Records / Championship (Championship stats), each of the first
  three with its count (`.segmented__count`); the tab lives in the URL
  (`?aba=free-agents`, `?aba=funcoes`, `?aba=recordes`,
  `?aba=campeonato`), so links and Back restore it. Below `md` it is
  `.segmented--row` (Segmented control): up to three tabs share a row
  across the page, the fourth and fifth fill a second row, 320px too —
  never a tab cut off or scrolled away. Beside it, a search field that
  filters every tab by nickname or Riot ID, ignoring case and accents.
- **Teams:** first a row of tag links, one per team (`#gen` anchors);
  then one group per team, in standings order — the large tag, the name as
  a heading, the player count and the president, a rule in the team color,
  and the team's mini cards. A team with no approved player yet keeps its
  group and anchor, with one muted line in place of the cards; a search
  shows only the teams it found players in.
- **Free agents:** two entry tiles open the board — "I want to play" and
  "Sign up my team", the join page's own tiles, each opening its flow
  there (`/participar?via=free-agent`, `?via=time`) — then the approved
  free agents. Entry tiles are dashed (a way in, not a player), with a
  "+" mark, a title and a line on what happens next.
- Empty search, empty board or a season with no team yet: one muted line
  saying so.
- **Records:** the league's championship records (Records): a title, a
  line on what counts, then a `.table` in a `.table-scroll` — the record,
  its value, who set it (team tag and a link to the player), the champion
  (icon and name), the game as a link to the game page ("vs JDG · game
  2") and the date. No game yet: one muted line.

### Team teaser

The home page's short take on the players page: a team card (top border in
the team color) whose tag and name are a team link to its group, and its
players as links to their pages, teams in standings order as on the
players page; below the cards, one primary button to the full players
page.

### Player page

`/jogadores/:id-:slug` (docs/players.md).

- **Layout:** phone — back and copy-link on top, the big card, the pager
  (previous / count / next, each with the neighbor's nickname), then the
  details. From `md` the pager's buttons flank the card as round chevron
  buttons (the nicknames stay as their accessible names) with the count
  below; from `lg` the details sit beside the card.
- **Details:** the nickname (the page's `h1`), Riot ID, the team link (or
  the free agent chip), position and president chips; then blocks with a
  title each: the **Nota Rakuzan** (its title with the info tip; the
  number in `--font-display-lg`, or a muted "–", beside where it stands —
  provisional, waiting for games or peers —, and under it the caption:
  computed only from Rakuzan League games, not a Riot ranking or MMR),
  then "More details" (primary `sm`; it opens the details panel), ranked
  (solo and flex, each with its season record), the ranked records
  (Records), "played together" (`.together`: the league players they
  queued ranked games with on the same team, each a team tag, a link and
  "12 games together · 8 wins" — shown only when both chose it; on the
  player's own page a checkbox makes the choice, with a line saying why;
  never "duo"), every champion (the first few, then "show all"),
  highlights, and the data note in muted text
  (games counted, since when, the flex fallback, and that the attributes
  use fixed references — the benchmark version — never league players).
- **Back:** "Back to <team>" (or to the free agents) returns to the same
  tab, group and scroll position. Below `md` the button shows only the
  list's name (the full text stays its accessible name), so back and copy
  link share one row. Copy link says "copied" in the button for a moment;
  a status line reads it out.
- **Claim:** a player of the season (on a team or the free agent board)
  no Discord user has claimed ends the details
  with "Is this you?" and a ghost button to the claim flow, which opens
  on "Is it you?" about that player (`?via=sou-eu&jogador={id}`;
  `.player-details__claim`, a hairline above it).
- **States:** loading — a card-shaped skeleton (the card's size); no Riot
  account — the card's no-account front and a line saying what completes
  it (the president registers the Riot ID, or data collection finds the
  account), and, with championship games, a card that flips to its
  championship series and the "More details" button; not enough games —
  the radar says "not enough data".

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
- The series color follows the view, never the order: ranked is always
  `--color-series-1`, championship always `--color-series-2`, alone or
  together.
- **Radar:** both series share one 1–99 scale and overlay. A null axis is
  a gap — no marker, and the outline breaks between its neighbors —
  never drawn as 0. A marker on a small sample (ranked under 30 games,
  championship under 6) is hollow, and the legend adds a "small sample"
  key with a hollow marker. The focused series (the card's switch) draws
  on top; the other at half opacity with a fainter fill. The axis labels
  are HTML buttons around the chart, never past the chart's edge: the
  top and bottom ones grow away from their point, the side ones center on
  it. Nine axes leave neighbors close, so a label that would cover one
  above it moves down below it, and the radar grows by what passes the
  chart's bottom; labels never overlap, at 320px too. Each one's
  accessible name carries every series' value, and it opens the axis's
  info tip. An sr-only table carries all values.
- **Line chart** (the details panel's gold curve): one series, a 2px line
  in the view's color, round markers with a 2px surface ring (squares for
  championship), a 10% area wash, three recessive gridlines with clean
  ticks (`notation: compact`), the last value labelled at its end. Hover
  shows a cursor line and the nearest point's value; an sr-only table has
  every point.
- **Diverging bars** (lane differences at 10 and 15): a signed number
  over a bar from the middle of a surface track, in the view's color
  whichever the sign — a deficit is not shamed with red.
- **Rift map:** our own marks over Data Dragon's minimap, by shape — kill
  a filled circle with a dark ring, death a light cross with a dark halo,
  assist a ring —, each kind toggled from the legend, and a minute range
  (`.rift-map__range`: two native sliders, "From" and "To", 0 to the last
  mark's minute, their values beside them, the ends never crossing, and a
  live line "Minute 0 to 25: 6 marks") narrowing every kind, the legend's
  counts and the table; a "Heat map" checkbox (the user, 2026-12-06)
  turns the marks into a 24 × 24 grid of blurred cells, one layer per
  kind shown in its color — kills `--color-series-1`, deaths
  `--color-danger`, assists `--color-series-2` —, each cell's opacity its
  share of the densest cell; a table counts them by zone (the text
  alternative).
- Tooltips enhance, never gate: every value is also in text or a table.

### Role views

The players page's "Funções" tab and the player page's role strip
(docs/players.md, Per-role views — the contract and the numbers).

- **Role icon** (`.role-icon`; `web/src/players/RoleIcon.tsx`, the
  manual's sprite repeats the drawings): our own line drawings on the
  Icon grid (24 units, 2px round strokes, `currentColor`) — top, mid and
  bot as their lane over a faint minimap frame, jungle a pine, support a
  shield. Never Riot's position art. Always beside the role's name, which
  carries the meaning. The **role mark** (`.role-mark`) is the icon in a
  `--color-surface-2` circle at the team tag's sizes (`lg` in a role
  group's header).
- **Page view** (`?visao=campeonato`; ranked when absent, championship
  for a player with no Riot account): the player page's numbers come from
  one view at a time. The role block opens with the switch "Ranqueadas |
  Camp", each option with its games at the role; the card back's series
  switch is the same choice. A link from the Funções tab to a role
  measured in championship games opens on it.
- **Role strip** (`.role-strip`, a `role="group"` named "Role"): five
  fixed rows (top → support) and a sixth, "Geral" — every lane together,
  its icon the minimap frame with the three lanes, a full bar (the user,
  2026-12-06) —: role icon and name, a share bar in a
  neutral fill (the role's games ÷ the view's), "48 jogos · 27V-21D ·
  56%"; the selected row is a pressed button outlined in the accent; the
  default is the view's main role (the radar series' position). A row
  under the minimum (ranked under 15 games, championship 0) is dimmed and
  `aria-disabled`: tapping it opens its info tooltip (the count and the
  rule) instead of selecting it. Below `md` the strip is five segments
  side by side — icon, name and games — inside 390px (320px too), "Geral"
  a full line under them, and one
  line under it repeats the selected role's numbers in full. Switching
  role grows the radar's series again from the center (off under reduced
  motion), and everything below follows: the Nota, tiles, Mais detalhes,
  the champion table and recent form. A selected role this view does not
  offer stays outlined and the blocks below say why — but a view with no
  game at all (no Riot account, no championship game yet) says nothing
  about the role: its blocks show the view's own empty state, since no
  other role would help. While the chosen role loads, the tiles and recent
  form keep the last role's numbers at the dimmed rows' opacity
  (`aria-busy`), so nothing below them moves.
- **Funções tab:** a third option of the players page's segmented
  control (`?aba=funcoes`), with its count. A row of role links (role
  icon and name, anchors `#top` … `#support`) like the team links, then
  one group per role in fixed order — the role mark, the name as heading,
  the player count — and "Sem função ainda" (`#sem-funcao`) last. A role
  with no player keeps its group with one muted line; a search keeps only
  the groups it found players in. Beside the search, a sort switch
  (segmented, "Nome | Nota Rakuzan", in the URL as `?ordem=nota`), Nome
  selected; Nota puts players without one last, by name.
- **Role mini card** (`.mini-card` in a role group): the art of the main
  champion at that role, the Nota in the corner and the team tag as
  usual; under the nickname a share chip — "Mid · 80% do camp" (measured
  in championship games), "Mid · pelo elenco" (the roster position),
  "Mid · por ranked" (a free agent's main ranked role) —, a muted
  "também: Top 30%" line for a second role with 20%+ of those games,
  then the same rank chip and three stats as the team groups — KDA,
  CS/min, win rate (the user, 2026-12-07; the games at the role and the
  win rate there before). The card links to
  the player page on that role (`?funcao=mid`, plus `?visao=campeonato`
  for a championship role); previous / next there walk the role group in
  the tab's order (the list key carries it: `de=funcoes-mid` by name,
  `de=funcoes-mid-nota` by the Nota, and Back returns to that order),
  opening each neighbor as its card does — unless the visitor picked
  another role or view on the page, which the walk keeps.
- **Sample size:** every rate with its n beside it. The **low-sample
  glyph** (`.sample`) marks a number resting on a small sample (the API's
  `small` flag: ranked under 30 games, championship under 6): the radar's
  hollow marker as a 10px ring in `--color-text-muted`, a 24px button
  with a 44px hit area on coarse pointers, its accessible name "Small
  sample" and an info tooltip with the count ("Small sample (4 games):
  this number can still move a lot"). Inside another button (a radar
  label) it is drawn but `aria-hidden`; the label's tip says it in words.
- **Headline tiles** (`.headline-tiles`): four compact tiles between the
  Nota and "More details", 2 × 2 below `md`, four across from `md` when
  the column has room (`repeat(auto-fit, minmax(…))`): the metric's name
  with its info tip — the "More details" stat's own words, one source for
  both (recent form's blocks too) —, the value in `--font-score` (with the
  low-sample glyph when small), a reference bar, and "típico 6,5 · 48
  jogos" (championship: "liga 6,5"), then its badge when earned
  (Badges). A value the role lacks shows "—" and "dados insuficientes".
  Colors stay neutral: no tile says good or bad.
- **Reference bar** (`.ref-bar`): a 4px track on `--color-surface-1`
  (`--color-line` on a surface-1 tile), the value as a fill from 0 in
  `--color-text-soft`, and the reference as a 2px tick taller than the
  track in `--color-text` — one linear scale from 0 to 1.25 × the larger
  of the two, so the fill ends left of the tick when the value is under
  the reference. A negative value draws no fill. Decorative
  (`aria-hidden`): the text beside it carries both numbers. In "More
  details" every stat with a reference has one under its value. The
  **number-line variant** (`.ref-bar--line`) is for a radar axis's tip:
  no fill, the floor, typical and excellence as three ticks (short,
  medium, tall) and the value as the series' marker (circle or square in
  its color) on a scale from the smallest to the largest of the four,
  with "floor 5.5 · typical 6.9 · excellence 9.2" written under it —
  from the benchmarks, never the Nota's league-lowest anchor.
- **Champion table** (`.champ-table`): champion, games, W-L, WR, KDA,
  CS/min, damage/min, KP and % of games leaving lane ahead, at the page's
  role and view; most games first. Each header is a button inside its
  `th` (`aria-sort` on the `th`; a small chevron shows the direction);
  pressing it sorts by that column, again reverses it. A row whose
  champion the view's filter offers (ranked: 10+ games there; any count
  in the championship view) has its champion as a link that opens More
  details filtered to it; the others are plain text. The table sits in
  its own scroll container (`.table-scroll`: `overflow-x: auto`, focusable,
  named by the table) with the champion column sticky on
  `--color-bg`, so the page never scrolls sideways. The first six rows,
  then "Mostrar todos (N)". Missing values are "—".
- **Recent form** (`.form-blocks`; ranked only, from 40 games at the
  role): a caption "Últimos 20 jogos vs os 312 da temporada como Mid",
  then four small blocks (2 × 2 below `md`): the name, the last-20 value
  in `--font-score`, "temporada 52%", and the difference in text with a
  neutral arrow (↑, ↓ or → for no change) in `--color-text-soft` —
  never red or green, never a verdict.
- **By game length** (`.length-table`; ranked only, from 40 games at the
  role): under the recent form, a caption and a `.table` in a
  `.table-scroll` (it scrolls inside itself on phones) of four length
  bands — under 25 min, 25–30, 30–35, 35+ — with the games, the win rate
  and the role's first headline tile over each; an empty band shows "—".
  Plain numbers, no verdict.

### Team logo

A team's uploaded image (docs/league_rules.md, Team images) inside its
tag circle. From the default tag size up (36px: team headers, the
standings, the players page's groups and quick links, the player card,
the series cards; `lg`) the circle shows the image, cropped round, on the
team color, with the team name as its accessible name; the small tags
(28px: fixtures, mini cards, ballot rows, the presidents' words) keep the
letters, which stay readable at that size. Without an image, or while it
fails to load, every tag shows the letters, as today. One exception for
now: the join flow's claim steps (pick, confirm, pending) keep the
letters, the same in all three — a pending claim's team comes from the
accounts API with its color alone.

- **Size rule (`.tag--logo`):** the tag is its own size container, so
  the rule follows the size a place gives it — no list of places to keep.
  Letters stay in the tag under the image, hidden from 36px up. The
  image is sized absolutely against the tag's box and the tag clips it:
  a grid item's percentage height inside a size container is not honored
  everywhere (iOS Safari drew the image at its natural size over the
  card's caption — the user, 2026-12-06).
- **Admin (`.team-logo`):** in the Teams tab (the user, 2026-12-06:
  "essa parte de enviar imagem devia ser em times") each team's card
  shows the image (or the letters) in its head's tag, then "Enviar
  imagem" (ghost, `sm`) and, with an image, "Remover" (danger, `sm`),
  under the head and above Edit / Remove. "Enviar imagem" opens a file picker (PNG,
  JPEG or WebP) and a panel form opens below the head: the image as the
  tags will show it, in a round preview (`--logo-preview`, on the team
  color), "Nova imagem" and a line saying it is not saved yet, then the
  zoom, then "Salvar imagem" (primary) and "Cancelar".
  "Remover" opens the same form with the current image, a sentence saying
  the tags go back to the letters, "Remover imagem" (danger) and
  "Cancelar". A step's confirm button takes the focus; closing it gives
  the focus back. A file the browser can't read, or the server refuses,
  is one error line.
- **Zoom (`.team-logo__zoom`):** a labeled native slider (the accent
  color, at most `--zoom-max` wide; 36px tall, 44px on touch screens)
  with its value beside it in tabular figures. 100% — where it opens —
  is the file's centered square filling the circle; it goes up to 300%
  (the center magnified: a small mark in a big picture) and down to the
  whole file inside the square (a tall or wide logo kept whole), the
  space around it left transparent, so the team color shows there in
  every tag. The preview redraws as it moves; what goes up is the
  preview's 256×256 pixels, as a PNG.

### Details panel

"Mais detalhes" (docs/players.md, docs/riot_data.md → Details): every stat
we collect for a player, in the user's groups, each beside a neutral
reference; the timeline; the latest games.

- **Where:** a native modal `<dialog>` opened from the player page (the
  card's back and the details column). It lives in the URL —
  `?detalhes=ranqueadas` or `?detalhes=campeonato` — so a link opens it
  and Back closes it; switching views replaces the URL, closing goes back
  (or drops the parameter when the page was opened on it).
- **Layout:** full screen below `md`; from `md` a panel up to 64rem wide
  and the viewport's height less `--space-6` on each side. The title ("More
  details · Pitbull", `--font-display-md`) and a round close button (cross
  icon, "Close") stay; the view switch follows; then the body scrolls.
- **Ranked × Championship, clearly apart** (the user, 2026-12-05: "no
  mais detalhes tem que separar bem com boa UX ranked × camp"):
  - The switch is the first thing under the title, full width on phones,
    a large segmented control "Ranqueadas | Camp" with each option's game
    count; it is **always shown** — with no championship game yet, Camp
    stays selectable and opens its empty state (what will fill it and
    when), never a hidden option. The counts are the games at the page's
    role in each view; the panel follows the page's role (`?funcao=`),
    and a role the view does not offer (ranked under 15 games there) shows
    one muted line with its count instead of the numbers; a view with no
    game at all opens its own empty state, whatever the role.
  - Each view wears its series color from the radar — ranked
    `--color-series-1`, championship `--color-series-2` — on the selected
    option, a top rule of the panel body and the summary line's marker,
    so a glance says which numbers are on screen; the color always comes
    with the view's name (never color alone).
  - The summary line opens the view in words: "Median of your 200 ranked
    Solo/Duo games as Jungle — beside the position's typical value in the
    reference lobbies" / "Average of your 4 championship games as Jungle —
    beside the league's average at the position".
  - Each view has its own champion filter (docs/players.md, Per-champion
    view): each champion at the position it was played most at; ranked
    lists champions with 10+ games there, championship every champion
    played. Switching views keeps the group open/closed state but
    resets the champion to "All" when that champion is not offered there.
  - The two views never share a grid, a heading or a number; the timeline
    and game list below follow the selected view.
- **Champion filter** (`.champion-filter`): first in the body, above the
  summary line, and kept on screen while a champion's numbers load. A
  label ("Champion", `--font-label`, soft) with its info tip — which
  champions the view offers and why: ranked "only champions with 10 or
  more Solo/Duo games at one position", championship "every champion
  played", both "each counts at the position you played it most" —, then a
  segmented control (`.segmented--scroll`): "All" with the view's game
  count, then each offered champion, most played first — its Data Dragon
  icon, small and round (`.segmented__champ`, the initials when the image
  fails), name and game count (`.segmented__count`) — "Mid · 31" when the
  champion is measured at another position than the view's. Its
  accessible name says it in words ("Vel'Koz, 31 games as Mid"). It scrolls sideways
  inside itself, never the page; in the URL (`?campeao=Velkoz`), replaced
  like the view switch, so a link opens it and Back closes the panel. The
  summary line and the game list's title name the champion and its
  position ("… as Mid on Vel'Koz"). A ranked view with no champion at 10 games shows "All"
  alone, its tip saying why.
- **Body:** a summary line (which games, the position, the queue and what
  the numbers sit beside: the position's typical value in the reference
  lobbies with the benchmark version, or the league's average at the
  position), the stat groups, the timeline section, the game list. A
  state with nothing to show is one muted line (no Riot account, no games,
  no timeline: where it will come from).
- Loading: a skeleton block; a failed load: the error and Retry.

### Stat group

One of the user's groups (Combat, Damage, Survival, Team and support,
Farm and gold, Vision, Objectives, Early game) in the details panel.

- **Head:** a disclosure button (chevron that turns, the group's name in
  `--font-title-sm`, uppercase, and its count of numbers, muted) with
  `aria-expanded`, then the group's info tip. Below `md` only the first
  group starts open; from `md` all do.
- **Grid:** `repeat(auto-fill, minmax(150px, 1fr))` cells on
  `--color-surface-2`: the stat's name with its info tip (what it
  measures, how it is aggregated — median, mean, % of games, total with a
  per-game rate, ratio of totals —, over how many games, the reference,
  and which radar axis it feeds), the value in `--font-score` (a total
  adds its per-game rate), a reference bar (Role views) when it has a
  reference, and the reference in muted caption ("typical 42.9%",
  "league 42.9%"), with "n 12" when the stat rests on fewer games than
  the view. Low values look like any other: no color says good or bad.

### Game list

The latest games (10), newest first, as a `.table`: the game (champion
icon, name, then date and time in the season's time zone, queue or "vs
{team} · game n", and duration), the result chip (Chip table), K/D/A and
CS; from `md` also gold, damage (compact), vision, kill participation,
damage share, CS at 10 and gold against the lane opponent at 10.
Abbreviated headers carry their full name. The game cell stays a table
cell (its divider lines up) with the icon, never squeezed, beside the
words; the meta line wraps, so the table fits 320px; under the meta
line, the gold at the game's end against the lane opponent and the
team's against the other team ("+1,2 mil vs rota · time +4 mil", each
only when known), then the game's badges (Badges). Below `md` the rows
are compact (less vertical padding). Under the table, "Show more (10 of
312)" (ghost `sm`) appends the next ten; it goes once every game shows,
and a failure says so beside it. Never another participant's data or a
Riot ID read from a stored match.

### Box score

A game's lines as the championship will show them, first used by the
admin's test games (`.box-score`). A muted meta line — match ID, queue,
duration, when it was played — then one `.table` in a `.table-scroll`
(a focusable region named after the match): the player (champion icon
and name, then the nickname or the Riot ID the admin typed, and the
position), K/D/A, CS, gold, damage, vision, kill participation and damage
share, with the Game list's headers (an abbreviation carries its full
name). A `tbody` per side, blue first, opened by a row naming the side
with its result chip (the Game list's Win / Loss). The player column
sticks while the rest scrolls, on the surface the table sits on, and so
does each side's name with its chip; numbers never wrap. Only league players and the Riot IDs the admin named are
shown ([riot_data.md](../docs/riot_data.md), Riot policy constraints): a
side with none is one muted line, and a note under the table says the
others count only in the team totals the shares come from.

### Game page

A championship game, lane by lane (`/jogos/{seriesId}?jogo=n`; the
user's phase 4 list, docs/players.md): a Back link to the home's games,
the stage name, the two teams as the title and the series card (teams,
score, status, its MVP poll), then the **series preview** — the two
rosters' starters side by side at each position in the same `.lane`
rows: the nickname as a link, the official rank as text, the Nota
Rakuzan, and, when the player's role comes from championship games, the
championship games and wins there and the main champion; otherwise a
muted "no championship game at this role yet"; a lane with no starter
says so. Championship data only — never ranked numbers —, and never on
or linked from the tavern's bet screen. Then one segmented option per
game entered
(`aria-pressed`, the number in the URL so a link opens that game). The
game: a muted meta line (date and time in the season's time zone,
duration, the winner, whether the admin typed it or Riot read it), the
two sides' heads (tag, "Blue side · team", the Game list's Win / Loss
chip), five `.lane` rows — the blue player's line on the left, the lane's
name in the middle, the red player's on the right, mirrored (the
champion on the outside, the numbers right-aligned, each still label then
value); below `md` the lane name comes first and the two lines stack —,
a note on the differences, and each team's totals under its tag and
name. A line: the champion (icon and
name), the nickname as a link to the player page, K/D/A, kill
participation, damage with a bar of its share of the game's highest
damage in the team's color (the full number and the team share in the
title), CS, gold, vision, then the end-of-game differences against the
lane opponent, signed ("+1.2K gold · −12 CS · +3.1K damage"): the one
exception to "no other participant's data" — both are league players in
a championship game. A share a typed scoreboard cannot give reads "not
recorded", never 0; a lane with no line says so. The game's two
standouts (docs/players.md, Stats views — item 5) — the line scored
highest against the league's means at its position on the winning side
and on the losing side — wear a gold chip beside the name ("Win
standout", "Loss standout", the score in the title: "1.42× the league's
mean at the position") and are named in a line above the lanes; while
the series' MVP poll is open that line says they come once it closes.
Numbers never wrap; the page never scrolls sideways at 320px.

### Records

Positive records only (docs/riot_data.md, Riot policy constraints) — most
kills, most assists, most damage to champions, most gold, best CS/min,
highest vision score, pentakills — never a worst list, and no color says
good or bad. On the player page, `.records`: a muted line (how many
ranked games, since when), then one card-like row per record (the ranks'
rows) with the record's name as the term, the value in `--font-title-sm`
and the game under it — champion, queue, date and the Game list's Win /
Loss chip (pentakills: the total and the last one). No ranked game yet,
or no Riot account: one muted line saying so. The league's records live on
the players page's Records tab (Players grid).

### Championship stats

The players page's "Campeonato" tab (`?aba=campeonato`; docs/players.md,
Stats views — item 10): two `.table`s in `.table-scroll`. *By role*: the
five lanes in order, each led by its role icon, with games, players,
"K / D / A" per game, CS/min, damage/min, gold/min, vision/min and kill
participation (abbreviations with their full words in a title); a lane
with no game shows "—". *Champion meta*: every champion picked, with its
icon, games, W-L, win rate, players and where it was played ("Mid (4) ·
Top (1)"); a segmented "By games | By name" beside the title is the only
order — never by win rate, no color says good or bad (Riot policy). Lane
matchups (item 12) on the player page, in the ranked view under the
champion table: "Lane matchups as Mid", one line on what counts (games
with a known lane opponent, 5+ games to show), then a table of the
champions faced — icon and name, games, W-L, win rate — most games first,
then by name; the one place an opponent's champion is shown, never a
name.

### Card image

A player's uploaded image (docs/league_rules.md, Card images) in place
of the main champion's art, on the big card's art band and the mini
card's art alike: `object-fit: cover`, framed a little above center
(`.player-card__photo`, `.mini-card__photo`), under the same scrims, the
Nota corner, the team tag, the position and the "Main · champion"
caption as before. Without one, the champion art as today.

- **Admin tools (`.player-tools`):** after the image editor, under the
  same row: a "Nota provisória" number field (55–99) with Salvar and
  Remover (ghost `sm`), and a Krakens block — the tavern balance as a
  caption, a signed amount field, a reason field, Aplicar (primary
  `sm`) — each with its status line. Both are admin only.
- **Admin (`.card-image`):** under each approved player's controls in
  the Rosters tab, "Imagem da carta" (ghost, `sm`; "Trocar imagem da
  carta" once there is one) and "Remover imagem". The upload opens a
  file picker (PNG, JPEG or WebP) and a `.panel-form` below the row: the
  4:3 preview (`--card-image-preview` wide, on `--color-surface-2`),
  "Nova imagem da carta" and a line saying it is not saved yet, the zoom
  (Team logo → Zoom, over the 4:3 frame), a line saying the preview can
  be dragged, and two sliders, "Horizontal" and "Vertical" (-100% to
  100%: which part of the overflow shows; "cabe inteira" and disabled on
  an axis the image does not overflow) — dragging the preview moves the
  same crop (the user, 2026-12-06: "deixa recortar a foto e posicionar
  direito") —, then "Salvar imagem" (primary) and "Cancelar". Remove shows the current image, a sentence saying the
  champion art comes back, "Remover imagem" (danger) and "Cancelar". The
  confirm button takes the focus. Below 480px the form stacks.

### Badges

Positive badges only (the user, 2026-12-05), as small gold chips (Chip)
with the number in their title — never a verdict, never a "bad" badge,
no "comeback" (it would need the team's gold per minute, which is not
kept). **Per game** (`.game-list__badges`, under the game's meta line in
the Game list; the chips may wrap so the table still fits 320px): "Sem
mortes" (no death with a takedown), "Pentakill" (how many), "Perfeito"
(Riot's perfect game), "Roubo" (objectives stolen, how many) and "First
Blood" (took part) — the game's own English words stay in both languages
(the user, 2026-12-06: "não traduz first blood, fica muito feio") —,
from what the match keeps, the full words and the number in the title; a
typed scoreboard knows deaths only. **On the profile** (`.headline-tile__badge`): a
headline tile whose value stands 15% past the position's typical value
(15% under it for deaths per minute), not on a small sample, earns its
name — "Farmer" for CS/min, "Lane boss" for the laning lead, "Sharp eye"
for vision per minute… — with "Farmer: 8.9 CS/min · typical 7.1" in the
title.

### Rift map

The kill and death map: Data Dragon's `map11.png` (allowed by the CSP's
`img-src`, Imagery), dimmed, up to `--minimap-max` square on
`--color-surface-2` (what shows when the image cannot load); our marks
over it in an SVG in image space (x right, y down, the minimap's
orientation). Beside it from `md` (below on phones): the legend's toggle
buttons ("12 kills", `aria-pressed`; an off kind is struck through) and
the zone table — blue and red base, top, mid and bot lane, river, blue and
red jungle — with kills, deaths and assists per zone.

### Segmented control

Switches between views of the same content (the calendar's list and
month views). A `role="group"` with an `aria-label`, holding buttons with
`aria-pressed`; icon + label, never icon only. The pressed option takes
the accent fill. The choice is remembered per browser; storage access is
wrapped in try/catch, and blocked storage falls back to the default view.
When an option's accessible name says more than its text (a count in
words), it starts with the visible label ("Camp, 4 jogos do campeonato"),
so a voice command naming the label finds it.

- `.segmented--fill`: below `md` two options per row, an odd last one
  across the row (Panels → Tabs).
- `.segmented--row`: below `md` every option in one row of equal
  columns across the width, each its label over its count, with
  `--space-1` padding — three options fit 320px; from `md` the usual
  pill. For three short options at most (the players page's tabs).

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

The ball is also the site icon: `web/public/favicon.svg`, the same drawing
with the token values written in, since a favicon cannot read CSS. A
change to the ball or its tokens updates it too.

### Fixture

One series in a line: small tags, "×", then the agreed time (ball in a
ring), the result (a double walkover reads "both lost") or the status. An undecided playoff side shows its slot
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

### Skeleton

Stands in for data while it loads, in the real layout's shape: what never
depends on data (titles, the hero art, buttons) shows at once; blocks in
`--color-surface-2` fill the rest — text lines, a circle per tag, a pill
per chip, a `.skeleton-series` per series card (the series grid, blocks
inside). A light sweep crosses them every `--duration-shimmer`; reduced
motion keeps them still. Skeletons are `aria-hidden`; one `role="status"`
line says the page is loading and the region is `aria-busy`. Never a lone
"Loading…" line: the page would jump when the data lands.

### Date-time picker

Our replacement for `<input type="datetime-local">`, whose look and keys
change per browser and which ignores the season's timezone. Props are
documented in `web/src/components/DateTimePicker.tsx`.

- **Field:** label above; a button styled as an input shows the value
  ("Wed 13/01 21:00"), or what is missing; under it the season's timezone,
  named in the active locale ("Horário Padrão de Brasília"). Error below,
  linked with `aria-describedby`.
- **Panel:** opens below the field, in the flow (it never covers the form
  or pushes the page sideways); max width 24rem. It is a `.cal`: the month
  calendar's title, weekday row (Monday first, names from `Intl`) and day
  cells — no second grid. Month arrows (disabled past `min` / `max`).
- **Days:** 44px rows. In range: text color, hover in `--color-surface-2`.
  Out of range: 40% opacity like a disabled button, never pickable. The
  pick outranks today: today is a ring in the text color
  (`aria-current="date"`; the month calendar's light disc would outshine
  the pick). Picked: accent disc (`aria-selected`); picked today keeps the
  ring outside it.
- **Weekend:** games are ideally played on the weekend
  ([league_rules.md](../docs/league_rules.md), Weekly cycle), so Saturday
  and Sunday carry the month calendar's weekend tint and a small ball in
  the cell's corner (`ball--sm`), in range or not; each reads ", weekend,
  preferred" after its date. A legend line under the grid — the ball and
  the words — says what they mean. Hover and the pick still outrank the
  tint.
- **Time:** quick times 19:00 · 20:00 · 21:00 · 22:00 in a segmented
  control (one pressed), and a free hh:mm field that also takes digits only
  ("2130") for keypads without a colon. Committed on Enter or blur; a bad
  time shows an error under the field.
- **Keyboard:** Enter or Space on the field opens it and focuses the picked
  day — else the range's first Saturday (a stage week's weekend), else
  today, clamped to the range; a click opens on the same day. In the
  grid: arrows move a day / a week, Home / End to the week's ends, Page
  Up / Down a month — focus never leaves the range; Enter or Space picks.
  Esc closes from anywhere in the panel and returns focus to the field.
- **Screen readers:** the grid is a `role="grid"` labelled by the month
  (`aria-live`, so a new month is read); each day reads as its full date.
- The value is emitted once a day and a time are both picked, as an
  instant (UTC ISO) of that wall-clock time in the season's timezone.

### Panels

The admin panel (`/admin`) and the president panel (`/painel`): work
pages, dense but every control labelled, usable on a 360px phone. Rules:
docs/league_rules.md (Roles, Results, Player registration). Editing lives
here, never inline on public pages.

- **Gate:** signed out, one line and the sign-in button; signed in but not
  an admin (or not a team's president), one line saying who the page is for
  and a link home. Never a blank page or a raw error.
- **Head (`.panel-head`):** the role as a gold caption ("Admin",
  "President"), the title in `--font-display-lg`; the president's team tag
  (`lg`) and name beside it.
- **Tabs (admin):** a segmented control, Queue (with its count), Series,
  Test game, Teams, Rosters, Activity, Admins; the tab lives in the URL (`?aba=`). Below
  `md` `.segmented--fill` lays the options out two per row, an odd last
  one across the row — it never scrolls sideways.
- **Queue:** one group per kind (claims, free agents, team applications,
  signings, proposed players, Riot IDs, presidents who disagree), each item
  a `.request` row: the team tag (a neutral tag with initials without a
  team), what and who, when, then Approve (primary) and Reject (danger),
  both `sm`. A team application lists its players in a `<details>`.
  Deciding is optimistic: the row shows its outcome chip at once; a failure
  brings the buttons back with the error under the row. An empty queue is
  one muted line.
- **Series editor (`.series-edit`):** one card per series, grouped by stage
  (this week's stage first, then the ones still open, then the rest): the
  fixture, its status chip and an Edit toggle (`aria-expanded`). Open, two
  parts side by side from `md`: Agreed time — the date-time picker limited
  to the stage week — with Save and Clear, and Result — the score pick —
  with Save and Remove. Each part opens with the presidents' words on it
  (`.series-edit__words`): each team's confirmation or "waiting", a warning
  line when they differ, and "Use" to take one as the draft.
- **Game file (`.game-file`, in the games part):** for the chosen game, a
  drop zone (`.file-drop`: dashed, the plus icon, "Drop game 1's file
  here" and "or click to choose"; it lights up on hover, drag-over and
  focus; the hidden file input is the accessible control) for the match a
  player exported from the client (the site's `/ferramentas/exportar-partidas.txt`). The server maps the
  file's ten Riot IDs to the rosters and the preview (`.file-preview`)
  shows the file's name, blue side, winner, duration and date, the
  problems as a `warning` notice list (a Riot ID on neither roster, a side
  with both teams, two players at one lane, not ten players, a bad
  duration), and the ten lines in a `.table` inside a `.table-scroll`
  (tag, nickname and lane, champion, the seven numbers). "Confirm game 1"
  (primary `sm`) stores it — disabled while a problem stands — and
  "Discard" drops the preview; "Game 1 saved from the file" is the status.
  A file that is not a match says so under the zone. The typed form
  stays below as the other way in.
- **Pairings editor (`.pairings-edit`, admin):** who plays whom in a
  regular season round (docs/league_rules.md, Changing a round's
  pairings). Under each round's title, before its series cards, "Edit
  matchups" (ghost, `sm`, `aria-expanded`) opens it; a playoff stage has
  none, its sides come from the standings. Open, it is a single-column
  panel form: a muted line on what a change does (the agreed time and the
  presidents' words go, bets on a team that left come back), then a list
  with a row per series (`.pairings-edit__row` inside the list item, a
  group named after the series): its
  name, then the two sides, each a team tag following the pick and a
  select of the season's teams ("JDG · Já Deu Gala"), "×" between them —
  side by side from `md`, stacked below it. A changed row carries a chip
  with the matchup it had ("Was JDG × MDP"); a series with a result shows
  its teams as text (tag and name) instead of selects, with "Remove the
  result to change its teams" under them. A round has ⌊teams ÷ 2⌋
  series: with fewer, "Add a series" (ghost, `sm`) under the rows adds one
  with the first two teams left out; with more, each row without a result
  has Remove (ghost, `sm`, named after the series). Below the rows, live,
  one line each with the alert icon in `--color-danger`: the series count
  the teams need, a side not picked, a team against itself, a team in two
  series. With an odd number of teams the one left out is a muted line,
  "Bye this round: Kono". A matchup another round already holds is a
  `warning` notice naming it and the round, and what avoids it (change
  that round too). Save (primary) waits for a change and a valid round; with a
  repeat it reads "Save anyway" — the notice right above is the question
  — and confirms the repeat. Cancel (ghost) drops the draft and closes.
  A save closes the editor, reloads the series, and leaves "Matchups
  saved" beside the button, which takes the focus back.
- **Teams editor (`.teams-edit`, admin, its own tab):** the season's
  teams (docs/league_rules.md, Managing teams; asked 2026-12-05: "o admin
  pode remover times do campeonato … ou adicionar novos times"). A muted
  line on what the tab does, then "New team" (primary, `sm`,
  `aria-expanded`) until the first stage's Monday; from then on a muted
  line says no team joins a season under way, and the button is gone.
  *New team* is a single-column panel form: with approved team
  applications left, a row "From an application" — a select of them
  ("NOVA · Nova Esports, by Nelly") and "Fill in" (ghost, `sm`), which
  fills the fields below and replaces the players; the fields (tag, name,
  the team color with the join page's color check — its verdict line
  reads live), the image ("Choose image", ghost `sm`; once picked, the
  round preview with the zoom of the Team logo editor and "Drop image",
  ghost `sm`); then *Players* (a `fieldset`, `.teams-edit__players`): a
  row per player (`.teams-edit__player`) — nickname, Riot ID and
  position, or, for a free agent picked from the board, their nickname
  and Riot ID as text with a Free agent chip (`accent`) and the position
  — each with Remove (ghost, `sm`, named after the player); under the
  rows "Add player" (ghost, `sm`) and, while the board has anyone, a
  select of the free agents with "Add free agent" (ghost, `sm`). Create
  (primary, `sm`), Cancel and the status line. A player Riot refused does
  not stop the team: the form closes, the status says the team was
  created, and a `warning` notice above the list names each player left
  out and why — the admin adds them from Rosters.
  *The list* (`.teams-edit__list`): a card per team, in standings order
  (`.teams-edit__team`): the `lg` tag, the name (`.teams-edit__name`) and
  tag, the player count chip and, for a withdrawn team, the Withdrawn
  chip (Chip table); then Edit (ghost, `sm`) and Remove team (danger,
  `sm`), both named after the team, neither on a withdrawn team. Edit
  opens a panel form under the head: tag (disabled once the season
  started, its hint saying so), name, color with the check, Save
  (primary) and Cancel. Remove team opens the confirm step
  (`.teams-edit__remove`, a group named after the team) with the confirm
  button focused: one sentence on what follows — with no result yet, the
  team and its series go and the rounds left odd get a bye, re-paired
  from Series; with a result, the team withdraws, each remaining series
  a walkover for the opponent, and it stays in the standings marked
  withdrawn —; then "Every player:" with "Leaves the season" and "Becomes
  a free agent" (ghost, `sm`) setting all rows, and the players
  (`.teams-edit__dispositions`), each a row with the nickname and a
  two-option segmented control (Leaves the season · Becomes a free
  agent, `aria-pressed`, named after the player); "Remove {name}"
  (danger) and Cancel. A removal closes the step, reloads the season and
  rosters, and says what happened ("Kono removed" or "Kono withdrew: 4
  walkovers") in the card's status line. Below `md` every row stacks;
  from `md` a player row is one line, fields side by side.
- **Score pick (`.score-pick`):** every valid score of the best-of as a
  segmented option between the two tags, team A's sweep first (BO3: 2–0,
  2–1, 1–2, 0–2); each option's accessible name names both teams' games, so
  an invalid score can't be entered. The admin also gets a Walkover group,
  one option per team that did not show up, then Neither showed up (a
  double walkover; a playoff series refuses it with a sentence saying
  why). Options wrap below `md`.
- **Games editor (`.games-edit`, admin):** a third part of the open series
  editor, across both columns, once the series has a played result (not
  a walkover): its championship games for the player cards — never the
  result (docs/league_rules.md, Championship games). A segmented row picks
  the game, one option per game the score allows, a check on a stored one.
  The game is a panel form: blue side and winner (segmented, the two
  tags), duration (`mm:ss`), then one block per team, blue first, a row
  per lane (`.games-edit__line`): the player (a select of the team's
  roster, substitutes included), the champion (a text field with a
  datalist of names) and K, D, A, CS, gold, damage, vision (numeric
  `input--sm`, each with its caption). Below `lg` a row's numbers wrap
  under player and champion, four then three. A new game starts from the
  roster lanes; a stored one is prefilled. Save game (primary), Remove
  (danger, confirms in place) and the status line; then "Attach a Riot
  match": the match ID and Attach, its hint saying only tournament-code
  games can be read. A game stored beyond the played count (a correction
  to fewer games left it) is a `warning` notice under the row
  (`.games-edit__ignored`): it no longer counts, and Remove (danger,
  confirms in place) with its status line. The duration field keeps the
  text keyboard (a phone's numeric pad has no ":"). A failed load of the
  games or the champions is the panel's error state with a retry, never
  an empty form.
- **Mode banner (tournament codes):** atop the Series and Test game tabs,
  a notice with a title saying what codes do on this server
  (docs/riot_data.md, Tournament codes): *off* (default notice) — no
  codes, championship games are typed, a test game still reads a pasted
  match; *stub* (`warning`) — Riot's test codes, which open no real lobby
  and never get a game; *real* (default notice) — each code opens a
  tournament lobby in the client and its game comes in on its own. A
  failed load of the mode is the same notice as a `warning` with Retry
  (ghost, `sm`): the series stay editable.
- **Tournament codes (`.codes`, admin):** a part of the open series
  editor, across both columns, between Result and the Games editor, while
  codes are on (stub or real) and both sides are known. A row per game of
  the best-of (`.codes__game`): "Game n" as a caption, the code value,
  then Generate code (ghost, `sm`; "Generate another" once there is one,
  each named after its game), and the lobby in one muted line, icon +
  words: no code yet; waiting for a game (hourglass); Riot reported a game
  at hh:mm, the match is being looked up (clock); n games played (check);
  then "n earlier codes still count" when it replaced some. A new code's
  `missing` — players with no linked Riot account, who can't get in — is
  a `warning` notice under its row, and the write's status line sits
  there too. Under the rows, the games the series' codes played, oldest
  first (`.codes__played`): when and the match ID, the detected winner
  (its tag and "won", or "winner not identified") and the state chip
  (Chip table); a game not attached says why under the list (no result
  yet, or refused; attach it by ID below to see the reason). Last, the
  score those winners make, "From the codes: JDG 2–1 MDP"
  (`.codes__score`): a full score of the best-of gets "Use in the result"
  (ghost, `sm`), which puts it in the Result's draft — never saved on its
  own, the line then says to check and save; the recorded result already
  reads "Matches the recorded result" with a check; a score short of the
  wins needed is the line alone.
- **Code value (`.code-value`):** the code in `--font-code` on
  `--color-surface-2`, breaking anywhere (a stub code is 45 characters),
  selecting whole on a tap; then Copy (ghost, `sm`, named after what it
  copies) and a polite status — "Copied", or, when the browser refuses the
  clipboard, the code selected and "Selected: copy it".
- **Test game (admin, its own tab):** a game outside the season to try
  the Riot pipeline (docs/riot_data.md, Test games). The mode banner, a
  muted line on what a test game is (it never counts anywhere; delete it
  once done), then "New test game" (primary, `sm`, `aria-expanded`),
  which opens a panel form (`.test-game__form`: wider tracks than the
  default, so the name and the two sides sit in three columns where they
  fit and stack on phones): the name (1–60 characters) and the two sides,
  Blue and Red, each a `fieldset` (`.test-side`): its people as rows —
  the nickname or the Riot ID typed, and Remove (ghost, `sm`, named after
  them) — then one field with the season's players as suggestions ("a
  nickname or Name#TAG") and Add (ghost, `sm`); up to five a side, nobody
  twice, the error under the field. Create (primary) and Cancel. Below,
  the test games, newest first, each in the series editor's card: the
  name, "by {admin} · {date}", its chip (Chip table) and the Open toggle.
  Open, it loads the game: the sides (two lists side by side from `md`,
  each person with "account found" or "account not found yet"); the
  tournament code while codes are on or it has one — the code value,
  Generate code / Generate another, the missing notice and, while the
  code has played no game, the lobby's events, oldest first (time and
  what happened), with Refresh (ghost, `sm`): one Riot request each, never
  on a timer; the match — the match ID and Read match (primary, `sm`),
  any finished game on Summoner's Rift —; the box score of the match
  read; last Delete (danger, confirms in place). A refusal (Riot down or
  off, no such match, another map, codes off, Riot rejecting the
  accounts) is the panel status line of the write that met it.
- **President requests (the user, 2026-12-06):** in the president's
  roster editor each approved player but the president has "Pedir saída"
  (danger, `sm`) that confirms in place ("Pedir a saída de X"), then an
  accent "Saída pedida" chip with "Cancelar pedido" while the admin
  decides. A "Trocas" stage: offers made to the team first (accept
  primary, decline ghost), then "Nova oferta" — three selects in a
  `.panel-form`: your player, the team, their player (filled once a team
  is chosen), lined up at the top — then a row of its own for the
  optional Krakens (`.trade-offer__krakens`: the label, a 12rem number
  field, its hint beside it from `md`; 2026-12-09) — with a hint and
  "Enviar oferta", then the team's own
  offers with their status chip (pending, accepted, declined, cancelled,
  approved, rejected) and "Cancelar oferta" while open. The admin's
  queue gets "Saídas de elenco" and "Trocas" groups, the trade's title
  naming both players and teams.
- **Roster editor (`.member`):** one row per player — the nickname links to
  their page; under it the Riot ID and whether data collection found the
  account (check) or not yet; a pending chip for proposals and pending Riot
  IDs. Controls: the position select (a starting position another player
  holds swaps the two), and small text buttons — Make president (admin, on
  the other approved players; its accessible name names the player),
  Refresh Riot data, Edit, Unlink (admin, on a player linked to a Discord
  user; its accessible name names both), Remove (danger). Below `md`
  the controls wrap under the name; from `lg` it is one line, and the rows
  share their columns (the list is the grid, each row a subgrid): name,
  chips, position, actions — so the position select stands in one column
  down the roster whatever buttons a row has, and the actions end on the
  same edge. The select is `input--sm`, the height of the `sm` buttons
  beside it. Edit opens the row's form (nickname and Riot ID for the
  admin, the Riot ID for a president) under the row; an add form
  (nickname, Riot ID, position) closes the roster. Both are panel forms.
  Unlink opens its confirm step under the row the same way, a panel form
  with no fields: what follows (the user may claim another player; the
  player keeps roster spot, wallet and card, and a president stays
  president), then "Unlink {name}" (danger, focused) and Cancel. Once it
  closes, focus goes back to Unlink, or to the player's name when the
  unlink took the button away. A player on no roster is unlinked from
  Admins. Remove confirms in place: its button turns into "Remove
  {nickname}" and Cancel.
- **Panel form (`.panel-form`):** a dashed box of fields that wrap
  (`auto-fit`, one column on phones); fields align at the top, so labels
  and inputs line up whatever hint a field carries; the actions (`sm`
  buttons, submit first, then Cancel and the status line) take their own
  row below the fields, and so does a note (a direct `<p>`).
- **Activity (`.audit`):** the latest panel writes, newest first: when
  (tabular), who, what in a sentence, and on what.
- **Fresh while open:** the admin's queue and the president's panel
  reload themselves every 30 s while the tab is visible, and the moment
  the tab comes back into view or the window is focused (the user,
  2026-12-06: "a fila só atualiza se eu atualizar a página") — the counts
  and rows follow what other admins, presidents and players do, with no
  spinner: a stale value stays on screen until the fresh one lands.
- **Admins (admin):** one line on where admins come from (and that
  anyone linked to a player is unlinked here too — and anyone not linked
  can be linked by hand: "Vincular a jogador" (ghost, `sm`) opens, in the
  row, a select of the season's unclaimed players ("Nick · TAG" or "Nick
  · free agent") with a hint, Confirm (primary) disabled until one is
  chosen — the user, 2026-12-06), then two
  groups of `.request` rows, each led by the person's Discord avatar
  (`.request__avatar`, a `--tag-md` circle; the name is the row's title,
  so the image is `alt=""`). *Current admins*: a root admin carries a
  Root chip (`chip--accent`) and the note that the server sets it, never
  a revoke; a granted one says who granted it and when, and has Revoke
  (danger, `sm`) — except the viewer's own row, a You chip and the note
  that another admin can revoke it. *Add an admin*: a search field (Discord
  name or linked player, case and accents ignored) over everyone else who
  has signed in, each row with the linked player (a text link to their
  page) or "no linked player", the last sign-in, and Make admin (primary,
  `sm`). Any row with a linked player, in either group, also has Unlink
  (ghost, `sm`, before the other button; its accessible name names both)
  — the one place that reaches a link no roster shows. Every write asks
  first, in the row: the buttons give way to the question (an unlink adds
  what follows, muted, under it), Confirm (primary, or danger for a
  revoke or an unlink) and Cancel (ghost), with focus on Confirm; Esc or
  Cancel puts the buttons back, focus on the one pressed — or on the
  row's other button when an unlink took it away. The outcome is a
  `.panel-status` line above the groups.
- **President:** the same pieces stacked: the team's series with the
  confirm flow (their word, the other president's, "Confirm the same" when
  only theirs exists), the roster (positions, a Riot ID to approve, propose
  or withdraw a player), and the free agent board with Sign, then their
  signings with status chips.
- **Feedback:** a write puts `aria-busy` on its button, then a status line
  (`.panel-status`, check + "Saved") where it was made, read by a polite
  live region; an API error code becomes a sentence there, in
  `--color-danger`, never a raw code.

### Progress, notice, form controls, dialog, hero, footer

- **Progress:** native `<progress>`, always paired with a text label.
- **Notice:** gold left border; calendar breaks and announcements. The
  outcome of something the user did takes a variant: `success` (done: a
  claim proven) and `warning` (not yet: the icon doesn't match, the
  challenge expired, Riot is down). The words lead with what happened,
  optionally under a `.notice__title`; the border only repeats it.
- **Form controls:** 44px tall, label above, a hint (`.field__hint`) and
  the error below, linked with `aria-describedby`. `input--sm` is the
  compact control for dense rows (a roster row's position select): 36px
  like `btn--sm`, 44px on touch screens. Dates are entered (with
  the date-time picker) and shown in `America/Sao_Paulo`, formatted with
  `Intl` for the active locale.
- **Dialog:** native `<dialog>`, title in `--font-display-md`.
- **Hero:** gradient from `--color-hero-tint`; art on the right, masked
  and faded. A CTA leads to something the viewer can do (the prototype's
  public "Marcar jogos" led to an admin-only action): the schedule
  (primary), the standings and "Participar" (ghost) — the join page, so a
  newcomer finds the way in from the first screen (the user, 2026-12-06).
- **Footer:** on every page. It must carry Riot's legal notice (Riot
  developer policies), then the author's signature on its own line, "made
  by pitbull#cat 2026", in the same small muted type. The words are a
  locale key ("made by" in both languages); the Riot ID and the year are
  data — 2026 is the year it was made, not the current year.

### Join page

`/participar`: the three ways into the league (docs/league_rules.md,
Player registration and Linking a Discord account to a player) and the
user's requests. The flow lives in the URL (`?via=sou-eu`, `free-agent`,
`time`; `&jogador={id}` preselects a claim), so links open one and Back
returns.

- **Join tour** (`.join-tour`; the user, 2026-12-06: "um tutorial
  simples, uma animação em CSS e HTML"): under the page's title, "How to
  join the league" as four numbered steps in a row from `md` (stacked
  below) — and on the home, a "Como participar" section after the teams
  with the same four steps (no title of its own, the section carries it)
  and a primary "Participar" button to the join page (the user: "colocar o
  tutorial na home também"): sign in with Discord (the mark in a circle and an accent pill),
  pick your way in (the three entry tiles, miniature), prove it or wait
  (the icon check's gold frame, "or", the admin's green stamp), get your
  card (a miniature card whose radar series grows). The steps light up in
  turn — opacity and an accent border, a 12s CSS loop, 3s each, the
  miniature tiles taking turns inside step 2 — with no script; under
  reduced motion all four stay lit. The scenes are `aria-hidden`: the
  titles and lines carry the meaning.
- **Join paths:** the players page's entry tiles, three of them ("This is
  me" with a check mark, "I want to play" and "Sign up my team" with "+"),
  as links that choose the flow shown below them. The chosen one is
  `aria-current` — solid accent border, subtle accent tint — so the choice
  is a shape as well as a color. Below `md` each tile is one row (mark
  beside the words); from `md` three columns. Choosing one scrolls its flow
  into view (`#pedido`), so a phone lands on the form.
- **Signed out:** the paths, then a card that says why Discord (who you
  are; nothing is posted) and a primary button with the Discord mark.
- **Request list ("My requests"):** first on the page once there is one.
  A row per request: a tag (the claimed player's team, the application's
  own color, a neutral "FA" for a free agent), what it is ("This is me ·
  Pitbull"), when it was sent or decided (and how a claim was proven),
  the status chip, and "My page" on an approved claim or an approved or
  signed free agent, while the user is still linked to that player. Below
  `md` the
  action wraps under the words.
- **Claim picker:** a search (nickname or Riot ID, case and accents
  ignored), then the players of the season no one has claimed, grouped by
  team — tag and name over a players grid of buttons (nickname, Riot ID or
  "not registered yet") — and last the free agents, under a neutral "FA"
  tag. Picking one opens "Are you X?" (the team's group head: large tag,
  rule in the team color; a neutral "FA" for a free agent), with "Yes,
  it's me" and "Pick someone else"; focus moves to its title.
- **Linked:** a notice titled with the player the account is linked to,
  whose words say how to switch (an admin unlinks, then claim again), at a
  readable measure; then a ghost button to the player's page. A free agent
  an admin unlinked sees a notice that says so, with a link to claim the
  player back, over the registration form.
- **Claim ways:** a pending claim shows its two ways side by side from
  `md` (icon check wider): prove it now with the profile icon, or wait for
  an admin (nothing to do). When the icon check can't run, the first way
  says why — no Riot ID yet (ask the team's president) or the account not
  collected yet — and points to the admin.
- **Icon check:** the starter profile icon from Data Dragon in a
  `--profile-icon` frame (its number shows when the image can't load), the
  three steps, and the time left (clock icon, gold, `role="timer"`, never
  announced each second). Verify is primary; "Show another icon" is ghost.
  A mismatch, an expired challenge or Riot down is a warning notice; Riot
  down also says an admin will approve, and its retry repeats what failed.
  The time left runs on the server's clock (its `Date` header), so a
  device set wrong neither hides a live icon nor shows a dead one; the
  server's "expired" wins over the countdown. Proven: a success notice
  and a primary button to the player's page.
- **Roster editor:** one row per player — position (select), nickname,
  Riot ID — five starting rows, one per lane; "Add a substitute" appends a
  substitute row, which alone has a remove button (icon, labelled with the
  player's number). Each row is a `fieldset` named "Player n". Below `md` a
  row is a small surface card, position over the two fields; from `md` one
  line. An error about one player sits under that player's field.
- **Color check:** the color input, the tag as it will look (the typed
  tag, or "TAG"), the hex, and the team color rule's verdict from
  `team-color.js` — check or alert icon, the words, both ratios with two
  decimals (one would round 4.48 up to the 4.5 it fails). A failing color
  is refused on the page, before any request.
- **Sent:** a free agent registration and a team application show as
  cards with their status chip and what happens next; the application is
  the team card (top border in its color) with its players in aligned
  columns. An approved or signed free agent gets a primary button to their
  page; an approved one also a ghost button to the board (a signed one
  has left it).

### Arena (Gnar Fu)

docs/arena.md. Styles: `web/src/arena/arena.css`. Two screens.

- **Lobby:** a page in the container: the `Arena` caption, the title with
  "Shubba!" in gold `--font-title-sm`, a ghost `sm` back link; the lead
  (free queue, the prize); a `warning` notice when the viewer can only
  watch (a phone), or the register notice (no linked player). Then two
  columns from `lg` (3:2), one below.
  - **The play card** (left, first): a glowing card in the neon pink and
    cyan of the Gnar Fu marquee: "+10 Krakens" in gold display type with
    "per win · free queue" after it, then **the viewer's Krakens** in gold
    label type; the **queue's size** as a segmented control (2, 3, 4,
    "First that fills"); the **way in** as two radio tiles
    (`.arena__mode`, the `.bet-side` pattern — the radio fills the tile,
    picked: accent border and tint, a check mark): "Free" (the win pays
    10) and "Kleptomancy" with the rune's icon (stake 25, the win pays
    50, a loss costs the 25); under them a checkbox tile of the same
    shape (a square mark) for "Rengar's passive" with Rengar's champion
    icon (stake 10, 15 per kill, stacks with either); the big primary
    "Join the queue" — "for N" with the stakes summed (full width on
    phones); the **queue slots** — one round seat per place in the
    queue, a champion icon in it when taken, a dashed empty one otherwise,
    with "N of 2 waiting" beside them. While queued: a pulsing dot and
    "Looking for an opponent…" (`role="status"`), the slots, a primary
    "Train while waiting" and a ghost "Leave the queue". The error line
    under it. Watchers see only the prize and the slots.
  - **The icon picker** (left): 56px round champion squares, the picked
    one ringed and glowing in the champion's colour, `aria-pressed`, the
    picked name beside the title and, under the icons, the champion's
    special in one line (its name in bold).
  - **Training** (left, not while queued): one line and a ghost "Train".
  - **Season ranking** (right, first): a `.table` in a scroll box ten
    rows tall with a sticky header — #, player, W, L, kills, won (gold),
    lost (muted); the viewer's row tinted accent; "Nobody has played yet"
    when empty.
  - **Rooms running** (right): `.arena__room` cards — a `success` "Live"
    chip, the room and its map's name, the players with their icons and
    a Kleptomancy mark, the clock
    in tabular figures (red "sudden death"), a ghost Watch; "No match
    right now" when empty.
  - **Controls** (right): a `dl` of key → action rows, the keys as `.kbd`
    (Key below): move, aim, throw (hold to charge), recall, slash or
    punch, dash, and how bounces spend momentum. Beside the chosen
    icon's special, a **preview vignette** (160 × 80, nav background,
    subtle border): an inline SVG of the special's beat in the champion's
    colour — Garen's blades whirl and bounce a boomerang, Vel'Koz's bolt
    splits into a T, Sivir's shield blinks on and her big boomerang comes
    back, Teemo's shroom pops and blows under a passer-by, Jinx's rocket
    crosses and leaves fire, Kai'Sa fades and walks past a puzzled foe;
    reduced motion holds the last frame.
- **Match:** a fixed stage with the pixel canvas (the tavern's shader; the
  alley in cobbles and wood, Vel'Koz's pit in void purple with black holes
  rimmed in a faint glow; the puppets little figures in the champion's
  colour with the icon as the head; a crate or column fades to a third
  while a puppet stands in its shadow, so nothing on the map covers a
  player) under a HUD that takes no pointer
  events: the map's name as a muted caption, the clock in a pill; under
  the score tiles the player's own lines: the boomerang's state, the dash
  bar (cyan when ready) and the special's bar (pink when ready, the
  special's name and uses left); on a touch screen, the controls over
  the stage: two 136px translucent sticks low on each side (the aim one
  rimmed cyan) with a 52px knob that follows the finger, and three 64px
  round buttons (Q, Slash, Dash) stacked above the aim stick (red "SUDDEN DEATH" in sudden death), one score tile per player
  (icon, name, kills or "Eliminated", a left border in their colour,
  struck through when dead), a four-line event feed, "Watching room N"
  for spectators and a ghost "Stop watching" at the bottom left. The end
  is a card over the stage: the winner's line in gold display type and a
  primary "Back to the lobby"; it scales in under no-preference only.
- Colours per champion live in `scene.ts` (`champColor`) and feed the
  rings, the boomerangs and the `--champ` custom property of the tiles.

### System window

The tavern's bet screen (docs/tavern.md): an isekai "system window" over
the scene at Garen's table — a native modal `<dialog>`, so it is real,
readable HTML, never part of the 3D render. Styles: `web/src/tavern/tavern.css`.
While the tavern's walk is off it is **persistent**: no close button and
no Esc; the footer's ghost button is "Voltar ao site" instead of
"Fechar"; it opens non-modal (`show()`, `.system-window--free`: fixed,
centred below the corner's exit link, which stays clickable).

- **The arena's call** (docs/arena.md; the user, 2026-12-07: "uma CTA
  mais chamativa, ganha 10 Krakens, propaganda pesada"): a marquee card
  right under the greeting, the slot's 24 bulbs breathing around its edge
  (the same `.slot__bulbs`), a pink-to-cyan glow on the frame. Inside: a
  "NOVO" `accent` chip, "GNAR FU" in `--font-display-lg` with "Shubba!" in
  gold beside it, the prize line "+10 Krakens" in `--font-display-md`
  gold with a glow and "por vitória" after it, a one-line pitch, the
  Kleptomancy line with the rune icon ("25 viram 50"), and a full-width
  primary CTA "Jogar agora" (the chevron-right icon). The numbers
  come from `rules.arena` on the table (one source), with fallbacks while
  it loads. Under reduced motion nothing breathes or pulses; the CTA's
  pulse is the only motion besides the bulbs. The chip and the numbers are
  text, never images; the card is a `section` named by its title.
- **Frame:** translucent (`--color-backdrop` under an accent tint), an
  accent border and an accent glow — the one place that glows, an
  exception to "no shadows". `[ System ]` tag in mono caps, the title in
  `--font-display-md` with a soft glow, a one-line greeting. Up to 600px
  wide, the page gutter on phones, centred (it used to sit off to the
  right while the room was drawn; the user, 2026-12-07: "centraliza"). It
  scrolls inside, never the page. Opening, it
  unfolds from a line (`--duration-slow`; none under reduced motion), and
  the focus goes to the title.
- **Panels inside** keep the glass: an accent tint (`--tint-subtle`) and an
  accent hairline (`--tint-bold`), never an opaque surface.
- **Wallet:** the balance in gold `--font-display-md`, then the currency
  name; the "Broke" chip when at zero; the debt to Vel'Koz (when any) and
  the alley pot in gold `--font-score`. Labels are accent captions.
- **Sivir's news:** a `warning` notice on top, read as an alert: the total
  stolen as its title, then the series without a bet.
- **Views:** a segmented control, Bets / Slot machine / The alley's rich;
  the window opens on the view the scene asked for (the cabinet opens the
  slot machine). The walk's dialogue box gains a row of ghost `sm` "Talk
  to X" buttons under the caption at stops with company; a line said
  replaces the caption until the next stop.
- **Series card:** the stage as an accent caption, the fixture by tags
  ("JDG × MDP") in `--font-title`, the closing time with the clock icon,
  and the player's bet as an `accent` chip (stake, team and the odds it
  locked). Then the sides: two radio tiles (team tag, name, **the odds in
  gold `--font-score`**, "1,90×", and how many back it — never the pool,
  never a player comparison) — the radio fills its tile,
  invisible; picked: accent border, accent tint, a faint glow and a check
  mark; a side the player may not back (they play the other one): dashed
  border, faded tag and name, with the reason under the tiles. Then the
  stake: a number field (the control; min and max, the range as its hint,
  red when out of range) with a slider beside it for pointers (hidden from
  screen readers), and quick picks Minimum / Half / All in (`aria-pressed`)
  — both left out when the range is a single value. Then what the bet
  would pay back, in gold ("200 Krakens back (100 × 2,00×)"), with "the
  odds lock when you bet; the house pays" under it; with no side picked,
  a line asking for one. Place or Change (primary `sm`) and the
  panel status line.
- **Broke:** while broke, a `warning`-edged panel above the series:
  Samira's alms and Vel'Koz's tab (the tab's button stays disabled while
  loans are off, 2026-12-06), each a line with its terms and a
  primary `sm` button; spent, the line says so and the button is disabled.
  A claim that lifts the balance closes the panel; its status line moves
  under the balance.
- **Your bets:** the closed ones, newest first: fixture, stake and team,
  then the outcome chip (Chip table), as the server judged it.
- **Slot machine** (docs/tavern.md → Slot machine): a cabinet panel in the
  glass with 24 bulbs around its edge in `--color-neon-pink` and
  `--color-neon-cyan` (the two neon tokens, used nowhere else) — breathing
  at rest, chasing while the reels roll, flashing on a win; the cabinet's
  glow (`data-mood`) turns cyan on a win, pink and pulsing on the jackpot,
  red on a loss. The jackpot in gold `--font-display-md` under a pink caps
  label. Three reels (72px faces, 60px under 400px) on `--color-bg` with
  cyan borders, each a strip of champion squares (Data Dragon) and the
  basketball; they roll and land one by one (0.9 / 1.5 / 2.1 s, the last
  0.7 s later on a near miss) with a spring; under reduced motion they
  just show the result. The result line is a live region: cyan for a win,
  red for a loss, the "JACKPOT!" banner in pink display type. The lever
  is the primary button, "Spin for free" when the day's free spin is
  there, disabled while rolling or broke; a sound toggle (ghost `sm`,
  `aria-pressed`, off by default) in the head. A `<details>` paytable
  lists three faces, the name, what it pays in gold and the chance; the
  season line (spins, net) closes the panel. Sounds are synthesized, never
  Riot's audio. Casino dressing (2026-12-06): a gold hairline on the
  cabinet, the week's jackpot under a pink caps label with the queue of
  closed weeks as a small line, the balance in gold `--font-score` that
  pops on a win, a coin picker (segmented, 1 / 2 / MAX; MAX fills gold
  when picked; disabled during Rengar's free spins), a coin shower (20
  gold coins falling over the cabinet) on a win, "BIG WIN!" in gold and
  "FREE SPINS!" in `--color-success` as banners; Rengar's free-spin mode
  turns the bulbs green and gold. Under the coin picker, one line per
  tier (its cost in gold, what it changes), the picked one on a gold tint
  (`aria-current`). The paytable reads "Three (1 coin)" and "Two (MAX)".
  After a spin the rich table is patched from the spin (the table carries
  `playerId`), never refetched.
- **Tickets** (docs/tavern.md → Lucky tickets; the view shows once the
  sale opened or the player holds a ticket): the lead, the sale's state
  with the price, a form (a number field for how many, the cost as its
  hint, a primary `sm` Buy) while the sale is open, then the player's
  numbers as gold `--font-score` tiles (a `success` chip on the free one)
  and the urn's totals. Admin side: the panel's Taverna tab opens or
  closes the sale (a confirm question first) and lists the urn in a
  `.table` (number, holder, origin).
- **The alley's rich:** a `.table` — rank (ties share it, by total),
  player, Krakens, tickets (the lucky tickets held) and the total in gold,
  numbers right-aligned in tabular figures; the only richest by total gets
  a `gold` "Baron of Bilgewater, for now" chip, the viewer's row an accent
  tint and a "You" chip, a zero balance the "Broke" chip. The table sits
  in `.bet-rich__scroll`: at most ten rows tall (`max-height`), scrolling
  inside with a sticky header, so the window stays short. Under it, the
  ticket's worth ("1 bilhete vale 100 Krakens") and the pot.
- **Gates:** signed out — one line and the Discord sign-in button, with a
  text link to the join page; signed in without a player on a roster — one
  line and a primary button to the join page; a failed load — the error
  and Try again.
- **Below `md`:** side tiles put the tag above the name; the player's bet
  chip goes under the closing time.

## Motion

Hover and press use `--duration-fast`; the progress fill uses
`--duration-slow`. Beyond that, only:

- **Series entrance:** the first time a stage is seen, its series cards
  rise in (`--duration-slow`), one `--duration-stagger` after another,
  then the stage's MVP card. Screen only: printed, every card is there,
  seen or not.
- **Skeleton sweep:** `--duration-shimmer`, while data loads.
- The player card's tilt and radar draw (Player card).
- **Card morph:** opening a player from a list, the mini card grows into
  the big card and Back shrinks it again (View Transitions API, the same
  `view-transition-name` on both, `--duration-slow`). Without support, or
  under reduced motion, no transition starts: the page just changes.

`prefers-reduced-motion: reduce` turns off transforms, transitions,
animations and smooth scroll: cards are simply there, skeletons stay still.

## Accessibility

- Focus: 2px gold outline, 2px offset, on `:focus-visible` only.
- Touch targets ≥ 44×44px on coarse pointers.
- `lang` follows the active locale.

## i18n

All UI text comes from locale keys (`pt-BR`, `en`). Plan for ~30% length
variance between locales: no fixed widths on text, no text baked into
images.

Numbers follow the active locale — 8,1 in pt-BR, 8.1 in en; percentages
and signed numbers too — through one helper, `formatNumber` in
`web/src/format.ts` (`Intl.NumberFormat` options for percent and sign).
Never `toFixed` or string concatenation for a number shown to people.

## Imagery

- No hotlinking, Data Dragon aside (below: Riot serves it for exactly
  this). Assets live in the repo (or our storage) with a known license.
- The prototype's Kuroko no Basket art (hero and the three stage cards)
  is kept for this private league site, self-hosted in `web/public/art/`
  — never hotlinked. It is not ours: replace it before the site goes
  public beyond the league. A missing file hides its `<img>` and the
  design's gradient shows instead.
- Champion images come from Data Dragon — Riot's image CDN, allowed by
  the CSP in `deploy/Caddyfile` — pinned to one version: square icons
  (`/cdn/{v}/img/champion/{Id}.png`) in lists, loading art
  (`/cdn/img/champion/loading/{Id}_0.jpg`, portrait) on player cards.
  `{Id}` is the internal ID from `champion.json` (Wukong is `MonkeyKing`).
- Data Dragon has no position icons; positions are text, with our own
  role icons beside the name where a role is the subject (Role views).
- Riot's game art is allowed; Riot's logos are not.

## Not designed yet

A single game's detail page (a champion's numbers are the details
panel's champion filter). Spec it here, and add it to `index.html`,
before building it.
