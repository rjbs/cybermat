package gravitywell

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"cybermat/game"
	"cybermat/game/gametest"
)

// at is a ship at (x, y) moving at (vx, vy) with its nose at angle a,
// fully fueled and armed.
func at(x, y, vx, vy, a float64) Ship {
	return Ship{Body: Body{X: x, Y: y, VX: vx, VY: vy}, Angle: a, Fuel: FuelMax, Torps: TorpsMax}
}

// parked is a ship far out in a corner, where the star's pull is weakest,
// to stand by while the other is tested.
var parked = at(60, 60, 0, 0, 0)

// pulled lets a ship at rest at (x, y) fall for a tick, and checks which
// way the star pulls it: the signs of its velocity afterward.
func pulled(t *testing.T, name string, x, y float64, sx, sy int) {
	t.Helper()
	g := New(1)
	g.Ships = [2]Ship{at(x, y, 0, 0, 0), parked}
	g.Step([2]game.Input{})
	v := g.Ships[0].Body
	if sign(v.VX) != sx || sign(v.VY) != sy {
		t.Errorf("%s: velocity (%.4f, %.4f), want signs (%d, %d)", name, v.VX, v.VY, sx, sy)
	}
}

func sign(v float64) int {
	switch {
	case v > 1e-9:
		return 1
	case v < -1e-9:
		return -1
	}
	return 0
}

func TestGravity(t *testing.T) {
	pulled(t, "left of the star", StarX-200, StarY, 1, 0)
	pulled(t, "right of the star", StarX+200, StarY, -1, 0)
	pulled(t, "above the star", StarX, StarY-200, 0, 1)
	pulled(t, "below and left", StarX-150, StarY+150, 1, -1)
}

// afterCoasting places the ships, lets them fly for ticks with nobody at
// the controls, and checks the result.
func afterCoasting(t *testing.T, name string, ships [2]Ship, ticks int, want game.Result) {
	t.Helper()
	g := New(1)
	g.Ships = ships
	for range ticks {
		g.Step([2]game.Input{})
	}
	if g.Result() != want {
		t.Errorf("%s: result %+v, want %+v", name, g.Result(), want)
	}
}

func TestStar(t *testing.T) {
	afterCoasting(t, "falls into the star", [2]Ship{at(StarX-80, StarY, 0, 0, 0), parked}, 240, game.Win(1))
	afterCoasting(t, "the other falls in", [2]Ship{parked, at(StarX, StarY+80, 0, 0, 0)}, 240, game.Win(0))
	afterCoasting(t, "both fall in together", [2]Ship{at(StarX-80, StarY, 0, 0, 0), at(StarX+80, StarY, 0, 0, 0)}, 240, game.Tie)
	afterCoasting(t, "the starting orbits hold", [2]Ship{Start(0), Start(1)}, 600, game.Ongoing)
}

// afterFlying places ship 0 as given, lets it fly for ticks, and checks
// where it ends up, give or take a unit.
func afterFlying(t *testing.T, name string, s Ship, ticks int, x, y float64) {
	t.Helper()
	g := New(1)
	g.Ships = [2]Ship{s, at(StarX, 40, 0, 0, 0)}
	for range ticks {
		g.Step([2]game.Input{})
	}
	if got := g.Ships[0]; math.Abs(got.X-x) > 1 || math.Abs(got.Y-y) > 1 {
		t.Errorf("%s: at (%.1f, %.1f), want (%.1f, %.1f)", name, got.X, got.Y, x, y)
	}
}

// orbiting sets ship 0 on a circular orbit of radius r and lets it fly for
// ticks, and checks that it keeps within a unit of that radius all the
// way round.
func orbiting(t *testing.T, name string, r float64, ticks int) {
	t.Helper()
	g := New(1)
	g.Ships = [2]Ship{at(StarX-r, StarY, 0, -math.Sqrt(GM/r), 0), at(StarX+r, StarY, 0, math.Sqrt(GM/r), 0)}
	for range ticks {
		g.Step([2]game.Input{})
		if d := fromStar(g.Ships[0].X, g.Ships[0].Y); math.Abs(d-r) > 1 {
			t.Errorf("%s: %.1f from the star, want %.1f", name, d, r)
			return
		}
	}
}

func TestOrbit(t *testing.T) {
	orbiting(t, "close in", 60, 300)
	orbiting(t, "where the ships start", StartR, 700)
	orbiting(t, "far out", 280, 1000)
}

