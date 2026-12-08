package arena

import (
	"math"
	"slices"
)

// The champions' specials (docs/arena.md, Specials; milestone 3): one per
// champion, Q on the keyboard, SpecialUses per match with SpecialCooldown
// between two. Each is a few lines on the simulation; the clients draw
// what the state carries (spin, shield, stealth, bolts, shrooms, rockets).
const (
	SpecialUses     = 2
	TeemoUses       = 3 // the user, 2026-12-07: "vamos deixar ele usar 3"
	SpecialCooldown = 5.0

	SpinTime    = 2.0  // Garen: seconds spinning, killing on touch, deflecting boomerangs
	SpinSpeed   = 0.8  // × PlayerSpeed while spinning
	SpinToss    = 2.0  // metres a shielded player touching the spin is thrown
	BoltSpeed   = 9.8  // Vel'Koz: his Q, a bolt straight ahead (14 until patch 1.2: "reduz a velocidade em 30%")...
	BoltRange   = 14.0 // ...that, at the end of its path, splits in a T (8 m, then 11 on 2026-12-07, then 14 with patch 1.2: "aumenta mais o range")
	BoltArm     = 10.0 // metres each arm of the T flies (6, then 8 on 2026-12-07)
	BoltRadius  = 0.35
	ShroomLife  = 20.0 // Teemo: seconds the shroom waits (the user, 2026-12-07: 20 s)
	ShroomArm   = 0.5  // seconds before it is live
	ShroomReach = 0.7  // metres from its centre that set it off
	RocketSpeed = 16.8 // Jinx: m/s (12 until patch 1.2: "aumenta a velocidade da ult em 40%", the user, 2026-12-08)
	RocketLife  = 2.5  // seconds before it blows on its own
	RocketBlast = 1.5  // metres
	ShieldTime  = 2.0  // Sivir: seconds no damage lands (3 until the user's nerf of 2026-12-07)
	TeemoStill  = 1.0  // Teemo's passive: seconds standing still before she vanishes (2 s first, "1 s parado" the same day)
	StealthTime = 1.5  // Kai'Sa: seconds unseen and shielded ("3 s tá muito")
	StealthRush = 2.0  // Kai'Sa: m/s more while unseen (patch 1.2, the user, 2026-12-08: "quando ulta ganha +2 m/s")
	// Kai'Sa out of stealth by a blow: she shows at once and the slash,
	// punch or throw goes StealthWindup later (patch 1.2, the user,
	// 2026-12-08: "primeiro aparece e só depois de 0,7 s ela bate ou solta").
	StealthWindup = 0.7
	TeemoRush     = 4.0 // Teemo: m/s more for TeemoRushTime once out of hiding (patch 1.2: "+4 m/s durante 1 s")
	TeemoRushTime = 1.0
	BigBoom       = 1.6 // × BoomRadius for Sivir's shielded throws
	BlockShove    = 1.2 // metres two slashes that meet throw each other back
)

// usesFor is how many specials a champion gets a match.
func usesFor(champion string) int {
	if champion == ChampTeemo {
		return TeemoUses
	}
	return SpecialUses
}

// Specials by champion id (web/src/arena: CHAMPIONS).
const (
	ChampGaren  = "Garen"
	ChampVelkoz = "Velkoz"
	ChampSivir  = "Sivir"
	ChampTeemo  = "Teemo"
	ChampJinx   = "Jinx"
	ChampKaisa  = "Kaisa"
)

// HeroStats is a hero of the alley's movement, shown in the lobby's pick
// (the user, 2026-12-08: "mostrar o movespeed e o tamanho do dash; no
// futuro vamos ajustar individualmente"): walking speed and the ground a
// dash covers. All the same for now.
type HeroStats struct {
	Speed float64 `json:"speed"` // m/s
	Dash  float64 `json:"dash"`  // metres
}

// dashTicks is how many ticks a dash lasts: its distance is spread over them.
var dashTicks = math.Ceil(DashTime/Tick - 1e-9)

// baseStats: PlayerSpeed, and the dash as it always went — DashSpeed ×
// PlayerSpeed for dashTicks ticks (3 m).
var baseStats = HeroStats{Speed: PlayerSpeed, Dash: PlayerSpeed * DashSpeed * dashTicks * Tick}

// Heroes are the stats by champion id; one missing takes baseStats.
var Heroes = map[string]HeroStats{
	ChampGaren: baseStats, ChampVelkoz: baseStats, ChampSivir: baseStats,
	ChampTeemo: baseStats, ChampJinx: baseStats, ChampKaisa: baseStats,
}

