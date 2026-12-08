// Package arena is Gnar Fu (docs/arena.md): a small multiplayer arena in
// the tavern where every player has one boomerang and one hit eliminates.
// This file is the simulation alone — deterministic, no clock, no
// network — so the rules are plain Go tests.
package arena

import (
	"math"
)

// The maps (docs/arena.md, The maps): rectangles centred on the origin
// with pillars, and holes to fall into on some. Metres. Width and Height
// are the first map's, the training ground's.
const (
	Width  = 22.0 // 20 × 12 until patch 1.2: five things on it, a bigger floor
	Height = 13.0
	Tick   = 1.0 / 30 // seconds per step

	PlayerRadius = 0.5 // the ring on the floor is the hitbox (the user, 2026-12-07: "melhorar o hitbox")
	PlayerSpeed  = 6.0 // m/s

	BoomRadius = 0.3
	BoomSpeed  = 11.3 // m/s; 14, then 9.8 ("reduz 30%"), then +15% (the players, 2026-12-07)
	BoomFlight = 2.2  // seconds out before it turns back on its own

	// The throw is a click and the boomerang comes back on its own, as in
	// the first version (patch 1.2, the players, 2026-12-08: "clicava, ia e
	// voltava, sem precisar carregar"; a charge, bounces that cost energy
	// and a pulled recall were tried on 2026-12-07). On its way home it
	// slides along what it meets (slideOff) and keeps that course for
	// Detour before aiming at the owner again; HomeGhost into a trip home
	// that still has not arrived, it flies over everything.
	Detour    = 0.1
	HomeGhost = 3.0

	DashTime     = 0.18 // seconds, invulnerable (the user, 2026-12-07: "tá muito longo")
	DashSettle   = 0.4  // seconds after a dash before a throw or a slash ("só pra ninguém dar dash e cortar rapidão")
	DashSpeed    = 2.5  // × PlayerSpeed
	DashCooldown = 2.0  // 2 s once more (the user, 2026-12-07: "dobra o cd do dash"; 1 s before, halved earlier that day)

	SlashRadius   = 1.2
	SlashTime     = 0.25 // the arc shows, and the guard holds, this long
	SlashCooldown = 1.0  // seconds between two right-button hits, slash or punch (the user, 2026-12-07: "1 s mesmo", after a 0.4 s try)

	PunchRadius = 1.0 // without the boomerang: a shove, no kill
	PunchPush   = 2.5 // metres the shoved one slides
	PunchTime   = 0.2 // seconds the slide takes

	MatchTime  = 60.0
	SuddenTime = 15.0 // sudden death: the walls close in to half
	SuddenMin  = 0.5  // of the arena, at the end of sudden death
)

// Pillar is an axis-aligned block; a hole is the same rectangle with no
// floor.
type Pillar struct{ X, Y, W, H float64 }

// Map is one arena (docs/arena.md, The maps).
type Map struct {
	Name    string   `json:"name"`
	Width   float64  `json:"width"`
	Height  float64  `json:"height"`
	Pillars []Pillar `json:"pillars"`
	// Holes: a player whose centre crosses one falls (a dash jumps it);
	// boomerangs fly over.
	Holes []Pillar `json:"holes"`
	// Spawns for up to four players: the ends, then the sides, facing the
	// centre; the first two see each other.
	Spawns [][2]float64 `json:"-"`
	// Cages, on the walls, are where the colosseum's crab comes out, in turn (crab.go).
	Cages [][2]float64 `json:"cages,omitempty"`
	// Trash is how many cans the map scatters at the start (trash.go).
	Trash int `json:"-"`
	// Rifts: the map gets void rifts; Gates: the crossings that flood with
	// lava (hazards.go).
	Rifts bool     `json:"-"`
	Gates []Pillar `json:"-"`
	// Ferry: the tide cave's boat and its two docks (hazards.go).
	Ferry *Ferry `json:"-"`
	// Treasure: where a pile of Krakens waits for the first to reach it
	// (hazards.go).
	Treasure *[2]float64 `json:"-"`
	// Ball: Shurima's spiked ball rolls here (ball.go).
	Ball bool `json:"-"`
}