func TestWrap(t *testing.T) {
	afterFlying(t, "off the left", at(2, 40, -4, 0, 0), 1, W-2, 40)
	afterFlying(t, "off the right", at(W-2, 40, 4, 0, 0), 1, 2, 40)
	afterFlying(t, "off the top", at(40, 2, 0, -4, 0), 1, 40, H-2)
	afterFlying(t, "off the bottom", at(40, H-2, 0, 4, 0), 1, 40, 2)
}

// eventsAfterFiring places the ships, has player 0 tap fire on each of
// the first taps ticks, and runs for ticks in all, checking the events
// reported along the way, each written as kind:player, and the result.
func eventsAfterFiring(t *testing.T, name string, ships [2]Ship, taps, ticks int, want []string, result game.Result) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		g.Ships = ships
		fire := game.Input{Held: game.A, Pressed: game.A}
		var got []string
		for i := range ticks {
			var in [2]game.Input
			if i < taps {
				in[0] = fire
			}
			g.Step(in)
			for _, ev := range g.Events() {
				got = append(got, fmt.Sprintf("%s:%d", ev.Kind, ev.Player))
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("events %v, want %v", got, want)
		}
		if g.Result() != result {
			t.Errorf("result %+v, want %+v", g.Result(), result)
		}
	})
}

func TestTorpedoes(t *testing.T) {
	shooter := at(100, 60, 0, 0, 0)
	empty := shooter
	empty.Torps = 0
	eventsAfterFiring(t, "a hit", [2]Ship{shooter, at(250, 60, 0, 0, 0)}, 1, 60,
		[]string{"fire:0", "destroyed:1"}, game.Win(0))
	eventsAfterFiring(t, "aimed away", [2]Ship{shooter, at(40, 200, 0, 0, 0)}, 1, 60,
		[]string{"fire:0"}, game.Ongoing)
	eventsAfterFiring(t, "across the edge", [2]Ship{at(40, 60, 0, 0, math.Pi), at(860, 60, 0, 0, 0)}, 1, 60,
		[]string{"fire:0", "destroyed:1"}, game.Win(0))
	eventsAfterFiring(t, "swallowed by the star", [2]Ship{at(StarX-150, StarY, 0, 0, 0), at(StarX+150, StarY, 0, 0, 0)}, 1, 45,
		[]string{"fire:0"}, game.Ongoing)
	eventsAfterFiring(t, "out of torpedoes", [2]Ship{empty, at(250, 60, 0, 0, 0)}, 1, 60,
		nil, game.Ongoing)
	eventsAfterFiring(t, "reloading between shots", [2]Ship{at(100, 60, 0, 0, -math.Pi/2), parked}, Reload+1, Reload+1,
		[]string{"fire:0", "fire:0"}, game.Ongoing)
}

// curve fires a torpedo from a ship at rest at (x, y) with its nose at
// angle a and follows it for ticks, and checks which way gravity has
// bent it: the sign of its velocity's turn, clockwise positive.
func curve(t *testing.T, name string, x, y, a float64, ticks, want int) {
	t.Helper()
	g := New(1)
	g.Ships = [2]Ship{at(x, y, 0, 0, a), at(StarX, H-30, 0, 0, 0)}
	g.Step([2]game.Input{{Held: game.A, Pressed: game.A}})
	for range ticks {
		g.Step([2]game.Input{})
	}
	if len(g.Torps) != 1 {
		t.Fatalf("%s: %d torpedoes in flight, want 1", name, len(g.Torps))
	}
	tp := g.Torps[0]
	if got := sign(math.Remainder(math.Atan2(tp.VY, tp.VX)-a, 2*math.Pi)); got != want {
		t.Errorf("%s: turned %d, want %d", name, got, want)
	}
}

func TestTorpedoGravity(t *testing.T) {
	curve(t, "passing above the star bends down", StarX-200, StarY-60, 0, 40, 1)
	curve(t, "passing below the star bends up", StarX-200, StarY+60, 0, 40, -1)
}

