package updraft

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"cybermat/game"
	"cybermat/game/gametest"
)

// alone is a game with player 0's rider at r and player 1's out of the
// arena for good, so nothing meets it.
func alone(r Rider) *Game {
	g := New(1)
	g.Riders = [2]Rider{r, {Down: math.MaxInt32}}
	return g
}

// near says whether two riders are in the same state, give or take a
// hundredth of a unit, leaving aside when they last flapped.
func near(a, b Rider) bool {
	close := func(x, y float64) bool { return math.Abs(x-y) < 0.01 }
	return close(a.X, b.X) && close(a.Y, b.Y) && close(a.VX, b.VX) && close(a.VY, b.VY) &&
		a.Face == b.Face && a.Ground == b.Ground && a.Down == b.Down && a.Shield == b.Shield
}

func show(r Rider) string {
	return fmt.Sprintf("{x %.2f y %.2f vx %.2f vy %.2f face %d ground %v down %d shield %d}",
		r.X, r.Y, r.VX, r.VY, r.Face, r.Ground, r.Down, r.Shield)
}

// flight starts a rider alone at from and runs it for ticks, holding held
// throughout and tapping the flap button on each tick listed in flaps,
// counting from 0.  The rider should then be want.
func flight(t *testing.T, name string, from Rider, held game.Buttons, flaps []int, ticks int, want Rider) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := alone(from)
		for i := range ticks {
			in := game.Input{Held: held}
			if slices.Contains(flaps, i) {
				in.Held |= game.A
				in.Pressed |= game.A
			}
			g.Step([2]game.Input{in, {}})
		}
		if got := g.Riders[0]; !near(got, want) {
			t.Errorf("rider %s\n          want %s", show(got), show(want))
		}
	})
}

func TestFlight(t *testing.T) {
	at := func(x, y, vx, vy float64) Rider { return Rider{X: x, Y: y, VX: vx, VY: vy} }
	right, left := game.Right, game.Left
	none := game.Buttons(0)

	flight(t, "falls", at(480, 300, 0, 0), none, nil, 10, at(480, 308.25, 0, 1.5))
	flight(t, "a flap kicks upward", at(480, 300, 0, 0), none, []int{0}, 1, at(480, 297.55, 0, -2.45))
	flight(t, "holding flap does nothing", at(480, 300, 0, 0), game.A, nil, 10, at(480, 308.25, 0, 1.5))
	flight(t, "flaps stack up to the most rise", at(480, 300, 0, 0), none, []int{0, 1, 2}, 3, at(480, 289.85, 0, -3.85))

	flight(t, "steering builds speed", at(480, 300, 0, 0), right, nil, 10,
		Rider{X: 484.4, Y: 308.25, VX: 0.8, VY: 1.5, Face: 1})
	flight(t, "wraps off the right edge", Rider{X: 950, Y: 300, VX: 4, Face: 1}, right, nil, 3,
		Rider{X: 2, Y: 300.9, VX: 4, VY: 0.45, Face: 1})
	flight(t, "wraps off the left edge", Rider{X: 10, Y: 300, VX: -4, Face: -1}, left, nil, 3,
		Rider{X: 958, Y: 300.9, VX: -4, VY: 0.45, Face: -1})
	flight(t, "turns to face its way", Rider{X: 480, Y: 300, VX: 0.3, Face: 1}, left, nil, 8,
		Rider{X: 479.52, Y: 305.4, VX: -0.34, VY: 1.2, Face: -1})

	flight(t, "lands on a ledge", at(225, 290, 0, 0), none, nil, 30, Rider{X: 225, Y: 300, Ground: true})
	flight(t, "walks off a ledge's end", Rider{X: 295, Y: 300, VX: 2, Face: 1, Ground: true}, right, nil, 4,
		Rider{X: 304.43, Y: 300.15, VX: 2.53, VY: 0.15, Face: 1})
	flight(t, "stops walking", Rider{X: 200, Y: 300, VX: 2, Face: 1, Ground: true}, none, nil, 60,
		Rider{X: 211.33, Y: 300, VX: 0, Face: 1, Ground: true})
	flight(t, "bumps its head on a ledge", at(480, 240, 0, -4), none, nil, 3, at(480, 230, 0, 0))
	flight(t, "knocked back from the top", at(480, 45, 0, -4), none, nil, 2, at(480, 40, 0, Knock))
}

// meeting puts player 0's rider at a and player 1's at b, with the score
// at score, and steps once with nobody touching the controls.  The score,
// the events, each written as kind:player, and the result should then be
// as wanted.
func meeting(t *testing.T, name string, a, b Rider, score [2]int, wantScore [2]int, wantEvents []string, wantResult game.Result) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		g.Riders, g.Score = [2]Rider{a, b}, score
		g.Step([2]game.Input{})
		var got []string
		for _, ev := range g.Events() {
			got = append(got, fmt.Sprintf("%s:%d", ev.Kind, ev.Player))
		}
		if g.Score != wantScore {
			t.Errorf("score %v, want %v", g.Score, wantScore)
		}
		if !slices.Equal(got, wantEvents) {
			t.Errorf("events %v, want %v", got, wantEvents)
		}
		if g.Result() != wantResult {
			t.Errorf("result %+v, want %+v", g.Result(), wantResult)
		}
	})
}