// Maps (the user, 2026-12-07: "melhora o primeiro mapa, se der coloca 2,
// se inspira no universo do LoL e do Rakuzan"). The first is the training
// ground too. Patch 1.2 (the players, 2026-12-08): three to five things
// on a map — five on a bigger one — a little smaller, in two or three
// sizes, and at most three places to fall.
var Maps = []Map{
	{
		// The alley behind the tavern: two crates at opposite corners of
		// the cross, a long table by the top wall, two trash cans.
		Name: "Beco do Kraken", Width: Width, Height: Height,
		Pillars: []Pillar{
			{-5, 2.6, 1.1, 1.1}, {5, -2.6, 1.1, 1.1}, // crates
			{0, 4.6, 2.2, 0.7}, // the table
		},
		Spawns: [][2]float64{{-10, 0}, {10, 0}, {-3.5, -5.2}, {3.5, 5.2}},
		Trash:  TrashCans, // the cans and their banana peels (trash.go)
	},
	{
		// Vel'Koz's pit: the corners are gone, a chasm opens in the middle,
		// two shards to hide behind. A punch sends people over the edge.
		Name: "Poço do Vel'Koz", Width: 22, Height: 12,
		Pillars: []Pillar{{-4.5, 0, 1, 1}, {4.5, 0, 1, 1}, {-4.5, 3.5, 0.6, 0.6}, {4.5, -3.5, 0.6, 0.6}},
		Rifts:   true, // void rifts (hazards.go)
		Holes: []Pillar{
			{-9.5, 4.5, 3, 3}, {9.5, -4.5, 3, 3}, // two corners gone (four until patch 1.2)
			{0, 0, 2.2, 2.4}, // a dash (2.7 m) clears it from the edge
		},
		Spawns: [][2]float64{{-8, 0}, {8, 0}, {0, -4.6}, {0, 4.6}},
	},
	{
		// Bilgewater's docks, twice the alley, for the queues of three and
		// four (the user, 2026-12-07: "um mapa 2x maior para o x3 e x4,
		// mais bonitinho, com ponte"): a river runs across the middle, two
		// plank bridges cross it, barrels and crates line the quays, a
		// lantern post at each corner. Spawns at the four corners.
		Name: "Cais de Sentina", Width: 36, Height: 20,
		Pillars: []Pillar{
			{-13, 6, 1.2, 1.2}, {13, -6, 1.2, 1.2}, // barrels by the quays
			{0, 5.5, 0.7, 0.7}, {0, -5.5, 0.7, 0.7}, // lantern posts facing the bridges
		},
		// The river: three stretches of water, the bridges between them.
		Holes:  []Pillar{{-12.25, 0, 11.5, 2.8}, {0, 0, 6, 2.8}, {12.25, 0, 11.5, 2.8}},
		Spawns: [][2]float64{{-15, -7.5}, {15, 7.5}, {-15, 7.5}, {15, -7.5}},
	},
	{
		// The Wuju Temple (the user, 2026-12-07: "uma sala de treino
		// aberta, sem boneco, até 10 jogadores, morrer revive, qualquer um
		// pode dar spec; ela fica lá sempre"): a wide hall, two rows of
		// columns, an altar in the middle, no chasms; ten spawns around the
		// edges, so a tenth player still has their own corner.
		Name: "Templo Wuju", Width: 32, Height: 18,
		Pillars: []Pillar{
			{-8, 3.5, 1, 1}, {8, -3.5, 1, 1}, {8, 3.5, 0.7, 0.7}, {-8, -3.5, 0.7, 0.7}, // the columns
			{0, 0, 2, 1.2}, // the altar
		},
		Spawns: [][2]float64{{-14, 0}, {14, 0}, {-14, 7}, {14, -7}, {-14, -7}, {14, 7}, {0, 7.5}, {0, -7.5}, {-7, -7.5}, {7, 7.5}},
	},
	{
		// Noxus's colosseum (the user, 2026-12-07: "faça outros mapas, onde
		// cair mata", after a gladiator arena): sand, four bronze pillars at
		// the corners and four at the ends of the cross, two bowed rubble
		// walls facing the middle, two rubble heaps, and four spike pits
		// (holes) around the centre.
		Name: "Coliseu de Noxus", Width: 26, Height: 15, // 24 × 14 until patch 1.2
		Pillars: []Pillar{
			{-9, 5, 1.1, 1.1}, {9, -5, 1.1, 1.1}, // bronze pillars
			{0, 3.2, 1.8, 0.8}, {0, -3.2, 1.8, 0.8}, // rubble heaps
			{0, 0, 0.7, 0.7}, // a small pillar in the middle
		},
		Spawns: [][2]float64{{-11.5, 0}, {11.5, 0}, {-11.5, 5.5}, {11.5, -5.5}},
		Cages:  [][2]float64{{-13, 0}, {13, 0}}, // the crab's cages in the side walls, in turn (crab.go)
	},
	{
		// Ornn's forge (the same day, after a lava arena): four basalt
		// islands on a cross of lava, a rock crossing on each arm and the
		// anvil's platform where the arms meet; a brazier on each island.
		// Twice the floor since patch 1.2 (the user, 2026-12-08: "dobrar de
		// tamanho"; 28 × 16 until then): everything 1.5× apart, the lava
		// arms as narrow as before.
		Name: "Forja do Ornn", Width: 42, Height: 24,
		Pillars: []Pillar{
			{-10.5, 6.75, 1.1, 1.1}, {10.5, -6.75, 1.1, 1.1}, {10.5, 6.75, 0.8, 0.8}, {-10.5, -6.75, 0.8, 0.8}, // braziers
			{0, 0, 1.2, 0.8}, // the anvil
		},
		Holes: []Pillar{
			{-17.25, 0, 7.5, 2.4}, {-5.625, 0, 6.75, 2.4}, {5.625, 0, 6.75, 2.4}, {17.25, 0, 7.5, 2.4}, // the lava across
			{0, -10.125, 2.4, 3.75}, {0, -3.375, 2.4, 2.25}, {0, 3.375, 2.4, 2.25}, {0, 10.125, 2.4, 3.75}, // and along
		},
		Spawns: [][2]float64{{-18, -8.25}, {18, 8.25}, {-18, 8.25}, {18, -8.25}},
		// The four rock crossings between the islands flood in turn (hazards.go).
		Gates: []Pillar{{-11.25, 0, 4.5, 2.4}, {11.25, 0, 4.5, 2.4}, {0, -6.375, 2.4, 3.75}, {0, 6.375, 2.4, 3.75}},
	},
	{
		// Bilgewater's tidewater shrine (the user, 2026-12-07: "a da água,
		// coloca na temática de Águas de Sentina"): a river across the
		// arena, a stone platform in it with a well at its heart and a
		// spectral lantern at each corner, two plank bridges from the
		// banks, palms on the banks. The water is holes, as at the docks.
		// Twice the floor since patch 1.2 (the user, 2026-12-08: "dobrar de
		// tamanho", "pode colocar mais terra"; 26 × 16 until then): the
		// water as it was, so the river that ran wall to wall is now a ring
		// round the platform with banks all about.
		Name: "Águas de Sentina", Width: 39, Height: 24,
		Pillars: []Pillar{
			{-3.8, 3.4, 0.8, 0.8}, {3.8, -3.4, 0.8, 0.8}, // lanterns
			{-17.7, 9.75, 1, 1}, {17.7, -9.75, 1, 1}, // palms
		},
		Holes: []Pillar{
			{-7.5, 4.6, 4, 6.8}, {-7.5, -4.6, 4, 6.8}, {7.5, 4.6, 4, 6.8}, {7.5, -4.6, 4, 6.8}, // the river beside the platform
			{0, 6.5, 11, 3}, {0, -6.5, 11, 3}, // and above and below it
		},
		// Where the well was, 5 Krakens for the first to get there (the
		// user, 2026-12-08: "no centro tem 5 krakens").
		Treasure: &[2]float64{0, 0},
		Spawns:   [][2]float64{{-16.5, 0}, {16.5, 0}, {-16.5, -6}, {16.5, 6}},
	},
	{
		// Shurima's oasis (after an arena with a moat): sand, a round dais
		// in a ring of water crossed by a bridge on each side, two
		// sandstone obelisks, two statues by the walls; the four pools went
		// with patch 1.2 (the user, 2026-12-08: "fica só o do centro").
		Name: "Oásis de Shurima", Width: 28, Height: 18,
		Ball: true, // the spiked ball (ball.go)
		Pillars: []Pillar{
			{-6.2, 5.2, 0.9, 0.9}, {6.2, -5.2, 0.9, 0.9}, // obelisks
			{0, 8, 1.4, 0.7}, {0, -8, 1.4, 0.7}, // statues
		},
		Holes: []Pillar{
			{0, 4, 9.2, 1.6}, {0, -4, 9.2, 1.6}, // the moat, above and below the dais
			{-4.6, 2, 1.6, 2.4}, {-4.6, -2, 1.6, 2.4}, {4.6, 2, 1.6, 2.4}, {4.6, -2, 1.6, 2.4}, // and beside it, the bridges between
		},
		Spawns: [][2]float64{{-12, 0}, {12, 0}, {-12, 6.5}, {12, -6.5}},
	},
	{
		// The tide cave (the fifth new map of 2026-12-07, after a sea cave):
		// grey rock round a turquoise pool, one outlet running to the right
		// wall and one to the bottom, a plank bridge over each, boulders on
		// the ledges. Patch 1.2 (the user, 2026-12-08: "aumenta o mapa, mas
		// só a terra, e coloca um bote relativamente rápido que passa de um
		// lado pro outro"): 32 × 22 (24 × 16 before), the pool as it was,
		// the outlets longer to reach the walls, and a boat across the pool.
		Name: "Gruta das Marés", Width: 32, Height: 22,
		Pillars: []Pillar{
			{-12, 7, 1, 1}, {-11, -7, 1.2, 0.9}, {10, -7, 0.8, 0.8}, {0, 8.5, 1.4, 0.7}, // boulders
		},
		Holes: []Pillar{
			{-1, 0.5, 16, 9},                         // the pool (10 × 6 with a bay until the boat grew, 2026-12-08)
			{7.75, 2.5, 1.5, 1.6}, {13, 2.5, 6, 1.6}, // the outlet to the right, a bridge between
			{2.8, -4.75, 1.6, 1.5}, {2.8, -8.75, 1.6, 4.5}, // the outlet to the bottom, a bridge between
		},
		Spawns: [][2]float64{{-13, 0}, {13, -3}, {-13, -8}, {13, 7}},
		// The boat docks at the pool's left and right shores, overlapping
		// each by 0.4 m so a player steps on and off; 2.5× its first deck
		// (2.6 × 1.8; the user, 2026-12-08: "aumenta o barco em 2,5").
		Ferry: &Ferry{A: [2]float64{-6.15, 0.5}, B: [2]float64{4.15, 0.5}, W: 6.5, H: 4.5},
	},
}