// afterBurning has player 0 hold thrust for ticks with fuel to start, and
// checks the fuel left and how fast the ship is going, give or take a
// little for the star's pull.
func afterBurning(t *testing.T, name string, fuel, ticks, wantFuel int, wantSpeed float64) {
	t.Helper()
	s := at(60, 60, 0, 0, 0)
	s.Fuel = fuel
	g := New(1)
	g.Ships = [2]Ship{s, at(StarX, H-30, 0, 0, 0)}
	for range ticks {
		g.Step([2]game.Input{{Held: game.Up}})
	}
	got := g.Ships[0]
	if got.Fuel != wantFuel || math.Abs(got.VX-wantSpeed) > 0.1 {
		t.Errorf("%s: fuel %d, speed %.2f; want %d, %.2f", name, got.Fuel, got.VX, wantFuel, wantSpeed)
	}
}

func TestFuel(t *testing.T) {
	afterBurning(t, "burning", FuelMax, 20, FuelMax-20, 20*Thrust)
	afterBurning(t, "running dry", 10, 20, 0, 10*Thrust)
	afterBurning(t, "empty", 0, 20, 0, 0)
}

// atTheLimit places the ships at the limit and steps once.  The result
// should be want, with events as given.
func atTheLimit(t *testing.T, name string, ships [2]Ship, want game.Result, events []string) {
	t.Helper()
	g := New(1)
	g.Ships, g.Tick = ships, Limit-1
	g.Step([2]game.Input{})
	var got []string
	for _, ev := range g.Events() {
		got = append(got, fmt.Sprintf("%s:%d", ev.Kind, ev.Player))
	}
	if g.Result() != want || !slices.Equal(got, events) {
		t.Errorf("%s: result %+v with %v, want %+v with %v", name, g.Result(), got, want, events)
	}
}

func TestLimit(t *testing.T) {
	far, near := at(60, 60, 0, 0, 0), at(StarX-200, StarY, 0, 0, 0)
	atTheLimit(t, "nearer the star loses", [2]Ship{near, far}, game.Win(1), []string{"destroyed:0"})
	atTheLimit(t, "the other nearer", [2]Ship{far, near}, game.Win(0), []string{"destroyed:1"})
	atTheLimit(t, "both alike", [2]Ship{Start(0), Start(1)}, game.Tie, nil)
}

// collapsing checks the star's pull and reach some ticks into a round.
func collapsing(t *testing.T, name string, tick int, pull, reach float64) {
	t.Helper()
	if Pull(tick) != pull || Reach(tick) != reach {
		t.Errorf("%s: pull %.0f, reach %.0f; want %.0f, %.0f", name, Pull(tick), Reach(tick), pull, reach)
	}
}

func TestCollapse(t *testing.T) {
	collapsing(t, "at the start", 0, GM, StarR)
	collapsing(t, "just before", CollapseAt, GM, StarR)
	collapsing(t, "five seconds on", CollapseAt+5*game.TickHz, GM*(1+5*Deepen), StarR+5*Swell)
}

// cpuFlying sets the ships as given and lets a CPU of skill fly ship 0
// for ticks while ship 1 coasts, and checks the result.
func cpuFlying(t *testing.T, name string, skill int, ships [2]Ship, ticks int, want game.Result) {
	t.Helper()
	g := New(1)
	g.Ships = ships
	cpu := Info.CPU(g, 0, skill, 1)
	for range ticks {
		g.Step([2]game.Input{cpu.Think(g)})
	}
	if g.Result() != want {
		t.Errorf("%s: result %+v, want %+v", name, g.Result(), want)
	}
}

func TestCPU(t *testing.T) {
	unarmed := func(s Ship) Ship { s.Torps = 0; return s }
	falling := unarmed(at(StarX-140, StarY, 0, 0.3, 0))
	circling := unarmed(at(StarX+StartR, StarY, 0, math.Sqrt(GM/StartR), 0))
	cpuFlying(t, "easy steers clear of the star", game.Easy, [2]Ship{falling, circling}, 300, game.Ongoing)
	cpuFlying(t, "hard steers clear of the star", game.Hard, [2]Ship{falling, circling}, 300, game.Ongoing)
	cpuFlying(t, "normal leads a moving target", game.Normal, [2]Ship{Start(0), circling}, 300, game.Win(0))
	cpuFlying(t, "hard shoots round the star", game.Hard, [2]Ship{Start(0), Start(1)}, 300, game.Win(0))
}

func TestCPURounds(t *testing.T) {
	gametest.CheckRounds(t, Info, 100, [2]int{game.Normal, game.Normal}, 0.1)
	gametest.CheckRounds(t, Info, 100, [2]int{game.Hard, game.Easy}, 0.1)
}
