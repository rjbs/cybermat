package touchdown

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"cybermat/game"
	"cybermat/game/gametest"
)

// An approach is a lander's state just before touchdown: how far its
// center is from the middle of its pad, its velocity, and its tilt in
// degrees, all in the left half's frame.
type approach struct {
	dx, vx, vy, tilt float64
}

// flat is a lander upright over its pad's center, barely moving: it will
// land gently.
var flat = approach{vy: 0.1}

// high is a lander parked far above its pad, nowhere near touching down.
var high = approach{vy: -1}

// approached is a new game with each player's lander a few units above
// its pad as described by its approach.
func approached(approaches [2]approach) *Game {
	g := New(1)
	for p, a := range approaches {
		pad := g.Pad
		y := pad.Y - FootDrop - 3
		if a == high {
			y = StartY
		}
		g.Landers[p] = Lander{
			X: (pad.X0+pad.X1)/2 + a.dx, Y: y,
			VX: a.vx, VY: a.vy, Angle: a.tilt * math.Pi / 180, Fuel: FuelMax,
		}
	}
	return g
}

// touchdown places each player's lander as described by its approach, lets
// them fall with no input, and checks the round's result when it first
// ends.
func touchdown(t *testing.T, name string, approaches [2]approach, want game.Result) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := approached(approaches)
		for i := 0; i < 30 && !g.Result().Done; i++ {
			g.Step([2]game.Input{})
		}
		if got := g.Result(); got != want {
			t.Errorf("result %+v, want %+v", got, want)
		}
	})
}

func TestTouchdown(t *testing.T) {
	touchdown(t, "gentle landing wins", [2]approach{flat, high}, game.Win(0))
	touchdown(t, "right side lands too", [2]approach{high, flat}, game.Win(1))
	touchdown(t, "drifting a little is fine", [2]approach{{dx: 10, vx: 0.5, vy: 0.6, tilt: 13}, high}, game.Win(0))
	touchdown(t, "falling too fast crashes", [2]approach{{vy: 1.0}, high}, game.Win(1))
	touchdown(t, "sliding too fast crashes", [2]approach{{vx: 0.8, vy: 0.2}, high}, game.Win(1))
	touchdown(t, "tilted crashes", [2]approach{{vy: 0.2, tilt: 18}, high}, game.Win(1))
	touchdown(t, "a foot off the pad crashes", [2]approach{{dx: PadW/2 - 4, vy: 0.2}, high}, game.Win(1))
	touchdown(t, "landing beats crashing", [2]approach{{vy: 0.9}, flat}, game.Win(1))
	touchdown(t, "both land alike", [2]approach{flat, flat}, game.Tie)
	touchdown(t, "both land, the softer wins", [2]approach{{vy: 0.3}, {vx: 0.1, vy: 0.3}}, game.Win(0))
	touchdown(t, "both crash", [2]approach{{vy: 1}, {vy: 1}}, game.Tie)
}

// eventsOnApproach places each player's lander as touchdown does, lets
// them fall until the round ends, and checks the events reported along the
// way, each written as kind:player.  Every event must also be placed where
// the view shows that player's lander.
func eventsOnApproach(t *testing.T, name string, approaches [2]approach, want []string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := approached(approaches)
		var got []string
		for i := 0; i < 30 && !g.Result().Done; i++ {
			g.Step([2]game.Input{})
			v := g.View().(view)
			for _, ev := range g.Events() {
				got = append(got, fmt.Sprintf("%s:%d", ev.Kind, ev.Player))
				if l := v.Landers[ev.Player]; ev.X != l.X || ev.Y != l.Y {
					t.Errorf("%s at (%.1f, %.1f), but lander at (%.1f, %.1f)", ev.Kind, ev.X, ev.Y, l.X, l.Y)
				}
			}
		}
		g.Step([2]game.Input{})
		if len(g.Events()) != 0 {
			t.Errorf("events %v after the round ended", g.Events())
		}
		if !slices.Equal(got, want) {
			t.Errorf("events %v, want %v", got, want)
		}
	})
}

func TestEvents(t *testing.T) {
	eventsOnApproach(t, "a landing", [2]approach{flat, high}, []string{"landed:0"})
	eventsOnApproach(t, "a crash on the right", [2]approach{high, {vy: 1}}, []string{"destroyed:1"})
	eventsOnApproach(t, "one lands as one crashes", [2]approach{{vx: 0.7, vy: 0.5}, {vy: 0.5}}, []string{"destroyed:0", "landed:1"})
	eventsOnApproach(t, "both crash", [2]approach{{vy: 1}, {vy: 1}}, []string{"destroyed:0", "destroyed:1"})
}

