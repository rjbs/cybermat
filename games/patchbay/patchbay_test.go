package patchbay

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"cybermat/game"
	"cybermat/game/gametest"
)

// snake is a board wired up: one long wire winding back and forth across
// the grid, through the source at the centre.
var snake = []string{
	"2aaac",
	"6aaa9",
	"3aaac",
	"6aaa9",
	"3aaa8",
}

// deal makes a game whose boards, both alike, are dealt as rows: each
// tile's wires a hex digit, as the setup writes them.
func deal(rows []string) *Game {
	g := New(1)
	for y, row := range rows {
		for x, ch := range row {
			var m uint8
			fmt.Sscanf(string(ch), "%x", &m)
			g.Dealt[y*Cols+x] = m
		}
	}
	for p := range g.P {
		pl := &g.P[p]
		pl.Turns = [Tiles]uint8{}
		pl.Lit = g.Dealt.lit(g.source())
		pl.Count = count(pl.Lit)
	}
	return g
}

// picture is the set of tiles lit, a row of '*' and '.' for each row.
func picture(lit uint32) []string {
	var rows []string
	for y := range Rows {
		var sb strings.Builder
		for x := range Cols {
			if lit&(1<<(y*Cols+x)) != 0 {
				sb.WriteByte('*')
			} else {
				sb.WriteByte('.')
			}
		}
		rows = append(rows, sb.String())
	}
	return rows
}

// turning checks mask turned k quarter turns clockwise.
func turning(t *testing.T, mask uint8, k int, want uint8) {
	t.Helper()
	if got := turn(mask, k); got != want {
		t.Errorf("%04b turned %d: %04b, want %04b", mask, k, got, want)
	}
}

func TestTurning(t *testing.T) {
	turning(t, North, 1, East)
	turning(t, North, 3, West)
	turning(t, West, 1, North)
	turning(t, North|East, 1, East|South)
	turning(t, North|East, 2, South|West)
	turning(t, North|South, 1, East|West)
	turning(t, North|East|South, -1, West|North|East)
	turning(t, North|East|South, 4, North|East|South)
}

// lighting deals rows and checks which tiles are joined to the source in
// the centre, drawn as picture draws them, and how many.
func lighting(t *testing.T, name string, rows []string, want []string, wantCount int) {
	t.Helper()
	g := deal(rows)
	if got := picture(g.P[0].Lit); !slices.Equal(got, want) || g.P[0].Count != wantCount {
		t.Errorf("%s: lit\n%s\n(%d) want\n%s\n(%d)", name, strings.Join(got, "\n"), g.P[0].Count, strings.Join(want, "\n"), wantCount)
	}
}

func TestLighting(t *testing.T) {
	lighting(t, "all wired", snake, []string{"*****", "*****", "*****", "*****", "*****"}, 25)
	lighting(t, "a straight turned across the wire",
		[]string{"2aaac", "6aaa9", "3aa5c", "6aaa9", "3aaa8"},
		[]string{"*****", "*****", "***..", ".....", "....."}, 13)
	lighting(t, "the source turned", []string{"2aaac", "6aaa9", "3a5ac", "6aaa9", "3aaa8"},
		[]string{".....", ".....", "..*..", ".....", "....."}, 1)
	lighting(t, "a wire meeting no wire", []string{"2aaac", "6aaa9", "3aaaa", "6aaa9", "3aaa8"},
		[]string{"*****", "*****", "*****", ".....", "....."}, 15)
	lighting(t, "nothing at the edge wraps", []string{"aaaaa", "aaaaa", "aaaaa", "aaaaa", "aaaaa"},
		[]string{".....", ".....", "*****", ".....", "....."}, 5)
	lighting(t, "a loop lights too", []string{"00000", "06c00", "03b00", "00000", "00000"},
		[]string{".....", ".**..", ".**..", ".....", "....."}, 4)
}

// pressing deals rows, puts player 0's cursor at from, presses b and
// checks where the cursor is, each tile's turns, and how many are lit.
func pressing(t *testing.T, name string, rows []string, from spot, b game.Buttons, want spot, wantTurns string, wantCount int) {
	t.Helper()
	g := deal(rows)
	g.P[0].CX, g.P[0].CY = from.X, from.Y
	g.Step([2]game.Input{{Pressed: b}})
	v := g.View().(view).Players[0]
	if v.Cursor != want || v.Turns != wantTurns || v.Count != wantCount {
		t.Errorf("%s: cursor %v, turns %s, %d lit; want %v, %s, %d", name, v.Cursor, v.Turns, v.Count, want, wantTurns, wantCount)
	}
}

