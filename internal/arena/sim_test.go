package arena

import (
	"math"
	"testing"
)

func steps(s *Sim, n int) {
	for i := 0; i < n; i++ {
		s.Step()
	}
}

// fullThrow throws: a click, at full speed (patch 1.2).
func fullThrow(s *Sim, id int64, ax, ay float64) {
	s.SetInput(id, Input{AimX: ax, AimY: ay, Throw: true})
	s.Step()
}

func has(s *Sim, kind string) bool {
	for _, e := range s.Events {
		if e.Kind == kind {
			return true
		}
	}
	return false
}

// A throw across open ground hits and eliminates; the thrower wins.
func TestThrowKills(t *testing.T) {
	s := New([]int64{1, 2})
	a, b := s.Players[0], s.Players[1]
	a.X, a.Y, b.X, b.Y = -3, 0, 3, 0
	s.SetInput(1, Input{AimX: 1, Throw: true})
	s.Step()
	if a.Holding || len(s.Boomerangs) != 1 || !has(s, "throw") {
		t.Fatalf("after the throw: holding %v, boomerangs %d, events %v", a.Holding, len(s.Boomerangs), s.Events)
	}
	for i := 0; i < 60 && s.Phase != PhaseOver; i++ {
		s.Step()
	}
	if b.Alive || s.Winner != 1 || a.Kills != 1 {
		t.Errorf("target alive %v, winner %d, kills %d", b.Alive, s.Winner, a.Kills)
	}
}

// The boomerang bounces off the wall and comes back on its own; the
// owner catches it.
func TestBounceAndCatch(t *testing.T) {
	s := New([]int64{1, 2})
	a := s.Players[0]
	a.X, a.Y = 0, 0
	s.Players[1].X, s.Players[1].Y = 0, -4 // out of the way
	fullThrow(s, 1, 0, 1)                  // a tap would fall on the bounce
	bounced, caught := false, false
	for i := 0; i < 120; i++ {
		s.Step()
		if has(s, "bounce") {
			bounced = true
		}
		if has(s, "catch") {
			caught = true
			break
		}
	}
	if !bounced || !caught || !a.Holding || len(s.Boomerangs) != 0 {
		t.Errorf("bounced %v, caught %v, holding %v, boomerangs %d", bounced, caught, a.Holding, len(s.Boomerangs))
	}
}

// Recall turns the boomerang back at once.
func TestRecall(t *testing.T) {
	s := New([]int64{1, 2})
	s.Players[0].X, s.Players[0].Y = -6, 0
	s.Players[1].X, s.Players[1].Y = 0, -4
	s.SetInput(1, Input{AimX: 1, Throw: true})
	steps(s, 5)
	s.SetInput(1, Input{Recall: true})
	s.Step()
	if !s.Boomerangs[0].Returning || s.Boomerangs[0].VX >= 0 {
		t.Errorf("after recall: returning %v, vx %.1f", s.Boomerangs[0].Returning, s.Boomerangs[0].VX)
	}
}

// The recall is a click (patch 1.2): the boomerang turns home at once,
// at full speed, and keeps coming with the button let go.
func TestRecallClick(t *testing.T) {
	s := New([]int64{1, 2})
	s.Cans = nil
	a := s.Players[0]
	a.X, a.Y, s.Players[1].X, s.Players[1].Y = -6, 0, 0, -4
	fullThrow(s, 1, 1, 0)
	steps(s, 5)
	s.SetInput(1, Input{Recall: true})
	s.Step()
	bm := s.Boomerangs[0]
	if !bm.Returning || bm.VX >= 0 || math.Hypot(bm.VX, bm.VY) != BoomSpeed {
		t.Fatalf("after the click: returning %v, vx %.1f (want full speed toward a)", bm.Returning, bm.VX)
	}
	for i := 0; i < 60 && !a.Holding; i++ {
		s.Step()
	}
	if !a.Holding {
		t.Errorf("the recalled boomerang never came home: %+v", bm)
	}
}

// Holding the boomerang, the slash button kills an enemy within reach
// and keeps the boomerang; a throw near an enemy is still a throw.
func TestSlash(t *testing.T) {
	s := New([]int64{1, 2})
	a, b := s.Players[0], s.Players[1]
	a.X, a.Y, b.X, b.Y = 0, 0, 1.2, 0
	s.SetInput(1, Input{AimX: 1, Slash: true})
	s.Step()
	if b.Alive || !a.Holding || !has(s, "slash") || len(s.Boomerangs) != 0 {
		t.Errorf("slash: target alive %v, holding %v, events %v, boomerangs %d", b.Alive, a.Holding, s.Events, len(s.Boomerangs))
	}
	s2 := New([]int64{1, 2})
	s2.Players[0].X, s2.Players[0].Y, s2.Players[1].X, s2.Players[1].Y = 0, 0, 1.2, 0
	s2.SetInput(1, Input{AimX: 1, Throw: true})
	s2.Step()
	if !has(s2, "throw") || s2.Players[0].Holding {
		t.Errorf("a throw near an enemy should throw: events %v", s2.Events)
	}
}

// Empty-handed, the same button is a punch: the enemy is shoved away,
// alive.
func TestPunch(t *testing.T) {
	s := New([]int64{1, 2})
	a, b := s.Players[0], s.Players[1]
	a.X, a.Y, b.X, b.Y = 0, 0, 1.0, 0
	s.SetInput(1, Input{AimX: 0, AimY: 1, Throw: true}) // the boomerang leaves
	s.Step()
	s.SetInput(1, Input{Slash: true})
	s.Step()
	if !has(s, "punch") || !b.Alive {
		t.Fatalf("punch: events %v, alive %v", s.Events, b.Alive)
	}
	for i := 0; i < 10; i++ {
		s.Step()
	}
	if b.X < 1.0+PunchPush*0.9 {
		t.Errorf("shoved to x = %.2f, want about %.2f", b.X, 1.0+PunchPush)
	}
}

// A slash knocks an incoming boomerang back the way it came.
func TestSlashParries(t *testing.T) {
	s := New([]int64{1, 2})
	a, b := s.Players[0], s.Players[1]
	a.X, a.Y, b.X, b.Y = -4, 0, 4, 0
	s.SetInput(2, Input{AimX: -1, Throw: true})
	s.Step()
	// Wait until the boomerang is within slash reach of a, then slash.
	for i := 0; i < 60; i++ {
		bm := s.Boomerangs[0]
		if math.Hypot(bm.X-a.X, bm.Y-a.Y) <= SlashRadius+BoomRadius {
			break
		}
		s.Step()
	}
	s.SetInput(1, Input{AimX: 1, Slash: true})
	s.Step()
	if !a.Alive || !has(s, "slash") || s.Boomerangs[0].VX <= 0 {
		t.Errorf("parry: alive %v, events %v, vx %.1f", a.Alive, s.Events, s.Boomerangs[0].VX)
	}
}

