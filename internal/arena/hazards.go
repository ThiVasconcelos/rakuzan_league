package arena

import "math"

// Map hazards (the user, 2026-12-07): in Vel'Koz's pit a **void rift** —
// "cai um círculo roxo que explode de energia tipo o E do Vel'Koz; mostra
// que vai cair ali e 3 s depois sai a explosão roxa; a cada 8 s cai um;
// 3× o hitbox dos bonecos" — and in Ornn's forge **lava gates** — "fica
// fechando as passagens aleatoriamente": a crossing floods with lava for a
// while, warned first.

const (
	RiftEvery  = 8.0 // seconds between rifts
	RiftWarn   = 3.0 // seconds the mark shows before the burst
	RiftRadius = PlayerRadius * 3

	GateEvery  = 6.0 // seconds between a crossing closing and the next
	GateWarn   = 1.5 // seconds the crossing glows before the lava
	GateClosed = 4.0 // seconds it stays lava
)

// Rift is a void rift on the state: where it will burst and in how long.
type Rift struct {
	ID   int64   `json:"id"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	R    float64 `json:"r"`
	Left float64 `json:"left"` // seconds to the burst
}

// Gate is a forge crossing: open, warning, or closed (lava).
type Gate struct {
	ID    int64   `json:"id"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	W     float64 `json:"w"`
	H     float64 `json:"h"`
	Phase string  `json:"phase"` // open, warn, closed
	Left  float64 `json:"left,omitempty"`
}

// inHole is a hole of the map or a closed gate: a player's centre over
// one falls (fall), a peel over one is gone.
func (s *Sim) inHole(x, y float64) bool {
	if s.onBoat(x, y) {
		return false // on the tide cave's boat: afloat
	}
	if s.Map.InHole(x, y) {
		return true
	}
	for _, g := range s.Gates {
		if g.Phase == "closed" && math.Abs(x-g.X) < g.W/2 && math.Abs(y-g.Y) < g.H/2 {
			return true
		}
	}
	return false
}

func (s *Sim) tickHazards(dt float64) {
	s.tickBall(dt)
	if s.Map.Rifts {
		s.riftIn += dt
		if s.riftIn >= RiftEvery {
			s.riftIn = 0
			s.nextID++
			var x, y float64
			for try := 0; try < 20; try++ {
				x = (s.rand01()*2 - 1) * (s.Map.Width/2 - RiftRadius)
				y = (s.rand01()*2 - 1) * (s.Map.Height/2 - RiftRadius)
				if !s.Map.InHole(x, y) {
					break
				}
			}
			s.Rifts = append(s.Rifts, &Rift{ID: s.nextID, X: x, Y: y, R: RiftRadius, Left: RiftWarn})
			s.Events = append(s.Events, Event{Kind: "rift"})
		}
		kept := s.Rifts[:0]
		for _, r := range s.Rifts {
			r.Left -= dt
			if r.Left > 0 {
				kept = append(kept, r)
				continue
			}
			// The burst: the void takes whoever stands in the circle.
			for _, q := range s.Players {
				if q.Alive && q.dash == 0 && math.Hypot(q.X-r.X, q.Y-r.Y) <= r.R+PlayerRadius*0.5 {
					s.eliminate(q, nil, "void")
				}
			}
			s.nextID++
			s.Blasts = append(s.Blasts, &Blast{ID: s.nextID, X: r.X, Y: r.Y, R: r.R, Void: true, left: BlastShow})
			s.Events = append(s.Events, Event{Kind: "riftboom"})
		}
		s.Rifts = kept
	}
	if len(s.Gates) > 0 {
		busy := false
		for _, g := range s.Gates {
			if g.Phase == "open" {
				continue
			}
			busy = true
			g.Left -= dt
			if g.Left > 0 {
				continue
			}
			if g.Phase == "warn" {
				g.Phase, g.Left = "closed", GateClosed
				s.Events = append(s.Events, Event{Kind: "gate"})
			} else {
				g.Phase, g.Left = "open", 0
			}
		}
		if !busy {
			s.gateIn += dt
			if s.gateIn >= GateEvery {
				s.gateIn = 0
				g := s.Gates[int(s.rand01()*float64(len(s.Gates)))%len(s.Gates)]
				g.Phase, g.Left = "warn", GateWarn
			}
		}
	}
}

// The tide cave's boat (patch 1.2; the user, 2026-12-08: "um barquinho
// relativamente rápido que dê para se movimentar bem, um bote, que passa
// de um lado pro outro"): it crosses the pool between its two docks at
// BoatSpeed and waits BoatDock at each; whoever stands on it rides along
// and does not fall, and may walk about on its deck. Boomerangs fly over.
const (
	BoatSpeed = 3.5 // m/s
	BoatDock  = 1.0 // seconds at each dock
)

// Ferry is a map's boat: its two docks (centres) and its deck.
type Ferry struct {
	A, B [2]float64
	W, H float64
}

// Boat is the boat on the state: where its deck is.
type Boat struct {
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	W    float64 `json:"w"`
	H    float64 `json:"h"`
	to   int     // the dock it heads for: 0 A, 1 B
	wait float64 // seconds left at a dock
}

// onBoat: a point on the boat's deck.
func (s *Sim) onBoat(x, y float64) bool {
	b := s.Boat
	return b != nil && math.Abs(x-b.X) <= b.W/2 && math.Abs(y-b.Y) <= b.H/2
}

// tickBoat moves the boat toward its dock and carries those aboard.
func (s *Sim) tickBoat(dt float64) {
	b := s.Boat
	if b == nil {
		return
	}
	if b.wait > 0 {
		b.wait = math.Max(0, b.wait-dt)
		return
	}
	dock := s.Map.Ferry.A
	if b.to == 1 {
		dock = s.Map.Ferry.B
	}
	dx, dy := dock[0]-b.X, dock[1]-b.Y
	d := math.Hypot(dx, dy)
	step := math.Min(BoatSpeed*dt, d)
	var mx, my float64
	if d > 0 {
		mx, my = dx/d*step, dy/d*step
	}
	for _, p := range s.Players {
		if p.Alive && s.onBoat(p.X, p.Y) {
			p.X += mx
			p.Y += my
		}
	}
	b.X += mx
	b.Y += my
	if step >= d {
		b.to ^= 1
		b.wait = BoatDock
	}
}

// The treasure (the user, 2026-12-08: "no centro de Águas de Sentina tem 5
// Krakens"): a pile of TreasureKrakens in the middle of a map that has one;
// the first player to touch it takes it, once a match, paid at the end
// with the rest, won or lost. Training leaves it out: nothing is paid.
const TreasureKrakens = 5

// Treasure is the pile on the state.
type Treasure struct {
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Krakens int64   `json:"krakens"`
}

// takeTreasure: the first live player to touch the pile takes it.
func (s *Sim) takeTreasure() {
	t := s.Treasure
	if t == nil {
		return
	}
	if s.Training {
		s.Treasure = nil // training and the temple pay nothing: no pile
		return
	}
	for _, p := range s.Players {
		if !p.Alive || p.ID < 0 || math.Hypot(p.X-t.X, p.Y-t.Y) > PlayerRadius+0.3 {
			continue
		}
		if s.Loot == nil {
			s.Loot = map[int64]int64{}
		}
		s.Loot[p.ID] += t.Krakens
		s.Treasure = nil
		s.Events = append(s.Events, Event{Kind: "treasure", Player: p.ID})
		return
	}
}