func TestPressing(t *testing.T) {
	broken := []string{"2aaac", "6aaa9", "3aa5c", "6aaa9", "3aaa8"}
	unturned := strings.Repeat("0", Tiles)
	pressing(t, "right", snake, spot{2, 2}, game.Right, spot{3, 2}, unturned, 25)
	pressing(t, "wrap right", snake, spot{4, 1}, game.Right, spot{0, 1}, unturned, 25)
	pressing(t, "wrap left", snake, spot{0, 3}, game.Left, spot{4, 3}, unturned, 25)
	pressing(t, "wrap up", snake, spot{2, 0}, game.Up, spot{2, 4}, unturned, 25)
	pressing(t, "wrap down", snake, spot{1, 4}, game.Down, spot{1, 0}, unturned, 25)
	pressing(t, "turn right into place", broken, spot{3, 2}, game.A, spot{3, 2}, "0000000000000100000000000", 25)
	pressing(t, "turn left into place", broken, spot{3, 2}, game.B, spot{3, 2}, "0000000000000300000000000", 25)
	pressing(t, "turn out of place", snake, spot{0, 0}, game.A, spot{0, 0}, "1000000000000000000000000", 24)
	pressing(t, "turn the source", snake, spot{2, 2}, game.B, spot{2, 2}, "0000000000003000000000000", 1)
	pressing(t, "both ways at once", snake, spot{2, 2}, game.A|game.B, spot{2, 2}, unturned, 25)
}

// holding deals the snake, puts player 0's cursor at from, holds b for
// ticks and checks where the cursor ends up.
func holding(t *testing.T, name string, from spot, b game.Buttons, ticks int, want spot) {
	t.Helper()
	g := deal(snake)
	g.P[0].CX, g.P[0].CY = from.X, from.Y
	g.Step([2]game.Input{{Held: b, Pressed: b}})
	for range ticks - 1 {
		g.Step([2]game.Input{{Held: b}})
	}
	if got := (spot{g.P[0].CX, g.P[0].CY}); got != want {
		t.Errorf("%s: cursor at %v, want %v", name, got, want)
	}
}

func TestHolding(t *testing.T) {
	holding(t, "short of repeating", spot{2, 2}, game.Down, AutoDelay+AutoRepeat-1, spot{2, 3})
	holding(t, "repeating", spot{2, 2}, game.Down, AutoDelay+AutoRepeat, spot{2, 4})
	holding(t, "repeating round the edge", spot{2, 2}, game.Right, AutoDelay+3*AutoRepeat, spot{1, 2})
}

// events deals rows, puts player 0's cursor at x, y, presses b and checks
// player 0's events, each written as kind@x,y in cells from the board's
// top left, and the tick they solved it, if they did.
func events(t *testing.T, name string, rows []string, x, y int, b game.Buttons, want []string, wantSolved int) {
	t.Helper()
	g := deal(rows)
	g.P[0].CX, g.P[0].CY = x, y
	g.Step([2]game.Input{{Pressed: b}})
	var got []string
	for _, ev := range g.Events() {
		if ev.Player == 0 {
			got = append(got, fmt.Sprintf("%s@%g,%g", ev.Kind, (ev.X-boardX(0))/Cell, (ev.Y-BoardTop)/Cell))
		}
	}
	if !slices.Equal(got, want) || g.P[0].Solved != wantSolved {
		t.Errorf("%s: events %v, solved at %d; want %v, %d", name, got, g.P[0].Solved, want, wantSolved)
	}
}

func TestEvents(t *testing.T) {
	broken := []string{"2aaac", "6aaa9", "3aa5c", "6aaa9", "3aaa8"}
	events(t, "moving", broken, 3, 2, game.Left, nil, 0)
	events(t, "turning", broken, 0, 0, game.A, []string{"bounce@0.5,0.5"}, 0)
	events(t, "turning into place", broken, 3, 2, game.A, []string{"bounce@3.5,2.5", "cleared@2.5,2.5"}, 1)
}

// ending sets the tick, how many tiles each player has lit and since
// when, and when each solved their board, if they did, and checks the
// result.
func ending(t *testing.T, name string, tick int, counts, countAt, solved [2]int, want game.Result) {
	t.Helper()
	g := New(1)
	g.Tick = tick
	for p := range g.P {
		g.P[p].Count, g.P[p].CountAt, g.P[p].Solved = counts[p], countAt[p], solved[p]
	}
	if got := g.decide(); got != want {
		t.Errorf("%s: result %+v, want %+v", name, got, want)
	}
}

func TestEndings(t *testing.T) {
	mid := 20 * game.TickHz
	ending(t, "both working", mid, [2]int{20, 9}, [2]int{900, 800}, [2]int{}, game.Ongoing)
	ending(t, "left solves", mid, [2]int{Tiles, 24}, [2]int{mid, 700}, [2]int{mid, 0}, game.Win(0))
	ending(t, "right solves", mid, [2]int{3, Tiles}, [2]int{100, mid}, [2]int{0, mid}, game.Win(1))
	ending(t, "both solve at once", mid, [2]int{Tiles, Tiles}, [2]int{mid, mid}, [2]int{mid, mid}, game.Tie)
	ending(t, "limit, more lit wins", Limit, [2]int{18, 21}, [2]int{900, 2000}, [2]int{}, game.Win(1))
	ending(t, "limit, level, sooner wins", Limit, [2]int{18, 18}, [2]int{900, 800}, [2]int{}, game.Win(1))
	ending(t, "limit, level all round", Limit, [2]int{18, 18}, [2]int{900, 900}, [2]int{}, game.Tie)
}