func TestMeetings(t *testing.T) {
	at := func(x, y float64) Rider { return Rider{X: x, Y: y} }
	nil0 := [2]int{}
	meeting(t, "higher lance wins", at(480, 300), at(500, 310), nil0, [2]int{1, 0}, []string{"destroyed:1", "score:0"}, game.Ongoing)
	meeting(t, "lower lance loses", at(480, 310), at(500, 300), nil0, [2]int{0, 1}, []string{"destroyed:0", "score:1"}, game.Ongoing)
	meeting(t, "level lances glance", at(480, 300), at(500, 303), nil0, nil0, []string{"bounce:-1"}, game.Ongoing)
	meeting(t, "too far across to meet", at(480, 300), at(520, 300), nil0, nil0, nil, game.Ongoing)
	meeting(t, "too far up to meet", at(480, 300), at(480, 345), nil0, nil0, nil, game.Ongoing)
	meeting(t, "across the wrap", at(5, 300), at(950, 320), nil0, [2]int{1, 0}, []string{"destroyed:1", "score:0"}, game.Ongoing)
	meeting(t, "shielded riders pass", at(480, 300), Rider{X: 500, Y: 310, Shield: 30}, nil0, nil0, nil, game.Ongoing)
	meeting(t, "the winning point", at(480, 310), at(500, 300), [2]int{1, 2}, [2]int{1, 3}, []string{"destroyed:0", "score:1"}, game.Win(1))
	meeting(t, "into the lava", at(200, 547.9), at(700, 300), nil0, [2]int{0, 1}, []string{"destroyed:0", "score:1"}, game.Ongoing)
	meeting(t, "saved by the ground", at(480, 499), at(700, 300), nil0, nil0, nil, game.Ongoing)
}

// glance puts the riders at a and b, level, and steps once.  They should
// then be moving apart at wantVX.
func glance(t *testing.T, name string, a, b Rider, wantVX [2]float64) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		g.Riders = [2]Rider{a, b}
		g.Step([2]game.Input{})
		if got := [2]float64{g.Riders[0].VX, g.Riders[1].VX}; got != wantVX {
			t.Errorf("speeds %v, want %v", got, wantVX)
		}
		if d := math.Abs(Across(g.Riders[0].X, g.Riders[1].X)); d < Reach {
			t.Errorf("still %.1f apart, want at least %.1f", d, Reach)
		}
	})
}

func TestGlance(t *testing.T) {
	glance(t, "0 on the left", Rider{X: 470, Y: 300, VX: 2}, Rider{X: 490, Y: 300, VX: -2}, [2]float64{-BounceSpeed, BounceSpeed})
	glance(t, "0 on the right", Rider{X: 490, Y: 300, VX: -2}, Rider{X: 470, Y: 300, VX: 2}, [2]float64{BounceSpeed, -BounceSpeed})
	glance(t, "across the wrap", Rider{X: 950, Y: 300, VX: 2}, Rider{X: 5, Y: 300, VX: -2}, [2]float64{-BounceSpeed, BounceSpeed})
	glance(t, "dead on, at rest", Rider{X: 480, Y: 300}, Rider{X: 480, Y: 300}, [2]float64{-BounceSpeed, BounceSpeed})
}

// afterUnseat has player 0 unseat player 1 and then runs for ticks with
// nobody touching the controls.  Player 1's rider should then be want.
func afterUnseat(t *testing.T, name string, ticks int, want Rider) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		g.Riders = [2]Rider{{X: 480, Y: 300}, {X: 500, Y: 310}}
		g.Step([2]game.Input{})
		for range ticks {
			g.Step([2]game.Input{})
		}
		if got := g.Riders[1]; !near(got, want) {
			t.Errorf("rider %s\n          want %s", show(got), show(want))
		}
	})
}

func TestRespawn(t *testing.T) {
	back := Spawn(1)
	shielded := back
	shielded.Shield = ShieldTicks
	afterUnseat(t, "gone for a moment", 30, Rider{X: 500, Y: 310.15, Down: RespawnTicks - 30})
	afterUnseat(t, "back on its ledge, shielded", RespawnTicks, shielded)
	afterUnseat(t, "shield worn off", RespawnTicks+ShieldTicks, back)
}

// resultAt sets the clock to tick and the score to score, and steps once
// with the riders apart.  The round should then have come to want.
func resultAt(t *testing.T, name string, tick int, score [2]int, want game.Result) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		g.Tick, g.Score = tick-1, score
		g.Step([2]game.Input{})
		if g.Result() != want {
			t.Errorf("result %+v, want %+v", g.Result(), want)
		}
	})
}

func TestResult(t *testing.T) {
	resultAt(t, "a lead early", LeadWins-1, [2]int{1, 0}, game.Ongoing)
	resultAt(t, "a lead in sudden death", LeadWins, [2]int{0, 2}, game.Win(1))
	resultAt(t, "level in sudden death", LeadWins, [2]int{1, 1}, game.Ongoing)
	resultAt(t, "level at the limit", Limit, [2]int{1, 1}, game.Tie)
}

func TestCPURounds(t *testing.T) {
	gametest.CheckRounds(t, Info, 100, [2]int{game.Normal, game.Normal}, 0.1)
	gametest.CheckRounds(t, Info, 100, [2]int{game.Hard, game.Easy}, 0.1)
}