// MapNamed is the map of that name, or nil.
func MapNamed(name string) *Map {
	for i := range Maps {
		if Maps[i].Name == name {
			return &Maps[i]
		}
	}
	return nil
}

// The map indexes the picker draws from (hub.go): pairs, and three or four.
var (
	PairMaps  = []int{0, 1, 4, 6, 8} // the alley, the pit, the colosseum, the tidewater shrine, the tide cave
	GroupMaps = []int{2, 5, 7}       // the docks, the forge, the oasis
)

// OpenRoomSize is how many may train in the temple at once.
const OpenRoomSize = 10

// Bridges of a map's river (the floor between its water), for the clients
// and for Rails. A bridge is drawn W+1.2 by H+0.4; its long side runs
// along the water, so the rails sit on the two long edges (the user,
// 2026-12-07: "tem corrimão, era pra não deixar cair da ponte").
func (m *Map) Bridges() []Pillar {
	switch m.Name {
	case "Cais de Sentina":
		// The decks cover the river's gaps (x 3–6.5 each side) whole: at
		// ±6.5 and 0.5 wide they sat half on the water, and a player on the
		// deck's outer half fell (the user, 2026-12-07: "bug no Cais").
		return []Pillar{{-4.75, 0, 2.4, 3.4}, {4.75, 0, 2.4, 3.4}}
	case "Águas de Sentina": // decks 4 × 2 m over the river's gaps
		return []Pillar{{-7.5, 0, 2.8, 1.6}, {7.5, 0, 2.8, 1.6}}
	case "Oásis de Shurima": // across the moat's gaps, long along x
		return []Pillar{{-4.6, 0, 0.6, 1.0}, {4.6, 0, 0.6, 1.0}}
	case "Gruta das Marés": // planks over the outlets' gaps
		return []Pillar{{9.25, 2.5, 0.3, 1.2}, {2.8, -6, 0.4, 0.6}}
	}
	return nil
}

// RailWidth is how thick a bridge's hand rail is, as a wall to players.
const RailWidth = 0.1

// Rails are the hand rails of a map's bridges: thin walls along each
// deck's long edges that keep players on the deck (boomerangs and bolts
// fly over them). The deck is a bridge's W+1.2 by H+0.4; the rails run
// along the longer side.
func (m *Map) Rails() []Pillar {
	var out []Pillar
	for _, b := range m.Bridges() {
		w, h := b.W+1.2, b.H+0.4
		if w >= h { // long along x: rails on the ±y edges
			out = append(out, Pillar{b.X, b.Y + h/2, w, RailWidth}, Pillar{b.X, b.Y - h/2, w, RailWidth})
		} else {
			out = append(out, Pillar{b.X + w/2, b.Y, RailWidth, h}, Pillar{b.X - w/2, b.Y, RailWidth, h})
		}
	}
	return out
}

// railBlock keeps a player from crossing a rail's line this tick (a dash
// too: the line is checked, not a box, so nothing tunnels through), along
// the rail's span less a player's radius at each end, so the deck's ends
// stay open.
func railBlock(p *Player, x0, y0 float64, rail Pillar) {
	const keep = 0.2     // metres the centre stays off the rail
	if rail.W < rail.H { // a rail along y: blocks crossings in x
		if math.Abs(p.Y-rail.Y) > rail.H/2-PlayerRadius {
			return
		}
		was, now := x0-rail.X, p.X-rail.X
		if (was < 0) != (now < 0) || math.Abs(now) < keep {
			p.X = rail.X + math.Copysign(keep, was)
		}
		return
	}
	if math.Abs(p.X-rail.X) > rail.W/2-PlayerRadius {
		return
	}
	was, now := y0-rail.Y, p.Y-rail.Y
	if (was < 0) != (now < 0) || math.Abs(now) < keep {
		p.Y = rail.Y + math.Copysign(keep, was)
	}
}

// Pillars and Spawns of the first map, for the tests and the dummy.
var (
	Pillars = Maps[0].Pillars
	Spawns  = Maps[0].Spawns
)

// Spawn is where the i-th player of a map starts.
func (m *Map) Spawn(i int) [2]float64 { return m.Spawns[i%len(m.Spawns)] }

// InHole reports whether a point stands over a hole.
func (m *Map) InHole(x, y float64) bool {
	for _, h := range m.Holes {
		if math.Abs(x-h.X) < h.W/2 && math.Abs(y-h.Y) < h.H/2 {
			return true
		}
	}
	return false
}

// Phase of the match.
type Phase string

const (
	PhasePlay   Phase = "play"
	PhaseSudden Phase = "sudden"
	PhaseOver   Phase = "over"
)

// Input is what a player holds and presses this tick: move and aim as
// unit-ish vectors, the buttons as "pressed since the last tick".
type Input struct {
	MoveX, MoveY float64
	AimX, AimY   float64
	Throw        bool
	Recall       bool // the recall button held: the boomerang comes home (a level)
	Dash         bool
	Slash        bool // the slash with the boomerang in hand, a punch without
	Special      bool // the champion's special (specials.go)
}

// Player is one of the match.
type Player struct {
	ID       int64
	X, Y     float64
	Dir      float64 // facing, radians
	Alive    bool
	Holding  bool // has the boomerang in hand
	Kills    int
	dash     float64 // seconds of dash left
	settle   float64 // seconds after a dash in which no throw or slash goes
	cooldown float64 // seconds until the next dash
	slash    float64 // seconds the slash arc still shows
	slashCd  float64 // seconds before the next slash or punch
	kb       float64 // seconds of a shove left
	kbX, kbY float64 // the shove's direction (unit)
	pushedBy int64   // who shoved last: a fall soon after is their kill
	slip     float64 // seconds of a banana slip left (trash.go): a slide with no cover
	slipX    float64 // the slip's direction (unit)
	slipY    float64
	slow     float64 // seconds of the slowness after a slip
	pushedAt float64 // seconds left for that credit
	input    Input
	// The special (specials.go): the champion it belongs to, the uses
	// left, the wait before the next, and what is running.
	Champion  string
	Specials  int
	specialCd float64
	spin      float64 // Garen: seconds left spinning
	shield    float64 // Sivir, Kai'Sa: seconds no damage lands
	stealth   float64 // Kai'Sa: seconds the others do not see her
	still     float64 // Teemo: seconds standing still (TeemoStill of them and she vanishes)
	rush      float64 // Teemo: seconds left of the burst of speed out of hiding
	windup    float64 // Kai'Sa: seconds before the blow she started unseen goes (StealthWindup)
	pending   string  // that blow: "slash" (a slash or a punch) or "throw"
}

