package coolant

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"cybermat/game"
	"cybermat/game/gametest"
)

// lay makes a game whose grids, both alike, have rows as their top rows:
// '@' is the source, with its outlet on side out, '#' a blocked cell, and
// anything else a piece written as in Kinds.
func lay(rows []string, out Dir) *Game {
	g := New(1)
	g.Layout = [Rows][Cols]uint8{}
	var grid Grid
	for y, row := range rows {
		for x, ch := range row {
			switch ch {
			case '@':
				g.Layout[y][x] = Source
				g.SX, g.SY = x, y
			case '#':
				g.Layout[y][x] = Blocked
			default:
				grid[y][x].Kind = uint8(strings.IndexRune(Kinds, ch))
			}
		}
	}
	g.SOut = out
	for p := range g.P {
		g.P[p].Grid = grid
		g.P[p].Flow = Flow{X: g.SX, Y: g.SY, Out: out}
	}
	return g
}

// top is the first n rows of player p's grid, written as lay takes them,
// with each filled piece's channels after it in brackets.
func top(g *Game, p, n int) []string {
	var rows []string
	for y := range n {
		var sb strings.Builder
		for x, c := range g.P[p].Grid[y] {
			switch {
			case g.Layout[y][x] == Source:
				sb.WriteByte('@')
			case g.Layout[y][x] == Blocked:
				sb.WriteByte('#')
			default:
				sb.WriteByte(Kinds[c.Kind])
			}
			if c.Full != 0 {
				fmt.Fprintf(&sb, "[%d]", c.Full)
			}
		}
		rows = append(rows, sb.String())
	}
	return rows
}

// place lays out rows, with the source pointing east, puts player 0's
// cursor at x, y, deals kind next and makes them busy for busy ticks, then
// presses Z, after the coolant has started if flowing is set.  It
// checks the rows after, and how long the player is then busy.
func place(t *testing.T, name string, rows []string, x, y int, kind byte, busy int, flowing bool, want []string, wantBusy int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := lay(rows, East)
		g.Queue = string(kind)
		g.P[0].CX, g.P[0].CY, g.P[0].Busy = x, y, busy
		if flowing {
			g.Tick = Countdown - 1
			g.Step([2]game.Input{})
		}
		g.Step([2]game.Input{{Pressed: game.A}})
		if got := top(g, 0, len(want)); !slices.Equal(got, want) {
			t.Errorf("grid\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if g.P[0].Busy != wantBusy {
			t.Errorf("busy %d, want %d", g.P[0].Busy, wantBusy)
		}
	})
}

func TestPlacing(t *testing.T) {
	place(t, "in an empty cell", []string{"@..."}, 2, 0, 'L', 0, false, []string{"@.L...."}, 0)
	place(t, "over another piece", []string{"@.|."}, 2, 0, '+', 0, false, []string{"@.+...."}, ReplaceDelay)
	place(t, "not while busy", []string{"@..."}, 2, 0, 'L', 5, false, []string{"@......"}, 4)
	place(t, "not on the source", []string{"@..."}, 0, 0, 'L', 0, false, []string{"@......"}, 0)
	place(t, "not on a blocked cell", []string{"@.#."}, 2, 0, 'L', 0, false, []string{"@.#...."}, 0)
	place(t, "not where coolant is", []string{"@-.."}, 1, 0, '|', 0, true, []string{"@-....."}, 0)
	place(t, "just ahead of the coolant", []string{"@-|."}, 2, 0, '-', 0, true, []string{"@--...."}, ReplaceDelay)
}

// move puts player 0's cursor at from, holds button b down for held
// ticks, and checks where the cursor ends up.
func move(t *testing.T, name string, from spot, b game.Buttons, held int, want spot) {
	t.Helper()
	g := lay(nil, East)
	g.P[0].CX, g.P[0].CY = from.X, from.Y
	g.Step([2]game.Input{{Held: b, Pressed: b}})
	for range held - 1 {
		g.Step([2]game.Input{{Held: b}})
	}
	if got := (spot{g.P[0].CX, g.P[0].CY}); got != want {
		t.Errorf("%s: cursor at %v, want %v", name, got, want)
	}
}

