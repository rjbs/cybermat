package flood

import (
	"fmt"
	"slices"
	"testing"

	"cybermat/game"
	"cybermat/game/gametest"
)

// gameFrom is a game whose board's top left is drawn by pattern, a string
// a row: a digit is an unowned cell of that color, a letter from a is a
// cell of player 0's of color 0 on, and one from A is player 1's.  The
// rest of the board is a checkerboard of colors 4 and 5, which no pattern
// uses, so it stays out of the way.
func gameFrom(pattern []string) *Game {
	g := New(1)
	g.P = [2]Player{}
	for y := range Rows {
		for x := range Cols {
			g.Cells[y][x], g.Owner[y][x] = uint8(4+(x+y)%2), -1
		}
	}
	for y, row := range pattern {
		for x, ch := range row {
			owner, c := int8(-1), uint8(ch-'0')
			switch {
			case ch >= 'a':
				owner, c = 0, uint8(ch-'a')
			case ch >= 'A':
				owner, c = 1, uint8(ch-'A')
			}
			g.Cells[y][x], g.Owner[y][x] = c, owner
			if owner >= 0 {
				g.P[owner].Color = c
				g.P[owner].Count++
			}
		}
	}
	g.settle()
	return g
}

// drawn is the top left of g's board, w by h, written as gameFrom reads it.
func drawn(g *Game, w, h int) []string {
	var rows []string
	for y := range h {
		row := ""
		for x := range w {
			c := g.Cells[y][x]
			switch g.Owner[y][x] {
			case 0:
				row += string(rune('a' + c))
			case 1:
				row += string(rune('A' + c))
			default:
				row += string(rune('0' + c))
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func checkBoard(t *testing.T, g *Game, pattern, want []string) {
	t.Helper()
	if got := drawn(g, len(pattern[0]), len(pattern)); !slices.Equal(got, want) {
		t.Errorf("board\n%v, want\n%v", got, want)
	}
}

// mirrored is who owns a cell whose mirror image is owned by o.
func mirrored(o int8) int8 {
	if o < 0 {
		return o
	}
	return 1 - o
}

// symmetric checks that the board made from seed looks the same from
// either corner, with each color swapped for its twin, and that the
// players start alike.
func symmetric(t *testing.T, seed uint64) {
	t.Helper()
	g := New(seed)
	for y := range Rows {
		for x := range Cols {
			mx, my := Cols-1-x, Rows-1-y
			if g.Cells[y][x] != twin(g.Cells[my][mx]) || g.Owner[y][x] != mirrored(g.Owner[my][mx]) {
				t.Fatalf("seed %d: %d,%d isn't the twin of %d,%d", seed, x, y, mx, my)
			}
		}
	}
	a, b := g.P[0], g.P[1]
	if a.Count != b.Count || a.Color != twin(b.Color) || a.Sel != twin(b.Sel) || a.Color == b.Color {
		t.Errorf("seed %d: players start %+v and %+v", seed, a, b)
	}
}

func TestBoard(t *testing.T) {
	for seed := range uint64(20) {
		symmetric(t, seed)
	}
}

// floods has player p flood the board drawn by pattern with color c, and
// checks the board after.
func floods(t *testing.T, name string, pattern []string, p int, c uint8, want []string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := gameFrom(pattern)
		g.take(p, c, g.capture(p, c))
		checkBoard(t, g, pattern, want)
	})
}

func TestFlood(t *testing.T) {
	floods(t, "takes the joined run and nothing else", []string{
		"aa11",
		"a122",
		"1101",
		"3333",
		"D333",
	}, 0, 1, []string{
		"bbbb",
		"bb22",
		"bb01",
		"3333",
		"D333",
	})
	floods(t, "a flood with nothing to take still recolors", []string{
		"aa1",
		"222",
		"C22",
	}, 0, 3, []string{
		"dd1",
		"222",
		"C22",
	})
	floods(t, "the opponent's cells block the way", []string{
		"a1D1",
		"2222",
	}, 0, 1, []string{
		"bbD1",
		"2222",
	})
	floods(t, "player 1 floods alike", []string{
		"a000",
		"2000",
		"2B00",
	}, 1, 0, []string{
		"aAAA",
		"2AAA",
		"2AAA",
	})
}

// allows checks which colors a player colored mine may flood with
// against an opponent colored theirs.
func allows(t *testing.T, mine, theirs uint8, want []uint8) {
	t.Helper()
	g := gameFrom([]string{string(rune('a'+mine)) + string(rune('A'+theirs))})
	var got []uint8
	for c := range uint8(Colors) {
		if g.allowed(0, c) {
			got = append(got, c)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("colored %d against %d: allowed %v, want %v", mine, theirs, got, want)
	}
}

func TestAllowed(t *testing.T) {
	allows(t, 0, 1, []uint8{2, 3, 4, 5})
	allows(t, 3, 0, []uint8{1, 2, 4, 5})
	allows(t, 2, 2, []uint8{0, 1, 3, 4, 5})
}

// selects colors player p mine and the opponent theirs, puts p's selector
// on sel, and taps each of taps on a tick of its own, checking where the
// selector is after each.
func selects(t *testing.T, name string, p int, mine, theirs, sel uint8, taps []game.Buttons, want []uint8) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		ab := []string{string(rune('a'+mine)) + string(rune('A'+theirs))}
		if p == 1 {
			ab = []string{string(rune('a'+theirs)) + string(rune('A'+mine))}
		}
		g := gameFrom(ab)
		g.P[p].Sel = sel
		var got []uint8
		for _, b := range taps {
			var in [2]game.Input
			in[p].Pressed = b
			g.Step(in)
			got = append(got, g.P[p].Sel)
		}
		if !slices.Equal(got, want) {
			t.Errorf("selector went %v, want %v", got, want)
		}
	})
}