// The slash is a guard while its arc shows: a slash on a guarding player
// is blocked, a boomerang reaching a guarding player is deflected, and a
// punch guards nothing.
func TestGuard(t *testing.T) {
	// Two slashes at once: both block, both live.
	s := New([]int64{1, 2})
	a, b := s.Players[0], s.Players[1]
	a.X, a.Y, b.X, b.Y = 0, 0, 1.2, 0
	s.SetInput(1, Input{AimX: 1, Slash: true})
	s.SetInput(2, Input{AimX: -1, Slash: true})
	s.Step()
	if !a.Alive || !b.Alive || !has(s, "block") {
		t.Errorf("mutual slash: alive %v %v, events %v", a.Alive, b.Alive, s.Events)
	}
	// A guards (slash into the void), B slashes a tick later: blocked.
	s = New([]int64{1, 2})
	a, b = s.Players[0], s.Players[1]
	a.X, a.Y, b.X, b.Y = 0, 0, 3, 0
	s.SetInput(1, Input{AimX: 1, Slash: true})
	s.Step()
	b.X = 1.2
	s.SetInput(2, Input{AimX: -1, Slash: true})
	s.Step()
	if !a.Alive || !has(s, "block") {
		t.Errorf("guarded slash: alive %v, events %v", a.Alive, s.Events)
	}
	// A guards as B's boomerang arrives: deflected, A lives.
	s = New([]int64{1, 2})
	a, b = s.Players[0], s.Players[1]
	a.X, a.Y, b.X, b.Y = -4, 0, 4, 0
	s.SetInput(2, Input{AimX: -1, Throw: true})
	s.Step()
	for i := 0; i < 60 && math.Hypot(s.Boomerangs[0].X-a.X, s.Boomerangs[0].Y-a.Y) > SlashRadius+BoomRadius+1; i++ {
		s.Step()
	}
	s.SetInput(1, Input{AimX: 1, Slash: true}) // too far to parry on the press; the guard does it
	s.Step()
	for i := 0; i < 6; i++ {
		s.Step()
	}
	if !a.Alive || s.Boomerangs[0].VX <= 0 {
		t.Errorf("guard vs boomerang: alive %v, vx %.1f, events %v", a.Alive, s.Boomerangs[0].VX, s.Events)
	}
	// Empty-handed, the punch guards nothing: the boomerang kills.
	s = New([]int64{1, 2})
	a, b = s.Players[0], s.Players[1]
	a.X, a.Y, b.X, b.Y = -4, 0, 4, 0
	a.Holding = false // empty-handed, with no boomerang of A's about to clash
	s.SetInput(2, Input{AimX: -1, Throw: true})
	s.Step()
	for i := 0; i < 90 && a.Alive; i++ {
		s.SetInput(1, Input{AimX: 1, Slash: true})
		s.Step()
	}
	if a.Alive {
		t.Errorf("punching should not block a boomerang: events %v", s.Events)
	}
}

// The throw is a click (patch 1.2): full speed at once, bounces cost
// nothing, and it comes home on its own.
func TestThrowComesHome(t *testing.T) {
	s := New([]int64{1, 2})
	s.Cans = nil
	a, b := s.Players[0], s.Players[1]
	a.X, a.Y, b.X, b.Y = 4, 0, 0, -4
	s.SetInput(1, Input{AimX: 1, Throw: true})
	s.Step()
	if bm := s.Boomerangs[0]; math.Hypot(bm.VX, bm.VY) != BoomSpeed {
		t.Fatalf("a click should throw at full speed: %+v", bm)
	}
	bounces, caught := 0, false
	for i := 0; i < 150 && !caught; i++ {
		s.Step()
		if has(s, "bounce") {
			bounces++
		}
		if has(s, "drop") {
			t.Fatalf("a boomerang fell after %d bounces", bounces)
		}
		caught = has(s, "catch")
	}
	if bounces < 1 || !caught || !a.Holding {
		t.Errorf("bounces %d (want 1+), caught %v", bounces, caught)
	}
}

// On its way home a boomerang rounds an obstacle (slideOff): neither
// stopped against it nor through it, and in hand well before HomeGhost.
func TestHomeRoundsObstacle(t *testing.T) {
	m := Maps[0]
	m.Pillars = []Pillar{{X: 0, Y: 0, W: 1, H: 3}}
	s := NewOn(&m, []int64{1, 2})
	s.Cans = nil
	a, b := s.Players[0], s.Players[1]
	a.X, a.Y, b.X, b.Y = -4, 0, 0, 5
	a.Holding = false
	s.Boomerangs = []*Boomerang{{Owner: 1, X: 4, Y: 0, Returning: true, flight: BoomFlight}}
	for i := 0; i < int(HomeGhost/Tick) && !a.Holding; i++ {
		s.Step()
		if len(s.Boomerangs) == 1 {
			bm := s.Boomerangs[0]
			if bm.Stopped || (math.Abs(bm.X) < 0.5+BoomRadius-0.01 && math.Abs(bm.Y) < 1.5+BoomRadius-0.01) {
				t.Fatalf("the boomerang stopped or went through: %+v", bm)
			}
		}
	}
	if !a.Holding {
		t.Errorf("the boomerang never came home round the pillar: %+v", s.Boomerangs)
	}
	// One lying on the floor (two that met in the air): the recall lifts it.
	s.Boomerangs = []*Boomerang{{Owner: 1, X: 4, Y: 3, Stopped: true}}
	a.Holding = false
	s.SetInput(1, Input{Recall: true})
	for i := 0; i < 60 && !a.Holding; i++ {
		s.Step()
	}
	if !a.Holding {
		t.Errorf("the recall should bring the fallen boomerang back")
	}
}

// Dashing through a boomerang: invulnerable, and the dash moves faster.
func TestDash(t *testing.T) {
	s := New([]int64{1, 2})
	a, b := s.Players[0], s.Players[1]
	a.X, a.Y, b.X, b.Y = -2, 0, 4, 0
	s.SetInput(2, Input{AimX: -1, Throw: true})
	s.Step()
	for i := 0; i < 60; i++ {
		bm := s.Boomerangs[0]
		if bm.X-a.X < 1.6 { // the next step would not hit yet (0.47 m a tick, 0.7 m to touch)
			break
		}
		s.Step()
	}
	before := a.X
	s.SetInput(1, Input{MoveX: 1, Dash: true})
	s.Step()
	if a.X-before < PlayerSpeed*Tick*2 {
		t.Errorf("dash moved %.2f, want more than a run's %.2f", a.X-before, PlayerSpeed*Tick)
	}
	for i := 0; i < 6; i++ {
		s.SetInput(1, Input{MoveX: 1})
		s.Step()
	}
	if !a.Alive {
		t.Errorf("the dash should pass through the boomerang")
	}
	if a.cooldown <= 0 {
		t.Errorf("no cooldown after the dash")
	}
}

// Nobody dies: at the bell the most kills wins; with no kills, sudden
// death closes the walls, and whoever stands outside dies.
func TestClockAndSuddenDeath(t *testing.T) {
	s := New([]int64{1, 2})
	s.Players[0].X, s.Players[0].Y = -7, 0
	s.Players[1].X, s.Players[1].Y = 0, 0
	n := int(MatchTime/Tick) + 1
	steps(s, n)
	if s.Phase != PhaseSudden {
		t.Fatalf("phase after the bell = %s, want sudden death", s.Phase)
	}
	// The player by the wall stands still and dies as the zone closes in;
	// the one in the middle wins.
	for i := 0; i < int(SuddenTime/Tick)+2 && s.Phase != PhaseOver; i++ {
		s.Step()
	}
	if s.Phase != PhaseOver || s.Winner != 2 {
		t.Errorf("after sudden death: phase %s, winner %d; want player 2", s.Phase, s.Winner)
	}
}

// Both in the middle, no kills: sudden death ends in a draw.
func TestDraw(t *testing.T) {
	s := New([]int64{1, 2})
	s.Players[0].X, s.Players[0].Y = -1, 0
	s.Players[1].X, s.Players[1].Y = 1, 0
	steps(s, int((MatchTime+SuddenTime)/Tick)+3)
	if s.Phase != PhaseOver || !s.Draw || s.Winner != 0 {
		t.Errorf("phase %s, draw %v, winner %d; want a draw", s.Phase, s.Draw, s.Winner)
	}
}

