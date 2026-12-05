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

### Chip

The state → color (and icon) mapping lives here and only here. Series and
standings chips open with their icon, then the label — never one alone.

| Context | State | Variant | Icon |
|---|---|---|---|
| Series | Awaiting schedule / mandatory weekend | neutral | `calendar` |
| Series | Scheduled (shows date and time) | `gold` | `clock` |
| Series | Awaiting result | `accent` | `hourglass` |
| Series | Finished | `success` | `check` |
| Series | Walkover / walkover overdue | `warning` | `alert` |
| Standings | Final spot | `gold` | `flag` |
| Standings | Semifinal spot | `accent` | `check` |
| Standings | Eliminated | neutral | `cross` |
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
carries the name as its accessible name.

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
muted, and a screen-reader sentence states the winner. Once decided, the
winner's team color edges the card on the winner's side and rings the
winner's tag. Each side is a team link. Below `md`, tags stack above names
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

A collectible card that flips. **One fixed size** (decided 2026-12-05):
width up to 340px and a trading-card ratio (63:88), the same for every
card and for both faces, so flipping never changes the card's size and
cards side by side line up. A face whose content is taller than the card
scrolls inside itself (thin scrollbar in the surface tokens, a fade at the
cut edge, keyboard-scrollable, scroll back to the top on each flip); the
front is laid out to fit without scrolling.

- **Front:** position, team tag (or a "Free agent" chip), champion art
  (main champion's loading art) with the **overall rating 0–99** in its
  corner (`--font-jersey`) — the card's one big number, FIFA style, from
  championship games only (docs/riot_data.md, "Card scoring v2"), labelled
  as the championship rating. Before the player has enough championship
  games the corner shows a muted "–" whose label says the rating comes
  after the first championship games. No jersey number (decided
  2026-12-05: a small number in that corner read as a rating), nickname, Riot ID, solo/duo
  rank as Riot reports it ("Flex" added when the card fell back to flex),
  three season stats, flip button. Background glows in the team color;
  `--pattern-court` draws faint half-court lines behind it — the Rakuzan
  identity.
- **No Riot account:** a silhouette instead of the art, "no Riot account
  linked" instead of the stats, no flip button.
- **Back:** radar of performance attributes (ranked vs league games),
  top champions (icon, games, win rate, KDA), positive highlights, flip
  button.
- **Motion:** 3D flip (`--duration-flip`); on pointer devices the card
  tilts toward the pointer with a foil sheen; the radar series grow from
  the center (`--duration-draw`), one after the other. All off under
  reduced motion.
- **Accessibility:** the hidden face is `inert`; focus moves to the other
  face's flip button.
- **Policy:** stats are shown as measured; the overall rating comes only
  from the league's own championship games, never from ranked (Riot
  forbids MMR/ELO-style alternatives to its ladder; wording in
  docs/riot_data.md), and highlights are positive only (no shaming).
- **In the manual:** real cards of four league players, from
  `data/players.js` — the JSON of `GET /api/players/{id}/card`, generated
  from a copy of the league database, never edited by hand. A classic
  script that sets a global, so `index.html` still opens from `file://`.
  The same file feeds the mini cards, players grid, team teaser and player
  page below. Regenerate it the same way when the card's shape changes.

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

### Mini card

The small front of a player card, for lists (docs/players.md): the main
champion's art cropped to the top, the overall rating over it (the same
number and "–" rule as the big card), the team tag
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

### Players grid

The players page (`/jogadores`): mini cards in a
`repeat(auto-fill, minmax(…))` grid, two columns on a 360px phone. Every
mini card in a grid has the same size (the rows stretch them; nickname
and stats never grow a card — long text truncates with its full value in
the accessible name).

- **Tabs:** a segmented control, Teams / Free agents, each option with its
  count (`.segmented__count`); the tab lives in the URL
  (`?aba=free-agents`), so links and Back restore it. Beside it, a search
  field that filters both tabs by nickname or Riot ID, ignoring case and
  accents.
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
  title each: ranked (solo and flex, each with its season record), every
  champion (the first few, then "show all"), highlights, and the data note
  in muted text (games counted, since when, the flex fallback, how many
  peers the axes compare with).
- **Back:** "Back to <team>" (or to the free agents) returns to the same
  tab, group and scroll position. Below `md` the button shows only the
  list's name (the full text stays its accessible name), so back and copy
  link share one row. Copy link says "copied" in the button for a moment;
  a status line reads it out.
- **Claim:** a team player no Discord user has claimed ends the details
  with "Is this you?" and a ghost button to the claim flow, which opens
  on "Is it you?" about that player (`?via=sou-eu&jogador={id}`;
  `.player-details__claim`, a hairline above it).
- **States:** loading — a card-shaped skeleton; no Riot account — the
  card's no-account front and a line saying what completes it (the
  president registers the Riot ID, or data collection finds the account);
  not enough games — the radar says "not enough data".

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
  sr-only table carries all values. Each axis is a focus stop
  (`role="img"`) named with the same values, so focusing it says what the
  tooltip shows. Tooltips enhance, never gate.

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

The ball is also the site icon: `web/public/favicon.svg`, the same drawing
with the token values written in, since a favicon cannot read CSS. A
change to the ball or its tokens updates it too.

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
- **Time:** quick times 19:00 · 20:00 · 21:00 · 22:00 in a segmented
  control (one pressed), and a free hh:mm field that also takes digits only
  ("2130") for keypads without a colon. Committed on Enter or blur; a bad
  time shows an error under the field.