func TestCursor(t *testing.T) {
	move(t, "a tap steps once", spot{3, 3}, game.Right, 1, spot{4, 3})
	move(t, "held short of repeating", spot{3, 3}, game.Up, AutoDelay+AutoRepeat-1, spot{3, 2})
	move(t, "held to repeat", spot{3, 3}, game.Up, AutoDelay+AutoRepeat, spot{3, 1})
	move(t, "held to repeat twice", spot{3, 3}, game.Left, AutoDelay+2*AutoRepeat, spot{0, 3})
	move(t, "stops at the edge", spot{1, 3}, game.Left, AutoDelay+3*AutoRepeat, spot{0, 3})
}

// connects checks which way coolant leaves a piece of kind, written as in
// Kinds, coming in from side in, and which channel it fills; ok false if
// it can't come in that way.
func connects(t *testing.T, kind byte, in Dir, wantChannel uint8, wantOut Dir, wantOK bool) {
	t.Helper()
	k := uint8(strings.IndexByte(Kinds, kind))
	ch, out, ok := through(k, in)
	if ch != wantChannel || out != wantOut || ok != wantOK {
		t.Errorf("%c from %d: channel %d, out %d, ok %v; want %d, %d, %v", kind, in, ch, out, ok, wantChannel, wantOut, wantOK)
	}
}

func TestConnections(t *testing.T) {
	connects(t, '-', West, 1, East, true)
	connects(t, '-', East, 1, West, true)
	connects(t, '-', North, 0, 0, false)
	connects(t, '|', North, 1, South, true)
	connects(t, '|', West, 0, 0, false)
	connects(t, 'L', North, 1, East, true)
	connects(t, 'L', East, 1, North, true)
	connects(t, 'L', South, 0, 0, false)
	connects(t, 'J', West, 1, North, true)
	connects(t, 'J', East, 0, 0, false)
	connects(t, 'r', South, 1, East, true)
	connects(t, 'r', East, 1, South, true)
	connects(t, 'r', North, 0, 0, false)
	connects(t, '7', West, 1, South, true)
	connects(t, '7', South, 1, West, true)
	connects(t, '7', East, 0, 0, false)
	connects(t, '+', West, 1, East, true)
	connects(t, '+', South, 2, North, true)
	connects(t, '.', West, 0, 0, false)
}

