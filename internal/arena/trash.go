package arena

import "math"

// The alley's trash (the user, 2026-12-07: "uns lixos no Beco do Kraken
// que, se bater, derruba casca de banana; 3 lixos no mapa, com spawn
// aleatório; você pode cortar a casca e jogar pra longe; quem pisar
// escorrega — dá um dash vulnerável — e fica lento por 2 s"). TrashCans
// cans land at random spots when the sim starts; any hit on a can — a
// boomerang in flight, a slash, a punch, a spin — knocks a peel out of
// it (CanEvery between two). A slash or a punch on a peel flings it
// PeelFling away. Stepping on a peel slips: a SlipDist slide in SlipTime
// with none of a dash's protection (a blade or a hole still kills), then
// SlowTime at SlowFactor speed.

const (
	TrashCans  = 2 // cans on a map with trash (3 until patch 1.2)
	CanRadius  = 0.45
	CanEvery   = 15.0      // seconds a can waits before it gives another peel (2 at first; the user: "1 a cada 15 s")
	MaxPeels   = TrashCans // on the floor at once: one per can
	PeelDrop   = 1.4       // metres a peel pops out of its can
	PeelReach  = 0.45
	PeelFling  = 4.0 // metres a slash or a punch sends a peel
	FlingTime  = 0.4
	SlipTime   = 0.25
	SlipDist   = 2.5
	SlowTime   = 2.0
	SlowFactor = 0.5
)

// Can is a trash can on the state: a round obstacle players walk around.
type Can struct {
	ID int64   `json:"id"`
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
	cd float64 // seconds before it gives another peel
}