func statsFor(champion string) HeroStats {
	if h, ok := Heroes[champion]; ok {
		return h
	}
	return baseStats
}

// Shroom is Teemo's trap on the floor.
type Shroom struct {
	ID       int64   `json:"id"`
	Owner    int64   `json:"owner"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Fresh    bool    `json:"fresh,omitempty"` // just planted: everyone sees it for ShroomShow (the user, 2026-12-07)
	life     float64 // seconds left
	arm      float64 // seconds before it is live
	ownerOff bool    // the owner has stepped off it: from then on it is hers to spring too
}

// ShroomShow is how long a planted shroom stays in everyone's sight.
const ShroomShow = 1.0

// Rocket is Jinx's, flying straight until it hits something or runs out.
type Rocket struct {
	ID     int64   `json:"id"`
	Owner  int64   `json:"owner"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	VX, VY float64
	life   float64
}

// Blast is an explosion: Jinx's rocket on a wall, a pillar, an enemy or
// its own fuse; Teemo's shroom going off. The flash is drawn BlastShow,
// then the ground burns BurnTime more (the user, 2026-12-07: "fica
// pegando fogo essa área"): whoever steps into the fire dies, the owner
// included (the user, 2026-12-07: "se a Jinx passar no próprio fogo ela
// também morre").
type Blast struct {
	ID     int64   `json:"id"`
	Owner  int64   `json:"owner"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	R      float64 `json:"r"`              // metres
	Burn   bool    `json:"burn"`           // the flash is over: flames on the ground
	Void   bool    `json:"void,omitempty"` // a rift's burst: purple, no fire (hazards.go)
	left   float64 // seconds still there
	skill  bool    // a rocket's or a shroom's: a spinning Garen tanks it (tank)
	spared []int64 // who tanked the hit that lit it: its fire spares them
}

const (
	BlastShow = 0.3 // the flash (0.45 until 2026-12-07)
	BurnTime  = 1.0 // the fire after it (1.5 before: it outlived the shields, the user: "o fogo mata alguns segundos depois")
)

func (s *Sim) blast(owner int64, x, y, r float64) *Blast {
	s.nextID++
	b := &Blast{ID: s.nextID, Owner: owner, X: x, Y: y, R: r, left: BlastShow + BurnTime}
	s.Blasts = append(s.Blasts, b)
	return b
}

// tickBlasts turns a flash into fire and burns whoever stands in it.
func (s *Sim) tickBlasts(dt float64) {
	kept := s.Blasts[:0]
	for _, b := range s.Blasts {
		b.left -= dt
		if b.left <= 0 {
			continue
		}
		b.Burn = !b.Void && b.left <= BurnTime
		if b.Burn {
			owner := s.player(b.Owner)
			for _, q := range s.Players {
				if !q.Alive || q.dash > 0 || slices.Contains(b.spared, q.ID) {
					continue
				}
				if math.Hypot(q.X-b.X, q.Y-b.Y) <= b.R*0.8 {
					if b.skill && s.tank(q, owner) {
						b.spared = append(b.spared, q.ID)
						continue
					}
					s.eliminate(q, owner, "fire")
				}
			}
		}
		kept = append(kept, b)
	}
	s.Blasts = kept
}

// Bolt is Vel'Koz's plasma: straight ahead for BoltRange, then it splits
// into two bolts at right angles (the T), each flying BoltArm. Anyone it
// touches dies.
type Bolt struct {
	ID     int64   `json:"id"`
	Owner  int64   `json:"owner"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	VX, VY float64
	left   float64 // metres still to fly
	split  bool    // an arm of the T (never splits again)
	spared []int64 // spinning Garens it hit (tank): it passes them by, its arms too
}

