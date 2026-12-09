# Gnar Fu — the arena

A multiplayer minigame inside the Kraken's tavern (docs/tavern.md), in
the style of Boomerang Fu with League of Legends dressing: a few players
in a small arena, one boomerang each, one hit eliminates. Decided by the
user on 2026-12-06 ("vamos de arena"; "começar simples sem as skills
únicas"; "apenas 1 mapa de início"). It costs Krakens, pays Krakens, and
is never money (docs/tavern.md, the rules there apply).

## Access

- From the tavern's system window: a neon marquee under Garen's greeting
  ("Gnar Fu — Shubba!", "+10 Krakens por vitória", the Kleptomancy line,
  a "Jogar agora" CTA; design-manual → System window, "The arena's call")
  leads to the arena page (the room's walk is off for now, docs/tavern.md
  → The walk, so the window is where everything is). The numbers come
  from `rules.arena` on the tavern table. **Phones play too** (the user,
  2026-12-07; `web/src/arena/touch.tsx`, shown under `(pointer: coarse)`
  without a fine pointer): a move stick low on the left, an aim stick low
  on the right that aims while held and throws on release (recalls when
  the hand is empty), a Dash button, and **two small sticks for Q and the
  slash** that aim while dragged and fire on release (a tap fires the way
  the player faces; the slash itself still hits all around); each stick
  follows its own pointer so both work at once (the stage's own mouse
  aiming and the window's release are off for fingers, which once made
  the aim stick fight the screen pick); the camera fits the map to the
  phone's frame as on desktop. The HUD keeps only the clock, the scores
  and the two bars (no words), a **Full screen** button sits at the top
  right (and asks for landscape), and a phone held upright gets a
  "turn it sideways" card with a little rotating phone. A signed-in
  user with no league player sees, in the lobby, a warning notice with a
  "Registrar na liga" button to `/participar` instead of the queue (Mike,
  2026-12-06: an admin typing the nick is not enough, the player has to
  register the account; "aparecer uma msg e um botão redirecionando") —
  when the tavern is closed; under approval the notice asks for a seat
  (then says it is pending), and when the tavern is open the socket seats
  a guest on its own (docs/tavern.md, Access). A seat is the linked player
  or the approved guest; a rejected guest only watches.
- Route: `/beco-escuro-do-perigo/taverna-do-kraken/gnar-fu` (hidden like
  the tavern, never in the nav). Lazy chunk `web/src/arena`.
- Playing needs a signed-in participant (docs/tavern.md → Access): the
  linked player's id and nickname are the identity in the room. Anyone
  signed in may watch.

## Rooms and queues

- Up to `ARENA_ROOMS` rooms at once (10 on the 1 OCPU / 6 GB VM); a full
  house refuses new queues with `arena_full`.
- Milestone 1: queues of 2. Milestone 2 adds 3, 4 and "the first that
  fits".
- Picking an icon shows its special's name and text with a little
  looping animation of it (`web/src/arena/preview.tsx`; the user,
  2026-12-07: "uma pequena animação mostrando a ult dos campeões quando
  seleciona").
- The lobby lists the running rooms (players, time left) with a Watch
  button, and who is waiting in each queue (a Kleptomancy icon beside
  those who staked). **A waiting player may watch** a running match (the
  queue stays; the ready check reaches them there, and a start pulls
  them out of the seat). Queues are free: five in the queue of four means
  a match of four and one still waiting for three more, or for the
  "first that fills" queue to supply them.
- **Stakes up front** (the user, 2026-12-07): a queue with Kleptomancy,
  Rengar's passive or both is refused (`broke`) when the balance cannot
  cover the stakes together — checked fresh from the ledger on `queue`;
  the lobby's join button is disabled with a note saying what it costs
  and what the player has. (Before, the match's start refused everyone.)
- **The ready check** (the user, 2026-12-07): when a queue fills, the
  match is *found*, not started — every player gets `found` (the
  players, how many said yes, the seconds left) and has **10 s** to
  `accept`; with every yes the match starts. A `leave` while found is a
  no: that player (and whoever stays silent past the clock, or
  disconnects) **leaves the queue** (`declined` error) and **the others
  go back to the front of the queue they came from**; the queues are
  tried again at once. No matchmaking or balancing beyond that ("deixar
  livre mesmo"). The lobby card shows the players found, a countdown bar
  and Accept / Decline; after accepting, how many have.
- **The queue is free and the winner gets 10 Krakens** from the house
  (`bets.Rules.Arena.Prize`; the user, 2026-12-06: "para entrar na fila é
  de graça, o vencedor ganha 10"). **Kleptomancy** (named after the rune,
  its icon from Data Dragon's perk images): a player may queue with a
  **stake of 25** (`KleptoStake`, taken when the match starts, never for
  waiting); winning pays **50** (`KleptoPrize`) instead of 10, losing
  loses the 25, a draw gives it back. The ledger rows are `arena_entry`
  (−25, the stake) and `arena_pot` (+10 or +50 to the winner, +25 back on
  a draw); the prizes are the house's, created (docs/tavern.md, Engine).
  A player without 25 cannot queue with Kleptomancy (`broke`).
- **Rengar's passive** (the user, 2026-12-07: "aposta 10 de gold, cada
  kill paga 15 e vc pode ir de Cleptomancia tb"): on top of free or
  Kleptomancy, a **stake of 10** (`RengarStake`, taken at the start with
  the Kleptomancy stake, all or none) and **15 per kill** (`RengarKill`)
  to whoever took it, winner or not, paid at the end; the stake is never
  given back, a draw included. Zone deaths in sudden death are nobody's
  kill. Ledger rows: `arena_entry` (−10, or −35 with Kleptomancy) and
  `arena_pot` (the prize plus 15 × kills). The lobby marks those who took
  it with Rengar's champion icon.
- Every match is recorded in `arena_matches` (players, winner, what they
  won, when).
- A match lasts **60 s**: the last one alive wins; at the bell, the most
  eliminations; a tie goes to **sudden death**, 15 s with a zone closing
  in to half the arena (standing outside it kills; the walls stay); still
  tied, a draw.
- **One seat per player** (the user, 2026-12-07: "um player não pode dar
  fila em diferentes dispositivos/navegadores"): a player may hold any
  number of sockets to watch, but a `queue` or `train` claims the seat —
  every other socket of that player is told `replaced`, dropped from its
  queue, training or watch, and closed (the page offers "Play from
  here"); if one of them is **playing a running match**, the claim is
  refused instead (`elsewhere`), until that match ends.
- A player who disconnects stays in the match as a sitting duck for 5 s,
  then is eliminated. A room whose players all left ends as a draw.

## Training

A room for one (the user, 2026-12-06: "um modo treino, pra testar as
coisas enquanto espera na fila"; "só com o player e um boneco de teste"):
the player and a **dummy** (`DummyID` −1, Teemo's icon by default, named
by the client) that strolls a loop around the pillars and aims at the
player. **The dummy fights when told to** (the user, 2026-12-07; the
panel "Boneco e ícones" on the stage, message `dummy` `{throws, special,
champion}`, echoed as `dummy` on `start`): with `throws` it taps a throw
at the player within 9 m every 2.5 s (`DummyThrowEvery`, `DummyReach`)
and pulls its boomerang back meanwhile; with `special` it uses its
champion's Q every 5 s (`DummySpecialEvery`). The trainee picks **the
dummy's champion** there and **their own** (`hello` with the new
champion mid-training applies it); either change re-sends `start`, so
the puppets are rebuilt with the new icons. **The map** is picked there
too (the user, 2026-12-07: "deixa escolher o mapa no modo treino"; `dummy`
with `map`, a name from `start.maps` — every map but the temple): the
training starts over on it. No clock, no stake, no prize; whoever dies — the dummy or
the player — is back at their spawn 2 s later (`RespawnTime`), holding.
Nobody can watch a training room and it is not listed in the lobby, but
it counts toward `ARENA_ROOMS`. The player may **queue from training**
(the lobby offers "Train while waiting"): when the queue fills, the
training room is stopped and the match is put to them (the ready check
below). `train` opens it, `leave` closes it **without leaving the queue**
(the user, 2026-12-07: "sair do treino não sai da fila"; the same goes
for closing a watch — only the lobby's own Leave leaves the queue); the
`start` and `end` messages carry `training: true`.

## The Wuju Temple

The open training hall (the user, 2026-12-07: "uma sala de treino
aberta, onde não tem boneco de treino e pode entrar até 10 jogadores,
morrer revive depois de N segundos, e qualquer pessoa pode dar spec";
"ela fica lá sempre"; "com nome engraçado chamativo"): **room 0**, made
with the hub and running for its whole life, on its own map **"Templo
Wuju"** (32 × 18: four columns, two of them smaller, an altar, no chasms, ten spawns
around the edges; warm stone and gold light). Up to **`OpenRoomSize`
(10) players**, no dummy, no clock, no stake, no prize, specials
unlimited as in training; the dead are back at a spawn after
**`OpenRespawnTime` (3 s)**. It does not count toward `ARENA_ROOMS`.

- `open` seats the client (`JoinOpen`): from the lobby, from a watch, or
  from a training (which is stopped); never from a match. It claims the
  seat like a queue does (one seat per player). The newcomer gets
  `start` with `open: true`; everyone in the room (players and watchers)
  gets **`seats` `{room, players}`** on every arrival and departure, and
  the lobby lists the temple first (`rooms[].open: true`) with who is
  in. `leave` walks out (the queue stays); a disconnect walks out at
  once, no grace. An eleventh player gets `arena_full`.
- Anyone may **watch** it (`watch` with `room: 0`), signed in or not.
- The queue works from inside: a match found pulls the player out of
  the temple into the ready check.
- The lobby card: "Sala aberta, sempre de pé — Templo Wuju", the
  disciples inside, **TREINAR NO TEMPLO WUJU** and **ASSISTIR**.

## Patch notes

From 2026-12-07 every change to the heroes ships as a patch note (the
user: "a partir de agora ajustes nos champs entram como patch notes, com
nerf ou buff ou lançamento de herói do beco"). The champions are called
**heroes of the alley** ("heróis do beco") in the UI. `web/src/arena/patches.ts`
holds each patch — version, day, and per note the hero (or `all`) and
the kind (`buff`, `nerf`, `new`, `change`) — and the arena locales hold
the words (`patches.<version>.notes.<i>`, pt-BR and en; a value change
reads "before → after"). The lobby's side has two tabs, Ranking and Patch
notes (`?aba=patch-notes`); the patch notes show one patch a page, the
newest first, with Newer and Older buttons and "1 of 3" between them
(`?patch=<version>`, none for the newest; the user, 2026-12-08). **A change to a hero
is not done until its note is in the next patch.**

## The game

- Arena: one map for now — a 16 × 10 m rectangle with four pillars, in
  the Summoner's Rift's palette, low-poly with pixel textures
  (`NearestFilter`). Fixed isometric camera; no camera movement.
- Everyone is the same: the champion picked in the lobby is the circular
  icon on the billboard (Data Dragon's square cut round) and the
  boomerang's colour. Same hitbox (radius 0.4 m), same speed (6 m/s), same
  boomerang (radius 0.3 m, 11.3 m/s — 14, then 9.8 after the user's 30% cut, then +15% for the players, all on 2026-12-07). The hitbox is the ring drawn on the
  floor (radius 0.5 m; the icon is 1 m wide, the same), so what looks hit
  is hit (the user, 2026-12-07: "melhorar o hitbox"). Specials come in
  milestone 3, power-ups in milestone 4.
- The lobby (design-manual → Arena, Lobby): the play card with the prize,
  the way in (free or Kleptomancy) as radio tiles, the join button, the
  queue's seats; the icon picker; training; rooms running; the controls
  as key → action rows.
- **The maps** (the user, 2026-12-07: "melhora o primeiro mapa, se der
  coloca 2, se inspira no universo do LoL e do Rakuzan"; `arena.Maps`,
  a pair gets one of `PairMaps` at random — the alley, the pit, the
  colosseum, the tidewater shrine, the tide cave — three or four one of
  `GroupMaps` — the docks, the forge, the oasis; the first for training
  unless the trainee picks another; five maps added 2026-12-07 from the
  user's references, "onde cair mata", drawn in the game's own pixel
  style):
  - **Patch 1.2** (the players, 2026-12-08: "ter pouca coisa, 3 a 5, ou
    mapa maior no caso de 5, diminuir um pouco os objetos e variar os
    tamanhos; se tiver onde cair, no máximo 2 a 3 locais"): every map
    holds three to five things (trash cans count), in pairs of one size
    and the next pair a size smaller, and at most three places to fall
    (one water or lava body counts once); the two with five got bigger.
  - **Beco do Kraken** — the alley behind the tavern, 22 × 13 m (20 × 12
    until patch 1.2): cobbles with a cross of planks, two crates at
    opposite corners of the cross and a long table by the top wall;
    spawns at the ends (±10) and at (±3.5, ±5.2). **Trash cans and banana peels**
    (`trash.go`; the user, 2026-12-07): `TrashCans` (2; 3 until patch 1.2) cans land at
    random spots off the lanes each match (`Map.Trash`); a hit on a can
    — a boomerang in flight (which bounces off), a slash, a punch, a spin
    — knocks a peel out of it (one every `CanEvery` 15 s per can, and
    only while that can's last peel is gone: at most one per can on the
    floor); a slash or a punch on a peel **flings** it 4 m;
    stepping on one **slips** — a 2.5 m slide in 0.25 s with none of a
    dash's cover (a blade or a hole still kills) — then **2 s at half
    speed**; a dash hops a peel; the peel is gone. State: `cans`,
    `peels`, `slipping`/`slow` on the player; events `can`, `fling`,
    `slip`.
  - **Poço do Vel'Koz** — 22 × 12 m of void-purple stone: two opposite
    corners are gone (3 × 3 m holes; four until patch 1.2), a 2.2 × 2.4 m
    chasm opens in the middle (a dash clears it), two shards to hide
    behind and two smaller ones; spawns at ±8 and ±4.6.
    **Void rifts** (`hazards.go`; the user, 2026-12-07: "tipo o E do
    Vel'Koz"): every `RiftEvery` (8 s) a purple circle marks a random
    spot on the floor, `RiftRadius` (three times a player's hitbox,
    1.5 m) wide; `RiftWarn` (3 s) later it **bursts**: whoever stands in
    it dies (cause `void`; a dash saves) and a purple flash shows (a
    `blast` with `void: true`, no fire). State `rifts` `{x, y, r, left}`.
  - **Cais de Sentina** — Bilgewater's docks, 36 × 20 m, twice the
    alley, **the map of every match of three or four** (the user,
    2026-12-07: "um mapa 2x maior para o x3 e x4, mais bonitinho, com
    ponte"): quay planks, a river 2.8 m wide across the middle in three
    stretches of water with **two plank bridges** (over the gaps at x
    3–6.5 each side, railed; drawn at ±6.5 and half on the water until
    2026-12-07, when a player on the deck's outer half fell)
    between them, two barrels by the quays, two lantern posts facing
    the bridges (a warm light each; the crates and two barrels went with
    patch 1.2); spawns at
    the four corners. `Map.Bridges` tells the clients where the planks
    are; the river is holes like the pit's. **Every bridge has hand
    rails** (`Map.Rails`, 2026-12-07: "tem corrimão, era pra não deixar
    cair da ponte"): thin walls along the deck's long edges that stop
    players (not boomerangs or bolts); the deck's ends stay open.
  - **Coliseu de Noxus** — 26 × 15 m of sand (24 × 14 until patch 1.2):
    two bronze-capped pillars at opposite corners, a small one in the
    middle, two rubble heaps — no spike pits since patch 1.2 (four, then
    two; the user, 2026-12-08: "remove os espinhos") — and
    **the crab's cages** in the left and right walls, taking turns (`Map.Cages`;
    the top wall at first; `crab.go`; the user,
    2026-12-07: "um bicho que sai da jaula da parede a cada 15 s", the
    Rift Scuttler with a C4 strapped on). Every `CrabEvery` (5 s; 15 at
    first) a
    crab crawls out and wanders the sand (never into a pit). **Any hit**
    — a boomerang in flight (which bounces off), a slash, a punch, a spin
    — **arms the C4** and throws the crab `CrabPush` (3 m) away; armed, it
    freezes and ticks `CrabFuse` (1 s; 2 at first), then **blows**: everyone within
    `CrabBlast` (1.8 m) dies as the hitter's kills (the hitter too, if
    near), and the ground burns like a rocket's. The state carries
    `crab` `{id, x, y, dir, armed, fuse}`; events `crab`, `crabhit`
    (`by`), `crabboom`. The client draws the cage (a barred box in the
    wall) and the crab (green shell, yellow claws, the C4's dial blinking
    faster as the fuse runs down).
  - **Forja do Ornn** — 42 × 24 m (28 × 16 until patch 1.2: "dobrar de
    tamanho", the user, 2026-12-08), for groups: four basalt islands on a
    **cross of lava**, a rock crossing on each arm, the anvil's platform
    where they meet, a brazier (fire and light) on each island, two big
    and two small; spawns
    at the corners. **Lava gates** (`hazards.go`; the user: "fica
    fechando as passagens aleatoriamente"): every `GateEvery` (6 s) one
    of the four crossings (`Map.Gates`) **glows** for `GateWarn` (1.5 s),
    then is **lava** for `GateClosed` (4 s) — whoever is on it falls as
    into any hole — and opens again. State `gates` `{x, y, w, h, phase,
    left}`; event `gate` when one closes.
  - **Águas de Sentina** — 39 × 24 m (26 × 16 until patch 1.2, doubled
    with the forge; the water kept its size, so the river is a ring round
    the platform and banks run all about: "pode colocar mais terra"),
    Bilgewater: a **river** fills the
    middle; a stone platform in it and a spectral green lantern at two
    corners; two plank bridges from the banks (`Map.Bridges`); two palms
    on the banks, where the spawns are. **The treasure** (`Map.Treasure`,
    `hazards.go`; the user, 2026-12-08: "no centro tem 5 Krakens"): where
    the well was, a pile of `TreasureKrakens` (5) for the first player to
    touch it, once a match; it is paid at the end with the rest (`arena_pot`,
    `bets.Entrant.Loot`), won or lost. Training and the temple show none.
    State `treasure` `{x, y, krakens}`; event `treasure`.
  - **Oásis de Shurima** — 28 × 18 m, for groups: sand, a dais in a
    **ring of water** crossed by a bridge on each side — the only water
    since patch 1.2 (four pools until then; the user, 2026-12-08: "fica
    só o do centro") — two sandstone obelisks, two statues by the walls.
    **The spiked ball** (`ball.go`; the user, 2026-12-08, after Rammus's
    Powerball: "a cada 20 s sai da terra com animação uma bola de espinho
    girando aleatoriamente; bater joga a bola para o outro lado; ela gira
    andando durante 10 s e se enterra"; then 15 s each, "a cada 15 s", and
    "girar tipo um pneu"): every `BallEvery` (15 s) a ball
    rises out of the sand at a random open spot at least 3 m from anyone
    (`BallRise`, 1 s, harmless), rolls `BallLife` (15 s) at `BallSpeed`
    (4 m/s), turning up to 60° every 2 s and back off walls, pillars and
    water, then sinks (`BallSink`, 0.8 s, harmless). Rolling, it kills on
    touch (a dash or a shield saves; cause `spikes`), the kill going to
    whoever hit it last. Any hit — a boomerang in flight (which bounces
    off), a slash, a punch, a spin — sends it rolling straight away from
    the hitter. State `ball` `{id, x, y, dir, phase, left}`; events `ball`,
    `ballhit`. The client draws a red shell with gold treads and spikes
rolling on its axle like a tyre, and sand kicked up behind it as it
rolls — all round it as it rises and sinks ("levantando areia enquanto
gira"); none under reduced motion.
  - **Gruta das Marés** — 32 × 22 m (24 × 16 until patch 1.2, "aumenta o
    mapa, mas só a terra", then a bigger pool, 16 × 9 m, for the bigger
    boat; the outlets run to the walls): grey rock round a **turquoise pool**, an outlet to the
    right wall and one to the bottom, a plank bridge over each, boulders
    on the ledges. **The boat** (`Map.Ferry`, `hazards.go`; the user,
    2026-12-08: "um bote relativamente rápido que dê para se movimentar
    bem, que passa de um lado pro outro"): a 6.5 × 4.5 m deck (2.5× the
    first, 2.6 × 1.8, the same day) crossing
    the pool between its left and right shores at `BoatSpeed` (3.5 m/s),
    waiting `BoatDock` (1 s) at each, each dock overlapping the shore by
    0.4 m. Whoever stands on the deck rides along and does not fall
    (moved with it before their own step); off its side, the water.
    Boomerangs fly over it. State `boat` `{x, y, w, h}`; the client draws
    a hull and deck and stands the puppets aboard on it.
  - **Deaths look like what killed** (the user, 2026-12-07: "quando cai
    ou bate em algo que mata, deixa mais vivo"; `scene.ts` `death`): the
    `kill` event carries a `cause` — `slash`, `spin`, `boomerang`,
    `fire`, `bolt`, `zone` — and a `fall` takes the map's ground. Each
    is a flash at the spot, a ripple (on water, lava, the void), a burst
    of pixel chips flung up that fall, settle and fade (blood-red for a
    blade or a boomerang, embers and smoke for fire, drops for water,
    sparks for lava, wisps for the void, purple for a bolt), and a stain
    that fades over seconds (blood, scorch). Under reduced motion only
    the flash, the ripple and the stain show. The maps breathe too: lava
    pulses, water glints blink.
  - **Holes** ("mapas que desse para cair em alguns cantos ou ser
    empurrado"): a player falls once most of the ring is over a hole — the
    centre and four points `FallInset` (0.25 m) round it, so touching the
    edge does not drop anyone and two holes that meet leave no dry seam
    (patch 1.2, the user, 2026-12-08: "caindo na água só de encostar um
    pixel"; the centre alone until then) (event
    `fall`); shoved there within 0.6 s of a punch, the puncher gets the
    kill; walked in, nobody's; a dash jumps a hole; boomerangs fly over.
    The clients draw holes as black pits with a faint purple rim.
- **The map's name** shows big in the middle as a match starts and fades
  out over 2.6 s (the user, 2026-12-08); under reduced motion it shows
  and goes without the fade. **Water looks like water** (the same day): a
  drifting pixel texture of waves, crests and foam in each map's blue.
- **The puppet** is a little figure in its player's colour — the seat's,
  not the hero's (the user, 2026-12-09: "deixa a cor do boneco
  irrelevante ao herói, aí cada um sabe qual a sua cor"; `seatColors`,
  ten colours in seat order; the ring, the boomerang and the scoreboard
  row wear it too, so two who pick the same hero never look alike) — a body
  and two feet — with the champion's icon as its head; the ring on the
  floor is the hitbox (the user, 2026-12-07: "não precisa ser o modelo
  dos champs"). **It walks** (the user, 2026-12-08): the feet swing along
  the way it moves, the lifted one rises, the body bobs, all in step with
  the ground covered, settling when it stops (off under reduced motion).
  On a bridge's planks or the boat's deck it stands on top of them.
- **Each hero of the alley's walk and dash** (`arena.Heroes`; the user,
  2026-12-08: "mostrar o movespeed e o tamanho do dash; no futuro vamos
  ajustar individualmente"): speed in m/s and the ground a dash covers
  in metres, read by the simulation per player and sent in the lobby
  (`heroes`), where the pick shows them under the special. All the same
  for now: 6 m/s and 3 m (the dash as it always went: 2.5× the speed for
  six ticks).
- Controls: WASD or arrows (8 directions), the mouse aims, **left click
  throws** — at once, at full speed, no charge (patch 1.2, the players,
  2026-12-08: "clicava, ia e voltava, sem precisar carregar") — and, with
  the hand empty, **recalls** (the user, 2026-12-06: "o botão de jogar é o
  mesmo que puxa"); the middle button recalls too. The recall is a click:
  the boomerang turns home at once at full speed and keeps coming. **Space
  (or Shift) dashes** (the user, 2026-12-07: "o dash no espaço"; **0.18 s**
  (shortened the same day, "tá muito longo"), 2.5× speed, invulnerable,
  **2 s cooldown** (1 s until the user doubled it, 2026-12-07), and
  **0.4 s after it no throw or slash goes** ("só pra ninguém dar dash e
  cortar rapidão") — halved the same day, "tá muito grande"; the HUD shows a
  bar emptying while it recharges and "Dash pronto" after, from
  `cooldown` on the player's state). **Right click (or F) is the slash** (the
  user, 2026-12-06: "deixa o corte ser um botão fixo", then "botão direito
  é o corte"): with the boomerang in hand it eliminates anyone within
  1.2 m, knocks projectiles within reach back, and **guards** while its
  arc shows (0.25 s): a slash landing on a guarding player is blocked
  (event `block`), a boomerang reaching one is deflected the way it came.
  A slash or a punch comes at most **once a second** (`SlashCooldown`;
  the user, 2026-12-07: "era para ter um intervalo, tipo 1 s" — 0.4 s was
  tried and felt wrong), and only 0.4 s after a dash (`DashSettle`).
  Two who cut at once both block. Empty-handed it is a **punch** ("um
  soquinho que joga pra longe"): anyone within 1 m is shoved 2.5 m away,
  alive; it guards nothing.
- Whether the boomerang is in hand is always visible (the user,
  2026-12-07): the puppet carries a small boomerang at the hip on the aim
  side only while holding, its floor ring dims otherwise; each score row
  has a marker (full in the player's colour in hand, dim while out), and
  the player's own HUD line says "Bumerangue fora — clique para puxar".
- **The flight** (patch 1.2, the first version's, back for the players
  on 2026-12-08): the boomerang flies out `BoomFlight` (2.2 s), then turns
  home on its own. On the way out walls and pillars reflect it and a
  bounce costs nothing; on the way home walls hold it in and an obstacle
  turns it aside: it slides along the side it met, toward the nearer end,
  for `Detour` (0.1 s) before aiming home again, so it rounds crates,
  pillars and cans (`slideOff`); a trip home still going after
  `HomeGhost` (3 s) flies over everything. Tried on 2026-12-07 and
  dropped: a charged throw (power 0.5–1 held for 0.6 s), bounces that
  cost energy until it fell, a held and then clicked pull that ramped up,
  and a boomerang that stopped against obstacles on its way home.
- In the air it hits anyone but its owner, out or back; the owner catches
  it on touch once it is coming back. One hit eliminates. A dashing
  player is not hit. **Two boomerangs that meet in the air both drop
  where they are** (the user, 2026-12-06), grey on the floor, hurting
  nobody, until the owner recalls or touches it.

## Architecture

- `internal/arena`: `sim.go` the deterministic 2D simulation (no network,
  `go test` covers bounces, slash, dash, catches, the clock, sudden death),
  `room.go` one goroutine per room with a 30 Hz ticker, `hub.go` rooms,
  queues, the lobby and the money (through `bets.Engine`), `protocol.go`
  the messages.
- WebSocket: `github.com/coder/websocket` — Go 1.26's standard library has
  no WebSocket (checked: `net/http` has none; `x/net/websocket` is frozen),
  and the RFC 6455 framing, masking, pings and close handshake are not
  worth hand-rolling. It is pure Go with no dependencies of its own.
- `GET /api/arena/ws`: the session cookie identifies the user; the
  `Origin` must be the site's. Messages are JSON, one object per frame.
- **The match's fast lane: WebRTC** (the user, 2026-12-07: "websocket na
  partida causa engasgos; dentro do game tem que ser outro protocolo").
  The WebSocket keeps the lobby, the queue, `start` and `end`, and the
  signalling; the match's `state` frames and `input` messages go over a
  WebRTC **data channel** `game` — unordered, no retransmits, so a lost
  packet never holds the next ones back as TCP does. Server:
  `github.com/pion/webrtc/v4` (`internal/api/arena_rtc.go`), every
  connection on **one UDP port** (`ARENA_UDP_PORT`, an ICE UDP mux; 0
  turns the lane off) announced as `ARENA_PUBLIC_IP` behind the cloud's
  NAT; no STUN or TURN of our own (the client asks Google's public STUN
  for its own candidate). Flow: after `hello` the client sends `rtc` with
  no SDP; the server opens the connection and the channel, gathers its
  candidates and answers `rtc {sdp}` (the offer); the client sets it,
  gathers for up to 1.5 s and sends `rtc {sdp}` (the answer); once the
  channel opens, `arena.Client.SetFast` routes state frames to it (a full
  channel drops the frame, the next is 33 ms away) and inputs arriving on
  it reach the hub like the socket's. Inputs carry `seq`: the room drops
  one older than the newest seen (`room.seqs`). Without the lane — no
  WebRTC in the browser, the UDP port blocked, the channel closed — every
  message flows over the WebSocket as before: the lane is an upgrade,
  never a requirement. The client (`web/src/arena/rtc.ts`) sends inputs
  on the channel while it is open and on the socket otherwise.

  Client → server:
  | `type` | fields |
  |---|---|
  | `hello` | `{champion}` — the icon chosen |
  | `queue` | `{size, klepto, rengar}` — join the queue of that size (2, 3, 4) or, with `size` −1, the first that fills; with Kleptomancy and/or Rengar's passive or free (the stakes are taken when the match starts) |
  | `leave` | leave the queue, stop watching, close the training room, or say no to a match found |
  | `accept` | yes to the match found |
  | `train` | open a training room (Training above) |
  | `dummy` | `{dummy: {throws, special, champion}}` — what the training dummy does (Training above) |
  | `open` | into the Wuju Temple (above) |
  | `watch` | `{room}` — spectate |
  | `input` | `{seq, move: [x, y], aim: [x, y], throw, recall, dash, slash, special}` — held keys as -1/0/1, buttons as presses, `recall` held while the button is down, sent at most 30×/s; over the data channel when open |
  | `rtc` | `{}` asks for the fast lane; `{sdp}` is the client's answer (above) |

  Server → client:
  | `type` | fields |
  |---|---|
  | `found` | `{size, players, accepted, seconds}` — a match found, waiting for the accepts (also as `found` on the lobby while it waits) |
  | `seats` | `{room, players}` — who sits in the temple now |
  | `lobby` | `{rooms: [{id, map, players: [{id, nickname, champion, klepto, rengar}], left, phase}], queues: [{size, waiting: [...]}] (2, 3, 4 and −1), me, queued, money: {prize, kleptoStake, kleptoPrize, rengarStake, rengarKill}, ranking: [{playerId, nickname, matches, wins, losses, kills, won, lost}], balance, heroes: {<champion>: {speed, dash}}}` |
  | `start` | `{room, players, watching, training, map, width, height, pillars, holes}` — the match the client is in (or watches) |
  | `state` | one per tick: `{t, left, phase, players: [{id, x, y, dir, alive, holding, dashing, slash, kills, cooldown, rush}], boomerangs: [{owner, x, y, returning, stopped}], boat?: {x, y, w, h}, treasure?: {x, y, krakens}, ball?: {id, x, y, dir, phase, left}}` |
  | `event` | `{kind: kill|throw|catch|slash|end, ...}` |
  | `end` | `{room, winner, won, draw}` |
  | `error` | `{code}` — `arena_full`, `broke`, `not_participant`, `in_match`, `invalid_queue`, `room_not_found` |

- The client renders at 60 FPS interpolating between the last two states
  (one tick behind); its own player is predicted for movement only.
- The database is touched twice per match: the stakes when it starts and
  the prize when it ends (one transaction each, `bets.Engine.Charge` and
  `Settle`). Everything else is memory.

## Milestones

1. Rooms (≤10), queues of 2, the prize and Kleptomancy, the 30 Hz loop with movement,
   throw/recall, slash, dash, circular collisions and the clock; the page
   with lobby, fixed-camera arena, icons, input and spectating.
2. DONE 2026-12-07: **queues of 2, 3 and 4, and "the first that fills"**
   (`arena.AnyQueue`, −1: the waiter joins whichever sized queue
   completes first, the smallest checked first, their own waiters before
   the "any" ones, oldest first; `Hub.fillLocked`); the lobby picks the
   size with a segmented control. The ready check's clock restarts from
   the seconds of each `found` it gets (2026-12-08: counted from the first,
   it showed 0 while the server still waited). A **ranking of the players** in the
   lobby (`bets.ArenaRanking`, from `arena_matches` — migration 0028 adds
   `kills`, a JSON of per-player kills — and the ledger's `arena_pot` /
   `arena_entry` rows): matches, wins, losses (draws count as neither),
   kills, Krakens won and lost; ordered by wins, kills, net, nickname;
   refreshed after every match; five rows show, the rest scroll inside
   (the players, 2026-12-08). A player with no nickname shows by the
   Discord name of the account that claimed them, on the ranking and over
   the puppet (the user, 2026-12-09: "se não tiver vulgo, usa o nome do
   Discord"). A tavern guest merged into a league player
   (`accounts.absorbGuest`) takes their arena matches along — roster,
   kills and wins; an id no player has any more leaves the board. The lobby also shows **the viewer's
   Krakens** (`balance`, read on connect and after each match played).
3. DONE 2026-12-07: **the six champions' specials** (`specials.go`; Q;
   **two uses per match, 5 s between them** — in training the uses never
   run out, only the 5 s wait holds; the training dummy has none). The original list was lost with the context; this one was
   proposed and the user corrected Garen's (2026-12-07):
   - **Garen — Spin:** 2 s spinning at 80% speed, no throw, slash or
     dash meanwhile; whoever touches the blade (1.2 m) dies unless dashing or
     guarding — a **shielded** one (Sivir's, Kai'Sa's) is thrown 2 m
     clear instead (`SpinToss`); every boomerang within reach is
     deflected; a **skill** on him — a slash, a bolt, a rocket, a shroom,
     their fire — is **tanked but ends the spin** at once (patch 1.1, the
     user, 2026-12-07: "ele tanka skill mas cancela o giro na hora que toma
     a skill"; `tank`), and that skill's fire or bolt then passes him by.
     A map's hazards (the crab, a rift, lava, a hole) still kill. Until
     then specials killed him and a slash threw the slasher back.
   - **Vel'Koz — Plasma Fission** (his Q, the user: "sai reto e depois
     no final do trajeto faz um T"): a bolt (radius 0.35) straight along
     the aim at 9.8 m/s for 14 m, then two bolts at right angles, 10 m each (patch 1.2, the user, 2026-12-08: 30% slower, longer; 14 m/s, 11 m and 8 m until then)
     (8 m and 6 m until the user's buff of 2026-12-07);
     a wall or a pillar ends a bolt; whoever a bolt touches dies (a dash
     saves). **Q again while the bolt flies splits it there**, spending
     nothing (the user: "reapertado explode para os lados mais cedo").
   - **Sivir — Shield** (the user, 2026-12-07, replacing a ricochet-only
     special): 2 s in which no blow lands (`block` events; 3 s until the
     user's nerf of 2026-12-07); while it
     lasts, each throw's boomerang is **bigger** (radius × 1.6, hits and
     catches alike) (until patch 1.2 its bounces alone cost no energy;
     now no bounce does).
   - **Teemo — Shroom:** a trap where she stands, live after 0.5 s for
     20 s (the user, 2026-12-07); an enemy within 0.7 m sets it off and
     dies (the owner's kill). **Teemo herself springs it too** once she
     has stepped off it (the user, 2026-12-07: "se o Teemo passar no
     próprio cogumelo ele também morre"): no kill for anyone.
     Nothing disarms it, and **the other players do not see it** (the
     user) past its first second: the state carries every shroom with a
     `fresh` flag for `ShroomShow` (1 s) after planting, the client draws
     the viewer's own and the fresh ones while they play; watchers see
     them all. Drawn as a
     mushroom: pale stem, red cap, white spots. **Her passive** (the
     user, 2026-12-07): standing still for 1 s hides her from the others
     like Kai'Sa's stealth (faded to herself); a step, a dash, a shove or
     any button shows her. No shield with it. Out of hiding he runs
     `TeemoRush` (+4 m/s) faster for `TeemoRushTime` (1 s; patch 1.2, the
     user, 2026-12-08). **Three uses** of the
     shroom a match (`TeemoUses`), the others keep two.
   - **Jinx — Rocket:** flies straight at 16.8 m/s (12 until patch 1.2,
     +40%: the user, 2026-12-08) for up to 2.5 s; a wall,
     a pillar or an enemy within 0.8 m sets it off: everyone but Jinx
     within 1.5 m dies (a dash saves). The explosion is drawn (`blasts`
     on the state: a 0.3 s flash, a ball of fire swelling and fading)
     and then **the ground burns for 1 s** (the user: "fica pegando
     fogo essa área"; 0.45 s and 1.5 s until 2026-12-07, when the fire
     outlived the shields it had bounced off): flames on a scorch mark, and whoever steps in
     (80% of the blast's radius; not dashing) dies as her kill — **Jinx
     included** (the user, 2026-12-07: "se a Jinx passar no próprio fogo
     ela também morre"; nobody's kill). A shroom going off blasts and
     burns the same way, Teemo's kill, Teemo's own death if she walks in.
   - **Kai'Sa — Stealth** (the user, 2026-12-07: "fica invisível e ganha
     proteção contra dano", then "1,5 s, 3 s tá muito"): 1.5 s unseen by
     the other players (the
     state still carries her; the client hides her from the others and
     draws her at 35% to herself — a watcher sees everyone) and
     shielded. No dash reset. Walking is all she may do unseen:
     throwing, dashing, slashing or recalling ends the stealth (the user:
     "carregar boomerang ou dar dash cancela a invisibilidade, cortar
     também, em si ela só pode andar"); the shield runs its 1.5 s
     regardless. Unseen she runs `StealthRush` (+2 m/s) faster (patch
     1.2, the user, 2026-12-08: "quando ulta ganha +2 m/s"). **A blow from
     stealth winds up** (patch 1.2: "primeiro aparece e só depois de 0,7 s
     ela bate ou solta as coisas"): a slash, a punch or a throw shows her
     at once and goes `StealthWindup` (0.7 s) later, aimed where she aims
     then; no other blow meanwhile; a dash or a recall stays instant. The
     state's `windup` makes her ring flash; event `windup`.
   - **A burst of speed shows** (the user, 2026-12-08: "um ventinho nos
     pés"): while a hero runs faster than their speed (Teemo's burst,
     Kai'Sa unseen) the state carries `rush` and the client draws pale
     wind streaks trailing from the feet; whoever cannot see the hero
     cannot see the wind.
   Also from this round: **two slashes that meet throw both back 1.2 m**
   ("igual quando é os 2 cortando"). Events: `special`, `bolt`,
   `shroom`, `boom`; the state carries `specials`, `specialCd`, `spin`,
   `shield`, `stealth` per player, `big` on a boomerang, and the
   `shrooms`, `rockets` and `bolts` lists. A shield stops every
   elimination but a fall or the zone.
4. Power-ups: dropped (the user, 2026-12-07: "não vamos ter o marco 4").

Repo rules apply: standard library first (the one dependency is argued
above), i18n pt-BR/en, the design manual, append-only migrations, no e2e
for the tavern (the rules get Go tests).
