package arena

import "github.com/ThiVasconcelos/rakuzan_league/internal/bets"

// The messages over the socket (docs/arena.md, Architecture): JSON, one
// object per frame, `type` first.

// ClientMsg is anything a client sends.
type ClientMsg struct {
	Type     string     `json:"type"` // hello, queue, accept, leave, watch, input, train, open, dummy, rtc
	Champion string     `json:"champion,omitempty"`
	Dummy    *DummyOpts `json:"dummy,omitempty"` // dummy: what the training dummy does
	Size     int        `json:"size,omitempty"`
	Klepto   bool       `json:"klepto,omitempty"` // queue with Kleptomancy: a stake for a bigger prize
	Rengar   bool       `json:"rengar,omitempty"` // queue with Rengar's passive: a stake for a bounty per kill
	Room     int        `json:"room,omitempty"`
	Seq      int        `json:"seq,omitempty"`
	Move     [2]float64 `json:"move,omitempty"`
	Aim      [2]float64 `json:"aim,omitempty"`
	Throw    bool       `json:"throw,omitempty"`
	Recall   bool       `json:"recall,omitempty"` // the recall button held: the pull lasts as long
	Dash     bool       `json:"dash,omitempty"`
	Slash    bool       `json:"slash,omitempty"`
	Special  bool       `json:"special,omitempty"` // Q: the champion's special
	SDP      string     `json:"sdp,omitempty"`     // rtc: the client's answer (the API handles it)
}

// RTCMsg is the server's offer for the match's fast lane (docs/arena.md,
// Architecture); the client answers with an `rtc` message carrying its SDP.
type RTCMsg struct {
	Type string `json:"type"` // rtc
	SDP  string `json:"sdp"`
}

// Seat is a player as the lobby and the rooms name them.
type Seat struct {
	ID       int64  `json:"id"`
	Nickname string `json:"nickname"`
	Champion string `json:"champion"`
	Klepto   bool   `json:"klepto"` // entered with Kleptomancy
	Rengar   bool   `json:"rengar"` // entered with Rengar's passive
}

// RoomInfo is a running room, for the lobby.
type RoomInfo struct {
	ID      int    `json:"id"`
	Map     string `json:"map"` // the map's name
	Players []Seat `json:"players"`
	Left    int    `json:"left"` // seconds
	Phase   Phase  `json:"phase"`
	Open    bool   `json:"open,omitempty"` // the temple: always there, anyone in
}

// SeatsMsg says who sits in a room now (the temple's comings and goings).
type SeatsMsg struct {
	Type    string `json:"type"` // seats
	Room    int    `json:"room"`
	Players []Seat `json:"players"`
}

// QueueInfo is who waits for a match of this size (AnyQueue: for the
// first that fills).
type QueueInfo struct {
	Size    int    `json:"size"`
	Waiting []Seat `json:"waiting"`
}

// LobbyMsg is the lobby, sent to everyone outside a match whenever it
// changes and once a second while rooms run.
type LobbyMsg struct {
	Type   string      `json:"type"`
	Rooms  []RoomInfo  `json:"rooms"`
	Queues []QueueInfo `json:"queues"`
	Me     *Seat       `json:"me,omitempty"` // nil: watching only (no linked player)
	Queued int         `json:"queued"`       // the size the client waits in, AnyQueue, or 0
	Money  Money       `json:"money"`        // the prizes and the stake
	// Ranking is the season's players by wins, kills and Krakens
	// (docs/arena.md, milestone 2); Balance the viewer's Krakens.
	Ranking []bets.ArenaRank `json:"ranking"`
	Balance *int64           `json:"balance,omitempty"`
	// Found is the match waiting for the client's accept, when one is.
	Found *FoundMsg `json:"found,omitempty"`
	// Heroes: each hero of the alley's speed and dash, for the pick.
	Heroes map[string]HeroStats `json:"heroes"`
}

// FoundMsg is a match found: its players, how many said yes, and the
// seconds left to answer (docs/arena.md, Rooms and queues).
type FoundMsg struct {
	Type     string  `json:"type"` // found
	Size     int     `json:"size"`
	Players  []Seat  `json:"players"`
	Accepted int     `json:"accepted"`
	Seconds  float64 `json:"seconds"`
}

