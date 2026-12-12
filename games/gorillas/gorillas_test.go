package gorillas

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"cybermat/game"
	"cybermat/game/gametest"
)

// Flat is the roof height of the city flatCity builds.
const Flat = H - 200

// flatCity is a game on a level skyline, with the throwers on its second
// building from each end and the given wind.
func flatCity(wind float64) *Game {
	g := New(1)
	g.Buildings = nil
	for x := 0.0; x < W; x += 80 {
		g.Buildings = append(g.Buildings, Building{X: x, W: 80, Top: Flat})
	}
	g.Wind = wind
	g.Throwers[0] = Thrower{X: 120, Y: Flat, Angle: 45, Power: 10}
	g.Throwers[1] = Thrower{X: W - 120, Y: Flat, Angle: 45, Power: 10}
	return g
}

// aim is a throw: degrees above level and launch speed.
type aim struct{ angle, power float64 }

// throwAll has each player with an aim throw it on the first tick, in a
// flat city with the given wind, and runs until the round ends or ticks
// pass, calling each after every tick.
func throwAll(wind float64, aims [2]*aim, ticks int, each func(*Game)) *Game {
	g := flatCity(wind)
	var in [2]game.Input
	for p, a := range aims {
		if a != nil {
			g.Throwers[p].Angle, g.Throwers[p].Power = a.angle, a.power
			in[p].Pressed = game.A
		}
	}
	g.Step(in)
	each(g)
	for i := 1; i < ticks && !g.result.Done; i++ {
		g.Step([2]game.Input{})
		each(g)
	}
	return g
}

// afterThrows throws as throwAll does.  The result should then be want,
// with holes craters blasted.
func afterThrows(t *testing.T, name string, wind float64, aims [2]*aim, ticks int, want game.Result, holes int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := throwAll(wind, aims, ticks, func(*Game) {})
		if g.result != want {
			t.Errorf("result %+v, want %+v", g.result, want)
		}
		if len(g.Holes) != holes {
			t.Errorf("%d craters, want %d", len(g.Holes), holes)
		}
	})
}

func TestThrows(t *testing.T) {
	on := &aim{45, stillAir(flatCity(0), 0, 45)}
	short := &aim{45, 6}
	wild := &aim{20, 16}
	afterThrows(t, "on target wins", 0, [2]*aim{on, nil}, 300, game.Win(0), 0)
	afterThrows(t, "on target from the right wins", 0, [2]*aim{nil, on}, 300, game.Win(1), 0)
	afterThrows(t, "both on target is a tie", 0, [2]*aim{on, on}, 300, game.Tie, 0)
	afterThrows(t, "outward wind is mirrored, both miss alike", MaxWind, [2]*aim{on, on}, 300, game.Ongoing, 2)
	afterThrows(t, "short shot craters a roof", 0, [2]*aim{short, nil}, 300, game.Ongoing, 1)
	afterThrows(t, "wild shot leaves the city", 0, [2]*aim{wild, nil}, 300, game.Ongoing, 0)
	afterThrows(t, "outward wind holds a good throw back", MaxWind, [2]*aim{on, nil}, 300, game.Ongoing, 1)
}

// eventsAfterThrows throws as throwAll does, in still air, and checks the
// events reported along the way, each written as kind:player.
func eventsAfterThrows(t *testing.T, name string, aims [2]*aim, want []string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		var got []string
		throwAll(0, aims, 300, func(g *Game) {
			for _, ev := range g.Events() {
				got = append(got, fmt.Sprintf("%s:%d", ev.Kind, ev.Player))
			}
		})
		if !slices.Equal(got, want) {
			t.Errorf("events %v, want %v", got, want)
		}
	})
}

func TestEvents(t *testing.T) {
	on := &aim{45, stillAir(flatCity(0), 0, 45)}
	short := &aim{45, 6}
	wild := &aim{20, 16}
	eventsAfterThrows(t, "on target", [2]*aim{on, nil}, []string{"fire:0", "destroyed:1"})
	eventsAfterThrows(t, "both on target", [2]*aim{on, on}, []string{"fire:0", "fire:1", "destroyed:1", "destroyed:0"})
	eventsAfterThrows(t, "short shot hits a roof", [2]*aim{short, nil}, []string{"fire:0", "hit:-1"})
	eventsAfterThrows(t, "wild shot leaves the city", [2]*aim{nil, wild}, []string{"fire:1"})
}

// atTheBell sets each player's nearest miss (-1 for none) and runs the
// last tick of the round.  The result should be want.
func atTheBell(t *testing.T, name string, best [2]float64, want game.Result) {
	t.Helper()
	g := flatCity(0)
	g.Best = best
	g.Tick = RoundTicks - 1
	g.Step([2]game.Input{})
	if g.result != want {
		t.Errorf("%s: result %+v, want %+v", name, g.result, want)
	}
}