func TestSelector(t *testing.T) {
	d, u, l, r := game.Down, game.Up, game.Left, game.Right
	selects(t, "down skips both players' colors", 0, 1, 2, 0, []game.Buttons{d, d, d, d}, []uint8{3, 4, 5, 0})
	selects(t, "up wraps around", 0, 1, 2, 0, []game.Buttons{u, u, u}, []uint8{5, 4, 3})
	selects(t, "left and right too", 0, 4, 5, 2, []game.Buttons{r, r, l, l, l}, []uint8{3, 0, 3, 2, 1})
	// Player 1's palette runs 1 0 3 2 5 4.
	selects(t, "player 1 goes in their own order", 1, 3, 4, 1, []game.Buttons{d, d, d, d}, []uint8{0, 2, 5, 1})
}

// floodsAt has player 0 tap Space on the given ticks, and checks on which
// ticks they flooded.
func floodsAt(t *testing.T, name string, taps []int, want []int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := gameFrom([]string{"a1", "2B"})
		var got []int
		for tick := 1; tick <= slices.Max(taps); tick++ {
			var in [2]game.Input
			if slices.Contains(taps, tick) {
				in[0].Pressed = game.A
			}
			g.Step(in)
			for _, ev := range g.Events() {
				if ev.Kind == game.Fire {
					got = append(got, tick)
				}
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("flooded on ticks %v, want %v", got, want)
		}
	})
}

func TestCooldown(t *testing.T) {
	floodsAt(t, "taps during the cooldown are lost", []int{1, 2, 20, Cooldown}, []int{1})
	floodsAt(t, "a tap once it's over floods", []int{1, 1 + Cooldown - 1, 1 + Cooldown}, []int{1, 1 + Cooldown})
	floodsAt(t, "mashing floods at the cooldown's pace", []int{1, 2, 3, 37, 38, 72, 73, 74}, []int{1, 37, 73})
}

// together has both players flood the board drawn by pattern on the same
// tick, with their selectors on sels, and checks the board and their
// counts after.
func together(t *testing.T, name string, pattern []string, sels [2]uint8, want []string, counts [2]int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := gameFrom(pattern)
		g.P[0].Sel, g.P[1].Sel = sels[0], sels[1]
		g.Step([2]game.Input{{Pressed: game.A}, {Pressed: game.A}})
		checkBoard(t, g, pattern, want)
		if got := [2]int{g.P[0].Count, g.P[1].Count}; got != counts {
			t.Errorf("counts %v, want %v", got, counts)
		}
	})
}