// Money is the arena's numbers for the screen (bets.ArenaRules).
type Money struct {
	Prize       int64 `json:"prize"`
	KleptoStake int64 `json:"kleptoStake"`
	KleptoPrize int64 `json:"kleptoPrize"`
	RengarStake int64 `json:"rengarStake"`
	RengarKill  int64 `json:"rengarKill"`
}

// StartMsg opens a match for its players and watchers.
type StartMsg struct {
	Type     string       `json:"type"`
	Room     int          `json:"room"`
	Players  []Seat       `json:"players"`
	Watching bool         `json:"watching"`
	Training bool         `json:"training"`        // one player and the dummy; no clock, no prize
	Open     bool         `json:"open,omitempty"`  // the temple: no clock, no prize, the dead come back
	Dummy    *DummyOpts   `json:"dummy,omitempty"` // training: what the dummy does now
	Maps     []string     `json:"maps,omitempty"`  // training: the maps to pick from
	Map      string       `json:"map"`             // the map's name (docs/arena.md, The maps)
	Width    float64      `json:"width"`
	Height   float64      `json:"height"`
	Pillars  []Pillar     `json:"pillars"`
	Holes    []Pillar     `json:"holes"`
	Bridges  []Pillar     `json:"bridges,omitempty"` // planks drawn over the river's gaps
	Cages    [][2]float64 `json:"cages,omitempty"`   // the crab's cages on the walls (crab.go)
}

// PlayerState is a player this tick.
type PlayerState struct {
	ID       int64   `json:"id"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Dir      float64 `json:"dir"`
	Alive    bool    `json:"alive"`
	Holding  bool    `json:"holding"`
	Dashing  bool    `json:"dashing"`
	Slash    bool    `json:"slash"`
	Kills    int     `json:"kills"`
	Cooldown float64 `json:"cooldown,omitempty"` // the dash's wait left, 0–1 (the HUD's bar)
	// The special: uses left, the wait before the next (0–1), and the
	// effects running (specials.go).
	Specials  int     `json:"specials"`
	SpecialCd float64 `json:"specialCd,omitempty"`
	Spin      bool    `json:"spin,omitempty"`
	Shield    bool    `json:"shield,omitempty"`   // no damage lands (Sivir, Kai'Sa)
	Stealth   bool    `json:"stealth,omitempty"`  // Kai'Sa: the clients hide her from the others
	Slipping  bool    `json:"slipping,omitempty"` // on a banana peel (trash.go)
	Slow      bool    `json:"slow,omitempty"`     // the slowness after a slip
	Rush      bool    `json:"rush,omitempty"`     // running faster than their speed: the wind at the feet (Teemo's burst, Kai'Sa unseen)
	Windup    bool    `json:"windup,omitempty"`   // Kai'Sa winding up a blow out of stealth
}

// BoomState is a boomerang this tick.
type BoomState struct {
	Owner     int64   `json:"owner"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	Returning bool    `json:"returning"`
	Stopped   bool    `json:"stopped"`
	Big       bool    `json:"big,omitempty"` // Sivir's shielded throw // lies on the floor after a clash
}

// StateMsg is one tick.
type StateMsg struct {
	Type       string        `json:"type"`
	T          float64       `json:"t"`
	Left       float64       `json:"left"` // seconds in the phase
	Phase      Phase         `json:"phase"`
	HalfW      float64       `json:"halfW"`
	HalfH      float64       `json:"halfH"`
	Players    []PlayerState `json:"players"`
	Boomerangs []BoomState   `json:"boomerangs"`
	Shrooms    []Shroom      `json:"shrooms,omitempty"` // the clients show a shroom to its owner and to watchers only
	Rockets    []Rocket      `json:"rockets,omitempty"`
	Bolts      []Bolt        `json:"bolts,omitempty"`
	Blasts     []Blast       `json:"blasts,omitempty"`   // explosions, drawn for a moment
	Crab       *Crab         `json:"crab,omitempty"`     // the colosseum's crab, when out (crab.go)
	Cans       []Can         `json:"cans,omitempty"`     // the alley's trash cans (trash.go)
	Rifts      []Rift        `json:"rifts,omitempty"`    // void rifts about to burst (hazards.go)
	Gates      []Gate        `json:"gates,omitempty"`    // the forge's crossings
	Peels      []Peel        `json:"peels,omitempty"`    // banana peels on the floor
	Boat       *Boat         `json:"boat,omitempty"`     // the tide cave's boat (hazards.go)
	Treasure   *Treasure     `json:"treasure,omitempty"` // Krakens waiting in the middle (hazards.go)
	Ball       *Ball         `json:"ball,omitempty"`     // Shurima's spiked ball (ball.go)
	Events     []Event       `json:"events,omitempty"`
}