// Vel'Koz's pit: walk over a hole and fall (nobody's kill); shoved into
// one and the shove's author scores; a dash jumps it; boomerangs fly over.
func TestHoles(t *testing.T) {
	pit := &Maps[1]
	hole := pit.Holes[len(pit.Holes)-1] // the chasm in the middle
	s := NewOn(pit, []int64{1, 2})
	a, b := s.Players[0], s.Players[1]
	a.X, a.Y = hole.X-hole.W/2-1, hole.Y
	b.X, b.Y = 0, pit.Height/2-1
	for i := 0; i < 30 && a.Alive; i++ {
		s.SetInput(1, Input{MoveX: 1})
		s.Step()
	}
	if a.Alive || !has(s, "fall") || b.Kills != 0 {
		t.Fatalf("walking in: alive %v, events %v, b's kills %d", a.Alive, s.Events, b.Kills)
	}
	// Shoved over the edge: the puncher's kill.
	s = NewOn(pit, []int64{1, 2})
	a, b = s.Players[0], s.Players[1]
	a.X, a.Y = hole.X-hole.W/2-0.7, hole.Y // a step from the edge
	b.X, b.Y = a.X-1.2, hole.Y
	b.Holding = false
	s.SetInput(2, Input{AimX: 1, Slash: true}) // a punch, empty-handed
	for i := 0; i < 20 && a.Alive; i++ {
		s.Step()
	}
	if a.Alive || b.Kills != 1 {
		t.Errorf("shoved in: alive %v, b's kills %d (want 1)", a.Alive, b.Kills)
	}
	// A dash crosses the chasm.
	s = NewOn(pit, []int64{1, 2})
	a = s.Players[0]
	a.X, a.Y = hole.X-hole.W/2-0.3, hole.Y
	s.Players[1].X, s.Players[1].Y = 0, pit.Height/2-1
	s.SetInput(1, Input{MoveX: 1, Dash: true})
	for i := 0; i < int(math.Ceil(DashTime/Tick))+1; i++ {
		s.SetInput(1, Input{MoveX: 1})
		s.Step()
	}
	if !a.Alive || a.X < hole.X+hole.W/2 {
		t.Errorf("the dash should jump the chasm: alive %v, x %.2f (edge %.2f)", a.Alive, a.X, hole.X+hole.W/2)
	}
	// A boomerang over the chasm hits the other side.
	s = NewOn(pit, []int64{1, 2})
	a, b = s.Players[0], s.Players[1]
	a.X, a.Y, b.X, b.Y = -4, 1.8, 4, 1.8 // past the shards, over the pit
	fullThrow(s, 1, 1, 0)
	for i := 0; i < 60 && b.Alive; i++ {
		s.Step()
	}
	if b.Alive {
		t.Errorf("the boomerang should cross the chasm")
	}
}

// Walls and pillars keep players inside and out.
func TestCollisions(t *testing.T) {
	s := New([]int64{1, 2})
	a := s.Players[0]
	crate := Pillars[0] // the first crate, left of centre
	a.X, a.Y = crate.X-2, crate.Y
	for i := 0; i < 60; i++ {
		s.SetInput(1, Input{MoveX: 1})
		s.Step()
	}
	// Running right along the crate's row stops at its face.
	if a.X > crate.X-crate.W/2-PlayerRadius+0.01 {
		t.Errorf("walked into the pillar: x = %.2f", a.X)
	}
	a.X, a.Y = Width/2-1, Height/2-1
	for i := 0; i < 30; i++ {
		s.SetInput(1, Input{MoveX: 1, MoveY: 1})
		s.Step()
	}
	if a.X > Width/2-PlayerRadius+1e-9 || a.Y > Height/2-PlayerRadius+1e-9 {
		t.Errorf("left the arena: %.2f, %.2f", a.X, a.Y)
	}
}

// Two boomerangs that meet drop where they are, hurt nobody, and come
// back on a recall (or a touch).
func TestClash(t *testing.T) {
	s := New([]int64{1, 2})
	a, b := s.Players[0], s.Players[1]
	a.X, a.Y, b.X, b.Y = -4, 0, 4, 0
	s.SetInput(1, Input{AimX: 1, Throw: true})
	s.SetInput(2, Input{AimX: -1, Throw: true})
	s.Step()
	clashed := false
	for i := 0; i < 40 && !clashed; i++ {
		s.Step()
		clashed = has(s, "clash")
	}
	if !clashed || len(s.Boomerangs) != 2 || !s.Boomerangs[0].Stopped || !s.Boomerangs[1].Stopped {
		t.Fatalf("clash %v, boomerangs %+v", clashed, s.Boomerangs)
	}
	steps(s, 90) // they stay put; nobody dies; nothing comes back by itself
	if !a.Alive || !b.Alive || len(s.Boomerangs) != 2 || a.Holding || b.Holding {
		t.Errorf("after the clash: alive %v %v, boomerangs %d, holding %v %v", a.Alive, b.Alive, len(s.Boomerangs), a.Holding, b.Holding)
	}
	for i := 0; i < 60 && !a.Holding; i++ {
		s.SetInput(1, Input{Recall: true}) // held: a pull let go stops
		s.Step()
	}
	if !a.Holding || b.Holding {
		t.Errorf("after the recall: holding %v %v, want a alone", a.Holding, b.Holding)
	}
}

