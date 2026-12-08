package arena

import "math"

// Shurima's spiked ball (the user, 2026-12-08: "em Shurima, a cada 20 s
// sai da terra com animação uma bola de espinho girando aleatoriamente;
// bater joga a bola para o outro lado; ela gira andando durante 10 s e se
// enterra", after Rammus's Powerball): every BallEvery a ball rises out of
// the sand at a random spot (BallRise, harmless), rolls BallLife at
// BallSpeed — turning now and then, off walls, pillars and water — and
// sinks again (BallSink, harmless). Rolling, it kills whoever it touches
// (a dash or a shield saves; cause "spikes"), credited to the last who hit
// it. Any hit — a boomerang in flight (which bounces off), a slash, a
// punch, a spin — sends it rolling away from the hitter.
const (
	BallEvery  = 15.0 // seconds between balls, the first BallEvery in (20 at first; the user, 2026-12-08: "a cada 15 s")
	BallRise   = 1.0  // seconds coming out of the sand
	BallLife   = 15.0 // seconds rolling (10 at first: "aumenta a duração para 15 s")
	BallSink   = 0.8  // seconds going under
	BallSpeed  = 4.0  // m/s
	BallRadius = 0.6
	BallTurn   = 2.0 // seconds between its random turns
)

// Ball is the spiked ball on the state.
type Ball struct {
	ID    int64   `json:"id"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Dir   float64 `json:"dir"`   // radians, the way it rolls
	Phase string  `json:"phase"` // rise, roll, sink
	Left  float64 `json:"left"`  // seconds left in the phase
	hitBy int64   // the last player who hit it: its kills are theirs
	turn  float64 // seconds to the next random turn
}

func (s *Sim) tickBall(dt float64) {
	if !s.Map.Ball {
		return
	}
	b := s.Ball
	if b == nil {
		s.ballIn += dt
		if s.ballIn >= BallEvery {
			s.ballIn = 0
			s.riseBall()
		}
		return
	}
	b.Left -= dt
	switch b.Phase {
	case "rise":
		if b.Left <= 0 {
			b.Phase, b.Left, b.turn = "roll", BallLife, BallTurn
		}
	case "roll":
		if b.Left <= 0 {
			b.Phase, b.Left = "sink", BallSink
			return
		}
		b.turn -= dt
		if b.turn <= 0 {
			b.turn = BallTurn
			b.Dir += (s.rand01()*2 - 1) * math.Pi / 3 // up to 60° either way
		}
		s.rollBall(b, dt)
		// Boomerangs in flight send it away and bounce off it.
		for _, m := range s.Boomerangs {
			if m.Stopped || math.Hypot(m.X-b.X, m.Y-b.Y) > BallRadius+m.radius() {
				continue
			}
			s.hitBall(m.Owner, m.X-m.VX, m.Y-m.VY)
			if m.Returning {
				m.X, m.Y = b.X+(m.X-b.X)*1.2, b.Y+(m.Y-b.Y)*1.2
			} else {
				s.deflect(m)
			}
		}
		// The spikes.
		for _, q := range s.Players {
			if q.Alive && q.dash == 0 && math.Hypot(q.X-b.X, q.Y-b.Y) <= BallRadius+PlayerRadius*0.8 {
				s.eliminate(q, s.player(b.hitBy), "spikes")
			}
		}
	case "sink":
		if b.Left <= 0 {
			s.Ball = nil
		}
	}
}

// riseBall brings a ball up on open sand, clear of the players and the water.
func (s *Sim) riseBall() {
	var x, y float64
	for try := 0; try < 30; try++ {
		x = (s.rand01()*2 - 1) * (s.HalfW - 1.5)
		y = (s.rand01()*2 - 1) * (s.HalfH - 1.5)
		if s.ballClear(x, y) && s.nearestPlayer(x, y) > 3 {
			break
		}
	}
	s.nextID++
	s.Ball = &Ball{ID: s.nextID, X: x, Y: y, Dir: s.rand01() * 2 * math.Pi, Phase: "rise", Left: BallRise}
	s.Events = append(s.Events, Event{Kind: "ball"})
}

// ballClear: a ball can sit there — no water, no pillar.
func (s *Sim) ballClear(x, y float64) bool {
	if s.Map.InHole(x, y) {
		return false
	}
	for _, pl := range s.Map.Pillars {
		if math.Abs(x-pl.X) < pl.W/2+BallRadius && math.Abs(y-pl.Y) < pl.H/2+BallRadius {
			return false
		}
	}
	return true
}

func (s *Sim) nearestPlayer(x, y float64) float64 {
	best := math.Inf(1)
	for _, p := range s.Players {
		if p.Alive {
			best = math.Min(best, math.Hypot(p.X-x, p.Y-y))
		}
	}
	return best
}

// rollBall moves it a tick; a wall, a pillar or the water ahead turns it
// back on that axis.
func (s *Sim) rollBall(b *Ball, dt float64) {
	vx, vy := math.Cos(b.Dir)*BallSpeed*dt, math.Sin(b.Dir)*BallSpeed*dt
	if nx := b.X + vx; math.Abs(nx) > s.HalfW-BallRadius || !s.ballClear(nx, b.Y) {
		vx = -vx
	}
	if ny := b.Y + vy; math.Abs(ny) > s.HalfH-BallRadius || !s.ballClear(b.X+vx, ny) {
		vy = -vy
	}
	if s.ballClear(b.X+vx, b.Y+vy) {
		b.X += vx
		b.Y += vy
	}
	b.Dir = math.Atan2(vy, vx)
}

// hitBall: a hit from (fromX, fromY) sends the rolling ball the other way.
func (s *Sim) hitBall(by int64, fromX, fromY float64) {
	b := s.Ball
	if b == nil || b.Phase != "roll" {
		return
	}
	b.Dir = math.Atan2(b.Y-fromY, b.X-fromX)
	b.hitBy = by
	s.Events = append(s.Events, Event{Kind: "ballhit", By: by})
}

// ballNear: the rolling ball within reach of (x, y).
func (s *Sim) ballNear(x, y, reach float64) bool {
	b := s.Ball
	return b != nil && b.Phase == "roll" && math.Hypot(b.X-x, b.Y-y) <= reach+BallRadius
}