// unhide is Teemo leaving his hiding (any move or button): the still
// clock restarts and, if he was hidden, TeemoRush for TeemoRushTime.
func (p *Player) unhide() {
	if p.Champion == ChampTeemo && p.still >= TeemoStill {
		p.rush = TeemoRushTime
	}
	p.still = 0
}

// Hidden reports whether the others do not see the player: Kai'Sa's
// special, or Teemo's passive after TeemoStill seconds without moving.
func (p *Player) Hidden() bool {
	return p.stealth > 0 || (p.Champion == ChampTeemo && p.still >= TeemoStill)
}

// Boomerang in flight.
type Boomerang struct {
	Owner     int64
	X, Y      float64
	VX, VY    float64
	Returning bool
	// Stopped: it hit another boomerang and lies where it fell; the
	// owner's recall or touch brings it back.
	Stopped  bool
	flight   float64 // seconds since the throw
	homing   float64 // seconds on its way home
	detour   float64 // seconds left sliding along an obstacle (slideOff)
	ricochet bool    // Sivir's, thrown under her shield: bigger
}

// radius is the boomerang's: Sivir's shielded throw is bigger.
func (b *Boomerang) radius() float64 {
	if b.ricochet {
		return BoomRadius * BigBoom
	}
	return BoomRadius
}

// DashCooldownLeft is how much of the dash's wait is left, 0–1.
func (p *Player) DashCooldownLeft() float64 { return p.cooldown / DashCooldown }

// Event is something the clients show: a kill, a throw, a catch, a slash.
type Event struct {
	Kind   string `json:"kind"` // kill, fall, throw, catch, slash, punch, block, clash, bounce, drop, respawn, sudden, end, special, bolt, shroom, boom, crab, crabhit, crabboom, can, fling, slip, rift, riftboom, gate
	Player int64  `json:"player,omitempty"`
	By     int64  `json:"by,omitempty"` // the killer
	// Cause of a kill, for the clients' death effects (the user,
	// 2026-12-07: "quando cai ou bate em algo que mata, deixa mais vivo"):
	// slash, spin, boomerang, fire, bolt, zone, void (a rift's burst).
	Cause string `json:"cause,omitempty"`
}

// Sim is a match's whole state.
type Sim struct {
	Map        *Map
	rails      []Pillar        // the bridges' hand rails, walls to players alone (Map.Rails)
	Crab       *Crab           // the colosseum's crab, when out (crab.go)
	Cans       []*Can          // the alley's trash cans (trash.go)
	Peels      []*Peel         // the banana peels on the floor
	Rifts      []*Rift         // void rifts waiting to burst (hazards.go)
	Gates      []*Gate         // the forge's crossings and their state
	Boat       *Boat           // the tide cave's boat (hazards.go)
	Treasure   *Treasure       // the Krakens in the middle, until someone takes them (hazards.go)
	Ball       *Ball           // Shurima's spiked ball, when out (ball.go)
	ballIn     float64         // seconds since the last ball went under
	Loot       map[int64]int64 // Krakens each player picked up this match
	riftIn     float64         // seconds since the last rift
	gateIn     float64         // seconds since the last crossing closed
	crabIn     float64         // seconds the cage has been shut
	cageNext   int             // the cage the next crab comes out of
	seed       uint64          // the sim's own dice (rand01), deterministic per sim
	Players    []*Player
	Boomerangs []*Boomerang
	// What the specials left behind (specials.go).
	Shrooms []*Shroom
	Rockets []*Rocket
	Bolts   []*Bolt
	Blasts  []*Blast
	nextID  int64
	Time    float64 // seconds since the start
	Phase   Phase
	Winner  int64 // 0 while playing, and on a draw
	Draw    bool
	Events  []Event // this step's; cleared by Step
	// Sudden death shrinks the playable half-extents.
	HalfW, HalfH float64
	// Training (docs/arena.md, Training): no clock, no end; whoever dies
	// comes back at their spawn after RespawnTime.
	Training bool
	Respawn  float64 // the wait before a dead player is back; 0 is RespawnTime
	// Dummy is what the training dummy does besides strolling (the user,
	// 2026-12-07: "opção de ativar ou desativar o boneco soltar ult e
	// boomerang"): throws at the player, uses its champion's special.
	Dummy       DummyOpts
	dummyThrew  float64           // the sim's time of its last throw
	dummySpecal float64           // and of its last special
	respawn     map[int64]float64 // seconds until a dead player is back
}

// DummyID is the training dummy's player id: no account behind it.
const DummyID int64 = -1

// DummyOpts is the dummy's behaviour in training, set by the trainee.
type DummyOpts struct {
	Throws   bool   `json:"throws"`   // throws its boomerang at the player every DummyThrowEvery
	Special  bool   `json:"special"`  // uses its champion's special every DummySpecialEvery
	Champion string `json:"champion"` // the champion it plays (its icon and special)
	// Map is the training ground's map by name (the user, 2026-12-07:
	// "deixa escolher o mapa no modo treino"); "" keeps the current one.
	Map string `json:"map"`
}

const (
	DummyThrowEvery   = 2.5 // seconds between the dummy's throws
	DummySpecialEvery = 5.0 // seconds between its specials
	DummyReach        = 9.0 // metres: it throws within this
)

// RespawnTime is how long a dead player waits in training; in the temple
// a little longer (the user, 2026-12-07: "morrer revive depois de N
// segundos").
const (
	RespawnTime     = 2.0
	OpenRespawnTime = 3.0
)

// New starts a match on the first map with the players at their spawns.
func New(ids []int64) *Sim { return NewOn(&Maps[0], ids) }

// NewOn starts a match on a map.
func NewOn(m *Map, ids []int64) *Sim {
	s := &Sim{Map: m, Phase: PhasePlay, HalfW: m.Width / 2, HalfH: m.Height / 2, rails: m.Rails()}
	s.placeCans()
	for _, g := range m.Gates {
		s.nextID++
		s.Gates = append(s.Gates, &Gate{ID: s.nextID, X: g.X, Y: g.Y, W: g.W, H: g.H, Phase: "open"})
	}
	if f := m.Ferry; f != nil {
		s.Boat = &Boat{X: f.A[0], Y: f.A[1], W: f.W, H: f.H, to: 1, wait: BoatDock}
	}
	if t := m.Treasure; t != nil {
		s.Treasure = &Treasure{X: t[0], Y: t[1], Krakens: TreasureKrakens}
	}
	for i, id := range ids {
		sp := m.Spawn(i)
		s.Players = append(s.Players, &Player{ID: id, X: sp[0], Y: sp[1], Dir: math.Atan2(-sp[1], -sp[0]), Alive: true, Holding: true, Specials: SpecialUses})
	}
	return s
}

