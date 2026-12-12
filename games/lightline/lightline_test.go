package lightline

import (
	"fmt"
	"slices"
	"testing"

	"cybermat/game"
	"cybermat/game/gametest"
)

type spot struct {
	x, y int
	dir  Dir
}

// ride puts the cycles at starts and runs until they've moved steps cells
// or the round ends.  Each player's taps are delivered one per tick from
// the start, 0 for none.  The heads should end at wantHeads and the
// result should be want.
func ride(t *testing.T, name string, starts [2]spot, taps [2][]game.Buttons, steps int, wantHeads [2][2]int, want game.Result) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		g.Grid = [Cols * Rows]uint8{}
		for p, s := range starts {
			g.place(p, s.x, s.y, s.dir)
		}
		for tick := 0; g.Steps < steps && !g.result.Done; tick++ {
			var in [2]game.Input
			for p := range in {
				if tick < len(taps[p]) {
					in[p].Pressed = taps[p][tick]
				}
			}
			g.Step(in)
		}
		var heads [2][2]int
		for p, c := range g.Cycles {
			heads[p] = [2]int{c.X, c.Y}
		}
		if heads != wantHeads {
			t.Errorf("heads at %v, want %v", heads, wantHeads)
		}
		if g.result != want {
			t.Errorf("result %+v, want %+v", g.result, want)
		}
	})
}

func TestRiding(t *testing.T) {
	apart := [2]spot{{20, 10, East}, {70, 45, West}}
	none := [2][]game.Buttons{}
	ride(t, "straight on", apart, none, 5, [2][2]int{{25, 10}, {65, 45}}, game.Ongoing)
	ride(t, "a turn", apart, [2][]game.Buttons{{game.Down}}, 3, [2][2]int{{20, 13}, {67, 45}}, game.Ongoing)
	ride(t, "a reversal is ignored", apart, [2][]game.Buttons{{game.Left}}, 3, [2][2]int{{23, 10}, {67, 45}}, game.Ongoing)
	ride(t, "two quick taps make a U-turn", apart,
		[2][]game.Buttons{{game.Up, game.Left}}, 3, [2][2]int{{18, 9}, {67, 45}}, game.Ongoing)
	ride(t, "two taps at once also turn twice", apart,
		[2][]game.Buttons{{game.Up | game.Left}}, 3, [2][2]int{{18, 9}, {67, 45}}, game.Ongoing)
	ride(t, "a third quick tap is dropped", apart,
		[2][]game.Buttons{{game.Up, game.Left, game.Down}}, 3, [2][2]int{{18, 9}, {67, 45}}, game.Ongoing)
}

func TestCrashes(t *testing.T) {
	none := [2][]game.Buttons{}
	ride(t, "into the wall", [2]spot{{93, 10, East}, {10, 40, North}}, none, 10,
		[2][2]int{{95, 10}, {10, 37}}, game.Win(1))
	ride(t, "into the other's trail", [2]spot{{20, 10, South}, {10, 15, East}}, none, 20,
		[2][2]int{{20, 20}, {19, 15}}, game.Win(0))
	ride(t, "into its own trail", [2]spot{{20, 10, East}, {10, 40, North}},
		[2][]game.Buttons{{game.Down, game.Left, 0, game.Up, 0, 0, game.Right}}, 10, [2][2]int{{19, 10}, {10, 36}}, game.Win(1))
	ride(t, "meeting in one cell is a tie", [2]spot{{40, 20, East}, {44, 20, West}}, none, 10,
		[2][2]int{{41, 20}, {43, 20}}, game.Tie)
	ride(t, "passing head to head is a tie", [2]spot{{40, 20, East}, {43, 20, West}}, none, 10,
		[2][2]int{{41, 20}, {42, 20}}, game.Tie)
}

// whenWallCloses puts the cycles at starts just as the wall first closes,
// with no time to move, and wants the result to be want.
func whenWallCloses(t *testing.T, name string, starts [2]spot, want game.Result) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		g.Grid = [Cols * Rows]uint8{}
		for p, s := range starts {
			g.place(p, s.x, s.y, s.dir)
		}
		g.Tick = CloseStart - 1
		g.travel = -travelPerCell
		g.Step([2]game.Input{})
		if g.Closed != 1 {
			t.Errorf("%d rings closed, want 1", g.Closed)
		}
		if g.result != want {
			t.Errorf("result %+v, want %+v", g.result, want)
		}
	})
}

func TestClosingWall(t *testing.T) {
	whenWallCloses(t, "both clear", [2]spot{{1, 1, East}, {50, 30, West}}, game.Ongoing)
	whenWallCloses(t, "one on the edge", [2]spot{{0, 10, North}, {50, 30, West}}, game.Win(1))
	whenWallCloses(t, "both on the edge", [2]spot{{0, 10, North}, {Cols - 1, 30, South}}, game.Tie)
}

// eventsFrom puts the cycles at starts at tick from, lets them ride
// straight on for up to ticks ticks or until the round ends, and checks
// the events reported along the way, each written as kind:player@x,y.
func eventsFrom(t *testing.T, name string, starts [2]spot, from, ticks int, want []string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		g.Grid = [Cols * Rows]uint8{}
		for p, s := range starts {
			g.place(p, s.x, s.y, s.dir)
		}
		g.Tick = from
		var got []string
		for range ticks {
			g.Step([2]game.Input{})
			for _, ev := range g.Events() {
				got = append(got, fmt.Sprintf("%s:%d@%g,%g", ev.Kind, ev.Player, ev.X, ev.Y))
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("events %v, want %v", got, want)
		}
	})
}

func TestEvents(t *testing.T) {
	eventsFrom(t, "nothing happens", [2]spot{{20, 10, East}, {70, 45, West}}, 0, 60, nil)
	eventsFrom(t, "into the wall", [2]spot{{93, 10, East}, {10, 40, North}}, 0, 60,
		[]string{"destroyed:0@955,105"})
	eventsFrom(t, "meeting in one cell", [2]spot{{40, 20, East}, {44, 20, West}}, 0, 60,
		[]string{"destroyed:0@415,205", "destroyed:1@435,205"})
	eventsFrom(t, "caught by the closing wall", [2]spot{{0, 10, North}, {50, 30, West}}, CloseStart-1, 1,
		[]string{"destroyed:0@5,105"})
}

func TestFairStart(t *testing.T) {
	g := New(1)
	a, b := g.Cycles[0], g.Cycles[1]
	if a.X+b.X != Cols-1 || a.Y+b.Y != Rows-1 || a.Dir != b.Dir.reverse() {
		t.Errorf("starts %v and %v aren't point-symmetric", a, b)
	}
}

// Rounds between even CPUs tie only when both crash on one step, which
// is rare once their paths diverge; the closing wall ends the rest.
func TestCPURounds(t *testing.T) {
	for _, skills := range [][2]int{{game.Normal, game.Normal}, {game.Hard, game.Easy}} {
		t.Run("", func(t *testing.T) {
			t.Parallel()
			gametest.CheckRounds(t, Info, 100, skills, 0.15)
		})
	}
}
