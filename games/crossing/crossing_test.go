package crossing

import (
	"fmt"
	"slices"
	"testing"

	"cybermat/game"
	"cybermat/game/gametest"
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
	afterTaps(t, "onto a lily pad", Lane{}, Goal-1, 240, ticks(0, U), Goal, 240, false)
	afterTaps(t, "onto a pad's edge", Lane{}, Goal-1, 240+PadW/2, ticks(0, U), Goal, 240+PadW/2, false)
	afterTaps(t, "into the hedge", Lane{}, Goal-1, 160, ticks(0, U), Goal, 160, true)
	afterTaps(t, "just off a pad", Lane{}, Goal-1, 241+PadW/2, ticks(0, U), Goal, 241+PadW/2, true)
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

// eventsAfterTaps clears the field but for lane, at row 1, puts player p's
// frog at row and x, and steps once per entry of taps, tapping that entry
// for p.  It checks the events reported along the way, each written as
// kind:player, and that each was placed at its frog.
func eventsAfterTaps(t *testing.T, name string, p int, lane Lane, row int, x float64, taps []game.Buttons, want []string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		g.Lanes = [Rows]Lane{1: lane}
		g.Frogs[p].Row, g.Frogs[p].X = row, x
		var got []string
		for _, b := range taps {
			var in [2]game.Input
			in[p] = game.Input{Held: b, Pressed: b}
			g.Step(in)
			for _, ev := range g.Events() {
				got = append(got, fmt.Sprintf("%s:%d", ev.Kind, ev.Player))
				f := g.Frogs[ev.Player]
				if wx, wy := f.X+float64(ev.Player)*Half, rowY(f.Row); ev.X != wx || ev.Y != wy {
					t.Errorf("%s at (%.1f, %.1f), but its frog is at (%.1f, %.1f)", ev.Kind, ev.X, ev.Y, wx, wy)
				}
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("events %v, want %v", got, want)
		}
	})
}

func TestEvents(t *testing.T) {
	U := game.Up
	eventsAfterTaps(t, "safe hops", 0, Lane{}, 0, 240, ticks(HopCool, U, U), nil)
	eventsAfterTaps(t, "struck", 0, car, 0, 220, ticks(OutTicks, U), []string{"hit:0"})
	eventsAfterTaps(t, "struck on the right", 1, car, 0, 220, ticks(OutTicks, U), []string{"hit:1"})
	eventsAfterTaps(t, "drowned twice", 0, water, 0, 240, append(ticks(OutTicks, U), U), []string{"hit:0", "hit:0"})
	eventsAfterTaps(t, "home", 1, Lane{}, Goal-1, 240, ticks(5, U), []string{"score:1"})
	eventsAfterTaps(t, "into the hedge", 0, Lane{}, Goal-1, 160, ticks(5, U), []string{"hit:0"})
}

// The view gives a place for each thing in each lane of the setup, in
// order, and every place is within the first half-width, from which the
// renderer draws the thing on both halves.
func TestViewFitsSetup(t *testing.T) {
	g := New(7)
	s := g.Setup().(setup)
	for range 3 {
		v := g.View().(view)
		if len(v.Lanes) != len(s.Lanes) {
			t.Fatalf("tick %d: %d lanes in the view, %d in the setup", g.Tick, len(v.Lanes), len(s.Lanes))
		}
		for i, l := range s.Lanes {
			if len(v.Lanes[i]) != len(l.Things) {
				t.Errorf("tick %d, row %d: %d things in the view, %d in the setup", g.Tick, l.Row, len(v.Lanes[i]), len(l.Things))
				continue
			}
			for j, th := range v.Lanes[i] {
				if th.X < 0 || th.X > Half {
					t.Errorf("tick %d, row %d: thing %d at %.1f", g.Tick, l.Row, j, th.X)
				}
			}
		}
		g.Tick += 1000
	}
}

func TestCPURounds(t *testing.T) {
	gametest.CheckRounds(t, Info, 100, [2]int{game.Normal, game.Normal}, 0.25)
	gametest.CheckRounds(t, Info, 100, [2]int{game.Hard, game.Easy}, 0.25)
}

func TestSolo(t *testing.T) {
	gametest.CheckSolo(t, Info, 100, game.Normal, 0.5, 0)
}

// soloAfterTaps starts a solo round, clears the field but for lane, at row
// 1, sets the clock to tick, gives player 0 lives frogs with the pads in
// filled taken, puts its frog at row and x, and steps once per entry of
// taps, tapping that entry for both seats.  Player 0 should end with
// wantLives frogs, its frog at wantRow, wantFilled taken, and the round
// as want says; player 1's frog should never have moved.
func soloAfterTaps(t *testing.T, name string, lane Lane, tick, lives int, filled [3]bool, row int, x float64,
	taps []game.Buttons, wantLives, wantRow int, wantFilled [3]bool, want game.Result) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := Info.New(1, game.Options{Solo: true}).(*Game)
		g.Lanes = [Rows]Lane{1: lane}
		g.Tick, g.Lives, g.Filled = tick, lives, filled
		g.Frogs[0].Row, g.Frogs[0].X = row, x
		for _, b := range taps {
			in := game.Input{Held: b, Pressed: b}
			g.Step([2]game.Input{in, in})
		}
		if f := g.Frogs[0]; g.Lives != wantLives || f.Row != wantRow || g.Filled != wantFilled {
			t.Errorf("%d lives, frog at row %d, filled %v; want %d lives, row %d, filled %v",
				g.Lives, f.Row, g.Filled, wantLives, wantRow, wantFilled)
		}
		if r := g.Result(); r != want {
			t.Errorf("result %+v, want %+v", r, want)
		}
		if f := g.Frogs[1]; f != (Frog{Row: Start, X: Half / 2}) {
			t.Errorf("player 1's frog moved: %+v", f)
		}
	})
}

func TestSoloRules(t *testing.T) {
	U := game.Up
	none, mid, left := [3]bool{}, [3]bool{1: true}, [3]bool{0: true}
	soloAfterTaps(t, "struck: a frog lost, and on", car, 0, 3, none, 0, 220, ticks(OutTicks, U), 2, Start, none, game.Ongoing)
	soloAfterTaps(t, "struck: the last frog lost", car, 0, 1, none, 0, 220, ticks(0, U), 0, 1, none, game.Beaten)
	soloAfterTaps(t, "drowned: the last frog lost", water, 0, 1, none, 0, 240, ticks(0, U), 0, 1, none, game.Beaten)
	soloAfterTaps(t, "into the hedge", Lane{}, 0, 3, none, Goal-1, 160, ticks(0, U), 2, Goal, none, game.Ongoing)
	soloAfterTaps(t, "home fills a pad", Lane{}, 0, 3, none, Goal-1, 240, ticks(0, U), 3, Start, mid, game.Ongoing)
	soloAfterTaps(t, "onto a filled pad", Lane{}, 0, 3, mid, Goal-1, 240, ticks(0, U), 2, Goal, mid, game.Ongoing)
	soloAfterTaps(t, "second pad home wins", Lane{}, 0, 1, left, Goal-1, 240, ticks(0, U), 1, Goal, [3]bool{true, true}, game.Win(0))
	soloAfterTaps(t, "time runs out", Lane{}, Limit-1, 3, mid, 5, 240, ticks(1), 3, 5, mid, game.Beaten)
}

func TestUntimed(t *testing.T) {
	gametest.CheckUntimed(t, Info, 20, Limit)
}
