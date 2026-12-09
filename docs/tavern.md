# The tavern — betting satire

A joke betting game among league players, a satire of betting sites.
**No money in the app, ever:** the currency is fictitious — it cannot be
bought, sold, transferred or exchanged for anything — and the app neither
mentions nor hands out any prize. That keeps it out of Brazil's betting
law and within Riot's policies (no gambling functionality in a product
built on the Riot API).

**Lucky tickets (the user, 2026-12-05):** after the final, Krakens buy
raffle tickets with a lucky number. Whatever the organizer does with the
tickets — the user plans two RP draws among friends — happens off the
app, on Discord: the app shows tickets and numbers only, never a prize,
an amount or a brand, the same rule as the "favors".

Decided on 2026-12-04. Items marked *(proposed)* still need a confirmation.

## Access

- Hidden route, not in the nav — something like
  `/beco-escuro-do-perigo/taverna-do-kraken/nada-ilegal` *(wording
  proposed)*.
- **Who sits at the table** (decided 2026-12-05; modes added 2026-12-07,
  the user: "deixar jogar qualquer pessoa que logar com o Discord, mas só
  se o admin raiz ativar a flag"): a user signed in with Discord and
  linked to a player (docs/league_rules.md, Linking a Discord account to
  a player) who either
  - is on a team's approved roster this season, substitutes included — a
    team whose application an admin approved before the championship
    started is rostered, so its players are in; or
  - is an approved free agent of the season (docs/league_rules.md, Player
    registration);

  plus, by the season's **access mode** (`tavern_access`, migration
  0026; a root admin sets it in the panel's Taverna tab, audit
  `tavern.access`; closed until set):
  - `closed` — the two above only;
  - `approval` — a signed-in user with no league player asks for a seat
    (`POST /api/tavern/access`) and waits; any admin approves or rejects
    them in the same tab (audit `tavern.guest`);
  - `open` — anyone signed in with Discord sits on first contact (their
    first table or arena socket).

  A **guest** gets a player row of their own (`players.guest = 1`, the
  Discord name as nickname, numbered when taken; never on a roster or the
  free agent board, never listed on the players pages) and a
  `tavern_guests` row with the status, so the ledger, bets, spins,
  tickets and the arena keep one key. Guests are participants like free
  agents: the starting balance, every rule, no own team. A rejected
  guest's rows stay and they are out of the table; the mode going back
  to `closed` leaves approved guests seated. When a guest later links a
  league player (a claim, a free agent approval, an admin's link), their
  tavern rows move to that player and the guest row goes — one wallet per
  person; a grant the player already had wins. `GET /api/me` reports
  `tavern: {mode, status}` (`status`: `player`, `guest`, `pending`,
  `rejected`, `none`), so the gates know what to offer.

  Everyone else — signed out, signed in but linked to no player and not a
  seated guest, a free agent or a proposed player still waiting for an
  admin, a rejected one — gets `not_participant`.
- Free agents play by the same rules: the starting balance, a bet on every
  series, Sivir's fines. With no team of their own, the own-team rule
  never binds them: they back either side.
- A free agent a team signs becomes a roster player and keeps their one
  wallet: one starting balance per player and season, never two. From
  then on they back their team in its series.
- Desktop first. The bet screen itself must still work on a phone.
- No E2E tests (CLAUDE.md); the betting rules get Go unit tests.

## The walk

First-person, pixel-art look: three.js renders a low-resolution frame
(~320×180), upscaled with nearest-neighbor, limited palette and outlines.
Movement is point to point (click or arrow keys), not free WASD.

1. A dark alley: bricks, trash cans, wet ground reflecting street lamps,
   purple string lights.
2. **First visit:** you knock on the hidden door, a slot opens and someone
   asks for the password: **KOBA DE CALCINHA** — a league joke, not an
   account password. Typing it opens the door (case and extra spaces
   ignored *(proposed)*).
3. Inside, a clandestine tavern in warm red and orange brick:
   - Gragas, gangster style, behind the bar;
   - Kai'Sa at the bar;
   - Vel'Koz floating — the loan shark;
   - Samira — hands out alms to the broke;
   - Sivir — steals from those who did not bet;
   - Garen at the table.
   **The room's walk is off for now** (the user, 2026-12-06: "tirar o
   interior da taverna e fazer só a UI… desativar por enquanto que não
   melhoramos os modelos"; on desktop the room is never drawn either —
   the user, 2026-12-07: "no desktop ainda mostra o fundo de dentro, é
   pra tá desativado" — `World.enter` fades to black past the door and
   stays dark, Sivir's robbery is the caption alone, the skip mode lands
   on that dark, and Back fades the alley's door in again):
   `INTERIOR = false` in `Tavern.tsx` — through
   the door, Sivir's robbery plays if due, then the system window opens
   at once, as on a phone, and **stays open** (the user, 2026-12-07:
   no close button, Esc does nothing; its footer's "Voltar ao site" is
   the way out — the phone fallback too); the walk's stops, company and cabinet stay in
   the code for when the models improve. What follows describes them.
   Each stop has **company to talk to** (the user, 2026-12-06: better flow
   and choices inside the bar, no free movement): a "Talk to X" button per
   regular shows one of their lines (random, `talk.<who>.N`) and the model
   hops with a nod; the cat in the alley answers as Neeko would. By the
   fire, "Pedir esmola à Samira" takes the alms right there when the
   player is under the line and her days have passed, else she brushes
   them off; "Pedir fiado ao Vel'Koz" is a rude refusal — **loans are
   abandoned** (the user, 2026-12-07: "Vel'Koz e os Soberanos vai ser
   abandonado"; the endpoint is gone, the engine keeps `TakeLoan` and the
   repayment flows for the tests and any old debt); "Sentar com o Garen"
   walks straight to the table; a **slot machine cabinet** by the right wall (its own stop,
   between the floor and the table) opens it on the Rengarzinho view.
   **Sivir's robbery:** the table is read once when the page loads; if it
   carries fines, then on walking in Sivir steps up to the door, the
   caption says how much she took ("Quem não aposta, paga, meu bem."),
   and she slips back — once per visit. On a phone (no scene) only the
   notice in the window says it. The models have no rig (bind pose), so
   "alive" is procedural: breathing, a slow sway, the hop when addressed.
4. Walking up to Garen's table opens the bet screen: balance, open series,
   bets, notifications. It is an isekai-style magic **system window** —
   a glowing, translucent panel floating in front of you, with the tavern
   still visible behind it. It is a real HTML overlay (readable, keyboard
   and screen-reader friendly), not part of the 3D render.

- The walk, password included, is **mandatory once** per user. After that,
  a toggle in the bet screen menu skips the next walks: the system window
  opens straight away, over the tavern at Garen's table.
- Champions are the real game models (CommunityDragon), converted to glTF
  and rendered through the same pixel shader, with idle animations. Spike
  with Garen first. Riot allows game art in free fan content — never its
  logos.
- Reference mood: pixel-art alley at night (purple lights, wet street) and
  a warm brick speakeasy.

## Currency

- **Golden Krakens** — Bilgewater's coin, fictitious.
- Everyone starts the season with **500** (`bets.DefaultRules.StartingBalance`:
  300 at first, 1,000 on 2026-12-06, then 500 the same night when the user
  reset every balance to 500 after the slot machine's rules settled — the
  reset was adjusting ledger rows, `refund` up or `fine` down, per player).
- **Lucky tickets, implemented 2026-12-06:** `tavern_tickets` (number
  unique per season, random in 1000–9999, `guaranteed` for the free one)
  and `tavern_ticket_sales` (open per season). The admin panel's Taverna
  tab opens and closes the sale; once it has opened, every participant
  with a championship game this season **picks the number of their free
  ticket** (the user, 2026-12-06: "a galera pode escolher seu primeiro
  número da sorte"), any free number in the range, once. While
  open, the window's Bilhetes tab sells them at 100 Krakens each (ledger
  `ticket`, migration 0023 widened the CHECK), up to 20 a purchase; the
  tab also shows the player's numbers and how many are in the urn. The
  admin's list (number, holder) is what gets read out on Discord.
- **Lucky tickets, after the final:** every 100 Krakens buy one ticket
  with a lucky number (the player chooses how many to buy). **The admin
  opens and closes the sale** (the user, 2026-12-06: "o admin vai liberar
  quando puder comprar") — a switch in the admin panel, never automatic
  on the final's result; closed before the draw. A player who played the
  championship gets **one guaranteed ticket** even when broke, and
  chooses its number.
  The app lists every ticket and its number; the draws themselves happen
  off the app.
- **Games:** bets on series wins (below) and the slot machine (its own
  section below).

## Bets

- **Every series, everyone bets** on one side. Players in the series must
  bet on their own team.
- Minimum stake: 10% of the balance, rounded up, at least 10
  *(proposed)*.
- Window: opens on the stage's Monday; closes at the agreed time, or on
  Saturday 00:00 when there is none *(proposed)*.
- **Missed bet — the alley fine:** Sivir steals the minimum stake. The
  player sees a notification the next time they open the bet screen.
- **Payout: house odds** (decided 2026-12-07; the user: with pari-mutuel
  "se todo mundo apostar em 1, ninguém ganha nada"; before, winners
  shared the losing pool). Each side shows **odds** (`bets.OddsRules`,
  `odds.go`): the fair price from the teams' **strength** — the **median**
  card number of each roster's **starters** (`cards.TeamStrengths`: the
  championship Nota Rakuzan once computed — 3+ championship games at the
  position — else a temporary grade that is the mean of the ranked
  radar's axes, used for the odds and never shown; **never an admin's
  provisional grade** — the user, 2026-12-07: "vamos usar as rankeds e,
  caso tenha histórico do camp, os dados do camp", "não usa as notas
  provisórias do admin"; each number held to 50–85 so one player cannot
  carry or sink a team; a team with fewer than 3 numbers counts as even) on an
  Elo-like scale (`Scale` 30: a 10-point edge ≈ 68%; 20 and the plain
  mean until the review of 2026-12-07), less the house's
  `MarginPercent` (5), **nudged by the crowd** (`CrowdPercent` 30: a side
  everyone backs pays 15% less, one nobody backs 15% more; the bettor's
  own earlier bet is left out), bounded `Min` 1.15 – `Max` 6.00, rounded
  to hundredths. **No cap on what the house pays** and **no odds outside
  the tavern** (the user, 2026-12-07: "não é dinheiro real"; "não bota
  isso"). **The odds lock on the bet when placed** (`bets.odds`,
  migration 0027; bets from before got 1.90) and **the house pays** stake
  × odds, floored, to every winning bet regardless of the pools; the
  losing stakes go to the alley pot. Nothing per player is shown: the bet
  screen has the two numbers, never a lane-by-lane comparison (Riot
  policy, docs/players.md).
- Sivir's fines go to the alley pot, shared by the final's winners
  *(proposed)*.
- Walkovers count as normal results *(proposed)*.
- The final has no special rule: whoever went broke stays broke.

## Broke (0 Krakens)

- **Vel'Koz's tab: abandoned** (the user, 2026-12-07). No loans, no
  Súplicas. Whoever goes broke **works it back in the arena** (Gnar Fu,
  docs/arena.md: queuing is free, a win pays the house's prize); the
  window's Gnar Fu call changes under `ArenaCTABelow` (50) Krakens —
  "Tá duro? Vai trabalhar!" — and the panel under the balance (shown
  under `AlmsBelow`) leads with the arena.
- **Samira's alms:** `AlmsAmount` **25 Krakens every `AlmsEveryDays`
  (3) days** to whoever has **under `AlmsBelow` (100)** (the user,
  2026-12-07: "todo mundo abaixo de 100 Krakens ganha 25 a cada 3
  dias"); claimed, not automatic (Samira gives when asked, by the fire or
  in the window). Before: 20 once a week at zero. Alms still wait for the
  first stage to start.
- **Sivir's fines** stay as they are (the user: "Sivir continua roubando
  quem esquece de apostar").

## Slot machine — "o jogo do Rengarzinho"

Decided 2026-12-06 (the user: "um algoritmo viciante e divertido", "com
luzes e barulhos legais", "3 Garen tira % do total, tipo imposto"). The
rules live in `bets.SlotRules`; every value is adjustable.

- **A spin costs 5 Krakens (one coin) or 15 (MAX, three coins)** — the
  two-coin tier was dropped (the user, 2026-12-06, late: "simplificar,
  tirar o 2x"). **The tiers have their own chances since 2026-12-09**
  (`Chances` for one coin, `MaxChances` for MAX; hundredths of a percent):
  three Vel'Koz 0.02% at one coin, 2% at MAX; three Sivir 1% at one coin,
  4% at MAX; the rest the same. What else MAX buys is the pairs:
  - **1 coin (5):** only three of a kind pays; a pair is a near miss —
    except **two golden Kai'Sa, a third of three** (`PairThirdPercent`:
    11) and **two Rengar, one free spin**. Two Vel'Koz pay nothing here
    ("no 1x melhor não deixar tirar prêmio com 2 Vel'Koz, só com 3").
    **The jackpot comes out at one coin alone** (2026-12-09: "só dá para
    tirar todo jackpot na aposta de 5 Krakens"), **at most `JackpotCap`
    (1,500)**; what a queued week held over the cap stays with the house.
  - **MAX (15):** an edge and a high risk (the user: "uma vantagem e um
    risco alto"): every three of a kind pays or takes **×2** (`MaxTimes`:
    Gragas 200, golden Kai'Sa 70, Teemo or plain Kai'Sa 20, Sivir −140,
    Garen 20%, golden Garen 40%). **Three Vel'Koz pay a fixed 700**
    (`MaxVelkoz`, prize `velkoz`; the user, 2026-12-09) **taken off this
    week's pot** — several can drain it to 0, where it stays until the next
    week starts at the seed ("se tiver vários saques e zerar o jackpot da
    semana, ele fica 500 assim que começar a nova semana"); a drained week
    is not queued. **Two Vel'Koz pay a fixed 300** (`PairVelkoz`; 5% of the
    pot, 200–500, until 2026-12-09); a good pair pays **half of MAX's three**
    (`PairShare` 50: two Gragas 100, two golden Kai'Sa 35, two Teemo or
    plain Kai'Sa 10), a bad pair takes **twice the base penalty**
    (`PairPenaltyTimes` 2: two Sivir −140, two Garen 20%, two golden
    Garen 40%); two Rengar one free spin, two balls nothing.
  The Vel'Koz pair is rarer than the others (`PairWeights`: Vel'Koz 3%
  of pairs, the user: "a prob de vir 2 Vel no 3x tá muito alta"). The
  **first spin of each day is free** (one coin; the day in the season's
  time zone): a reason to come back.
- **Symbols and payouts** (the credit comes on top of the spin's cost,
  which is already gone; "per coin" means × the coins played). Positive
  chances were raised and negative ones cut on 2026-12-06 ("dopamina
  pura"):
  | Three of a kind | Pays | Chance per spin |
  |---|---|---|
  | Vel'Koz, money face | one coin: the **progressive jackpot** (up to 1,500); MAX: 700, off the week's pot | 0.02% · MAX 2% (0.2% both until 2026-12-09) |
  | Gragas | 100 per coin | 2% |
  | golden Kai'Sa | **35 per coin** (25 until 2026-12-07; 50 for an hour that day, which paid ~141% of a spin's cost on average) | 10% |
  | basketball | the spin back (what it cost: nothing on a free spin) | 18% |
  | Rengar | **3 free spins** (`BonusSpins`), played next, at the same coins; they can retrigger | 2% |
  | Teemo or plain Kai'Sa | 10 per coin (`Small`; they **pay** since 2026-12-07: "pagar ao invés de punir") | 4% (2% each) |
  | Garen | **Demacia's tax: −10% of the balance** (at least 1) | 2% |
  | golden Garen | **the heavy tax: −20% of the balance** (at least 1; the user, 2026-12-06) | 0.7% |
  | Sivir | −70 | 1% · MAX 4% (3% both until 2026-12-09) |

  The three penalties and their chances were **doubled on 2026-12-07**
  ("as punições agora o dobro, e no MAX também" — MAX doubles the
  amounts once more through `MaxTimes`) when Teemo and plain Kai'Sa turned into small wins.
  | anything else | a pair (below) 40% of the time, else nothing | the rest, ≈58% at one coin |

  **Pairs** (the user, 2026-12-06: "se cair 2 iguais ganhar um percentual
  do prêmio e se cair 2 negativos perde igual"): of the spins with no
  three of a kind, 40% show two of a kind with the third face one notch
  off. Which pair: Vel'Koz 3%, Gragas 17%, golden Kai'Sa 22%, Rengar
  10%, the ball 10%, Teemo or plain Kai'Sa 15%, a negative symbol
  (Garen, Sivir, the golden Garen) 23% (`PairWeights`). A pair is recorded as the prize `pair-<symbol>` at any
  coins; what it pays is the tier's (above) — at one coin the screen says
  "with MAX that would have paid" for the pairs that pay nothing there.
- **Weekly jackpots** (the user, 2026-12-06: "jackpot da semana"; one
  queue for the league): every week (Monday 00:00 in the season's time
  zone) has its own pot, which starts at 500 and grows **1 Kraken per
  spin** (free spins included), plus **everything the machine takes** (the
  spin's cost and the penalties; `JackpotLossShare` 100%), plus **100 a
  day** for every full day it ran (`JackpotDaily`) — so it grows even when
  nobody loses much. A week that closes with no hit keeps its pot in a
  **queue** (an idle week is worth 1,200). Three Vel'Koz pay the **oldest
  queued pot**; with none queued, **the seed alone (500)** and the running
  week's pot goes on growing until it closes — a hit never takes the
  running pot (the user, 2026-12-06: "jackpot foi full" was a bug). Four
  weeks without a hit mean four jackpots waiting, paid one per hit. No
  cap. The machine shows this
  week's pot counting up and the queue (`slot.queue`; `slot_jackpots`
  records every payout with its week).
- **Why this is fun rather than fair:** about half the spins pay
  something (hit frequency, pairs included), the return is a little above
  what goes in (the league plays with fictitious Krakens and the user
  wants dopamine, not a house edge), the jackpot is visibly growing, and
  losing spins are staged as pairs; a dry streak of **30 spins** forces
  at least the Mid on the next one (pity timer). The server draws the outcome from the table above and then
  renders reels that show it; the reels never decide. The user accepted
  these tricks because nothing is money.
- **Lights and sounds (the user):** Arcane look — three framed reels,
  pink and cyan bulbs chasing around the frame, neon glow on a win, a
  "JACKPOT" banner with star bursts; reel ticks while spinning, a coin
  clink per Kraken won, a bell on the jackpot, a sad note on Sivir and the
  tax. Sounds are synthesized in the browser (no recordings; Riot's own
  audio would need its assets served), off by default until the player
  turns them on, and the lights respect reduced motion.
- **Pace:** at most one spin per second per player (429 `slow_down`); a
  broke player cannot pay a spin (409 `broke`), but plays the day's free
  spin and Rengar's. Coins outside 1..3: 400 `invalid_coins`.
- **Ledger:** a spin is `slot_spin` (−5 × coins, none on a free spin), a
  credit `slot_win` (the small ones included), a penalty `slot_loss`; the jackpot pool is the
  `jackpot` rows with no player (the feed per spin and the loss share;
  −rows on a hit; the pool shown is 500 plus their sum plus the daily
  growth; less 700 for every MAX three Vel'Koz this week, never below 0 —
  counted from `slot_spins`, no ledger row). Spins are recorded in `slot_spins` (reels, outcome, delta,
  free, coins, bonus — migration 0022) for the streak, Rengar's spins
  left (3 × three-Rengar + pair-Rengar − bonus spins used, at the latest
  Rengar spin's coins), the history and the stats hub. The alley
  pot never counts `jackpot` rows. Conservation is in Engine below. The
  numbers live in `bets.SlotRules` (`DefaultSlotRules`), the engine in
  `internal/bets/slot.go`, the screen in `web/src/tavern/bets/SlotMachine.tsx`
  with its sounds in `sounds.ts`.

## Leaderboard

- "The alley's rich" ranking: Krakens, lucky tickets and the **total**
  (balance + tickets × the ticket price, 100) — the rank is by total (the
  user, 2026-12-07: "1 bilhete é equivalente a 100 krakens"). The table
  scrolls inside the window (sticky header).
- The richest at the end gets the title "Baron of Bilgewater" on their
  profile *(proposed)*.

## Open questions

1. The proposed values above.

Answered: signed-in users who are not participants do not walk in to
watch either — the tavern is for participants only (Access, 2026-12-05);
since 2026-12-07 the access mode lets guests in (Access).

## Engine

`internal/bets`, tables in migration `0005_bets.sql`. Every value above
lives in `bets.Rules`; `DefaultRules` holds the numbers. League rows the
tavern references (teams, series, stages) cannot be deleted while it
does; deleting the season removes everything.

- **Ledger.** Every Kraken movement is a row: player, season, series,
  kind, signed amount. Rows are never updated (a trigger refuses it). A
  balance is the sum of a player's rows in the season. Rows without a
  player are the alley pot, which spans seasons.
- **Sync.** Every write first brings the current season up to the given
  instant, in the same transaction: grant the starting balance to each
  participant (Access) that has none this season, mark the series taking
  bets as open, close the windows that are over, settle the closed
  series. A refused operation rolls back whole. A scheduler runs Sync so
  windows open and close on time. The league loader cannot run inside
  the transaction, so the season is read just before it; if the league
  changed in between, the operation reads it again.
- **Window.** From the stage's Monday 00:00 until the agreed time, or
  Saturday 00:00 without one; shut early once a result is in. Playoff
  series with undecided sides take no bets. An agreed time recorded late
  moves the close back: what was bet from then on does not count.
- **Stakes** leave the balance when placed. A bet can move to the other
  side or be raised, never lowered, so a stake counts as spent: going all
  in cannot claim alms or a loan, or dodge the fines of windows closing
  meanwhile, and then take the stake back. Each change is a new row; the
  latest is the bet. Minimum stake = min(balance, max(`MinStake`,
  ⌈`MinStakePercent`% × balance⌉)), on the balance before the bet; for a
  change, at least the stake already placed. A balance ≤ 0 is broke.
- **Fines.** When a window closes, in series order, each participant
  with Krakens and no bet placed before the close loses the minimum stake
  on the balance at that moment; the pot gets it and the player gets a
  notification. A series that never took bets (sides undecided, an agreed
  time before Monday, a result in before the window opened) fines nobody.
- **Settlement.** Each bet counts as it stood before the window closed:
  what a later change raised it by is refunded, and a bet placed only
  after the close is refunded whole. Each winning bet gets ⌊stake × its
  odds⌋ from the house (Bets above); the whole losing pool goes to the
  pot. A bet on a team that
  no longer plays the series (the bracket moved, an admin changed the
  pairings) is refunded, and so is a bet against the player's own team
  (a pairings change brought it into the series after the bet). Walkovers
  are normal results. A double walkover (neither team showed up, both
  lose: docs/league_rules.md, Weekly cycle) has no winner, so it is never
  settled: every bet on it is lost (outcome `lost`) and its stakes stay
  out, counted as stakes on an unsettled series.
- **The pot** is paid when the final settles, after the final's own
  leftover went in: each winning bet of the final gets ⌊pot × stake ÷
  winning pool⌋; the leftover stays. Without winners, the pot carries over
  to the next season's final.
- **Alms are claimed** (`POST /api/tavern/alms`): under `AlmsBelow`,
  none in the last `AlmsEveryDays` days (by the ledger's timestamps), once
  the first stage started; the row takes no stage. Loans are gone from
  the API; the engine's `TakeLoan` and the repayment flows remain (every
  payout and pot payout first repays min(amount, debt); refunds do not;
  debt does not outlive the season) for any debt already on the books.
- **Corrections.** A series is settled for a winner, its two sides and
  its window close. If any of them changes (a corrected result, a bracket
  that moved, an agreed time recorded late) or the result is removed,
  every payout, refund, repayment and pot payout it made gets a
  compensating row (same kind, negated, pointing at the original), then
  it is settled again. Stakes and fines stand. Any change before the final
  also re-settles a settled final, since the pot changed. A reversal that
  gives a borrower's repayment back also re-settles every series that paid
  the borrower after their first loan, in calendar order, so the debt is
  repaid as if the correction had come first. A score change that moves
  none of them changes nothing; settling twice changes nothing. A
  correction can leave a balance below zero: broke until it is positive
  again.
- **Leaderboard:** season balances plus tickets held at the ticket price,
  richest total first, ties by nickname.
- **Conservation:** grants + alms + loans + slot credits + the house's
  bet payouts (on settled series: stakes + payouts + refunds) = balances +
  pot + repaid debt + stakes on unsettled series + spins + slot penalties. The
  **Admins' adjustments** (`bets.Engine.Adjust`, `PUT
  /api/admin/players/{id}/krakens`, docs/league_rules.md → Krakens by
  hand): one `refund` (up) or `fine` (down, never below zero) row per
  adjustment, the reason in the audit log; like the reset below, the
  house creates or burns the difference.
  **The one deliberate break:** `server tavern-reset AMOUNT` (the admin,
  on the VM) sets every participant's balance to AMOUNT with one adjusting
  row each (`refund` up, `fine` down, no series, no pot side) — the house
  creates or burns the difference (`bets.Engine.ResetBalances`). Used once
  on 2026-12-06 to put everyone at 500. The
  week's jackpot pot is `JackpotSeed` plus the week's `jackpot` feed rows
  (per spin and the loss share, since Monday or since the week's last hit)
  plus `JackpotDaily` per full day it ran; a hit's payout row returns the
  paid pot's feeds. The seed and the daily growth are the house's,
  created, never taken from anyone (`bets_test.checkConservation`).

## API

`internal/api/tavern.go`. Every route needs a signed-in user linked to a
player (`players.user_id`) who is a participant this season (Access);
anyone else gets 403 `not_participant`. Every call brings the bets up to now first
(Sync, in the same transaction), and serve also runs Sync every minute, so
windows close and fines land on time without visitors.

| Endpoint | Answer |
|---|---|
| `GET /api/tavern` | 200 the table; marks the notifications it returns seen (reading them is seeing them). Since that changes state, only the site's own fetch reads it: a navigation (a link, a redirect, a typed address) or another site's request gets 403 `cross_origin`, by fetch metadata (`Sec-Fetch-Mode`, `Sec-Fetch-Site`) |
| `POST /api/tavern/bets` `{seriesId, teamId, amount}` | 200 the table: the bet placed, moved or raised |
| `POST /api/tavern/alms` | 200 the table: Samira's alms taken |
| `POST /api/tavern/tickets` `{count}` (1–20) | 200 the table with the new tickets in `tickets.mine`; 409 `sale_closed`, 409 `broke` (not enough Krakens), 400 `invalid_tickets`, 409 `numbers_out` |
| `GET /api/admin/tavern/tickets` (admin) | 200 `{open, tickets: [{number, playerId, nickname, guaranteed}]}`, by number: the list for the draw |
| `POST /api/tavern/tickets/free` `{number}` | 200 the table: the free ticket with the number chosen (1000–9999); 409 `no_free_ticket` (never played, the sale never opened, or already picked), 400 `invalid_number`, 409 `number_taken` |
| `PUT /api/admin/tavern/tickets` `{open}` (admin) | 200 `{open, pending}`: opens or closes the sale; `pending` counts the players whose free ticket's number is still theirs to pick (audit `tavern.tickets`) |
| `POST /api/tavern/access` (signed in) | 200 `{mode, status}`: asks for a guest seat (Access) — `guest` at once when open, `pending` under approval, unchanged when already asked; 409 `tavern_closed` when closed |
| `GET /api/admin/tavern/access` (admin) | 200 `{mode, guests: [{playerId, userId, name, nickname, status, createdAt}]}`, the pending ones first |
| `PUT /api/admin/tavern/access` `{mode}` (root admin) | 204: `closed`, `approval` or `open` (audit `tavern.access`); 400 `invalid_body`, 403 for other admins |
| `PUT /api/admin/tavern/guests/{playerId}` `{approved}` (admin) | 204: approves or rejects a guest, any time (audit `tavern.guest`); 404 `guest_not_found` |
| `POST /api/tavern/slot` `{coins}` (1–3; an empty body plays one) | 200 the spin (`bets.Spin`: `reels` (three symbol names), `prize` (`jackpot`, `velkoz`, `big`, `mid`, `refund`, `rengar`, `lose`, `tax`, `sivir`, `pair-<symbol>`, `none`), `coins`, `cost`, `delta`, `credit`, `free`, `bonus`, `bonusLeft`, `jackpot` (the pool after it), `balance`, `at`), not the table — the screen patches the table from it; 400 `invalid_coins`; 409 `broke` (no Krakens for a paid spin), 429 `slow_down` (one spin a second) |

The table (`bets.Table`):

- `wallet`: `{balance, debt, broke, loansLeft}` (`loansLeft` is a
  leftover); `almsReady`: under `AlmsBelow`, a stage started and no alms
  in the last `AlmsEveryDays` days.
- `slot`: the machine — `{jackpot, freeSpinReady, bonusLeft, bonusCoins,
  spins, net, last}`, `last` the player's latest ten spins (newest first,
  each a `bets.Spin`).
- `tickets`: `{saleOpen, freeToPick, mine: [{number, guaranteed, at}], sold, holders}`
  — the lucky tickets (`rules.ticket`: price 100, numbers 1000–9999,
  20 per purchase).
- `series`: the ones taking bets, in calendar order — `{seriesId,
  closesAt, sides, myBet, ownTeam, minStake, maxStake}`. `sides` is team A
  then team B, each `{teamId, pool, bettors, odds}` (`odds` what a bet
  placed now gets, hundredths); `myBet` a bet (below) or
  null; `ownTeam` the player's team in the series, the only side they may
  back, omitted when they play neither; `minStake`..`maxStake` what they
  may stake now (a change starts at the stake placed; `minStake` 0: broke).
- `nextOpens`: when the next window opens while none is open, else null.
- `bets`: the player's this season, in calendar order — `{seriesId,
  teamId, stake, odds, outcome, returned}` (`odds` as locked when placed).
  `outcome` is `pending` (not settled),
  `won`, `lost` (what was raised after the close came back) or `refunded`
  (all of it came back: placed after the close, on a team that left the
  series, or against the player's own team), judged on the bet as it stood
  at the close; `returned` is what
  settling paid back (stake and winnings, refunds, pot share) before
  Vel'Koz's cut.
- `notifications`: this season's, `{kind, amount, seriesId, at}`, the
  amount signed (a fine is negative). Any an earlier season left unseen
  are marked seen without being shown.
- `leaderboard`: `{playerId, nickname, balance, tickets, total}`, richest
  total first (`total = balance + tickets × rules.ticket.price`).
- `pot`, and `rules` (`bets.Rules`), so the screen states the numbers
  without repeating them.

Teams and series are ids: the screen names them from `GET /api/season`.
Times are RFC 3339 UTC.

Errors, on top of the auth ones ([auth.md](auth.md)):

| Status | Codes |
|---|---|
| 400 | `invalid_body`, `not_a_side`, `own_team` (a player in the series backs their team), `stake_too_low`, `stake_too_high`, `invalid_coins` |
| 403 | `not_participant` |
| 404 | `series_not_found`, `season_not_found` |
| 409 | `window_closed`, `sides_undecided`, `broke` (no bet or paid spin without Krakens), `not_broke` (alms are for the ones under `AlmsBelow`), `no_stage` (alms before the first stage), `alms_taken` (every `AlmsEveryDays` days) |
| 429 | `slow_down` (the slot machine: one spin a second) |

## Spike results

Built 2026-12-04: `web/src/tavern/`, `tools/tavern/skn2glb.mjs`.

- **Look.** Works as planned: a ~216-row HDR frame (about 360×225 on a
  16:10 screen), then one pass for ACES tone mapping, depth outlines, 4×4
  Bayer dithering, snapping to a per-scene palette (OKLab distance) and a
  vignette; CSS upscales it at a whole-pixel scale. Textures are 64 texels
  per meter, about one per screen pixel at 4 m — finer bricks averaged
  into noise.
- **Performance.** 60 fps in both scenes at 1440×900 on an integrated AMD
  Radeon GPU. The frame size does not grow with the window, so neither
  does the cost. The tavern is its own lazy chunk (681 kB, 175 kB gzip:
  three.js); the alley's wet street renders the scene twice (`Reflector`).
- **Real models.** All six regulars are game models: the script reads each
  base skin's `skin0.bin.json` (mesh, texture, per-submesh textures,
  submeshes hidden by default, in-game scale) and the `.skn`, and writes
  one GLB (1.8 MB for the six, loaded once the room is up). Submeshes with
  special shaders (Kai'Sa's wing membrane) and Samira's loose weapons are
  left out. League skins glow a little on their own (`selfIllumination`);
  the scene does the same, or dark skins vanish in the corners.
- **No idle animations yet.** CommunityDragon serves meshes and textures
  but not skeletons (`.skl`) or animations (`.anm`): the animation graph
  names `garen_2013_idle1.anm`, which returns 404. The regulars stand in
  bind pose (an A-pose) and breathe; Vel'Koz bobs. Animations need another
  source — reading a local game install's WAD files with our own parser
  (zstd: Node ≥ 22.15) — plus `.skl` and compressed `.anm` parsers.
- **Fallbacks.** Reduced motion: every transition jumps, no rain, still
  steam; the password is still asked. Phones, touch screens, windows
  narrower than 768 px and browsers without WebGL skip the walk: the
  password is asked on a plain form, then the system window opens. A
  returning visitor who knows it goes straight to the window.
- **Progress** (`known`, `walked`, `skip`) lives in `localStorage` until it
  moves server-side with sign-in.