// AddPlayer seats a player who joins a running sim (the temple): at the
// next spawn, holding, with their champion.
func (s *Sim) AddPlayer(id int64, champion string) {
	if s.player(id) != nil {
		return
	}
	sp := s.Map.Spawn(len(s.Players))
	s.Players = append(s.Players, &Player{ID: id, X: sp[0], Y: sp[1], Dir: math.Atan2(-sp[1], -sp[0]), Alive: true, Holding: true, Specials: SpecialUses})
	s.SetChampion(id, champion)
}

// RemovePlayer takes a player out of a running sim (the temple); what
// they left flying or planted stays, nobody's now.
func (s *Sim) RemovePlayer(id int64) {
	kept := s.Players[:0]
	for _, p := range s.Players {
		if p.ID != id {
			kept = append(kept, p)
		}
	}
	s.Players = kept
	delete(s.respawn, id)
}

// rand01 is the sim's own die, 0–1: a tiny xorshift, so tests and the
// server agree frame by frame.
func (s *Sim) rand01() float64 {
	if s.seed == 0 {
		s.seed = 0x9e3779b97f4a7c15
	}
	s.seed ^= s.seed << 13
	s.seed ^= s.seed >> 7
	s.seed ^= s.seed << 17
	return float64(s.seed>>11) / float64(1<<53)
}

// SetChampion names a player's champion, which picks their special.
func (s *Sim) SetChampion(id int64, champion string) {
	if p := s.player(id); p != nil {
		p.Champion = champion
		p.Specials = usesFor(champion)
	}
}

// SetInput records a player's input for the next step. Buttons latch
// until the step consumes them, so a press between ticks is never lost.
func (s *Sim) SetInput(id int64, in Input) {
	p := s.player(id)
	if p == nil {
		return
	}
	in.Throw = in.Throw || p.input.Throw
	in.Dash = in.Dash || p.input.Dash
	in.Slash = in.Slash || p.input.Slash
	in.Special = in.Special || p.input.Special
	p.input = in
}

// Kill eliminates a player from outside the rules (a disconnect).
func (s *Sim) Kill(id int64) {
	if p := s.player(id); p != nil && p.Alive {
		p.Alive = false
		s.Events = append(s.Events, Event{Kind: "kill", Player: id})
	}
}

func (s *Sim) player(id int64) *Player {
	for _, p := range s.Players {
		if p.ID == id {
			return p
		}
	}
	return nil
}

// Step advances the match by one tick.
func (s *Sim) Step() {
	s.Events = s.Events[:0]
	if s.Phase == PhaseOver {
		return
	}
	dt := Tick
	s.Time += dt
	s.tickBoat(dt) // the boat first: it carries whoever stands on it
	for _, p := range s.Players {
		if p.Alive {
			s.movePlayer(p, dt)
		}
	}
	s.fall()
	s.takeTreasure()
	for _, p := range s.Players {
		if p.Alive {
			s.act(p)
		}
		p.input.Throw, p.input.Recall, p.input.Dash, p.input.Slash, p.input.Special = false, false, false, false, false
	}
	s.moveBoomerangs(dt)
	s.tickSpecials(dt)
	s.tickCrab(dt)
	s.tickTrash(dt)
	s.tickHazards(dt)
	if s.Training {
		s.respawnDead(dt)
		return
	}
	s.shrink()
	s.judge()
}

// respawnDead brings training's dead back at their spawn, holding.
func (s *Sim) respawnDead(dt float64) {
	if s.respawn == nil {
		s.respawn = map[int64]float64{}
	}
	for i, p := range s.Players {
		if p.Alive {
			continue
		}
		left, waiting := s.respawn[p.ID]
		if !waiting {
			s.respawn[p.ID] = s.Respawn
			if s.Respawn == 0 {
				s.respawn[p.ID] = RespawnTime
			}
			continue
		}
		left -= dt
		if left > 0 {
			s.respawn[p.ID] = left
			continue
		}
		delete(s.respawn, p.ID)
		sp := s.Map.Spawn(i)
		p.X, p.Y, p.Dir = sp[0], sp[1], math.Atan2(-sp[1], -sp[0])
		p.Alive, p.Holding = true, true
		p.Specials, p.specialCd, p.spin, p.shield, p.stealth, p.rush, p.windup, p.pending = usesFor(p.Champion), 0, 0, 0, 0, 0, 0, ""
		p.dash, p.cooldown, p.kb = 0, 0, 0
		// The boomerang still flying is theirs again on catch; a lost one
		// is replaced.
		has := false
		for _, b := range s.Boomerangs {
			if b.Owner == p.ID {
				has = true
			}
		}
		if has {
			p.Holding = false
		}
		s.Events = append(s.Events, Event{Kind: "respawn", Player: p.ID})
	}
}

// DummyInput is the training dummy's move this tick: it walks a loop
// around the pillars and aims at the player, never attacking.
func (s *Sim) DummyInput() Input {
	d := s.player(DummyID)
	if d == nil || !d.Alive {
		return Input{}
	}
	// The loop's corners, visited in turn by time: inside the walls, past
	// the crates.
	w, h := s.Map.Width/2-3, s.Map.Height/2-2.5
	loop := [][2]float64{{w, h}, {-w, h}, {-w, -h}, {w, -h}}
	target := loop[int(s.Time/4)%len(loop)]
	dx, dy := target[0]-d.X, target[1]-d.Y
	if l := math.Hypot(dx, dy); l > 0.3 {
		dx, dy = dx/l*0.3, dy/l*0.3 // a stroll, not a sprint: a target, not an escape
	} else {
		dx, dy = 0, 0
	}
	in := Input{MoveX: dx, MoveY: dy}
	var dist float64
	for _, p := range s.Players {
		if p.ID != DummyID && p.Alive {
			in.AimX, in.AimY = p.X-d.X, p.Y-d.Y
			dist = math.Hypot(in.AimX, in.AimY)
		}
	}
	// Throws: a tap at the player when in reach, every so often; pulls
	// the boomerang back meanwhile. Specials: on its own clock.
	if s.Dummy.Throws {
		if d.Holding {
			if dist > 0 && dist <= DummyReach && s.Time-s.dummyThrew >= DummyThrowEvery {
				in.Throw = true
				s.dummyThrew = s.Time
			}
		} else {
			in.Recall = true
		}
	}
	if s.Dummy.Special && dist > 0 && s.Time-s.dummySpecal >= DummySpecialEvery {
		in.Special = true
		s.dummySpecal = s.Time
	}
	return in
}

