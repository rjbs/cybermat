package frogger

import (
	"testing"

	"circuitduel/game"
	"circuitduel/game/gametest"
)

// Some lanes for the rule tests, all with something whose left edge is at
// x = 200 at tick zero.
var (
	water   = Lane{River: true}
	car     = Lane{Things: []Thing{{At: 200, Len: 50, Dive: -1}}}
	slowLog = Lane{River: true, Vel: 1, Things: []Thing{{At: 200, Len: 120, Dive: -1}}}
	fastLog = Lane{River: true, Vel: 3, Things: []Thing{{At: 200, Len: 280, Dive: -1}}}
	// A raft that's under from tick 1 to DiveUnder.
	diving = Lane{River: true, Things: []Thing{{At: 200, Len: 80, Dive: DiveCycle - DiveUnder}}}
)

// afterTaps clears the field but for lane, at row 1, puts frog 0 at row
// and x, and steps once per entry of taps, tapping that entry.  The frog
// should end up at wantRow and wantX, and out if wantOut.
func afterTaps(t *testing.T, name string, lane Lane, row int, x float64, taps []game.Buttons,
	wantRow int, wantX float64, wantOut bool) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		g.Lanes = [Rows]Lane{1: lane}
		g.Frogs[0].Row, g.Frogs[0].X = row, x
		for _, b := range taps {
			g.Step([2]game.Input{{Held: b, Pressed: b}})
		}
		f := g.Frogs[0]
		if f.Row != wantRow || f.X < wantX-0.01 || f.X > wantX+0.01 || (f.Out > 0) != wantOut {
			t.Errorf("frog at row %d, x %.2f, out %v; want row %d, x %.2f, out %v",
				f.Row, f.X, f.Out > 0, wantRow, wantX, wantOut)
		}
	})
}

// ticks is n ticks with nothing tapped, after any taps given.
func ticks(n int, taps ...game.Buttons) []game.Buttons {
	return append(taps, make([]game.Buttons, n)...)
}

// then is n ticks with nothing tapped, then taps.
func then(n int, taps ...game.Buttons) []game.Buttons {
	return append(make([]game.Buttons, n), taps...)
}

func TestHops(t *testing.T) {
	U, L, R, D := game.Up, game.Left, game.Right, game.Down
	afterTaps(t, "hop up", Lane{}, 0, 240, ticks(0, U), 1, 240, false)
	afterTaps(t, "hop sideways", Lane{}, 0, 240, ticks(HopCool, L, R), 0, 240, false)
	afterTaps(t, "a tap while cooling down is kept", Lane{}, 0, 240, ticks(HopCool, U, U), 2, 240, false)
	afterTaps(t, "no hop below the start", Lane{}, 0, 240, ticks(0, D), 0, 240, false)
	afterTaps(t, "no hop off the side", Lane{}, 0, 20, ticks(0, L), 0, 20, false)
	afterTaps(t, "car strikes", car, 0, 220, ticks(0, U), 1, 220, true)
	afterTaps(t, "car misses", car, 0, 300, ticks(5, U), 1, 300, false)
	afterTaps(t, "car arrives", Lane{Vel: 2, Things: car.Things}, 0, 300, ticks(20, U), 1, 300, true)
	afterTaps(t, "water drowns", water, 0, 240, ticks(0, U), 1, 240, true)
	afterTaps(t, "log carries", slowLog, 0, 240, ticks(9, U), 1, 250, false)
	afterTaps(t, "log missed", slowLog, 0, 330, ticks(0, U), 1, 331, true)
	afterTaps(t, "log carries off the side", fastLog, 0, 460, ticks(9, U), 1, 481, true)
	afterTaps(t, "raft under", diving, 0, 240, ticks(0, U), 1, 240, true)
	afterTaps(t, "raft surfaced", diving, 0, 240, then(DiveUnder-1, U), 1, 240, false)
	afterTaps(t, "out, then back at the start", water, 0, 100, ticks(OutTicks, U), 0, 240, false)
	afterTaps(t, "safe on the median", water, 5, 240, ticks(30, U), Median, 240, false)
}

// atTick puts the frogs at the given rows, with the given bests reached
// at the given ticks, sets the clock to tick, and steps once with taps.
// The round should then have ended as want says.
func atTick(t *testing.T, name string, tick int, rows, best, bestAt [2]int, taps [2]game.Buttons, want game.Result) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		g.Lanes = [Rows]Lane{}
		g.Tick = tick
		for p := range g.Frogs {
			g.Frogs[p] = Frog{Row: rows[p], X: 240, Best: best[p], BestAt: bestAt[p]}
		}
		g.Step([2]game.Input{{Pressed: taps[0]}, {Pressed: taps[1]}})
		if r := g.Result(); r != want {
			t.Errorf("result %+v, want %+v", r, want)
		}
	})
}

func TestResults(t *testing.T) {
	U := game.Up
	z := [2]int{}
	atTick(t, "left home first", 100, [2]int{11, 11}, z, z, [2]game.Buttons{U, 0}, game.Win(0))
	atTick(t, "right home first", 100, [2]int{10, 11}, z, z, [2]game.Buttons{0, U}, game.Win(1))
	atTick(t, "home together", 100, [2]int{11, 11}, z, z, [2]game.Buttons{U, U}, game.Tie)
	atTick(t, "nobody home yet", 100, [2]int{10, 10}, z, z, [2]game.Buttons{U, U}, game.Ongoing)
	atTick(t, "time: further wins", Limit-1, [2]int{0, 0}, [2]int{8, 9}, [2]int{50, 900}, [2]game.Buttons{}, game.Win(1))
	atTick(t, "time: there first wins", Limit-1, [2]int{0, 0}, [2]int{9, 9}, [2]int{900, 50}, [2]game.Buttons{}, game.Win(1))
	atTick(t, "time: dead level", Limit-1, [2]int{0, 0}, [2]int{9, 9}, [2]int{50, 50}, [2]game.Buttons{}, game.Tie)
}

// Every lane repeats each half-width, so a frog at the same spot on either
// side meets the same fate.
func TestHalvesAlike(t *testing.T) {
	g := New(7)
	v := g.View().(view)
	for _, l := range v.Lanes {
		var sides [2][]float64
		for _, th := range l.Things {
			switch {
			case th.X >= 0 && th.X < Half:
				sides[0] = append(sides[0], th.X)
			case th.X >= Half:
				sides[1] = append(sides[1], th.X-Half)
			}
		}
		if len(sides[0]) != len(sides[1]) {
			t.Fatalf("row %d: %d things start on the left, %d on the right", l.Row, len(sides[0]), len(sides[1]))
		}
		for i := range sides[0] {
			if d := sides[0][i] - sides[1][i]; d < -1e-9 || d > 1e-9 {
				t.Errorf("row %d: thing %d at %.1f on the left, %.1f on the right", l.Row, i, sides[0][i], sides[1][i])
			}
		}
	}
}

func TestCPURounds(t *testing.T) {
	gametest.CheckRounds(t, Info, 100, [2]int{game.Normal, game.Normal}, 0.25)
	gametest.CheckRounds(t, Info, 100, [2]int{game.Hard, game.Easy}, 0.25)
}