func TestNearestMiss(t *testing.T) {
	atTheBell(t, "nearer miss wins", [2]float64{40, 90}, game.Win(0))
	atTheBell(t, "nearer miss wins from the right", [2]float64{90, 40}, game.Win(1))
	atTheBell(t, "any miss beats no throw", [2]float64{-1, 300}, game.Win(1))
	atTheBell(t, "no throws is a tie", [2]float64{-1, -1}, game.Tie)
	atTheBell(t, "level misses tie", [2]float64{50, 50}, game.Tie)
}

// throwsAfter has player 0 hold Space for ticks ticks and says how many
// charges they should have thrown.
func throwsAfter(t *testing.T, name string, ticks, want int) {
	t.Helper()
	g := flatCity(0)
	for range ticks {
		g.Step([2]game.Input{{Held: game.A, Pressed: game.A}})
	}
	if g.Thrown[0] != want {
		t.Errorf("%s: %d throws, want %d", name, g.Thrown[0], want)
	}
}

func TestReload(t *testing.T) {
	throwsAfter(t, "one at once", 1, 1)
	throwsAfter(t, "not again while in flight", Reload+5, 1)
	throwsAfter(t, "again once landed and reloaded", 120, 2)
}

// solidAt says whether a point in a flat city with the given craters is
// solid.
func solidAt(t *testing.T, name string, holes []Hole, x, y float64, want bool) {
	t.Helper()
	g := flatCity(0)
	g.Holes = holes
	if got := g.Solid(x, y); got != want {
		t.Errorf("%s: solid %v, want %v", name, got, want)
	}
}

func TestSolid(t *testing.T) {
	hole := []Hole{{X: 400, Y: Flat, R: Crater}}
	solidAt(t, "open sky", nil, 400, Flat-1, false)
	solidAt(t, "inside a building", nil, 400, Flat+1, true)
	solidAt(t, "inside a crater", hole, 400, Flat+Crater/2, false)
	solidAt(t, "just past a crater", hole, 400, Flat+Crater+1, true)
}

func TestMirrored(t *testing.T) {
	for seed := uint64(1); seed <= 50; seed++ {
		g := New(seed)
		n := len(g.Buildings)
		for i, b := range g.Buildings {
			m := g.Buildings[n-1-i]
			if math.Abs(b.X+b.W-(W-m.X)) > 1e-9 || b.W != m.W || b.Top != m.Top {
				t.Fatalf("seed %d: building %d %+v doesn't mirror %+v", seed, i, b, m)
			}
		}
		if a, b := g.Throwers[0], g.Throwers[1]; a.X != W-b.X || a.Y != b.Y || !g.Solid(a.X, a.Y+1) {
			t.Fatalf("seed %d: throwers %+v and %+v aren't mirrored on rooftops", seed, a, b)
		}
	}
}

func TestCPURounds(t *testing.T) {
	gametest.CheckRounds(t, Info, 100, [2]int{game.Normal, game.Normal}, 0.05)
	gametest.CheckRounds(t, Info, 100, [2]int{game.Hard, game.Easy}, 0.05)
}

// checkCrossing says where the CPU should judge a path came down through
// height y, and whether it should think the charge was still rising.
func checkCrossing(t *testing.T, name string, trail [][2]int, y, want float64, rising bool) {
	t.Helper()
	x, up := crossing(trail, y)
	if math.Abs(x-want) > 0.5 || up != rising {
		t.Errorf("%s: crossing %.1f rising %v, want %.1f rising %v", name, x, up, want, rising)
	}
}

func TestCrossing(t *testing.T) {
	arc := [][2]int{{0, 100}, {50, 50}, {100, 40}, {150, 80}, {200, 120}, {300, 300}}
	checkCrossing(t, "comes down through", arc, 100, 175, false)
	checkCrossing(t, "rises through, then comes down", arc, 60, 125, false)
	checkCrossing(t, "struck going up", arc[:2], 100, 50, true)
	checkCrossing(t, "struck coming down, above", arc[:4], 100, 150, false)
}

// afterHolding holds button b for player p for ten ticks and checks which
// way the aim's angle and power moved: +1, 0 or -1 each.
func afterHolding(t *testing.T, name string, p int, b game.Buttons, wantAngle, wantPower int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		before := g.Throwers[p]
		var in [2]game.Input
		in[p].Held = b
		for range 10 {
			g.Step(in)
		}
		after := g.Throwers[p]
		sign := func(d float64) int {
			switch {
			case d > 0:
				return 1
			case d < 0:
				return -1
			}
			return 0
		}
		if a, pw := sign(after.Angle-before.Angle), sign(after.Power-before.Power); a != wantAngle || pw != wantPower {
			t.Errorf("angle moved %d, power %d; want %d, %d", a, pw, wantAngle, wantPower)
		}
	})
}

func TestControls(t *testing.T) {
	afterHolding(t, "left player, ← raises", 0, game.Left, 1, 0)
	afterHolding(t, "left player, → lowers", 0, game.Right, -1, 0)
	afterHolding(t, "right player, → raises", 1, game.Right, 1, 0)
	afterHolding(t, "right player, ← lowers", 1, game.Left, -1, 0)
	afterHolding(t, "↑ adds power", 0, game.Up, 0, 1)
	afterHolding(t, "↓ cuts power", 1, game.Down, 0, -1)
}