func (s *Sim) movePlayer(p *Player, dt float64) {
	in := p.input
	x0, y0 := p.X, p.Y // where the tick began, for the rails
	p.cooldown = math.Max(0, p.cooldown-dt)
	p.slash = math.Max(0, p.slash-dt)
	p.slashCd = math.Max(0, p.slashCd-dt)
	p.settle = math.Max(0, p.settle-dt)
	// No dash while spinning (the user, 2026-12-07: "nerf no Garen, ele
	// não pode dar dash durante a ult").
	if in.Dash && p.cooldown == 0 && p.dash == 0 && p.spin == 0 {
		p.dash = DashTime
		p.settle = DashTime + DashSettle
		p.cooldown = DashCooldown
		if in.MoveX == 0 && in.MoveY == 0 {
			p.input.MoveX, p.input.MoveY = math.Cos(p.Dir), math.Sin(p.Dir)
			in = p.input
		}
	}
	mx, my := in.MoveX, in.MoveY
	if l := math.Hypot(mx, my); l > 1 {
		mx, my = mx/l, my/l
	}
	// Teemo's passive: standing still long enough hides her; any move,
	// dash, shove or button (act) shows her again.
	if mx == 0 && my == 0 && p.dash == 0 && p.kb == 0 && p.spin == 0 {
		p.still += dt
	} else {
		p.unhide()
	}
	st := statsFor(p.Champion) // the hero's own speed and dash (Heroes)
	speed := st.Speed
	// The bursts of patch 1.2: Teemo out of hiding, Kai'Sa unseen.
	if p.rush > 0 {
		speed += TeemoRush
		p.rush = math.Max(0, p.rush-dt)
	}
	if p.stealth > 0 {
		speed += StealthRush
	}
	if p.dash > 0 {
		speed = st.Dash / (dashTicks * Tick)
		p.dash = math.Max(0, p.dash-dt)
	}
	// A banana slip: the slide takes over the feet; then the slowness.
	if p.slip > 0 {
		step := math.Min(dt, p.slip)
		p.X += p.slipX * SlipDist / SlipTime * step
		p.Y += p.slipY * SlipDist / SlipTime * step
		p.slip -= step
		mx, my = 0, 0
	}
	if p.slow > 0 {
		speed *= SlowFactor
		p.slow = math.Max(0, p.slow-dt)
	}
	if p.spin > 0 {
		speed *= SpinSpeed
	}

	if mx != 0 || my != 0 {
		p.X += mx * speed * dt
		p.Y += my * speed * dt
	}
	// A shove slides the player along, on top of their own movement.
	if p.kb > 0 {
		step := math.Min(dt, p.kb)
		p.X += p.kbX * PunchPush / PunchTime * step
		p.Y += p.kbY * PunchPush / PunchTime * step
		p.kb -= step
	}
	if in.AimX != 0 || in.AimY != 0 {
		p.Dir = math.Atan2(in.AimY, in.AimX)
	} else if mx != 0 || my != 0 {
		p.Dir = math.Atan2(my, mx)
	}
	// Walls and pillars push the player back out. The walls are the
	// arena's: sudden death's closing zone kills, it does not push.
	p.X = clamp(p.X, -s.Map.Width/2+PlayerRadius, s.Map.Width/2-PlayerRadius)
	p.Y = clamp(p.Y, -s.Map.Height/2+PlayerRadius, s.Map.Height/2-PlayerRadius)
	p.pushedAt = math.Max(0, p.pushedAt-dt)
	for _, pl := range s.Map.Pillars {
		pushOut(&p.X, &p.Y, PlayerRadius, pl)
	}
	for _, c := range s.Cans {
		pushOut(&p.X, &p.Y, PlayerRadius, canBox(c))
	}
	for _, rail := range s.rails {
		railBlock(p, x0, y0, rail)
	}
	// Players never overlap: the later one is pushed off the earlier.
	for _, q := range s.Players {
		if q == p || !q.Alive {
			continue
		}
		dx, dy := p.X-q.X, p.Y-q.Y
		d := math.Hypot(dx, dy)
		if d > 0 && d < 2*PlayerRadius {
			p.X += dx / d * (2*PlayerRadius - d)
			p.Y += dy / d * (2*PlayerRadius - d)
		}
	}
}

// act handles the buttons: the recall, the slash (a punch without the
// boomerang) and the throw; the dash is in movePlayer. The slash is its
// own button (the user, 2026-12-06: "deixa o corte ser um botão fixo"),
// never a throw that turned into one.
func (s *Sim) act(p *Player) {
	in := p.input
	// The recall: a click with the hand empty (or the middle button) sends
	// the boomerang home at once, at full speed, lifting one that lies on
	// the floor (the first version's, back with patch 1.2).
	if in.Recall {
		for _, b := range s.Boomerangs {
			if b.Owner == p.ID && (!b.Returning || b.Stopped) {
				b.Returning, b.Stopped, b.homing = true, false, 0
			}
		}
	}
	// A blow from stealth winds up: she shows now, it goes StealthWindup
	// later, aimed where she aims then; meanwhile no other blow.
	if p.stealth > 0 && p.windup == 0 && ((in.Slash && p.slashCd == 0) || (in.Throw && p.Holding)) {
		p.windup, p.pending = StealthWindup, "throw"
		if in.Slash {
			p.pending = "slash"
		}
		s.Events = append(s.Events, Event{Kind: "windup", Player: p.ID})
	}
	if p.windup > 0 {
		in.Slash, in.Throw = false, false
		p.windup = math.Max(0, p.windup-Tick)
		if p.windup == 0 {
			in.Slash, in.Throw = p.pending == "slash", p.pending == "throw"
			p.pending = ""
		}
	}
	// Kai'Sa shows herself: anything but walking — throwing, dashing,
	// slashing, recalling — ends the stealth (the user, 2026-12-07: "em
	// si ela só pode andar"); the shield stays.
	if in.Dash || in.Throw || in.Slash || in.Recall || in.Special || p.windup > 0 {
		p.stealth = 0 // Kai'Sa shows herself
		p.unhide()    // and so does Teemo
	}
	if in.Special {
		s.useSpecial(p)
	}
	if p.spin > 0 || p.settle > 0 {
		return // spinning, or just out of a dash: no slash, no throw
	}
	if in.Slash && p.slashCd == 0 {
		if p.Holding {
			s.slash(p)
		} else {
			s.punch(p)
		}
	}
	if in.Throw && p.Holding {
		dx, dy := math.Cos(p.Dir), math.Sin(p.Dir)
		p.Holding = false
		s.Boomerangs = append(s.Boomerangs, &Boomerang{
			Owner: p.ID, X: p.X + dx*(PlayerRadius+BoomRadius+0.05), Y: p.Y + dy*(PlayerRadius+BoomRadius+0.05),
			VX: dx * BoomSpeed, VY: dy * BoomSpeed,
			ricochet: p.Champion == ChampSivir && p.shield > 0,
		})
		s.Events = append(s.Events, Event{Kind: "throw", Player: p.ID})
	}
}

// slash, with the boomerang in hand: an enemy within reach dies (unless
// dashing), and projectiles near are knocked back the way they came.
func (s *Sim) slash(p *Player) {
	for _, q := range s.Players {
		if q == p || !q.Alive {
			continue
		}
		if math.Hypot(q.X-p.X, q.Y-p.Y) > SlashRadius+PlayerRadius || q.dash > 0 {
			continue
		}
		if s.tank(q, p) {
			continue
		}
		if s.guarding(q) {
			// Two slashes that meet throw both back a little ("igual
			// quando é os 2 cortando").
			s.shove(p, q.X, q.Y, BlockShove)
			s.shove(q, p.X, p.Y, BlockShove)
			s.Events = append(s.Events, Event{Kind: "block", Player: q.ID, By: p.ID})
			continue
		}
		s.eliminate(q, p, "slash")
	}
	if s.crabNear(p.X, p.Y, SlashRadius) {
		s.hitCrab(p.ID, p.X, p.Y)
	}
	if s.ballNear(p.X, p.Y, SlashRadius) {
		s.hitBall(p.ID, p.X, p.Y)
	}
	s.hitTrash(p, SlashRadius)
	s.parry(p, SlashRadius)
	p.slash, p.slashCd = SlashTime, SlashCooldown
	s.Events = append(s.Events, Event{Kind: "slash", Player: p.ID})
}