- **Keyboard:** Enter or Space on the field opens it and focuses the picked
  day (else today, clamped to the range). In the grid: arrows move a day /
  a week, Home / End to the week's ends, Page Up / Down a month — focus
  never leaves the range; Enter or Space picks. Esc closes from anywhere in
  the panel and returns focus to the field.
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
  Rosters, Activity; the tab lives in the URL (`?aba=`). Below `md`
  `.segmented--fill` lays the options out as a 2 × 2 grid — it never
  scrolls sideways.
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
- **Score pick (`.score-pick`):** every valid score of the best-of as a
  segmented option between the two tags, team A's sweep first (BO3: 2–0,
  2–1, 1–2, 0–2); each option's accessible name names both teams' games, so
  an invalid score can't be entered. The admin also gets a Walkover group,
  one option per team that did not show up. Options wrap below `md`.
- **Roster editor (`.member`):** one row per player — the nickname links to
  their page; under it the Riot ID and whether data collection found the
  account (check) or not yet; a pending chip for proposals and pending Riot
  IDs. Controls: the position select (a starting position another player
  holds swaps the two), and small text buttons — Make president (admin, on
  the other approved players; its accessible name names the player),
  Refresh Riot data, Edit, Remove (danger). Below `md`
  the controls wrap under the name; from `lg` it is one line, and the rows
  share their columns (the list is the grid, each row a subgrid): name,
  chips, position, actions — so the position select stands in one column
  down the roster whatever buttons a row has, and the actions end on the
  same edge. The select is `input--sm`, the height of the `sm` buttons
  beside it. Edit opens the row's form (nickname and Riot ID for the
  admin, the Riot ID for a president) under the row; an add form
  (nickname, Riot ID, position) closes the roster. Both are panel forms.
- **Panel form (`.panel-form`):** a dashed box of fields that wrap
  (`auto-fit`, one column on phones); fields align at the top, so labels
  and inputs line up whatever hint a field carries; the actions (`sm`
  buttons, submit first, then Cancel and the status line) take their own
  row below the fields.
- **Activity (`.audit`):** the latest panel writes, newest first: when
  (tabular), who, what in a sentence, and on what.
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
  public "Marcar jogos" led to an admin-only action).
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
  signed free agent. Below `md` the
  action wraps under the words.
- **Claim picker:** a search (nickname or Riot ID, case and accents
  ignored), then the rostered players no one has claimed, grouped by team
  — tag and name over a players grid of buttons (nickname, Riot ID or "not
  registered yet"). Picking one opens "Are you X?" (the team's group head:
  large tag, rule in the team color), with "Yes, it's me" and "Pick someone
  else"; focus moves to its title.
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

### System window

The tavern's bet screen (docs/tavern.md): an isekai "system window" over
the scene at Garen's table — a native modal `<dialog>`, so it is real,
readable HTML, never part of the 3D render. Styles: `web/src/tavern/tavern.css`.

- **Frame:** translucent (`--color-backdrop` under an accent tint), an
  accent border and an accent glow — the one place that glows, an
  exception to "no shadows". `[ System ]` tag in mono caps, the title in
  `--font-display-md` with a soft glow, a one-line greeting. Up to 600px
  wide, the page gutter on phones; from `lg` it sits off to the right, so
  Garen stays in view. It scrolls inside, never the page. Opening, it
  unfolds from a line (`--duration-slow`; none under reduced motion), and
  the focus goes to the title.
- **Panels inside** keep the glass: an accent tint (`--tint-subtle`) and an
  accent hairline (`--tint-bold`), never an opaque surface.
- **Wallet:** the balance in gold `--font-display-md`, then the currency
  name; the "Broke" chip when at zero; the debt to Vel'Koz (when any) and
  the alley pot in gold `--font-score`. Labels are accent captions.
- **Sivir's news:** a `warning` notice on top, read as an alert: the total
  stolen as its title, then the series without a bet.
- **Views:** a segmented control, Bets / The alley's rich.
- **Series card:** the stage as an accent caption, the fixture by tags
  ("JDG × MDP") in `--font-title`, the closing time with the clock icon,
  and the player's bet as an `accent` chip. Then the sides: two radio
  tiles (team tag, name, pool and bettors) — the radio fills its tile,
  invisible; picked: accent border, accent tint, a faint glow and a check
  mark; a side the player may not back (they play the other one): dashed
  border, faded tag and name, with the reason under the tiles. Then the
  stake: a number field (the control; min and max, the range as its hint,
  red when out of range) with a slider beside it for pointers (hidden from
  screen readers), and quick picks Minimum / Half / All in (`aria-pressed`)
  — both left out when the range is a single value. Then what the bet
  would pay back, in gold, with "the pools move" under it; with no side
  picked, a line asking for one. Place or Change (primary `sm`) and the
  panel status line.
- **Broke:** while broke, a `warning`-edged panel above the series:
  Samira's alms and Vel'Koz's tab, each a line with its terms and a
  primary `sm` button; spent, the line says so and the button is disabled.
  A claim that lifts the balance closes the panel; its status line moves
  under the balance.
- **Your bets:** the closed ones, newest first: fixture, stake and team,
  then the outcome chip (Chip table), as the server judged it.
- **The alley's rich:** a `.table` — rank (ties share it), player, Krakens
  in gold, right-aligned; the only richest gets a `gold` "Baron of
  Bilgewater, for now" chip, the viewer's row an accent tint and a "You"
  chip; the pot under the table.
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
- The player card's flip, tilt and radar draw (Player card).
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
- Data Dragon has no position icons; positions are text.
- Riot's game art is allowed; Riot's logos are not.

## Not designed yet

Per-champion detail and maps on the player page, game detail. Spec each
one here, and add it to `index.html`, before building it.