// flow lays out rows, with the source's outlet on side out, starts the
// coolant, and runs until both runs spill.  It checks how many pieces
// were filled and the grid's top rows after.
func flow(t *testing.T, name string, rows []string, out Dir, wantFilled int, want []string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := lay(rows, out)
		g.Tick = Countdown - 1
		for i := 0; i < Limit && !(g.P[0].Spilled && g.P[1].Spilled); i++ {
			g.Step([2]game.Input{})
		}
		if !g.P[0].Spilled {
			t.Errorf("coolant never spilled")
		}
		if g.P[0].Filled != wantFilled {
			t.Errorf("filled %d, want %d", g.P[0].Filled, wantFilled)
		}
		if got := top(g, 0, len(want)); !slices.Equal(got, want) {
			t.Errorf("grid\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})
}

func TestFlow(t *testing.T) {
	flow(t, "nothing at the outlet", []string{"@......"}, East, 0, []string{"@......"})
	flow(t, "outlet blocked", []string{"@#....."}, East, 0, []string{"@#....."})
	flow(t, "outlet into a mismatched end", []string{"@|....."}, East, 0, []string{"@|....."})
	flow(t, "along to an empty cell", []string{"@--...."}, East, 2, []string{"@-[1]-[1]...."})
	flow(t, "to the edge", []string{"@------"}, East, 6, []string{"@-[1]-[1]-[1]-[1]-[1]-[1]"})
	flow(t, "into a blocked cell", []string{"@-#...."}, East, 1, []string{"@-[1]#...."})
	flow(t, "into a mismatched end", []string{"@-L...."}, East, 1, []string{"@-[1]L...."})
	flow(t, "around the elbows", []string{
		".r7....",
		".|L7...",
		".@.|...",
		"...L-..",
	}, North, 8, []string{
		".r[1]7[1]....",
		".|[1]L[1]7[1]...",
		".@.|[1]...",
		"...L[1]-[1]..",
	})
	flow(t, "south from the source", []string{".@.....", ".|....."}, South, 1, []string{".@.....", ".|[1]....."})
	flow(t, "west from the source", []string{"r@.....", "-......"}, West, 1, []string{"r[1]@.....", "-......"})
	flow(t, "through a cross twice", []string{
		".r7....",
		"@+J....",
		".|.....",
	}, East, 6, []string{
		".r[1]7[1]....",
		"@+[3]J[1]....",
		".|[1].....",
	})
}

// timing starts the coolant along a straight pipe and runs ticks more,
// and checks how many pieces are full and how far along the next is.
func timing(t *testing.T, name string, ticks, wantFilled int, wantK float64) {
	t.Helper()
	g := lay([]string{"@------"}, East)
	g.Tick = Countdown - 1
	for range ticks + 1 {
		g.Step([2]game.Input{})
	}
	v := g.View().(view).Players[0]
	if v.Filled != wantFilled || v.Flow.K < wantK-0.01 || v.Flow.K > wantK+0.01 {
		t.Errorf("%s: filled %d with the next %.2f full, want %d and %.2f", name, v.Filled, v.Flow.K, wantFilled, wantK)
	}
}

func TestTiming(t *testing.T) {
	second := StartFill - StartFill/FillSpeedup
	timing(t, "just started", 0, 0, 0)
	timing(t, "partway", StartFill/3, 0, 1.0/3)
	timing(t, "first piece full", StartFill, 1, 0)
	timing(t, "the second fills faster", StartFill+second, 2, 0)
	timing(t, "and is partway", StartFill+second/2, 1, float64(second/2)/float64(second))
}

// ending gives the players filled and spilled as here, and waste pieces
// each left dry, at tick, and checks the result.
func ending(t *testing.T, name string, tick int, filled [2]int, spilled [2]bool, waste [2]int, want game.Result) {
	t.Helper()
	g := lay(nil, East)
	g.Tick = tick
	for p := range g.P {
		g.P[p].Filled, g.P[p].Spilled = filled[p], spilled[p]
		for x := range waste[p] {
			g.P[p].Grid[Rows-1][x].Kind = Horiz
		}
	}
	if got := g.decide(); got != want {
		t.Errorf("%s: result %+v, want %+v", name, got, want)
	}
}

func TestEndings(t *testing.T) {
	mid := 30 * game.TickHz
	ending(t, "both flowing", mid, [2]int{9, 8}, [2]bool{}, [2]int{}, game.Ongoing)
	ending(t, "both spilled, left longer", mid, [2]int{9, 8}, [2]bool{true, true}, [2]int{}, game.Win(0))
	ending(t, "both spilled, right longer", mid, [2]int{7, 8}, [2]bool{true, true}, [2]int{}, game.Win(1))
	ending(t, "spilled, other already longer", mid, [2]int{6, 7}, [2]bool{true, false}, [2]int{}, game.Win(1))
	ending(t, "spilled, other level and flowing", mid, [2]int{7, 7}, [2]bool{false, true}, [2]int{}, game.Ongoing)
	ending(t, "spilled, other behind", mid, [2]int{8, 7}, [2]bool{true, false}, [2]int{}, game.Ongoing)
	ending(t, "level, fewer dry pieces wins", mid, [2]int{8, 8}, [2]bool{true, true}, [2]int{3, 2}, game.Win(1))
	ending(t, "level all round", mid, [2]int{8, 8}, [2]bool{true, true}, [2]int{2, 2}, game.Tie)
	ending(t, "limit, longer wins", Limit, [2]int{30, 31}, [2]bool{}, [2]int{}, game.Win(1))
	ending(t, "limit, dry pieces decide", Limit, [2]int{30, 30}, [2]bool{}, [2]int{1, 4}, game.Win(0))
}

// events lays out rows for both players, with the source pointing east,
// puts player 0's cursor at x, y with kind next, and runs from tick for
// ticks, pressing Z first if press is set.  It checks player 0's
// events, each written as kind@x,y, in cells from the grid's top left.
func events(t *testing.T, name string, rows []string, x, y int, kind byte, press bool, tick, ticks int, want []string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := lay(rows, East)
		g.Queue = string(kind)
		g.P[0].CX, g.P[0].CY = x, y
		g.Tick = tick
		var in [2]game.Input
		if press {
			in[0].Pressed = game.A
		}
		var got []string
		for range ticks {
			g.Step(in)
			in = [2]game.Input{}
			for _, ev := range g.Events() {
				if ev.Player == 0 {
					got = append(got, fmt.Sprintf("%s@%g,%g", ev.Kind, (ev.X-gridX(0))/Cell, (ev.Y-GridTop)/Cell))
				}
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("events %v, want %v", got, want)
		}
	})
}

func TestEvents(t *testing.T) {
	events(t, "laying a piece", []string{"@......"}, 2, 0, '-', true, 0, 1, []string{"bounce@2.5,0.5"})
	events(t, "replacing one", []string{"@.|...."}, 2, 0, '-', true, 0, 1, []string{"hit@2.5,0.5"})
	events(t, "flow starts and spills at an edge", []string{"@------"}, 0, 0, '-', false, Countdown-1, Limit,
		[]string{"fire@0.5,0.5", "destroyed@7,0.5"})
	events(t, "a cross filled twice", []string{".r7....", "@+J....", ".|....."}, 0, 0, '-', false, Countdown-1, Limit,
		[]string{"fire@0.5,1.5", "score@1.5,1.5", "destroyed@1.5,3"})
}

func TestCPURounds(t *testing.T) {
	gametest.CheckRounds(t, Info, 100, [2]int{game.Normal, game.Normal}, 0.25)
	gametest.CheckRounds(t, Info, 100, [2]int{game.Hard, game.Easy}, 0.25)
}

func TestSolo(t *testing.T) {
	gametest.CheckSolo(t, Info, 100, game.Normal, 0.6, 0)
}

func TestUntimed(t *testing.T) {
	gametest.CheckUntimed(t, Info, 20, Limit)
}

// layAlone is lay for a solo round, the source's outlet on side out, with
// player 0 needing need more pieces filled to reach the quota.
func layAlone(rows []string, out Dir, need int) *Game {
	g := lay(rows, out)
	g.solo = true
	g.P[0].Filled = SoloQuota - need
	return g
}

// pathLength lays out rows, the source's outlet on side out, and checks
// how many pieces the solo player's coolant has laid out ahead of it.
func pathLength(t *testing.T, name string, rows []string, out Dir, want int) {
	t.Helper()
	if got := len(layAlone(rows, out, SoloQuota).path()); got != want {
		t.Errorf("%s: path %d long, want %d", name, got, want)
	}
}

func TestPathLength(t *testing.T) {
	pathLength(t, "nothing laid", []string{"@......"}, East, 0)
	pathLength(t, "a straight run", []string{"@---..."}, East, 3)
	pathLength(t, "stops at a mismatch", []string{"@--|---"}, East, 2)
	pathLength(t, "pieces off the pipe don't count", []string{"@--....", "...---."}, East, 2)
	pathLength(t, "a cross run through twice", []string{
		".r7....",
		"@+J....",
		".|.....",
	}, East, 6)
}

// reserving lays out rows, the source pointing east, with player 0
// needing need more pieces, deals kind and lays it at x, y in a solo
// round, before the coolant flows.  It checks whether the reservoir was
// marked, and if so at which cell, and how many pieces are then to go.
func reserving(t *testing.T, name string, rows []string, need, x, y int, kind byte, wantPool *spot, wantToGo int) {
	t.Helper()
	g := layAlone(rows, East, need)
	g.Queue = string(kind)
	g.P[0].CX, g.P[0].CY = x, y
	g.Step([2]game.Input{{Pressed: game.A}})
	var pool *spot
	if g.Rush {
		pool = &spot{g.Pool.X, g.Pool.Y}
	}
	if !reflect.DeepEqual(pool, wantPool) || g.toGo() != wantToGo {
		t.Errorf("%s: reservoir %v with %d to go, want %v with %d", name, pool, g.toGo(), wantPool, wantToGo)
	}
}

func TestReserving(t *testing.T) {
	cross := []string{".r7....", "@.J....", ".|....."}
	reserving(t, "short of the quota", []string{"@--...."}, 4, 3, 0, '-', nil, 1)
	reserving(t, "laying the last piece", []string{"@--...."}, 3, 3, 0, '-', &spot{3, 0}, 0)
	reserving(t, "joining up a pipe past the quota", []string{"@--.---"}, 4, 3, 0, '-', &spot{4, 0}, 0)
	reserving(t, "replacing a piece of the pipe", []string{"@--|---"}, 4, 3, 0, '-', &spot{4, 0}, 0)
	reserving(t, "breaking the pipe", []string{"@------"}, 5, 2, 0, '|', nil, 4)
	reserving(t, "a cross short by one", cross, 7, 1, 1, '+', nil, 1)
	reserving(t, "a cross counted twice", cross, 6, 1, 1, '+', &spot{1, 2}, 0)
	reserving(t, "the reservoir at a cross", cross, 5, 1, 1, '+', &spot{1, 1}, 0)
}

// soloRound lays out rows, the source pointing east, with player 0
// needing need more pieces, in a solo round from tick, untimed or not,
// and runs it, pressing Z at x, y on each tick, for up to ticks ticks or
// until it ends.  The pieces dealt are '-' and then '|' over and over.  It checks how it ended and when, and where the
// reservoir filled, if it did, from the events.
func soloRound(t *testing.T, name string, rows []string, need, tick int, untimed bool, x, y, ticks int, want game.Result, wantTick int, wantCleared []string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := layAlone(rows, East, need)
		g.untimed = untimed
		g.Queue = "-|"
		g.Tick = tick
		g.P[0].CX, g.P[0].CY = x, y
		var cleared []string
		for range ticks {
			g.Step([2]game.Input{{Pressed: game.A}})
			for _, ev := range g.Events() {
				if ev.Kind == game.Cleared {
					cleared = append(cleared, fmt.Sprintf("%g,%g", (ev.X-gridX(0))/Cell, (ev.Y-GridTop)/Cell))
				}
			}
			if g.Result().Done {
				break
			}
		}
		if got := g.Result(); got != want || g.Tick != wantTick {
			t.Errorf("result %+v at tick %d, want %+v at %d", got, g.Tick, want, wantTick)
		}
		if !slices.Equal(cleared, wantCleared) {
			t.Errorf("cleared %v, want %v", cleared, wantCleared)
		}
	})
}