// punch, empty-handed: an enemy within reach is shoved away (the user:
// "um soquinho que joga pra longe"), no kill and no guard ("se não tem
// só empurra o outro").
func (s *Sim) punch(p *Player) {
	for _, q := range s.Players {
		if q == p || !q.Alive {
			continue
		}
		dx, dy := q.X-p.X, q.Y-p.Y
		d := math.Hypot(dx, dy)
		if d <= PunchRadius+PlayerRadius && q.dash == 0 {
			if d == 0 {
				dx, dy, d = math.Cos(p.Dir), math.Sin(p.Dir), 1
			}
			q.kb, q.kbX, q.kbY = PunchTime, dx/d, dy/d
			q.pushedBy, q.pushedAt = p.ID, PunchTime+0.4 // over the edge soon after: the puncher's kill
		}
	}
	if s.crabNear(p.X, p.Y, PunchRadius) {
		s.hitCrab(p.ID, p.X, p.Y)
	}
	if s.ballNear(p.X, p.Y, PunchRadius) {
		s.hitBall(p.ID, p.X, p.Y)
	}
	s.hitTrash(p, PunchRadius)
	p.slash, p.slashCd = SlashTime, SlashCooldown
	s.Events = append(s.Events, Event{Kind: "punch", Player: p.ID})
}

// parry knocks others' boomerangs within reach back the way they came.
func (s *Sim) parry(p *Player, radius float64) {
	for _, b := range s.Boomerangs {
		if b.Owner != p.ID && !b.Stopped && math.Hypot(b.X-p.X, b.Y-p.Y) <= radius+BoomRadius {
			s.deflect(b)
		}
	}
}

func (s *Sim) deflect(b *Boomerang) {
	b.VX, b.VY = -b.VX, -b.VY
	b.Returning = false
	b.flight = 0
}

// guarding: the slash, with the boomerang in hand, is a guard while its
// arc shows (the user, 2026-12-06: "se tem na mão ... bloqueia um ataque
// ou boomerang"). A slash pressed this same tick counts, so two players
// who cut at once both block. Garen's spin is no guard: it turns
// boomerangs (deflects) and takes skills (tank).
func (s *Sim) guarding(q *Player) bool {
	return q.Holding && (q.slash > 0 || q.input.Slash)
}

// tank: a spinning Garen takes a skill — a slash, a bolt, a rocket, a
// shroom, their fire — and lives, but the spin ends there (patch 1.1, the
// user, 2026-12-07: "ele tanka skill mas cancela o giro na hora que toma a
// skill"). A map's hazards (the crab, a rift, lava, a hole) still kill.
func (s *Sim) tank(q *Player, by *Player) bool {
	if q.spin == 0 {
		return false
	}
	q.spin = 0
	ev := Event{Kind: "block", Player: q.ID}
	if by != nil {
		ev.By = by.ID
	}
	s.Events = append(s.Events, ev)
	return true
}

// deflects: what turns a boomerang — a guard, or Garen's spin.
func (s *Sim) deflects(q *Player) bool {
	return q.spin > 0 || s.guarding(q)
}

// slideOff: a boomerang on its way home that meets an obstacle neither
// stops nor flies through it (patch 1.2): it leaves on the side it
// touched and slides along that side, at full speed, toward the nearer
// end — so it rounds the obstacle — for Detour before aiming home again.
func slideOff(b *Boomerang, p Pillar) bool {
	hw, hh := p.W/2+BoomRadius, p.H/2+BoomRadius
	dx, dy := b.X-p.X, b.Y-p.Y
	if math.Abs(dx) >= hw || math.Abs(dy) >= hh {
		return false
	}
	if hw-math.Abs(dx) < hh-math.Abs(dy) {
		b.X = p.X + math.Copysign(hw, dx)
		b.VX, b.VY = 0, math.Copysign(BoomSpeed, dy)
	} else {
		b.Y = p.Y + math.Copysign(hh, dy)
		b.VX, b.VY = math.Copysign(BoomSpeed, dx), 0
	}
	b.detour = Detour
	return true
}

func (s *Sim) moveBoomerangs(dt float64) {
	// Two boomerangs that meet in the air both drop where they are.
	for i, b := range s.Boomerangs {
		for _, c := range s.Boomerangs[i+1:] {
			if b.Stopped || c.Stopped || math.Hypot(b.X-c.X, b.Y-c.Y) > b.radius()+c.radius() {
				continue // one on the floor clashes with nothing
			}
			for _, x := range []*Boomerang{b, c} {
				x.VX, x.VY, x.Stopped, x.Returning = 0, 0, true, false
			}
			s.Events = append(s.Events, Event{Kind: "clash", Player: b.Owner, By: c.Owner})
		}
	}
	kept := s.Boomerangs[:0]
	for _, b := range s.Boomerangs {
		owner := s.player(b.Owner)
		if b.Stopped {
			// Lying there: it hurts nobody, flies nowhere, and the owner picks
			// it up by touch (or recalls it).
			if owner != nil && owner.Alive && math.Hypot(owner.X-b.X, owner.Y-b.Y) <= PlayerRadius+b.radius() {
				owner.Holding = true
				s.Events = append(s.Events, Event{Kind: "catch", Player: owner.ID})
				continue
			}
			kept = append(kept, b)
			continue
		}
		b.flight += dt
		if !b.Returning && b.flight >= BoomFlight {
			b.Returning = true
		}
		home := b.Returning && owner != nil && owner.Alive
		if home {
			b.homing += dt
			if b.detour > 0 {
				b.detour -= dt // sliding along an obstacle: the course holds
			} else {
				dx, dy := owner.X-b.X, owner.Y-b.Y
				if d := math.Hypot(dx, dy); d > 0 {
					b.VX, b.VY = dx/d*BoomSpeed, dy/d*BoomSpeed
				}
			}
		}
		b.X += b.VX * dt
		b.Y += b.VY * dt
		if home {
			// On the way home walls hold it in and obstacles turn it aside
			// (slideOff); a trip home that drags on flies over them.
			b.X = clamp(b.X, -s.HalfW+BoomRadius, s.HalfW-BoomRadius)
			b.Y = clamp(b.Y, -s.HalfH+BoomRadius, s.HalfH-BoomRadius)
			if b.homing < HomeGhost {
				for _, pl := range s.Map.Pillars {
					slideOff(b, pl)
				}
			}
		} else {
			// On the way out walls and pillars reflect it, free of cost.
			bounced := false
			if b.X < -s.HalfW+BoomRadius || b.X > s.HalfW-BoomRadius {
				b.X = clamp(b.X, -s.HalfW+BoomRadius, s.HalfW-BoomRadius)
				b.VX, bounced = -b.VX, true
			}
			if b.Y < -s.HalfH+BoomRadius || b.Y > s.HalfH-BoomRadius {
				b.Y = clamp(b.Y, -s.HalfH+BoomRadius, s.HalfH-BoomRadius)
				b.VY, bounced = -b.VY, true
			}
			for _, pl := range s.Map.Pillars {
				bounced = bounceOff(b, pl) || bounced
			}
			if bounced {
				s.Events = append(s.Events, Event{Kind: "bounce", Player: b.Owner})
			}
		}
		// Hits: anyone but the owner, unless dashing. The owner catches it
		// on touch once it is coming back.
		caught := false
		for _, q := range s.Players {
			if !q.Alive {
				continue
			}
			if math.Hypot(q.X-b.X, q.Y-b.Y) > PlayerRadius+b.radius() {
				continue
			}
			if q.ID == b.Owner {
				if b.Returning || b.flight > 0.2 {
					q.Holding = true
					caught = true
					s.Events = append(s.Events, Event{Kind: "catch", Player: q.ID})
				}
				continue
			}
			if q.dash > 0 {
				continue
			}
			if s.deflects(q) {
				s.deflect(b)
				s.Events = append(s.Events, Event{Kind: "block", Player: q.ID, By: b.Owner})
				continue
			}
			s.eliminate(q, owner, "boomerang")
		}
		if caught {
			continue
		}
		if owner == nil || !owner.Alive {
			// An orphan flies on until it has been out long enough, then vanishes.
			if b.flight > BoomFlight*2 {
				continue
			}
		}
		kept = append(kept, b)
	}
	s.Boomerangs = kept
}