// useSpecial spends one use when the champion has one ready.
func (s *Sim) useSpecial(p *Player) {
	// Vel'Koz's Q pressed again while the bolt flies: it splits at once
	// (the user, 2026-12-07: "reapertado explode para os lados mais cedo").
	if p.Champion == ChampVelkoz {
		for _, b := range s.Bolts {
			if b.Owner == p.ID && !b.split && b.left > 0 {
				b.left = 0 // the next tick makes the T where it is
				return
			}
		}
	}
	if (p.Specials <= 0 && !s.Training) || p.specialCd > 0 || p.spin > 0 || (p.ID == DummyID && !s.Dummy.Special) {
		return // in training the uses never run out (the user, 2026-12-07)
	}
	switch p.Champion {
	case ChampGaren:
		p.spin = SpinTime
	case ChampVelkoz:
		s.nextID++
		dx, dy := math.Cos(p.Dir), math.Sin(p.Dir)
		s.Bolts = append(s.Bolts, &Bolt{ID: s.nextID, Owner: p.ID, X: p.X + dx*(PlayerRadius+BoltRadius), Y: p.Y + dy*(PlayerRadius+BoltRadius),
			VX: dx * BoltSpeed, VY: dy * BoltSpeed, left: BoltRange})
	case ChampSivir:
		// A shield; while it lasts her throws are bigger and bounce for free.
		p.shield = ShieldTime
	case ChampTeemo:
		s.nextID++
		s.Shrooms = append(s.Shrooms, &Shroom{ID: s.nextID, Owner: p.ID, X: p.X, Y: p.Y, Fresh: true, life: ShroomLife, arm: ShroomArm})
	case ChampJinx:
		s.nextID++
		dx, dy := math.Cos(p.Dir), math.Sin(p.Dir)
		s.Rockets = append(s.Rockets, &Rocket{ID: s.nextID, Owner: p.ID, X: p.X + dx*(PlayerRadius+0.3), Y: p.Y + dy*(PlayerRadius+0.3),
			VX: dx * RocketSpeed, VY: dy * RocketSpeed, life: RocketLife})
	case ChampKaisa:
		// Gone from the others' sight, and shielded, for a while.
		p.shield, p.stealth = StealthTime, StealthTime
	default:
		return // no special: nothing spent
	}
	if !s.Training {
		p.Specials--
	}
	p.specialCd = SpecialCooldown
	s.Events = append(s.Events, Event{Kind: "special", Player: p.ID})
}

// tickSpecials runs what the specials left behind: the spin's touch, the
// beams, the shrooms and the rockets.
func (s *Sim) tickSpecials(dt float64) {
	for _, p := range s.Players {
		p.specialCd = math.Max(0, p.specialCd-dt)
		p.shield = math.Max(0, p.shield-dt)
		p.stealth = math.Max(0, p.stealth-dt)
		if p.spin > 0 {
			p.spin = math.Max(0, p.spin-dt)
			if p.Alive {
				s.spinTouch(p)
			}
		}
	}
	s.tickBolts(dt)
	s.tickShrooms(dt)
	s.tickRockets(dt)
	s.tickBlasts(dt)
}

// spinTouch: a spinning Garen kills whoever touches the blade (a dash or a
// guard saves them) and deflects every boomerang near.
func (s *Sim) spinTouch(p *Player) {
	for _, q := range s.Players {
		if q == p || !q.Alive || q.dash > 0 || s.guarding(q) {
			continue
		}
		if math.Hypot(q.X-p.X, q.Y-p.Y) <= SlashRadius+PlayerRadius {
			if q.shield > 0 {
				// A shielded one (Sivir's, Kai'Sa's) takes no blow but is
				// thrown clear (the user, 2026-12-07: "bate nos bonecos de
				// shield, joga eles para longe").
				s.shove(q, p.X, p.Y, SpinToss)
				s.Events = append(s.Events, Event{Kind: "block", Player: q.ID, By: p.ID})
				continue
			}
			s.eliminate(q, p, "spin")
		}
	}
	if s.crabNear(p.X, p.Y, SlashRadius) {
		s.hitCrab(p.ID, p.X, p.Y)
	}
	if s.ballNear(p.X, p.Y, SlashRadius) {
		s.hitBall(p.ID, p.X, p.Y)
	}
	s.hitTrash(p, SlashRadius)
	s.parry(p, SlashRadius)
}

// tickBolts flies Vel'Koz's plasma: straight, then the T; a wall or a
// pillar ends a bolt; whoever it touches dies (a dash saves).
func (s *Sim) tickBolts(dt float64) {
	kept := s.Bolts[:0]
	var born []*Bolt
	for _, b := range s.Bolts {
		step := math.Min(BoltSpeed*dt, b.left)
		if v := math.Hypot(b.VX, b.VY); v > 0 {
			b.X += b.VX / v * step
			b.Y += b.VY / v * step
		}
		b.left -= step
		owner := s.player(b.Owner)
		for _, q := range s.Players {
			if q.ID == b.Owner || !q.Alive || q.dash > 0 || slices.Contains(b.spared, q.ID) {
				continue
			}
			if math.Hypot(q.X-b.X, q.Y-b.Y) <= PlayerRadius+BoltRadius {
				if s.tank(q, owner) {
					b.spared = append(b.spared, q.ID)
					continue
				}
				s.eliminate(q, owner, "bolt")
			}
		}
		blocked := math.Abs(b.X) > s.HalfW || math.Abs(b.Y) > s.HalfH
		for _, pl := range s.Map.Pillars {
			if math.Abs(b.X-pl.X) < pl.W/2+BoltRadius && math.Abs(b.Y-pl.Y) < pl.H/2+BoltRadius {
				blocked = true
			}
		}
		if blocked {
			continue
		}
		if b.left > 0 {
			kept = append(kept, b)
			continue
		}
		if !b.split {
			// The end of the path: the T, one arm each way.
			for _, side := range []float64{1, -1} {
				s.nextID++
				born = append(born, &Bolt{ID: s.nextID, Owner: b.Owner, X: b.X, Y: b.Y, VX: -b.VY * side, VY: b.VX * side, left: BoltArm, split: true, spared: slices.Clone(b.spared)})
			}
			s.Events = append(s.Events, Event{Kind: "bolt", Player: b.Owner})
		}
	}
	s.Bolts = append(kept, born...)
}