// Peel is a banana peel on the floor, sliding when flung.
type Peel struct {
	ID      int64   `json:"id"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	VX, VY  float64
	sliding float64 // seconds of a fling left
	can     int64   // the can it came from: one of each can's on the floor at a time
}

// placeCans scatters the map's cans: on the floor, off the pillars and
// the holes, clear of the spawns and of each other.
func (s *Sim) placeCans() {
	m := s.Map
	for len(s.Cans) < m.Trash {
		var x, y float64
		ok := false
		for try := 0; try < 40 && !ok; try++ {
			x = (s.rand01()*2 - 1) * (m.Width/2 - 1.5)
			y = (s.rand01()*2 - 1) * (m.Height/2 - 1.5)
			// Off the two lanes through the middle: the path stays a path.
			ok = !m.InHole(x, y) && math.Abs(x) > 1.4 && math.Abs(y) > 1.4
			for _, pl := range m.Pillars {
				if math.Abs(x-pl.X) < pl.W/2+CanRadius+0.3 && math.Abs(y-pl.Y) < pl.H/2+CanRadius+0.3 {
					ok = false
				}
			}
			for _, sp := range m.Spawns {
				if math.Hypot(x-sp[0], y-sp[1]) < 2.2 {
					ok = false
				}
			}
			for _, c := range s.Cans {
				if math.Hypot(x-c.X, y-c.Y) < 2.5 {
					ok = false
				}
			}
		}
		if !ok {
			return // a crowded map keeps fewer cans
		}
		s.nextID++
		s.Cans = append(s.Cans, &Can{ID: s.nextID, X: x, Y: y})
	}
}

// canBox is a can as a pillar, for the pushes.
func canBox(c *Can) Pillar { return Pillar{c.X, c.Y, CanRadius * 2, CanRadius * 2} }

// tickTrash: the cans' waits, the peels' slides, boomerangs knocking
// peels out, and who steps on one.
func (s *Sim) tickTrash(dt float64) {
	if len(s.Cans) == 0 && len(s.Peels) == 0 {
		return
	}
	for _, c := range s.Cans {
		c.cd = math.Max(0, c.cd-dt)
		for _, b := range s.Boomerangs {
			if b.Stopped || math.Hypot(b.X-c.X, b.Y-c.Y) > BoomRadius+CanRadius {
				continue
			}
			sp := math.Hypot(b.VX, b.VY)
			if sp > 0 {
				s.dropPeel(c, b.VX/sp, b.VY/sp)
			}
			// Out of the can on the side it came from (it was put on the far
			// side, which sent it straight back in: the user, 2026-12-07,
			// "fica travado indo e voltando no lixo").
			if sp > 0 {
				b.X, b.Y = c.X-b.VX/sp*(BoomRadius+CanRadius+0.05), c.Y-b.VY/sp*(BoomRadius+CanRadius+0.05)
			}
			if b.Returning {
				slideOff(b, canBox(c)) // on the way home it rounds the can, as any obstacle
			} else {
				s.deflect(b)
			}
		}
	}
	for _, pe := range s.Peels {
		if pe.sliding > 0 {
			step := math.Min(dt, pe.sliding)
			pe.X += pe.VX * step
			pe.Y += pe.VY * step
			pe.sliding -= step
			pe.X = clamp(pe.X, -s.Map.Width/2+PeelReach, s.Map.Width/2-PeelReach)
			pe.Y = clamp(pe.Y, -s.Map.Height/2+PeelReach, s.Map.Height/2-PeelReach)
			for _, pl := range s.Map.Pillars {
				pushOut(&pe.X, &pe.Y, PeelReach, pl)
			}
			for _, c := range s.Cans {
				pushOut(&pe.X, &pe.Y, PeelReach, canBox(c))
			}
		}
	}
	// A peel that slid into a hole is gone.
	kept := s.Peels[:0]
	for _, pe := range s.Peels {
		if !s.inHole(pe.X, pe.Y) {
			kept = append(kept, pe)
		}
	}
	s.Peels = kept
	// Stepping on one: a slip. A dash hops it, as it hops a hole.
	for _, p := range s.Players {
		if !p.Alive || p.dash > 0 || p.slip > 0 || p.ID == DummyID && !s.Training {
			continue
		}
		for i, pe := range s.Peels {
			if pe.sliding > 0 || math.Hypot(p.X-pe.X, p.Y-pe.Y) > PeelReach+PlayerRadius*0.5 {
				continue
			}
			mx, my := p.input.MoveX, p.input.MoveY
			if mx == 0 && my == 0 {
				mx, my = math.Cos(p.Dir), math.Sin(p.Dir)
			}
			l := math.Hypot(mx, my)
			p.slip, p.slipX, p.slipY = SlipTime, mx/l, my/l
			p.slow = SlowTime
			p.still = 0
			s.Peels = append(s.Peels[:i], s.Peels[i+1:]...)
			s.Events = append(s.Events, Event{Kind: "slip", Player: p.ID})
			break
		}
	}
}

// dropPeel knocks a peel out of a can, tossed the way the hit went.
func (s *Sim) dropPeel(c *Can, dx, dy float64) {
	if c.cd > 0 || len(s.Peels) >= MaxPeels {
		return
	}
	for _, pe := range s.Peels {
		if pe.can == c.ID {
			return // this can's peel is still on the floor
		}
	}
	c.cd = CanEvery
	s.nextID++
	pe := &Peel{ID: s.nextID, X: c.X + dx*(CanRadius+PeelReach), Y: c.Y + dy*(CanRadius+PeelReach), can: c.ID}
	pe.VX, pe.VY, pe.sliding = dx*PeelDrop/FlingTime, dy*PeelDrop/FlingTime, FlingTime
	s.Peels = append(s.Peels, pe)
	s.Events = append(s.Events, Event{Kind: "can"})
}

// hitTrash is a slash, a punch or a spin by p within reach: cans give a
// peel away from p, peels fly away from p.
func (s *Sim) hitTrash(p *Player, reach float64) {
	for _, c := range s.Cans {
		dx, dy := c.X-p.X, c.Y-p.Y
		if d := math.Hypot(dx, dy); d <= reach+CanRadius {
			if d == 0 {
				dx, dy, d = math.Cos(p.Dir), math.Sin(p.Dir), 1
			}
			s.dropPeel(c, dx/d, dy/d)
		}
	}
	for _, pe := range s.Peels {
		dx, dy := pe.X-p.X, pe.Y-p.Y
		if d := math.Hypot(dx, dy); d <= reach+PeelReach {
			if d == 0 {
				dx, dy, d = math.Cos(p.Dir), math.Sin(p.Dir), 1
			}
			pe.VX, pe.VY, pe.sliding = dx/d*PeelFling/FlingTime, dy/d*PeelFling/FlingTime, FlingTime
			s.Events = append(s.Events, Event{Kind: "fling", Player: p.ID})
		}
	}
}