func (s *Sim) eliminate(q *Player, by *Player, cause string) {
	if q.shield > 0 {
		// Shielded (Sivir's, Kai'Sa's): the blow lands on nothing.
		ev := Event{Kind: "block", Player: q.ID}
		if by != nil {
			ev.By = by.ID
		}
		s.Events = append(s.Events, ev)
		return
	}
	q.Alive = false
	ev := Event{Kind: "kill", Player: q.ID, Cause: cause}
	if by != nil && by != q {
		by.Kills++
		ev.By = by.ID
	}
	s.Events = append(s.Events, ev)
}

// FallInset: a player falls only when the centre and four points this
// far round it are all over a hole (about three quarters of the ring
// over it); the centre alone dropped whoever touched the water's edge
// (the user, 2026-12-08: "tá caindo na água só de encostar um pixel",
// "o hitbox da ponte dá uma ajustada"). Points, not an inset box per
// hole: where two holes meet there is no dry seam.
const FallInset = 0.25

// overHole: the centre and the four points FallInset round it over holes.
func (s *Sim) overHole(x, y float64) bool {
	for _, d := range [][2]float64{{0, 0}, {FallInset, 0}, {-FallInset, 0}, {0, FallInset}, {0, -FallInset}} {
		if !s.inHole(x+d[0], y+d[1]) {
			return false
		}
	}
	return true
}

// fall drops whoever stands over a hole and is not mid-dash (the user,
// 2026-12-07: "mapas que desse para cair em alguns cantos ou ser
// empurrado"): shoved there a moment ago, the shove's author gets the
// kill; walked in, nobody's.
func (s *Sim) fall() {
	for _, p := range s.Players {
		if !p.Alive || p.dash > 0 || !s.overHole(p.X, p.Y) {
			continue
		}
		var by *Player
		if p.pushedAt > 0 {
			by = s.player(p.pushedBy)
		}
		p.Alive = false
		ev := Event{Kind: "fall", Player: p.ID}
		if by != nil && by != p {
			by.Kills++
			ev.By = by.ID
		}
		s.Events = append(s.Events, ev)
	}
}

// shrink closes the zone in during sudden death; whoever is outside dies
// (the clients draw the zone's edge closing over the floor).
func (s *Sim) shrink() {
	if s.Phase != PhaseSudden {
		return
	}
	k := math.Min(1, (s.Time-MatchTime)/SuddenTime)
	f := 1 - (1-SuddenMin)*k
	s.HalfW, s.HalfH = s.Map.Width/2*f, s.Map.Height/2*f
	for _, p := range s.Players {
		if p.Alive && (math.Abs(p.X) > s.HalfW || math.Abs(p.Y) > s.HalfH) {
			s.eliminate(p, nil, "zone")
		}
	}
}

// judge ends the match: the last one alive; at the bell the most kills,
// a tie into sudden death; after it, still a tie is a draw.
func (s *Sim) judge() {
	alive := 0
	var last *Player
	for _, p := range s.Players {
		if p.Alive {
			alive++
			last = p
		}
	}
	end := func(winner int64) {
		s.Phase = PhaseOver
		s.Winner = winner
		s.Draw = winner == 0
		s.Events = append(s.Events, Event{Kind: "end", Player: winner})
	}
	if alive == 1 {
		end(last.ID)
		return
	}
	if alive == 0 {
		end(0)
		return
	}
	if s.Phase == PhasePlay && s.Time >= MatchTime {
		if w := s.mostKills(); w != 0 {
			end(w)
			return
		}
		s.Phase = PhaseSudden
		s.Events = append(s.Events, Event{Kind: "sudden"})
	}
	if s.Phase == PhaseSudden && s.Time >= MatchTime+SuddenTime {
		end(s.mostKills())
	}
}

// mostKills is the one alive player with the most kills, or 0 on a tie.
func (s *Sim) mostKills() int64 {
	best, winner, tie := -1, int64(0), false
	for _, p := range s.Players {
		if !p.Alive {
			continue
		}
		switch {
		case p.Kills > best:
			best, winner, tie = p.Kills, p.ID, false
		case p.Kills == best:
			tie = true
		}
	}
	if tie {
		return 0
	}
	return winner
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

// pushOut moves a circle out of a pillar it overlaps, along the shortest axis.
func pushOut(x, y *float64, r float64, p Pillar) {
	hw, hh := p.W/2+r, p.H/2+r
	dx, dy := *x-p.X, *y-p.Y
	if math.Abs(dx) >= hw || math.Abs(dy) >= hh {
		return
	}
	if hw-math.Abs(dx) < hh-math.Abs(dy) {
		*x = p.X + math.Copysign(hw, dx)
	} else {
		*y = p.Y + math.Copysign(hh, dy)
	}
}

// bounceOff reflects a boomerang off a pillar it entered.
func bounceOff(b *Boomerang, p Pillar) bool {
	hw, hh := p.W/2+BoomRadius, p.H/2+BoomRadius
	dx, dy := b.X-p.X, b.Y-p.Y
	if math.Abs(dx) >= hw || math.Abs(dy) >= hh {
		return false
	}
	if hw-math.Abs(dx) < hh-math.Abs(dy) {
		b.X = p.X + math.Copysign(hw, dx)
		b.VX = -b.VX
	} else {
		b.Y = p.Y + math.Copysign(hh, dy)
		b.VY = -b.VY
	}
	return true
}
