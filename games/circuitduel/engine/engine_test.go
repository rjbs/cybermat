package engine

import (
	"fmt"
	"strings"
	"testing"
)

// in and want are row→power maps; unmentioned rows are unpowered.
func checkTransfer(t *testing.T, name string, el Element, in, want map[int]Power) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		var bound, expect [Rows]Power
		for r, m := range in {
			bound[r] = m
		}
		for r, m := range want {
			expect[r] = m
		}
		var latched [Rows]Power
		if got := transfer([]Element{el}, bound, &latched); got != expect {
			t.Errorf("got %v, want %v", got, expect)
		}
	})
}

func TestTransfer(t *testing.T) {
	checkTransfer(t, "wire", WireAt(2), map[int]Power{2: Own}, map[int]Power{2: Own})
	checkTransfer(t, "unpowered wire", WireAt(2), nil, nil)
	checkTransfer(t, "inverter", InvertAt(2), map[int]Power{2: Own}, map[int]Power{2: Theirs})
	checkTransfer(t, "dead end", DeadAt(2), map[int]Power{2: Own}, nil)
	checkTransfer(t, "fork", ForkAt(3), map[int]Power{3: Own}, map[int]Power{2: Own, 4: Own})
	checkTransfer(t, "fork ignores its stubs", ForkAt(3, 2, 4), map[int]Power{2: Own, 4: Own}, nil)
	checkTransfer(t, "and, both inputs", AndAt(3), map[int]Power{2: Own, 4: Own}, map[int]Power{3: Own})
	checkTransfer(t, "and, one input", AndAt(3), map[int]Power{2: Own}, nil)
	checkTransfer(t, "and, middle stub", AndAt(3, 3), map[int]Power{2: Own, 3: Own}, nil)
}

func TestLatchStaysOn(t *testing.T) {
	var latched [Rows]Power
	stage := []Element{LatchAt(5)}
	var on, off [Rows]Power
	on[5] = Own
	transfer(stage, on, &latched)
	if got := transfer(stage, off, &latched); got[5] != Own {
		t.Errorf("latch output after input dropped: got %v, want Own", got[5])
	}
}

func straight() [][]Element {
	stages := make([][]Element, Stages)
	for b := range stages {
		for r := 0; r < Rows; r++ {
			stages[b] = append(stages[b], WireAt(r))
		}
	}
	return stages
}

// replaced is straight wiring with the first stage's elements on the given
// rows swapped for el.
func replaced(el Element) [][]Element {
	stages := straight()
	occupied := map[int]bool{}
	for _, r := range append(append(append([]int{}, el.From...), el.To...), el.Stubs...) {
		occupied[r] = true
	}
	var first []Element
	for _, old := range stages[0] {
		if !occupied[old.From[0]] {
			first = append(first, old)
		}
	}
	stages[0] = append(first, el)
	return stages
}

type shot struct{ side, row, at int }

// afterShots plays a round with the given left-side wiring against straight
// right-side wiring, all cells starting in the right side's color.  Shots
// are fired from wherever the cursor is told to be, so travel time doesn't
// figure in.  After `ticks` ticks of play, the center column should read
// `want`, top to bottom, one digit per cell's color.
func afterShots(t *testing.T, name string, left [][]Element, shots []shot, ticks int, want string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(Options{Seed: 1, Shots: [2]int{9, 9}})
		g.Layouts = [2]Layout{{left}, {straight()}}
		for r := range g.Cells {
			g.Cells[r] = 1
		}
		g.Start(0)
		for i := 0; i < ticks; i++ {
			for _, s := range shots {
				if s.at == i {
					g.Sides[s.side].Cursor = s.row
					g.Fire(s.side, s.row)
				}
			}
			g.Step()
		}
		var got strings.Builder
		for _, c := range g.Cells {
			fmt.Fprint(&got, c)
		}
		if got.String() != want {
			t.Errorf("cells: got %s, want %s", got.String(), want)
		}
	})
}

func TestRounds(t *testing.T) {
	arrive := Stages*StageDelay + 1

	afterShots(t, "pulse not arrived", straight(), []shot{{0, 3, 0}}, arrive-1, "111111111111")
	afterShots(t, "pulse arrives", straight(), []shot{{0, 3, 0}}, arrive, "111011111111")
	afterShots(t, "cell holds after pulse", straight(), []shot{{0, 3, 0}}, 200, "111011111111")

	afterShots(t, "opposed pulses stall", straight(),
		[]shot{{0, 3, 0}, {1, 3, 0}}, 30, "111111111111")
	afterShots(t, "longer pulse wins after stall", straight(),
		[]shot{{0, 3, 0}, {1, 3, 20}}, 100, "111111111111")

	afterShots(t, "latch holds against later pulse", replaced(LatchAt(3)),
		[]shot{{0, 3, 0}, {1, 3, 150}}, 250, "111011111111")
	afterShots(t, "unlatched cell lost to later pulse", straight(),
		[]shot{{0, 3, 0}, {1, 3, 150}}, 250, "111111111111")

	afterShots(t, "and gate, one input", replaced(AndAt(3, 3)),
		[]shot{{0, 2, 0}}, 40, "111111111111")
	afterShots(t, "and gate, both inputs", replaced(AndAt(3, 3)),
		[]shot{{0, 2, 0}, {0, 4, 2}}, 40, "111011111111")
	afterShots(t, "inverter helps opponent", replaced(InvertAt(3)),
		[]shot{{0, 3, 0}}, 40, "111111111111")
}