// TestSpecials: each champion's special, two uses a match with a wait
// between them (specials.go).
func TestSpecials(t *testing.T) {
	pair := func(a, b string) (*Sim, *Player, *Player) {
		s := New([]int64{1, 2})
		s.SetChampion(1, a)
		s.SetChampion(2, b)
		return s, s.Players[0], s.Players[1]
	}
	// Two uses, five seconds apart.
	s, a, b := pair(ChampKaisa, ChampGaren)
	s.SetInput(1, Input{Special: true})
	s.Step()
	if a.Specials != 1 || a.shield == 0 || !has(s, "special") {
		t.Fatalf("first use: left %d, shield %.1f, events %v", a.Specials, a.shield, s.Events)
	}
	s.SetInput(1, Input{Special: true})
	s.Step()
	if a.Specials != 1 {
		t.Fatalf("a second use within the cooldown spent a use")
	}
	steps(s, int(SpecialCooldown/Tick)+1)
	s.SetInput(1, Input{Special: true})
	s.Step()
	s.SetInput(1, Input{Special: true})
	s.Step()
	steps(s, int(SpecialCooldown/Tick)+1)
	s.SetInput(1, Input{Special: true})
	s.Step()
	if a.Specials != 0 {
		t.Errorf("uses left after two: %d", a.Specials)
	}
	_ = b

	// Garen spins: a touch kills, a boomerang coming in is deflected, a
	// skill on him is tanked but ends the spin (patch 1.1).
	s, a, b = pair(ChampGaren, ChampSivir)
	a.X, a.Y, b.X, b.Y = 0, 0, 4, 0
	s.SetInput(1, Input{Special: true})
	s.Step()
	if a.spin == 0 {
		t.Fatalf("Garen should spin")
	}
	fullThrow(s, 2, -1, 0)
	for i := 0; i < 30 && s.Boomerangs[0].VX < 0; i++ {
		s.Step()
	}
	if !a.Alive || len(s.Boomerangs) == 0 || s.Boomerangs[0].VX <= 0 {
		t.Errorf("the spin should deflect the boomerang: alive %v, vx %.1f", a.Alive, s.Boomerangs[0].VX)
	}
	// A slash on the spinner: Garen lives, the spin stops, the slasher too lives.
	b.X, b.Y = 1.3, 0
	b.Holding, s.Boomerangs = true, nil // the blade back in hand: a slash, not a punch
	s.SetInput(2, Input{AimX: -1, Slash: true})
	s.Step()
	if !a.Alive || a.spin != 0 || !b.Alive {
		t.Errorf("a slash on the spin should be tanked and end it: garen %v, spin %.2f, slasher %v", a.Alive, a.spin, b.Alive)
	}
	s.SetInput(2, Input{AimX: -1})
	steps(s, int(SlashCooldown/Tick)+2)
	s.SetInput(2, Input{AimX: -1, Slash: true})
	s.Step()
	if a.Alive {
		t.Errorf("out of the spin, a slash should kill Garen")
	}
	// A bolt and a rocket: tanked, the spin gone, and the rocket's fire spares him.
	for _, champ := range []string{ChampVelkoz, ChampJinx} {
		s, b, a = pair(champ, ChampGaren)
		b.X, b.Y, a.X, a.Y = -6, 0, 0, 0.3
		s.SetInput(2, Input{Special: true})
		s.Step()
		s.SetInput(2, Input{})
		s.SetInput(1, Input{AimX: 1, Special: true})
		s.Step()
		s.SetInput(1, Input{AimX: 1})
		for i := 0; i < 40 && a.spin > 0; i++ {
			s.Step()
		}
		steps(s, int((BlastShow+BurnTime)/Tick)+2)
		if !a.Alive || a.spin != 0 || b.Kills != 0 {
			t.Errorf("%s on the spin should be tanked: alive %v, spin %.2f, kills %d", champ, a.Alive, a.spin, b.Kills)
		}
	}
	// And standing by the spin kills.
	s, a, b = pair(ChampGaren, ChampTeemo)
	a.X, a.Y, b.X, b.Y = 0, 0, 4, 0
	s.SetInput(1, Input{Special: true})
	s.Step()
	b.X = 1.0
	s.Step()
	if b.Alive {
		t.Errorf("standing by the spinner should kill")
	}

	// Two slashes that meet throw both back.
	s, a, b = pair(ChampSivir, ChampSivir)
	a.X, a.Y, b.X, b.Y = 0, 0, 1.2, 0
	s.SetInput(1, Input{AimX: 1, Slash: true})
	s.SetInput(2, Input{AimX: -1, Slash: true})
	s.Step()
	if a.kb == 0 || b.kb == 0 || a.kbX >= 0 || b.kbX <= 0 {
		t.Errorf("mutual slash: a kb %.2f dir %.1f, b kb %.2f dir %.1f; want both shoved apart", a.kb, a.kbX, b.kb, b.kbX)
	}

	// Vel'Koz's plasma: straight ahead, and at the end of its path a T.
	s, a, b = pair(ChampVelkoz, ChampTeemo)
	a.X, a.Y, b.X, b.Y = -6, 0, 0, 0.3 // on the straight path
	s.SetInput(1, Input{AimX: 1, Special: true})
	s.Step()
	if len(s.Bolts) != 1 {
		t.Fatalf("no bolt")
	}
	for i := 0; i < 40 && b.Alive; i++ {
		s.Step()
	}
	if b.Alive || a.Kills != 1 {
		t.Errorf("the bolt should kill on its line: alive %v, kills %d", b.Alive, a.Kills)
	}
	// Q again mid-flight: the T opens where the bolt is.
	s, a, b = pair(ChampVelkoz, ChampTeemo)
	a.X, a.Y, b.X, b.Y = -6, 0, -3, 2.5 // beside the path, early
	s.SetInput(1, Input{AimX: 1, Special: true})
	s.Step()
	steps(s, 5)
	s.SetInput(1, Input{AimX: 1, Special: true})
	s.Step()
	s.Step()
	if len(s.Bolts) != 2 || a.Specials != 1 {
		t.Errorf("Q again should split early without spending a use: bolts %d, uses left %d", len(s.Bolts), a.Specials)
	}
	for i := 0; i < 40 && b.Alive; i++ {
		s.Step()
	}
	if b.Alive {
		t.Errorf("the early T should reach the side")
	}
	s, a, b = pair(ChampVelkoz, ChampTeemo)
	a.X, a.Y, b.X, b.Y = -8, 0, 6.3, 3 // on an arm of the T (the split past x = 6: BoltRange 14 from -8, nothing above it)
	s.SetInput(1, Input{AimX: 1, Special: true})
	s.Step()
	for i := 0; i < 90 && b.Alive; i++ {
		s.Step()
	}
	if b.Alive || a.Kills != 1 {
		t.Errorf("the T should reach the side: alive %v, kills %d", b.Alive, a.Kills)
	}

	// Sivir's shield: no blow lands for 3 s, and her throws meanwhile are
	// bigger and bounce without losing energy.
	s, a, b = pair(ChampSivir, ChampTeemo)
	a.X, a.Y, b.X, b.Y = 0, 0, 1.2, 0
	s.SetInput(1, Input{Special: true})
	s.Step()
	s.SetInput(2, Input{AimX: -1, Slash: true})
	s.Step()
	if !a.Alive || !has(s, "block") {
		t.Errorf("a slash on the shield should land on nothing: alive %v, events %v", a.Alive, s.Events)
	}
	b.X, b.Y = 0, -4
	fullThrow(s, 1, 1, 0)
	if bm := s.Boomerangs[0]; !bm.ricochet || bm.radius() <= BoomRadius {
		t.Errorf("the shielded throw should be the big one: %+v", bm)
	}
	for i := 0; i < 60 && !has(s, "bounce"); i++ {
		s.Step()
	}
	for i := 0; i < int(ShieldTime/Tick)+2; i++ {
		s.Step()
	}
	if a.shield != 0 {
		t.Errorf("the shield should be over: %.2f", a.shield)
	}

	// Teemo's shroom: live after a moment, kills whoever steps on it.
	s, a, b = pair(ChampTeemo, ChampJinx)
	a.X, a.Y, b.X, b.Y = 0, 0, 3, 0
	s.SetInput(1, Input{Special: true})
	s.Step()
	if len(s.Shrooms) != 1 {
		t.Fatalf("no shroom")
	}
	a.X = -4 // Teemo walks off; Jinx walks in
	steps(s, int(ShroomArm/Tick)+1)
	for i := 0; i < 40 && b.Alive; i++ {
		s.SetInput(2, Input{MoveX: -1})
		s.Step()
	}
	if b.Alive || a.Kills != 1 || len(s.Shrooms) != 0 {
		t.Errorf("the shroom: alive %v, kills %d, shrooms %d", b.Alive, a.Kills, len(s.Shrooms))
	}
	// Her own shroom: safe while she stands on it, hers to spring once she
	// stepped off and came back (nobody's kill); the fire after it is hers
	// to die in as well (three players so the match goes on).
	s = NewOn(&Maps[0], []int64{1, 2, 3})
	s.SetChampion(1, ChampTeemo)
	a, b = s.Players[0], s.Players[1]
	a.X, a.Y, b.X, b.Y, s.Players[2].X, s.Players[2].Y = 0, 0, 6, 4, -6, -4
	s.SetInput(1, Input{Special: true})
	s.Step()
	steps(s, int(ShroomArm/Tick)+2)
	if !a.Alive {
		t.Fatal("Teemo died standing on her fresh shroom")
	}
	a.X = -3
	s.Step()
	a.X = 0
	s.Step()
	if a.Alive || a.Kills != 0 || b.Alive != true {
		t.Errorf("her own shroom: alive %v, kills %d", a.Alive, a.Kills)
	}

	// Jinx's rocket: flies straight, blows near the target.
	s, a, b = pair(ChampJinx, ChampTeemo)
	a.X, a.Y, b.X, b.Y = -6, 0, 4, 0.5
	s.SetInput(1, Input{AimX: 1, Special: true})
	s.Step()
	if len(s.Rockets) != 1 {
		t.Fatalf("no rocket")
	}
	for i := 0; i < 60 && b.Alive; i++ {
		s.Step()
	}
	if b.Alive || !has(s, "boom") || a.Kills != 1 || len(s.Blasts) != 1 {
		t.Errorf("the rocket: alive %v, events %v, kills %d, blasts %d", b.Alive, s.Events, a.Kills, len(s.Blasts))
	}
	// A rocket into the wall blows there.
	s, a, b = pair(ChampJinx, ChampTeemo)
	a.X, a.Y, b.X, b.Y = 6, 0, -8, -4
	s.SetInput(1, Input{AimX: 1, Special: true})
	s.Step()
	for i := 0; i < 30 && !has(s, "boom"); i++ {
		s.Step()
	}
	if !has(s, "boom") || len(s.Rockets) != 0 || len(s.Blasts) != 1 || s.Blasts[0].X < s.HalfW-1 {
		t.Errorf("the rocket should blow on the wall: events %v, rockets %d, blasts %+v", s.Events, len(s.Rockets), s.Blasts)
	}
	// The ground burns after the flash: walking into it kills.
	steps(s, int(math.Ceil(BlastShow/Tick))+1)
	if len(s.Blasts) != 1 || !s.Blasts[0].Burn {
		t.Fatalf("the fire should follow the flash: %+v", s.Blasts)
	}
	fx, fy := s.Blasts[0].X, s.Blasts[0].Y
	steps(s, int(math.Ceil(BurnTime/Tick))+2)
	if len(s.Blasts) != 0 {
		t.Errorf("the fire should go out: %+v", s.Blasts)
	}
	// Stepping into the fire kills (three players: the match goes on).
	s = NewOn(&Maps[0], []int64{1, 2, 3})
	s.SetChampion(1, ChampJinx)
	a, b = s.Players[0], s.Players[1]
	a.X, a.Y, b.X, b.Y = 6, 0, -8, -4
	s.SetInput(1, Input{AimX: 1, Special: true})
	s.Step()
	for i := 0; i < 30 && !has(s, "boom"); i++ {
		s.Step()
	}
	steps(s, int(math.Ceil(BlastShow/Tick))+1)
	b.X, b.Y = fx, fy
	s.Step()
	if b.Alive || a.Kills != 1 {
		t.Errorf("stepping into the fire: alive %v, kills %d", b.Alive, a.Kills)
	}
	// Training: the uses never run out.
	s = New([]int64{1, DummyID})
	s.Training = true
	s.SetChampion(1, ChampKaisa)
	for i := 0; i < 3; i++ {
		s.SetInput(1, Input{Special: true})
		s.Step()
		steps(s, int(SpecialCooldown/Tick)+1)
	}
	if s.Players[0].Specials != SpecialUses {
		t.Errorf("training spent uses: %d left", s.Players[0].Specials)
	}

	// Kai'Sa: out of sight and shielded for a while; a boomerang passes
	// through her.
	s, a, b = pair(ChampKaisa, ChampTeemo)
	a.X, a.Y, b.X, b.Y = -2, 0, 2, 0 // close: the throw lands well within the 1.5 s
	s.SetInput(1, Input{Special: true})
	s.Step()
	if a.stealth == 0 || a.shield == 0 {
		t.Fatalf("Kai'Sa's special: stealth %.1f, shield %.1f", a.stealth, a.shield)
	}
	s.SetInput(2, Input{AimX: -1, Throw: true}) // a tap: no charging time
	s.Step()
	for i := 0; i < 12; i++ {
		s.Step()
	}
	if !a.Alive || a.stealth == 0 {
		t.Errorf("the shield should stop the boomerang, the stealth hold: alive %v, stealth %.1f", a.Alive, a.stealth)
	}
	// A click (a throw, a recall, a dash) shows her again; the shield stays.
	s.SetInput(1, Input{Recall: true})
	s.Step()
	if a.stealth != 0 || a.shield == 0 {
		t.Errorf("a click should end the stealth alone: stealth %.1f, shield %.1f", a.stealth, a.shield)
	}
}