// counting deals rows and checks how many ways there are of wiring it,
// counting no further than limit.
func counting(t *testing.T, name string, rows []string, limit, want int) {
	t.Helper()
	g := deal(rows)
	if got := solutions(&g.Dealt, g.source(), limit); got != want {
		t.Errorf("%s: %d ways, want %d", name, got, want)
	}
}

func TestCounting(t *testing.T) {
	counting(t, "the snake", snake, 10, 1)
	counting(t, "the snake jumbled", []string{"45a59", "c5a53", "95a56", "35a5c", "c5a51"}, 10, 1)
	counting(t, "two ways", []string{"2c42c", "47d45", "397bd", "2ed29", "293a8"}, 10, 2)
	counting(t, "two ways, counting one", []string{"2c42c", "47d45", "397bd", "2ed29", "293a8"}, 1, 1)
	counting(t, "no way", []string{"2aaac", "6aaa9", "3aaac", "6aaa9", "3aaaa"}, 10, 0)
}

// dealt checks the board New deals for seed: cut from a tree spanning
// the grid, with no tile wired on all four sides and only the one way of
// wiring it up, and with at least MinWrong tiles needing turning.
func dealt(t *testing.T, seed uint64) {
	t.Helper()
	g := New(seed)
	src := g.source()
	if lit := g.Answer.lit(src); lit != 1<<Tiles-1 {
		t.Errorf("seed %d: the tree doesn't span the grid:\n%s", seed, strings.Join(picture(lit), "\n"))
	}
	if n := solutions(&g.Dealt, src, 2); n != 1 {
		t.Errorf("seed %d: %d ways of wiring the board", seed, n)
	}
	wrong := 0
	for i, m := range g.Dealt {
		if m == 15 {
			t.Errorf("seed %d: tile %d wired on every side", seed, i)
		}
		if m != g.Answer[i] {
			wrong++
		}
		if !slices.Contains([]uint8{m, turn(m, 1), turn(m, 2), turn(m, 3)}, g.Answer[i]) {
			t.Errorf("seed %d: tile %d dealt %04b, cut as %04b", seed, i, m, g.Answer[i])
		}
	}
	if wrong < MinWrong || g.P[0].Count == Tiles {
		t.Errorf("seed %d: only %d tiles wrong, %d lit", seed, wrong, g.P[0].Count)
	}
}

func TestDealing(t *testing.T) {
	for seed := range uint64(100) {
		dealt(t, seed)
	}
}

func TestCPURounds(t *testing.T) {
	gametest.CheckRounds(t, Info, 100, [2]int{game.Normal, game.Normal}, 0.05)
	gametest.CheckRounds(t, Info, 100, [2]int{game.Hard, game.Easy}, 0.05)
}

func TestSolo(t *testing.T) {
	gametest.CheckSolo(t, Info, 100, game.Normal, 0.55, 0)
}

func TestUntimed(t *testing.T) {
	gametest.CheckUntimed(t, Info, 20, SoloLimit)
}

// alone deals rows to player 0 alone, in a round untimed or not, sets the
// tick, puts the cursor at x, y and presses b, and checks the result and
// that player 1's board is left as dealt.
func alone(t *testing.T, name string, rows []string, untimed bool, tick, x, y int, b game.Buttons, want game.Result) {
	t.Helper()
	g := deal(rows)
	g.solo, g.untimed = true, untimed
	g.Tick = tick
	g.P[0].CX, g.P[0].CY = x, y
	g.P[1].CX, g.P[1].CY = x, y
	g.Step([2]game.Input{{Pressed: b}, {Pressed: b}})
	if got := g.Result(); got != want {
		t.Errorf("%s: result %+v, want %+v", name, got, want)
	}
	if g.P[1].Turns != ([Tiles]uint8{}) || g.P[1].Solved != 0 {
		t.Errorf("%s: player 1 played, turns %v", name, g.P[1].Turns)
	}
}

func TestSoloRules(t *testing.T) {
	broken := []string{"2aaac", "6aaa9", "3aa5c", "6aaa9", "3aaa8"}
	alone(t, "turning a tile wrong", broken, false, 0, 0, 0, game.A, game.Ongoing)
	alone(t, "lighting every tile wins", broken, false, 0, 3, 2, game.A, game.Win(0))
	alone(t, "lighting the last at the clock wins", broken, false, SoloLimit-1, 3, 2, game.A, game.Win(0))
	alone(t, "just before the clock plays on", broken, false, SoloLimit-2, 0, 0, game.A, game.Ongoing)
	alone(t, "the clock run out loses", broken, false, SoloLimit-1, 0, 0, game.A, game.Beaten)
	alone(t, "untimed, playing on past the clock", broken, true, Limit, 0, 0, game.A, game.Ongoing)
	alone(t, "untimed, lighting every tile wins", broken, true, Limit, 3, 2, game.A, game.Win(0))
}