func TestCursorSpeedLimit(t *testing.T) {
	g := New(Options{Seed: 1, Shots: [2]int{5, 5}})
	g.MoveTo(0, 0)
	g.MoveTo(0, Rows-1)
	ticks := 0
	for g.Sides[0].Cursor != Rows-1 {
		g.Step()
		ticks++
	}
	if want := (Rows-1-Rows/2-1)*MoveTicks + 1; ticks != want {
		t.Errorf("reached bottom in %d ticks, want %d", ticks, want)
	}
}

// afterBurst gives player 0 a burst of commands all at once, as quick taps
// arriving faster than the cursor can move, each "move N" or "fire N".  The
// cursor starts at Rows/2.  Once things settle, the shots should have been
// taken at wantShots, in order, and the cursor should rest at wantCursor.
func afterBurst(t *testing.T, name string, cmds []string, wantShots []int, wantCursor int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(Options{Seed: 1, Shots: [2]int{9, 9}})
		g.Start(0)
		for _, cmd := range cmds {
			var verb string
			var row int
			fmt.Sscanf(cmd, "%s %d", &verb, &row)
			switch verb {
			case "move":
				g.MoveTo(0, row)
			case "fire":
				g.Fire(0, row)
			}
		}
		for i := 0; i < 40; i++ {
			g.Step()
		}
		var shots []int
		for _, p := range g.Sides[0].Pulses {
			shots = append(shots, p.Row)
		}
		if fmt.Sprint(shots) != fmt.Sprint(wantShots) || g.Sides[0].Cursor != wantCursor {
			t.Errorf("shots %v cursor %d, want shots %v cursor %d",
				shots, g.Sides[0].Cursor, wantShots, wantCursor)
		}
	})
}

// afterTravel sends player 0's cursor to row from, then to row to, and
// checks how many ticks the second trip takes.
func afterTravel(t *testing.T, from, to, wantTicks int) {
	t.Helper()
	g := New(Options{Seed: 1, Shots: [2]int{5, 5}})
	g.Start(0)
	g.MoveTo(0, from)
	for i := 0; i < Rows*MoveTicks; i++ {
		g.Step()
	}
	g.MoveTo(0, to)
	ticks := 0
	for g.Sides[0].Cursor != to {
		g.Step()
		ticks++
		if ticks > Rows*MoveTicks*2 {
			t.Fatalf("%d -> %d: never arrived", from, to)
		}
	}
	if ticks != wantTicks {
		t.Errorf("%d -> %d took %d ticks, want %d", from, to, ticks, wantTicks)
	}
}

func TestTravelWraps(t *testing.T) {
	afterTravel(t, Rows-1, 0, 1)
	afterTravel(t, 0, Rows-1, 1)
	afterTravel(t, 1, Rows-2, 2*MoveTicks+1)
	afterTravel(t, 3, 5, MoveTicks+1)
}

func TestBurstInput(t *testing.T) {
	afterBurst(t, "fire then move away", []string{"fire 8", "move 7"}, []int{8}, 7)
	afterBurst(t, "fire, move, fire", []string{"fire 8", "move 7", "fire 7"}, []int{8, 7}, 7)
	afterBurst(t, "move past, fire back", []string{"move 9", "fire 7"}, []int{7}, 7)
	afterBurst(t, "fire, then keep moving", []string{"fire 7", "move 8", "move 9"}, []int{7}, 9)
}

func TestGeneratedLayouts(t *testing.T) {
	for wiring := range Wirings {
		for seed := uint64(1); seed <= 300; seed++ {
			checkLayouts(t, New(Options{Seed: seed, Wiring: wiring}), wiring)
		}
	}
}

// checkLayouts fails if either side of g has an inverted wire feeding an AND
// gate, or too few cells it could ever claim.
func checkLayouts(t *testing.T, g *Game, wiring string) {
	t.Helper()
	seed := g.Seed
	for si, l := range g.Layouts {
		var all [Rows]Power
		for r := range all {
			all[r] = Own
		}
		bounds, _ := l.Propagate(all, [Stages][Rows]Power{})
		for b, stage := range l.Stages {
			for _, el := range stage {
				if el.Kind != And {
					continue
				}
				for _, in := range el.From {
					if bounds[b][in]&Theirs != 0 {
						t.Fatalf("%s seed %d side %d: inverted input to AND at stage %d row %d", wiring, seed, si, b, in)
					}
				}
			}
		}
		if n := l.usefulCells(); n < 7 {
			t.Fatalf("%s seed %d side %d: only %d useful cells", wiring, seed, si, n)
		}
	}
}

func TestDeterministic(t *testing.T) {
	a, b := New(Options{Seed: 42}), New(Options{Seed: 42})
	if fmt.Sprint(a.Layouts, a.Cells) != fmt.Sprint(b.Layouts, b.Cells) {
		t.Error("same seed gave different games")
	}
	c := New(Options{Seed: 43})
	if fmt.Sprint(a.Layouts, a.Cells) == fmt.Sprint(c.Layouts, c.Cells) {
		t.Error("different seeds gave the same game")
	}
}
