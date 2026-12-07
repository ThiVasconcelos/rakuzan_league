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