// EndMsg closes a match.
type EndMsg struct {
	Type     string `json:"type"`
	Room     int    `json:"room"`
	Winner   int64  `json:"winner"` // 0: a draw
	Won      int64  `json:"won"`    // what the winner got
	Draw     bool   `json:"draw"`
	Training bool   `json:"training"` // a training room closed: nothing to show
}

// ErrorMsg is a refusal, by code.
type ErrorMsg struct {
	Type string `json:"type"`
	Code string `json:"code"`
}

// Snapshot renders the simulation for the clients.
func Snapshot(s *Sim) StateMsg {
	m := StateMsg{Type: "state", T: s.Time, Phase: s.Phase, HalfW: s.HalfW, HalfH: s.HalfH, Players: make([]PlayerState, 0, len(s.Players)), Boomerangs: []BoomState{}}
	switch s.Phase {
	case PhasePlay:
		m.Left = MatchTime - s.Time
	case PhaseSudden:
		m.Left = MatchTime + SuddenTime - s.Time
	}
	if m.Left < 0 {
		m.Left = 0
	}
	for _, p := range s.Players {
		m.Players = append(m.Players, PlayerState{ID: p.ID, X: p.X, Y: p.Y, Dir: p.Dir, Alive: p.Alive, Holding: p.Holding, Dashing: p.dash > 0, Slash: p.slash > 0, Kills: p.Kills, Rush: p.rush > 0 || p.stealth > 0, Windup: p.windup > 0, Cooldown: p.DashCooldownLeft(),
			Specials: p.Specials, SpecialCd: p.specialCd / SpecialCooldown, Spin: p.spin > 0, Shield: p.shield > 0, Stealth: p.Hidden(), Slipping: p.slip > 0, Slow: p.slow > 0})
	}
	for _, b := range s.Boomerangs {
		m.Boomerangs = append(m.Boomerangs, BoomState{Owner: b.Owner, X: b.X, Y: b.Y, Returning: b.Returning, Stopped: b.Stopped, Big: b.ricochet})
	}
	for _, sh := range s.Shrooms {
		m.Shrooms = append(m.Shrooms, *sh)
	}
	for _, r := range s.Rockets {
		m.Rockets = append(m.Rockets, *r)
	}
	for _, b := range s.Bolts {
		m.Bolts = append(m.Bolts, *b)
	}
	for _, b := range s.Blasts {
		m.Blasts = append(m.Blasts, *b)
	}
	for _, c := range s.Cans {
		m.Cans = append(m.Cans, *c)
	}
	for _, r := range s.Rifts {
		m.Rifts = append(m.Rifts, *r)
	}
	for _, g := range s.Gates {
		m.Gates = append(m.Gates, *g)
	}
	for _, pe := range s.Peels {
		m.Peels = append(m.Peels, *pe)
	}
	if s.Crab != nil {
		c := *s.Crab
		m.Crab = &c
	}
	if s.Boat != nil {
		b := *s.Boat
		m.Boat = &b
	}
	if s.Treasure != nil {
		t := *s.Treasure
		m.Treasure = &t
	}
	if s.Ball != nil {
		b := *s.Ball
		m.Ball = &b
	}
	if len(s.Events) > 0 {
		m.Events = append([]Event(nil), s.Events...)
	}
	return m
}