// After a dash, a short settle: no throw and no slash for DashSettle.
func TestDashSettle(t *testing.T) {
	s := New([]int64{1, 2})
	a, b := s.Players[0], s.Players[1]
	a.X, a.Y, b.X, b.Y = 0, 0, 1.2, 0
	s.SetInput(1, Input{AimX: 1, Dash: true})
	s.Step()
	for i := 0; i < int(math.Ceil(DashTime/Tick)); i++ {
		s.Step()
	}
	s.SetInput(1, Input{AimX: 1, Slash: true})
	s.Step()
	if has(s, "slash") || !b.Alive {
		t.Fatalf("a slash right after the dash should not go: events %v, alive %v", s.Events, b.Alive)
	}
	for i := 0; i < int(math.Ceil(DashSettle/Tick))+1; i++ {
		s.Step()
	}
	b.X = 1.2 // back within reach after the dash carried a
	a.X = 0
	s.SetInput(1, Input{AimX: 1, Slash: true})
	s.Step()
	if !has(s, "slash") {
		t.Errorf("the slash should go once settled: events %v", s.Events)
	}
}

// The docks: walking into the river falls; the bridge carries across.
func TestDocks(t *testing.T) {
	docks := &Maps[2]
	s := NewOn(docks, []int64{1, 2, 3})
	a := s.Players[0]
	a.X, a.Y = -10, 3
	for i := 0; i < 60 && a.Alive; i++ {
		s.SetInput(1, Input{MoveY: -1})
		s.Step()
	}
	if a.Alive {
		t.Errorf("walking into the river should fall")
	}
	s = NewOn(docks, []int64{1, 2, 3})
	a = s.Players[0]
	a.X, a.Y = -6.5, 3 // on the western bridge's line
	for i := 0; i < 60; i++ {
		s.SetInput(1, Input{MoveY: -1})
		s.Step()
	}
	if !a.Alive || a.Y > -2.5 {
		t.Errorf("the bridge should carry across: alive %v, y %.1f", a.Alive, a.Y)
	}
	if len(docks.Bridges()) != 2 || len(Maps[0].Bridges()) != 0 {
		t.Errorf("bridges: docks %d, alley %d", len(docks.Bridges()), len(Maps[0].Bridges()))
	}
}