func TestSoloRounds(t *testing.T) {
	pipe := []string{"@------"}
	rush := 1 + 4*RushFill + PoolFill + PoolHold
	soloRound(t, "the rush starts before the countdown", pipe, 5, 0, false, 6, 6, Limit, game.Win(0), rush, []string{"5.5,0.5"})
	soloRound(t, "the rush beats the clock", pipe, 5, Limit-rush-1, false, 6, 6, Limit, game.Win(0), Limit-1, []string{"5.5,0.5"})
	soloRound(t, "the clock beats the rush", pipe, 5, Limit-rush+PoolHold+1, false, 6, 6, Limit, game.Beaten, Limit, nil)
	soloRound(t, "the clock waits on a full reservoir", pipe, 5, Limit-rush+1, false, 6, 6, Limit, game.Win(0), Limit, []string{"5.5,0.5"})
	soloRound(t, "untimed, the rush runs past the limit", pipe, 5, Limit-rush+1, true, 6, 6, Limit, game.Win(0), Limit+1, []string{"5.5,0.5"})
	soloRound(t, "placing is locked once marked", []string{"@--...."}, 3, 0, false, 3, 0, Limit, game.Win(0), 1+2*RushFill+PoolFill+PoolHold, []string{"3.5,0.5"})
	soloRound(t, "spilling short of the quota", []string{"@-....."}, 7, Countdown-1, false, 6, 6, Limit, game.Beaten, Countdown+StartFill, nil)
	soloRound(t, "the clock, timed", pipe, 7, Limit-10, false, 6, 6, 20, game.Beaten, Limit, nil)
	soloRound(t, "no clock, untimed", pipe, 7, Limit-10, true, 6, 6, 20, game.Ongoing, Limit+10, nil)
}
