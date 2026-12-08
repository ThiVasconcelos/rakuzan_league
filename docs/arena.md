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
  on the right that charges while held and throws on release (pulls when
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
Wuju"** (32 × 18: two rows of columns, an altar, no chasms, ten spawns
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
notes (`?aba=patch-notes`); the patch notes show the latest patch open and
the older ones folded. **A change to a hero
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
  - **Beco do Kraken** — the alley behind the tavern, 20 × 12 m: cobbles
    with a cross of planks, four crates at the corners of the cross and
    two long tables across the lanes; spawns at the ends (±9) and
    beside the tables (±3.5, ±4.8). **Trash cans and banana peels**
    (`trash.go`; the user, 2026-12-07): `TrashCans` (3) cans land at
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
  - **Poço do Vel'Koz** — 22 × 12 m of void-purple stone: the four
    corners are gone (3 × 3 m holes), a 2.2 × 2.4 m chasm opens in the
    middle (a dash clears it), two shards to hide behind; spawns at ±8 and ±4.6.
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
    between them, four barrels by the quays, two crates along the walls,
    two lantern posts facing the bridges (a warm light each); spawns at
    the four corners. `Map.Bridges` tells the clients where the planks
    are; the river is holes like the pit's. **Every bridge has hand
    rails** (`Map.Rails`, 2026-12-07: "tem corrimão, era pra não deixar
    cair da ponte"): thin walls along the deck's long edges that stop
    players (not boomerangs or bolts); the deck's ends stay open.
  - **Coliseu de Noxus** — 24 × 14 m of sand: bronze-capped pillars at
    the corners and the cross's ends, two bowed rubble walls facing the
    middle, two rubble heaps, **four spike pits** around the centre, and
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
  - **Forja do Ornn** — 28 × 16 m, for groups: four basalt islands on a
    **cross of lava**, a rock crossing on each arm, the anvil's platform
    where they meet, a brazier (fire and light) on each island; spawns
    at the corners. **Lava gates** (`hazards.go`; the user: "fica
    fechando as passagens aleatoriamente"): every `GateEvery` (6 s) one
    of the four crossings (`Map.Gates`) **glows** for `GateWarn` (1.5 s),
    then is **lava** for `GateClosed` (4 s) — whoever is on it falls as
    into any hole — and opens again. State `gates` `{x, y, w, h, phase,
    left}`; event `gate` when one closes.
  - **Águas de Sentina** — 26 × 16 m, Bilgewater: a **river** fills the
    middle; a stone platform in it with a **well** at its heart and a
    spectral green lantern at each corner; two plank bridges from the
    banks (`Map.Bridges`); palms on the banks, where the spawns are.
  - **Oásis de Shurima** — 28 × 18 m, for groups: sand, a dais in a
    **ring of water** crossed by a bridge on each side, **four pools**,
    four sandstone obelisks, two statues by the walls.
  - **Gruta das Marés** — 24 × 16 m: grey rock round a **turquoise
    pool**, an outlet to the right wall and one to the bottom, a plank
    bridge over each, boulders on the ledges, a boat in the pool.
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
    empurrado"): a player whose centre crosses a hole falls (event
    `fall`); shoved there within 0.6 s of a punch, the puncher gets the
    kill; walked in, nobody's; a dash jumps a hole; boomerangs fly over.
    The clients draw holes as black pits with a faint purple rim.
- **The puppet** is a little figure in the champion's colour — a body
  and two feet — with the champion's icon as its head; the ring on the
  floor is the hitbox (the user, 2026-12-07: "não precisa ser o modelo
  dos champs").
- Controls: WASD or arrows (8 directions), the mouse aims, left click
  throws — and, with the hand empty, **recalls** (the user, 2026-12-06:
  "o botão de jogar é o mesmo que puxa"); the middle button recalls
  too — and **the recall is a click** (the players, 2026-12-07: "segurar
  para voltar tá ruim, só clicar"; a hold until then, which stopped the
  boomerang where it was when let go; walking or not): the pull starts
  at 30% speed and reaches full speed in 0.35 s, and the boomerang keeps
  coming until it is back in hand; stopped against something on the way,
  another click calls it again; **on its way home it stops against a
  wall, a pillar or a trash can** and lies there until called again or
  picked up (the user, 2026-12-07: "na volta é para travar nas paredes";
  bounced, it steered back into the obstacle every tick and juddered); the boomerang flies at up to 11.3 m/s
  (+15% the same day); **Space (or Shift) dashes** (the user,
  2026-12-07: "o dash no espaço"; **0.18 s** (shortened the same day,
  "tá muito longo"), 2.5× speed, invulnerable, **2 s cooldown** (1 s until the user doubled it, 2026-12-07), and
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
- **The throw charges** (the user, 2026-12-07, after Boomerang Fu: "dá
  pra carregar o boomerang e soltar mais fraco ou mais forte"): the left
  button held with the boomerang in hand charges for up to 0.6 s (the
  ring swells, the boomerang in hand rises and spins); released, it
  throws at a power from 0.5 (a tap) to 1 (full). The power is the
  boomerang's **energy**: speed 5.65–11.3 m/s with it, and it flies out
  2.2 s × power before turning home on its own. A dash or a slash while
  charging cancels it ("para cancelar é com dash ou com corte"): the
  dash or slash happens, the release throws nothing.
- **Bounces cost energy, not a fixed count**: every wall or pillar
  reflects the angle and takes 0.3 energy; below 0.25 the boomerang
  **falls** where it is (event `drop`), grey on the floor, hurting nobody
  — a thing to collect. So a tap falls on its first bounce, a full charge
  takes two (three in a corridor would need more energy than it has) and
  comes home. The recall lifts a fallen boomerang with full energy; the
  owner's touch also picks it up.
- In the air it hits anyone but its owner, out or back; the owner catches
  it on touch once it is coming back. One hit eliminates. A dashing
  player is not hit. **Two boomerangs that meet in the air both drop
  where they are** (the user, 2026-12-06), like one out of energy.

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
  | `input` | `{seq, move: [x, y], aim: [x, y], throw, charge, recall, dash, slash, special}` — held keys as -1/0/1, buttons as presses, `charge` the throw button held, sent at most 30×/s; over the data channel when open |
  | `rtc` | `{}` asks for the fast lane; `{sdp}` is the client's answer (above) |

  Server → client:
  | `type` | fields |
  |---|---|
  | `found` | `{size, players, accepted, seconds}` — a match found, waiting for the accepts (also as `found` on the lobby while it waits) |
  | `seats` | `{room, players}` — who sits in the temple now |
  | `lobby` | `{rooms: [{id, map, players: [{id, nickname, champion, klepto, rengar}], left, phase}], queues: [{size, waiting: [...]}] (2, 3, 4 and −1), me, queued, money: {prize, kleptoStake, kleptoPrize, rengarStake, rengarKill}, ranking: [{playerId, nickname, matches, wins, losses, kills, won, lost}], balance}` |
  | `start` | `{room, players, watching, training, map, width, height, pillars, holes}` — the match the client is in (or watches) |
  | `state` | one per tick: `{t, left, phase, players: [{id, x, y, dir, alive, holding, dashing, slash, kills, charge, cooldown}], boomerangs: [{owner, x, y, returning, stopped}]}` |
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
   size with a segmented control. A **ranking of the players** in the
   lobby (`bets.ArenaRanking`, from `arena_matches` — migration 0028 adds
   `kills`, a JSON of per-player kills — and the ledger's `arena_pot` /
   `arena_entry` rows): matches, wins, losses (draws count as neither),
   kills, Krakens won and lost; ordered by wins, kills, net, nickname;
   refreshed after every match. The lobby also shows **the viewer's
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
     the aim at 14 m/s for 11 m, then two bolts at right angles, 8 m each
     (8 m and 6 m until the user's buff of 2026-12-07);
     a wall or a pillar ends a bolt; whoever a bolt touches dies (a dash
     saves). **Q again while the bolt flies splits it there**, spending
     nothing (the user: "reapertado explode para os lados mais cedo").
   - **Sivir — Shield** (the user, 2026-12-07, replacing a ricochet-only
     special): 2 s in which no blow lands (`block` events; 3 s until the
     user's nerf of 2026-12-07); while it
     lasts, each throw's boomerang is **bigger** (radius × 1.6, hits and
     catches alike) and loses no energy on its bounces out.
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
     any button shows her. No shield with it. **Three uses** of the
     shroom a match (`TeemoUses`), the others keep two.
   - **Jinx — Rocket:** flies straight at 12 m/s for up to 2.5 s; a wall,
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
     shielded. No dash reset. Walking is all she may do unseen: charging
     or throwing, dashing, slashing or pulling ends the stealth (the user:
     "carregar boomerang ou dar dash cancela a invisibilidade, cortar
     também, em si ela só pode andar"); the shield runs its 1.5 s
     regardless.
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