// Teemo's passive: still for two seconds and she is hidden; a step, a
// button or a dash shows her.
func TestTeemoStill(t *testing.T) {
	s := New([]int64{1, 2})
	s.SetChampion(1, ChampTeemo)
	a := s.Players[0]
	steps(s, int(math.Ceil(TeemoStill/Tick))-2)
	if a.Hidden() {
		t.Fatalf("hidden too soon")
	}
	steps(s, 3)
	if !a.Hidden() {
		t.Fatalf("still for %.0f s should hide her", TeemoStill)
	}
	s.SetInput(1, Input{MoveX: 1})
	s.Step()
	if a.Hidden() {
		t.Errorf("a step should show her")
	}
	s.SetInput(1, Input{}) // standing again
	steps(s, int(math.Ceil(TeemoStill/Tick))+1)
	if !a.Hidden() {
		t.Fatalf("still again should hide her")
	}
	s.SetInput(1, Input{AimX: 1, Slash: true})
	s.Step()
	if a.Hidden() {
		t.Errorf("a slash should show her")
	}
	if a.Specials != TeemoUses || s.Players[1].Specials != SpecialUses {
		t.Errorf("uses: Teemo %d (want %d), the other %d (want %d)", a.Specials, TeemoUses, s.Players[1].Specials, SpecialUses)
	}
	s2 := New([]int64{1, 2})
	s2.SetChampion(1, ChampGaren)
	steps(s2, int(math.Ceil(TeemoStill/Tick))+1)
	if s2.Players[0].Hidden() {
		t.Errorf("only Teemo hides by standing still")
	}
}

// TestDummyFights: the dummy strolls and aims by default; told to, it
// throws at the player in reach and uses its champion's special.
func TestDummyFights(t *testing.T) {
	s := New([]int64{1, DummyID})
	s.Training = true
	s.SetChampion(DummyID, ChampGaren)
	a, d := s.Players[0], s.Players[1]
	a.X, a.Y, d.X, d.Y = -2, 0, 2, 0
	for i := 0; i < 90; i++ {
		s.SetInput(DummyID, s.DummyInput())
		s.Step()
	}
	if len(s.Boomerangs) != 0 || d.spin > 0 {
		t.Fatalf("a quiet dummy threw or spun: boomerangs %d, spin %.2f", len(s.Boomerangs), d.spin)
	}
	s.Dummy = DummyOpts{Throws: true, Special: true, Champion: ChampGaren}
	threw, spun := false, false
	for i := 0; i < 150; i++ {
		a.X, a.Y = -2, 0 // the player stays put in reach
		s.SetInput(DummyID, s.DummyInput())
		s.Step()
		threw = threw || len(s.Boomerangs) > 0 || !d.Holding
		spun = spun || d.spin > 0
	}
	if !threw || !spun {
		t.Errorf("the fighting dummy: threw %v, spun %v", threw, spun)
	}
}

// TestGarenNoDash: the spin refuses the dash (the user, 2026-12-07).
func TestGarenNoDash(t *testing.T) {
	s := New([]int64{1, 2})
	s.SetChampion(1, ChampGaren)
	s.SetChampion(2, ChampTeemo)
	a := s.Players[0]
	s.SetInput(1, Input{Special: true})
	s.Step()
	if a.spin == 0 {
		t.Fatal("no spin")
	}
	s.SetInput(1, Input{Dash: true, MoveX: 1})
	s.Step()
	if a.dash != 0 || a.cooldown != 0 {
		t.Errorf("a dash went through the spin: dash %.2f, cooldown %.2f", a.dash, a.cooldown)
	}
}

// TestRails: a bridge's hand rails keep a player on the deck — walking
// off the docks' deck sideways into the river is stopped — while a
// boomerang flies over them.
func TestRails(t *testing.T) {
	m := MapNamed("Cais de Sentina")
	s := NewOn(m, []int64{1, 2})
	a := s.Players[0]
	b := m.Bridges()[1] // the right deck, long along y
	a.X, a.Y = b.X, b.Y
	for i := 0; i < 60; i++ {
		s.SetInput(1, Input{MoveX: 1})
		s.Step()
	}
	if !a.Alive || a.X > b.X+(b.W+1.2)/2 {
		t.Errorf("walking off the deck's side: alive %v, x %.2f (deck edge %.2f)", a.Alive, a.X, b.X+(b.W+1.2)/2)
	}
	// Along the deck, out onto the quay: free.
	s = NewOn(m, []int64{1, 2})
	a = s.Players[0]
	a.X, a.Y = b.X, b.Y
	for i := 0; i < 90; i++ {
		s.SetInput(1, Input{MoveY: 1})
		s.Step()
	}
	if a.Y < b.Y+(b.H+0.4)/2+0.5 {
		t.Errorf("the rails should not block the deck's ends: y %.2f", a.Y)
	}
}

// TestMapsSpawnClear: on every map each spawn is inside the walls and
// clear of the pillars and the holes, and the picker's pools name real
// maps that seat their party.
func TestMapsSpawnClear(t *testing.T) {
	for _, m := range Maps {
		for i, sp := range m.Spawns {
			if math.Abs(sp[0]) > m.Width/2-PlayerRadius || math.Abs(sp[1]) > m.Height/2-PlayerRadius {
				t.Errorf("%s spawn %d %v is outside the walls", m.Name, i, sp)
			}
			if m.InHole(sp[0], sp[1]) {
				t.Errorf("%s spawn %d %v is in a hole", m.Name, i, sp)
			}
			for _, p := range m.Pillars {
				if math.Abs(sp[0]-p.X) < p.W/2+PlayerRadius && math.Abs(sp[1]-p.Y) < p.H/2+PlayerRadius {
					t.Errorf("%s spawn %d %v touches the pillar %v", m.Name, i, sp, p)
				}
			}
		}
	}
	for _, i := range append(append([]int{}, PairMaps...), GroupMaps...) {
		if i >= len(Maps) || len(Maps[i].Spawns) < 2 {
			t.Errorf("pool index %d is not a playable map", i)
		}
	}
	for _, i := range GroupMaps {
		if len(Maps[i].Spawns) < 4 {
			t.Errorf("%s seats %d, a group needs 4", Maps[i].Name, len(Maps[i].Spawns))
		}
	}
}

// TestCrab: the colosseum's cage opens after CrabEvery; a slash arms the
// crab and throws it; CrabFuse later it blows, kills whoever stands near
// (the hitter's kill) and leaves fire; the cage then waits again.
func TestCrab(t *testing.T) {
	s := NewOn(MapNamed("Coliseu de Noxus"), []int64{1, 2, 3})
	a, b := s.Players[0], s.Players[1]
	steps(s, int(CrabEvery/Tick)+2)
	if s.Crab == nil {
		t.Fatal("no crab after the cage's wait")
	}
	c := s.Crab
	a.X, a.Y = c.X-1, c.Y
	b.X, b.Y = c.X+3, c.Y // far enough from the hit, near enough to the blast once thrown
	x0 := c.X
	s.SetInput(1, Input{Slash: true})
	s.Step()
	if !c.Armed || c.Fuse > CrabFuse || c.hitBy != 1 {
		t.Fatalf("a slash should arm the crab: %+v", c)
	}
	steps(s, int(PunchTime/Tick)+1)
	if c.X <= x0+1 {
		t.Errorf("the hit should throw the crab away: x %.2f from %.2f", c.X, x0)
	}
	b.X, b.Y = c.X+1, c.Y
	a.X, a.Y = c.X-6, c.Y
	steps(s, int(CrabFuse/Tick)+1)
	if s.Crab != nil || b.Alive || a.Kills != 1 || len(s.Blasts) != 1 {
		t.Errorf("the blast: crab %v, b alive %v, a kills %d, blasts %d", s.Crab != nil, b.Alive, a.Kills, len(s.Blasts))
	}
	if len(NewOn(&Maps[0], []int64{1, 2}).Map.Cages) != 0 {
		t.Error("the alley has no cage")
	}
}

