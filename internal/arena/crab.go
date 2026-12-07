package arena

import "math"

// The colosseum's crab (the user, 2026-12-07: "um bicho que sai da jaula
// da parede a cada 15 s; se você bater nele ele explode depois de 2 s e
// deixa a área pegando fogo, mata"; "pode bater com qualquer coisa:
// bumerangue, corte, corte sem bumerangue; além de explodir, joga ele pra
// longe"; the reference: the Rift Scuttler with a C4 strapped on). It
// crawls out of the cage in the wall, wanders the sand, and any hit arms
// the charge and knocks it away; CrabFuse later it blows: everyone within
// CrabBlast dies (the one who hit it gets the kills, or dies too), and the
// ground burns as after Jinx's rocket. Then the cage waits CrabEvery again.

const (
	CrabEvery  = 5.0 // seconds between the cage opening and the next crab after a blast (15 at first; the user: "a cada 5 s")
	CrabFuse   = 1.0 // seconds from the hit to the blast (2 at first: "reduz pela metade")
	CrabRadius = 0.5 // metres, its shell
	CrabSpeed  = 1.6 // m/s, wandering
	CrabBlast  = 1.8 // metres: the blast's reach (the fire burns 80% of it)
	CrabPush   = 3.0 // metres a hit throws it
)

// Crab is the creature on the state.
type Crab struct {
	ID     int64   `json:"id"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Dir    float64 `json:"dir"`
	Armed  bool    `json:"armed"`          // hit: the C4 ticks
	Fuse   float64 `json:"fuse,omitempty"` // seconds left once armed
	hitBy  int64   // who armed it: their kills
	tx, ty float64 // where it wanders to
	kb     float64 // seconds of a shove left
	kbX    float64
	kbY    float64
}

// tickCrab runs the cage's clock, the crab's wandering, its boomerang
// hits and its fuse. Only maps with a cage have one.
func (s *Sim) tickCrab(dt float64) {
	if len(s.Map.Cages) == 0 {
		return
	}
	if s.Crab == nil {
		s.crabIn += dt
		if s.crabIn >= CrabEvery {
			s.crabIn = 0
			s.nextID++
			// The cages take turns (the user, 2026-12-07: "na esquerda e na
			// direita, revezando"). Out of the cage, a step into the arena,
			// facing the middle.
			cage := s.Map.Cages[s.cageNext%len(s.Map.Cages)]
			s.cageNext++
			x, y := cage[0], cage[1]
			if math.Abs(x) >= s.Map.Width/2-0.01 {
				x -= math.Copysign(1.2, x)
			} else {
				y -= math.Copysign(1.2, y)
			}
			s.Crab = &Crab{ID: s.nextID, X: x, Y: y, Dir: math.Atan2(-y, -x)}
			s.crabTarget()
			s.Events = append(s.Events, Event{Kind: "crab"})
		}
		return
	}
	c := s.Crab
	if c.kb > 0 {
		step := math.Min(dt, c.kb)
		c.X += c.kbX * CrabPush / PunchTime * step
		c.Y += c.kbY * CrabPush / PunchTime * step
		c.kb -= step
	} else if !c.Armed { // armed, it freezes where it landed, ticking
		dx, dy := c.tx-c.X, c.ty-c.Y
		if d := math.Hypot(dx, dy); d < 0.3 {
			s.crabTarget()
		} else {
			c.X += dx / d * CrabSpeed * dt
			c.Y += dy / d * CrabSpeed * dt
			c.Dir = math.Atan2(dy, dx)
		}
	}
	c.X = clamp(c.X, -s.Map.Width/2+CrabRadius, s.Map.Width/2-CrabRadius)
	c.Y = clamp(c.Y, -s.Map.Height/2+CrabRadius, s.Map.Height/2-CrabRadius)
	for _, pl := range s.Map.Pillars {
		pushOut(&c.X, &c.Y, CrabRadius, pl)
	}
	// A boomerang in flight hits it: armed, thrown along the throw; the
	// boomerang bounces off as off a wall.
	for _, b := range s.Boomerangs {
		if b.Stopped || math.Hypot(b.X-c.X, b.Y-c.Y) > BoomRadius+CrabRadius {
			continue
		}
		if b.Returning {
			// On its way home it arms the crab once and flies on (a bounce
			// would steer it back into the crab every tick).
			if !c.Armed {
				s.hitCrab(b.Owner, b.X, b.Y)
			}
			continue
		}
		if sp := math.Hypot(b.VX, b.VY); sp > 0 {
			s.hitCrab(b.Owner, c.X-b.VX/sp, c.Y-b.VY/sp)
		} else {
			s.hitCrab(b.Owner, b.X, b.Y)
		}
		s.deflect(b)
	}
	if c.Armed {
		c.Fuse -= dt
		if c.Fuse <= 0 {
			s.crabBoom()
		}
	}
}

// crabTarget picks where the crab wanders next: a point on the sand,
// never in a pit.
func (s *Sim) crabTarget() {
	c := s.Crab
	for i := 0; i < 8; i++ {
		x := (s.rand01()*2 - 1) * (s.Map.Width/2 - 1.5)
		y := (s.rand01()*2 - 1) * (s.Map.Height/2 - 1.5)
		if !s.Map.InHole(x, y) {
			c.tx, c.ty = x, y
			return
		}
	}
	c.tx, c.ty = 0, 0
}

// hitCrab arms the C4 (the fuse starts over on every hit) and throws the
// crab away from (fromX, fromY); by is who hit it.
func (s *Sim) hitCrab(by int64, fromX, fromY float64) {
	c := s.Crab
	if c == nil {
		return
	}
	dx, dy := c.X-fromX, c.Y-fromY
	d := math.Hypot(dx, dy)
	if d == 0 {
		dx, dy, d = math.Cos(c.Dir), math.Sin(c.Dir), 1
	}
	c.kb, c.kbX, c.kbY = PunchTime, dx/d, dy/d
	c.Armed, c.Fuse, c.hitBy = true, CrabFuse, by
	s.Events = append(s.Events, Event{Kind: "crabhit", By: by})
}

// crabBoom: the C4 goes off — everyone in reach dies, the hitter's kills
// (or their own death), and the ground burns.
func (s *Sim) crabBoom() {
	c := s.Crab
	owner := s.player(c.hitBy)
	for _, q := range s.Players {
		if !q.Alive || q.dash > 0 {
			continue
		}
		if math.Hypot(q.X-c.X, q.Y-c.Y) <= CrabBlast+PlayerRadius {
			s.eliminate(q, owner, "fire")
		}
	}
	s.Events = append(s.Events, Event{Kind: "crabboom", By: c.hitBy})
	s.blast(c.hitBy, c.X, c.Y, CrabBlast)
	s.Crab = nil
	s.crabIn = 0
}

// crabNear reports the crab within reach of (x, y), for a slash, a
// punch or a spin.
func (s *Sim) crabNear(x, y, reach float64) bool {
	return s.Crab != nil && math.Hypot(s.Crab.X-x, s.Crab.Y-y) <= reach+CrabRadius
}