// leaves puts player 0's lander at (x, y) with velocity (vx, vy) and says
// whether it has crashed after ticks with no input.
func leaves(t *testing.T, name string, x, y, vx, vy float64, ticks int, want bool) {
	t.Helper()
	g := New(1)
	g.Landers[0] = Lander{X: x, Y: y, VX: vx, VY: vy, Fuel: FuelMax}
	g.Landers[1].Y = StartY
	for i := 0; i < ticks; i++ {
		g.Step([2]game.Input{})
	}
	if got := g.Landers[0].Crashed; got != want {
		t.Errorf("%s: crashed %v, want %v", name, got, want)
	}
}

func TestBounds(t *testing.T) {
	leaves(t, "off the left edge", 20, 100, -2, 0, 10, true)
	leaves(t, "across the divider", HalfW-20, 100, 2, 0, 10, true)
	leaves(t, "off the top", 200, 15, 0, -2, 10, true)
	leaves(t, "still inside", 200, 100, 0.5, 0, 10, false)
}

// hoverEnds has both landers burn just enough to hold altitude from the
// start, and checks the round still ends, both out of fuel and down,
// before the limit.
func hoverEnds(t *testing.T, seed uint64, want game.Result) {
	t.Helper()
	g := New(seed)
	for !g.Result().Done {
		var in [2]game.Input
		for p, l := range g.Landers {
			if l.VY > 0 {
				in[p].Held = game.Up
			}
		}
		g.Step(in)
	}
	if g.Tick >= Limit || g.Result() != want {
		t.Errorf("seed %d: %+v after %.1fs, want %+v before the limit", seed, g.Result(), float64(g.Tick)/game.TickHz, want)
	}
}

func TestFuelRunsOut(t *testing.T) {
	hoverEnds(t, 1, game.Tie)
	hoverEnds(t, 2, game.Tie)
}

// burn fires player 0's engine for ticks with fuel to start, and checks
// how much fuel is left and whether it's firing at the end.
func burn(t *testing.T, name string, fuel, ticks, wantFuel int, wantFiring bool) {
	t.Helper()
	g := New(1)
	g.Landers[0].Fuel = fuel
	for i := 0; i < ticks; i++ {
		g.Step([2]game.Input{{Held: game.A}})
	}
	if l := g.Landers[0]; l.Fuel != wantFuel || l.Firing != wantFiring {
		t.Errorf("%s: fuel %d, firing %v; want %d, %v", name, l.Fuel, l.Firing, wantFuel, wantFiring)
	}
}

func TestFuel(t *testing.T) {
	burn(t, "burning uses fuel", 100, 30, 70, true)
	burn(t, "empty tanks don't fire", 10, 30, 0, false)
}

// mirrorFlight has player 0 hold buttons for ticks and player 1 hold
// their mirror image, and checks the two landers are then reflections of
// each other in the view.
func mirrorFlight(t *testing.T, name string, held game.Buttons, ticks int) {
	t.Helper()
	mirror := held &^ (game.Left | game.Right)
	if held&game.Left != 0 {
		mirror |= game.Right
	}
	if held&game.Right != 0 {
		mirror |= game.Left
	}
	g := New(1)
	for i := 0; i < ticks && !g.Result().Done; i++ {
		g.Step([2]game.Input{{Held: held}, {Held: mirror}})
	}
	v := g.View().(view)
	a, b := v.Landers[0], v.Landers[1]
	if b.X != W-a.X || a.Y != b.Y || a.Angle != -b.Angle || a.Crashed != b.Crashed {
		t.Errorf("%s: landers %+v and %+v aren't mirrored", name, a, b)
	}
	s := g.Setup().(setup)
	if s.Pads[1].X1 != W-s.Pads[0].X0 || s.Terrain[1][len(s.Terrain[1])-2][0] != W-s.Terrain[0][1][0] {
		t.Errorf("%s: grounds aren't mirrored", name)
	}
}

func TestMirrored(t *testing.T) {
	mirrorFlight(t, "falling", 0, 60)
	mirrorFlight(t, "turning left and burning", game.Left|game.Up, 50)
	mirrorFlight(t, "turning right and burning", game.Right|game.A, 50)
	mirrorFlight(t, "all the way to a crash", game.Right, 2000)
}
func TestCPURounds(t *testing.T) {
	gametest.CheckRounds(t, Info, 100, [2]int{game.Normal, game.Normal}, 0.25)
	gametest.CheckRounds(t, Info, 100, [2]int{game.Hard, game.Easy}, 0.25)
}

func TestSolo(t *testing.T) {
	gametest.CheckSolo(t, Info, 100, game.Normal, 0.5, 0)
}

func TestUntimed(t *testing.T) {
	gametest.CheckUntimed(t, Info, 20, Limit)
}