// TestTrash: the alley scatters three cans clear of everything; a slash
// on a can drops a peel; a slash on the peel flings it; stepping on a
// peel slips (a slide, then slowness) and the peel is gone.
func TestTrash(t *testing.T) {
	s := New([]int64{1, 2})
	if len(s.Cans) != TrashCans {
		t.Fatalf("cans %d, want %d", len(s.Cans), TrashCans)
	}
	for _, c := range s.Cans {
		if s.Map.InHole(c.X, c.Y) || math.Abs(c.X) > s.Map.Width/2-1 || math.Abs(c.Y) > s.Map.Height/2-1 {
			t.Errorf("a can off the floor: %+v", c)
		}
	}
	a, b := s.Players[0], s.Players[1]
	c := s.Cans[0]
	c.X, c.Y = -6, -4.5 // a known spot, clear of the pillars
	b.X, b.Y = 9, 5     // out of the way
	a.X, a.Y = c.X-1, c.Y
	s.SetInput(1, Input{Slash: true})
	s.Step()
	if len(s.Peels) != 1 {
		t.Fatalf("a slash on the can should drop a peel: %d", len(s.Peels))
	}
	steps(s, int(FlingTime/Tick)+2)
	pe := s.Peels[0]
	// A slash on the peel: it flies away from the slasher.
	a.X, a.Y = pe.X-0.8, pe.Y
	x0 := pe.X
	steps(s, int(SlashCooldown/Tick)+1)
	s.SetInput(1, Input{Slash: true})
	s.Step()
	steps(s, int(FlingTime/Tick)+2)
	if len(s.Peels) != 1 || pe.X < x0+1 {
		t.Errorf("the peel should fly: x %.2f from %.2f, peels %d", pe.X, x0, len(s.Peels))
	}
	// Walking onto it: a slip, slowness, the peel gone.
	a.X, a.Y = pe.X-1.2, pe.Y
	for i := 0; i < 30 && a.slip == 0; i++ {
		s.SetInput(1, Input{MoveX: 1})
		s.Step()
	}
	if a.slip == 0 || a.slow == 0 || len(s.Peels) != 0 {
		t.Errorf("stepping on the peel: slip %.2f, slow %.2f, peels %d", a.slip, a.slow, len(s.Peels))
	}
	if n := len(NewOn(&Maps[1], []int64{1, 2}).Cans); n != 0 {
		t.Errorf("the pit has no trash, got %d cans", n)
	}
}

// TestHazards: the pit's rift marks a spot, bursts RiftWarn later and
// takes whoever stands in it; the forge closes a crossing in turn — warned,
// then lava that drops whoever is on it — and opens it again.
func TestHazards(t *testing.T) {
	s := NewOn(MapNamed("Poço do Vel'Koz"), []int64{1, 2})
	a, b := s.Players[0], s.Players[1]
	steps(s, int(RiftEvery/Tick)+2)
	if len(s.Rifts) != 1 {
		t.Fatalf("rifts %d, want 1", len(s.Rifts))
	}
	r := s.Rifts[0]
	a.X, a.Y = r.X, r.Y
	b.X, b.Y = r.X+r.R+2, r.Y
	steps(s, int(RiftWarn/Tick)+2)
	if a.Alive || !b.Alive || len(s.Rifts) != 0 || len(s.Blasts) != 1 || !s.Blasts[0].Void {
		t.Errorf("the burst: a alive %v, b alive %v, rifts %d, blasts %+v", a.Alive, b.Alive, len(s.Rifts), s.Blasts)
	}

	f := NewOn(MapNamed("Forja do Ornn"), []int64{1, 2, 3})
	if len(f.Gates) != 4 {
		t.Fatalf("gates %d", len(f.Gates))
	}
	steps(f, int(GateEvery/Tick)+2)
	var g *Gate
	for _, x := range f.Gates {
		if x.Phase == "warn" {
			g = x
		}
	}
	if g == nil {
		t.Fatal("no crossing warned")
	}
	p := f.Players[0]
	p.X, p.Y = g.X, g.Y
	f.Players[1].X, f.Players[2].X = 12, -12
	steps(f, int(GateWarn/Tick)+2)
	if g.Phase != "closed" || p.Alive {
		t.Errorf("the closed crossing: phase %s, player alive %v", g.Phase, p.Alive)
	}
	steps(f, int(GateClosed/Tick)+2)
	if g.Phase != "open" {
		t.Errorf("the crossing should open again: %s", g.Phase)
	}
}

// TestCanNoLoop: a boomerang thrown at a can bounces once and comes home;
// it never sticks bouncing between the can and its owner.
func TestCanNoLoop(t *testing.T) {
	s := New([]int64{1, 2})
	a, b := s.Players[0], s.Players[1]
	c := s.Cans[0]
	c.X, c.Y = -6, -4.5
	b.X, b.Y = 9, 5
	a.X, a.Y = c.X-3, c.Y
	s.SetInput(1, Input{Throw: true, AimX: 1})
	s.Step()
	for i := 0; i < 200 && !a.Holding; i++ {
		s.SetInput(1, Input{Recall: true})
		s.Step()
	}
	if !a.Holding {
		t.Errorf("the boomerang never came home: %+v", s.Boomerangs)
	}
}

// TestRecallRoundsCrate: a boomerang called back with a crate between it
// and its owner slides round the crate and comes home (patch 1.2; it
// stopped against it on 2026-12-07).
func TestRecallRoundsCrate(t *testing.T) {
	s := New([]int64{1, 2})
	s.Cans = nil
	a := s.Players[0]
	s.Players[1].X, s.Players[1].Y = 9, -5
	a.X, a.Y = -7, 2.6 // the crate at (-5, 2.6) between a and the boomerang
	b := &Boomerang{Owner: 1, X: -2, Y: 2.6, Stopped: true}
	s.Boomerangs = append(s.Boomerangs, b)
	a.Holding = false
	s.SetInput(1, Input{Recall: true})
	for i := 0; i < int(HomeGhost/Tick) && !a.Holding; i++ {
		s.Step()
		if b.Stopped {
			t.Fatalf("it stopped on the way: %+v", b)
		}
	}
	if !a.Holding {
		t.Fatalf("it should round the crate and come home before HomeGhost: %+v", b)
	}
}

// TestBoat: the tide cave's boat carries whoever stands on it across the
// pool without a fall, and walking off its deck into the water falls.
func TestBoat(t *testing.T) {
	s := NewOn(MapNamed("Gruta das Marés"), []int64{1, 2})
	a, b := s.Players[0], s.Players[1]
	f := s.Map.Ferry
	a.X, a.Y = s.Boat.X, s.Boat.Y
	for i := 0; i < int((BoatDock+(f.B[0]-f.A[0])/BoatSpeed)/Tick)+5 && a.Alive; i++ {
		s.Step()
	}
	if !a.Alive || math.Abs(a.X-f.B[0]) > 0.2 || math.Abs(s.Boat.X-f.B[0]) > 1e-6 {
		t.Fatalf("aboard: alive %v, at %.2f, boat at %.2f (dock %.2f)", a.Alive, a.X, s.Boat.X, f.B[0])
	}
	// Off the deck's side, into the pool: a fall.
	b.X, b.Y = s.Boat.X, s.Boat.Y-s.Boat.H/2-0.3
	s.Step()
	if b.Alive {
		t.Errorf("beside the boat, in the water, should fall")
	}
}