func (s *Sim) tickShrooms(dt float64) {
	kept := s.Shrooms[:0]
	for _, m := range s.Shrooms {
		m.life -= dt
		m.arm = math.Max(0, m.arm-dt)
		m.Fresh = ShroomLife-m.life < ShroomShow
		if m.life <= 0 {
			continue
		}
		sprung := false
		var tanked []int64 // spinning Garens it hit: they live, and its fire spares them
		if m.arm == 0 {
			owner := s.player(m.Owner)
			// The owner springs it too, once she has stepped off it (the
			// user, 2026-12-07: "se o Teemo passar no próprio cogumelo
			// ele também morre").
			if owner != nil && !m.ownerOff && math.Hypot(owner.X-m.X, owner.Y-m.Y) > ShroomReach+PlayerRadius {
				m.ownerOff = true
			}
			for _, q := range s.Players {
				if (q.ID == m.Owner && !m.ownerOff) || !q.Alive || q.dash > 0 {
					continue
				}
				if math.Hypot(q.X-m.X, q.Y-m.Y) <= ShroomReach {
					if s.tank(q, owner) {
						tanked = append(tanked, q.ID)
					} else {
						s.eliminate(q, owner, "fire")
					}
					sprung = true
				}
			}
		}
		if sprung {
			s.Events = append(s.Events, Event{Kind: "shroom", Player: m.Owner})
			b := s.blast(m.Owner, m.X, m.Y, ShroomReach+0.3)
			b.skill, b.spared = true, tanked
			continue
		}
		kept = append(kept, m)
	}
	s.Shrooms = kept
}

func (s *Sim) tickRockets(dt float64) {
	kept := s.Rockets[:0]
	for _, r := range s.Rockets {
		r.life -= dt
		r.X += r.VX * dt
		r.Y += r.VY * dt
		hit := r.life <= 0 || math.Abs(r.X) > s.HalfW-0.2 || math.Abs(r.Y) > s.HalfH-0.2
		for _, pl := range s.Map.Pillars {
			if math.Abs(r.X-pl.X) < pl.W/2+0.2 && math.Abs(r.Y-pl.Y) < pl.H/2+0.2 {
				hit = true
			}
		}
		for _, q := range s.Players {
			if q.ID != r.Owner && q.Alive && math.Hypot(q.X-r.X, q.Y-r.Y) <= PlayerRadius+0.3 {
				hit = true
			}
		}
		if !hit {
			kept = append(kept, r)
			continue
		}
		owner := s.player(r.Owner)
		var tanked []int64
		for _, q := range s.Players {
			if q.ID == r.Owner || !q.Alive || q.dash > 0 {
				continue
			}
			if math.Hypot(q.X-r.X, q.Y-r.Y) <= RocketBlast+PlayerRadius {
				if s.tank(q, owner) {
					tanked = append(tanked, q.ID)
					continue
				}
				s.eliminate(q, owner, "fire")
			}
		}
		s.Events = append(s.Events, Event{Kind: "boom", Player: r.Owner})
		b := s.blast(r.Owner, r.X, r.Y, RocketBlast)
		b.skill, b.spared = true, tanked
	}
	s.Rockets = kept
}

// shove throws q a distance away from (fromX, fromY).
func (s *Sim) shove(q *Player, fromX, fromY, metres float64) {
	dx, dy := q.X-fromX, q.Y-fromY
	d := math.Hypot(dx, dy)
	if d == 0 {
		dx, dy, d = math.Cos(q.Dir), math.Sin(q.Dir), 1
	}
	q.kb, q.kbX, q.kbY = PunchTime*metres/PunchPush, dx/d, dy/d
}