func TestTogether(t *testing.T) {
	together(t, "different colors don't meet", []string{
		"a1112",
		"03D22",
	}, [2]uint8{1, 2}, []string{
		"bbbbC",
		"03CCC",
	}, [2]int{4, 4})
	together(t, "a region both reach goes to neither", []string{
		"a111C",
		"02223",
	}, [2]uint8{1, 1}, []string{
		"b111B",
		"02223",
	}, [2]int{1, 1})
	together(t, "only the region both reach", []string{
		"a1C1",
		"1222",
		"1222",
	}, [2]uint8{1, 1}, []string{
		"b1BB",
		"b222",
		"b222",
	}, [2]int{3, 2})
}

// resultAt sets the players' counts, and the ticks they reached them, and
// the clock to tick, and steps once.  The result should then be want.
func resultAt(t *testing.T, name string, counts, since [2]int, tick int, want game.Result) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		g.Tick = tick
		for p := range g.P {
			g.P[p].Count, g.P[p].Since = counts[p], since[p]
		}
		g.Step([2]game.Input{})
		if got := g.Result(); got != want {
			t.Errorf("result %+v, want %+v", got, want)
		}
	})
}

func TestResult(t *testing.T) {
	half := Total / 2
	resultAt(t, "a majority wins", [2]int{10, half + 1}, [2]int{0, 0}, 100, game.Win(1))
	resultAt(t, "half isn't enough", [2]int{half, 10}, [2]int{0, 0}, 100, game.Ongoing)
	resultAt(t, "a full board goes to whoever got there first", [2]int{half, half}, [2]int{500, 400}, 600, game.Win(1))
	resultAt(t, "at the limit, more cells wins", [2]int{50, 40}, [2]int{900, 100}, Limit-1, game.Win(0))
	resultAt(t, "at the limit, level goes to whoever got there first", [2]int{50, 50}, [2]int{300, 700}, Limit-1, game.Win(0))
	resultAt(t, "at the limit, dead level is a tie", [2]int{50, 50}, [2]int{300, 300}, Limit-1, game.Tie)
	resultAt(t, "before it, play on", [2]int{50, 40}, [2]int{900, 100}, Limit-2, game.Ongoing)
}

// eventsOf has player 0 flood the board drawn by pattern with their
// selector on sel, and checks the events, each written kind:player.
func eventsOf(t *testing.T, name string, pattern []string, sel uint8, want []string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := gameFrom(pattern)
		g.P[0].Sel = sel
		g.Step([2]game.Input{{Pressed: game.A}})
		var got []string
		for _, ev := range g.Events() {
			got = append(got, fmt.Sprintf("%s:%d", ev.Kind, ev.Player))
		}
		if !slices.Equal(got, want) {
			t.Errorf("events %v, want %v", got, want)
		}
	})
}

func TestEvents(t *testing.T) {
	eventsOf(t, "a small flood", []string{"a11", "2C2"}, 1, []string{"fire:0"})
	eventsOf(t, "a flood taking nothing", []string{"a11", "2C2"}, 3, []string{"fire:0"})
	eventsOf(t, "a big flood", []string{
		"a11111",
		"111112",
		"C22222",
	}, 1, []string{"fire:0", "cleared:0"})
	eventsOf(t, "no flood, no events", []string{"a11", "2C2"}, 2, nil)
}

// beats plays n rounds of strong against weak, from each seat, and checks
// that strong wins at least share of them.
func beats(t *testing.T, strong, weak, n int, share float64) {
	t.Helper()
	won := 0
	for seed := uint64(1); seed <= uint64(n); seed++ {
		for seat := range 2 {
			var skills [2]int
			skills[seat], skills[1-seat] = strong, weak
			if r, _ := gametest.Play(Info, seed, skills); r.Winner == seat {
				won++
			}
		}
	}
	if got := float64(won) / float64(2*n); got < share {
		t.Errorf("skill %d beat %d in %.0f%% of rounds, want at least %.0f%%", strong, weak, got*100, share*100)
	}
}

func TestSkills(t *testing.T) {
	beats(t, game.Hard, game.Easy, 50, 0.9)
	beats(t, game.Hard, game.Normal, 50, 0.7)
	beats(t, game.Normal, game.Easy, 50, 0.7)
}

func TestCPURounds(t *testing.T) {
	gametest.CheckRounds(t, Info, 100, [2]int{game.Normal, game.Normal}, 0.05)
	gametest.CheckRounds(t, Info, 100, [2]int{game.Hard, game.Easy}, 0.05)
}