// TestTreasure: Águas de Sentina's pile goes to the first who touches it,
// once; training has none.
func TestTreasure(t *testing.T) {
	s := NewOn(MapNamed("Águas de Sentina"), []int64{1, 2})
	if s.Treasure == nil {
		t.Fatal("no treasure")
	}
	a, b := s.Players[0], s.Players[1]
	a.X, a.Y = 0.5, 0
	s.Step()
	if s.Treasure != nil || s.Loot[1] != TreasureKrakens || !has(s, "treasure") {
		t.Fatalf("a should take it: treasure %+v, loot %v", s.Treasure, s.Loot)
	}
	b.X, b.Y = 0, 0
	s.Step()
	if s.Loot[2] != 0 {
		t.Errorf("one pile a match: loot %v", s.Loot)
	}
	tr := NewOn(MapNamed("Águas de Sentina"), []int64{1, DummyID})
	tr.Training = true
	tr.Players[0].X, tr.Players[0].Y = 0, 0
	tr.Step()
	if tr.Treasure != nil || len(tr.Loot) != 0 {
		t.Errorf("training should have no treasure: %+v, loot %v", tr.Treasure, tr.Loot)
	}
}

// TestBall: Shurima's ball rises after BallEvery, rolls and kills on
// touch (credited to who last hit it), a slash sends it away, and it
// sinks after BallLife.
func TestBall(t *testing.T) {
	s := NewOn(MapNamed("Oásis de Shurima"), []int64{1, 2, 3}) // a third, so b's death ends nothing
	a, b := s.Players[0], s.Players[1]
	steps(s, int(BallEvery/Tick)+1)
	if s.Ball == nil || s.Ball.Phase != "rise" {
		t.Fatalf("no ball rising: %+v", s.Ball)
	}
	steps(s, int(BallRise/Tick)+1)
	bl := s.Ball
	if bl.Phase != "roll" {
		t.Fatalf("the ball should roll: %+v", bl)
	}
	// a slashes it from the west: it rolls east, and its kill is a's.
	bl.X, bl.Y, bl.Dir, bl.turn = 0, 0, math.Pi, 100
	a.X, a.Y = -1.2, 0
	b.X, b.Y = 2.5, 0
	a.Holding = true
	s.SetInput(1, Input{AimX: 1, Slash: true})
	s.Step()
	if math.Cos(bl.Dir) < 0.9 || bl.hitBy != 1 {
		t.Fatalf("the slash should send it east: dir %.2f, hitBy %d", bl.Dir, bl.hitBy)
	}
	for i := 0; i < 30 && b.Alive; i++ {
		s.Step()
	}
	if b.Alive || a.Kills != 1 {
		t.Errorf("the ball should kill b for a: alive %v, a's kills %d", b.Alive, a.Kills)
	}
	s.Players[2].X, s.Players[2].Y = -12, 7 // far from where it rolls on
	a.X, a.Y = -12, -7
	steps(s, int((BallLife+BallSink)/Tick)+2)
	if s.Ball != nil {
		t.Errorf("the ball should be gone: %+v", s.Ball)
	}
}

// TestRushes (patch 1.2): Teemo out of hiding runs TeemoRush faster for
// TeemoRushTime; Kai'Sa runs StealthRush faster while unseen.
func TestRushes(t *testing.T) {
	s := New([]int64{1, 2})
	s.Cans = nil
	s.SetChampion(1, ChampTeemo)
	s.SetChampion(2, ChampKaisa)
	a, b := s.Players[0], s.Players[1]
	a.X, a.Y, b.X, b.Y = -8, -5.5, 8, -5.5
	steps(s, int(TeemoStill/Tick)+2)
	if !a.Hidden() {
		t.Fatal("Teemo should hide standing still")
	}
	x := a.X
	s.SetInput(1, Input{MoveX: 1})
	s.Step()
	if got, want := (a.X-x)/Tick, PlayerSpeed+TeemoRush; math.Abs(got-want) > 1e-6 || a.Hidden() {
		t.Errorf("Teemo out of hiding: %.2f m/s, want %.2f; hidden %v", got, want, a.Hidden())
	}
	steps(s, int(TeemoRushTime/Tick)+1)
	x = a.X
	s.Step()
	if got := (a.X - x) / Tick; math.Abs(got-PlayerSpeed) > 1e-6 {
		t.Errorf("after the burst: %.2f m/s, want %.2f", got, PlayerSpeed)
	}
	s.SetInput(2, Input{Special: true})
	s.Step()
	x = b.X
	s.SetInput(2, Input{MoveX: -1})
	s.Step()
	if got, want := (x-b.X)/Tick, PlayerSpeed+StealthRush; math.Abs(got-want) > 1e-6 || b.stealth == 0 {
		t.Errorf("Kai'Sa unseen: %.2f m/s, want %.2f; stealth %.2f", got, want, b.stealth)
	}
}

// TestStealthWindup (patch 1.2): a slash from Kai'Sa's stealth shows her
// at once and lands StealthWindup later; a throw likewise.
func TestStealthWindup(t *testing.T) {
	s := New([]int64{1, 2})
	s.Cans = nil
	s.SetChampion(1, ChampKaisa)
	a, b := s.Players[0], s.Players[1]
	a.X, a.Y, b.X, b.Y = 0, -5.5, 1.2, -5.5
	s.SetInput(1, Input{Special: true})
	s.Step()
	s.SetInput(1, Input{AimX: 1, Slash: true})
	s.Step()
	if a.stealth != 0 || !b.Alive || has(s, "slash") || !has(s, "windup") {
		t.Fatalf("the slash should wait: stealth %.2f, b alive %v, events %v", a.stealth, b.Alive, s.Events)
	}
	steps(s, int(StealthWindup/Tick)-2)
	if !b.Alive {
		t.Fatal("the slash landed early")
	}
	steps(s, 3)
	if b.Alive {
		t.Errorf("the slash should land after %.1f s", StealthWindup)
	}
	// A throw from stealth waits too.
	s = New([]int64{1, 2})
	s.SetChampion(1, ChampKaisa)
	a = s.Players[0]
	s.SetInput(1, Input{Special: true})
	s.Step()
	s.SetInput(1, Input{AimX: 1, Throw: true})
	s.Step()
	if !a.Holding || len(s.Boomerangs) != 0 {
		t.Fatalf("the throw should wait: holding %v, boomerangs %d", a.Holding, len(s.Boomerangs))
	}
	steps(s, int(StealthWindup/Tick)+1)
	if a.Holding || len(s.Boomerangs) != 1 {
		t.Errorf("the throw should go after %.1f s: holding %v, boomerangs %d", StealthWindup, a.Holding, len(s.Boomerangs))
	}
}

// TestFallInset: a toe over the water is no fall; most of the ring is;
// where two stretches of water meet there is no dry seam.
func TestFallInset(t *testing.T) {
	cave := MapNamed("Gruta das Marés")
	pool := cave.Holes[0]
	edge := pool.X - pool.W/2 // the pool's left shore
	s := NewOn(cave, []int64{1, 2, 3})
	a, b, c := s.Players[0], s.Players[1], s.Players[2]
	a.X, a.Y = edge+0.15, pool.Y+3 // the centre just over the water
	b.X, b.Y = edge+FallInset+0.05, pool.Y-3
	outlet := cave.Holes[1]                       // meets the pool at its right shore
	c.X, c.Y = outlet.X-outlet.W/2+0.01, outlet.Y // on the seam
	s.Step()
	if !a.Alive {
		t.Errorf("a toe over the water should not fall")
	}
	if b.Alive {
		t.Errorf("most of the ring over the water should fall")
	}
	if c.Alive {
		t.Errorf("the seam between two waters should not hold anyone")
	}
}
