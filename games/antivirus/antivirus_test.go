package antivirus

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"cybermat/game"
	"cybermat/game/gametest"
)

// board builds a board whose bottom rows are rows, top to bottom, written
// as Board.rows writes them: two characters a cell, '..' empty, a capital
// and '.' a virus, a small letter and '.', '(', ')', 'n' or 'u' a capsule
// half alone or the left, right, top or bottom end of a capsule.
func board(rows ...string) Board {
	var b Board
	for i, row := range rows {
		y := Rows - len(rows) + i
		for x := range Cols {
			color, link := row[2*x], row[2*x+1]
			switch {
			case color == '.':
			case color >= 'A' && color <= 'Z':
				b[y][x] = Cell{Kind: Virus, Color: uint8(strings.IndexByte(colorChars, color-'A'+'a'))}
			default:
				b[y][x] = Cell{Kind: Half, Color: uint8(strings.IndexByte(colorChars, color)),
					Link: uint8(strings.IndexByte(linkChars, link))}
			}
		}
	}
	return b
}

// bottom is the last n rows of b, in board's notation.
func bottom(b Board, n int) []string {
	return b.rows(nil)[Rows-n:]
}

// flat and upright are capsules: flat with left on the left, upright with
// top on top.
func flat(left, right uint8, x, y int) Capsule {
	return Capsule{Colors: [2]uint8{left, right}, X: x, Y: y}
}

func upright(top, bottom uint8, x, y int) Capsule {
	return Capsule{Colors: [2]uint8{top, bottom}, Rot: 1, X: x, Y: y}
}

// steer gives player 0 the board rows and the capsule, taps each button in
// turn, one a tick, and checks where the capsule ends up.
func steer(t *testing.T, name string, rows []string, c Capsule, taps []game.Buttons, want Capsule) {
	t.Helper()
	g := New(1)
	g.P[0].Board = board(rows...)
	g.P[0].Capsule = c
	for _, b := range taps {
		g.Step([2]game.Input{{Pressed: b}})
	}
	if got := g.P[0].Capsule; got != want {
		t.Errorf("%s: capsule at %+v, want %+v", name, got, want)
	}
}

func TestSteering(t *testing.T) {
	ag := flat(Amber, Green, 3, 5)
	L, R, U, X, Z := game.Left, game.Right, game.Up, game.B, game.A
	steer(t, "slides right", nil, ag, []game.Buttons{R, R}, flat(Amber, Green, 5, 5))
	steer(t, "stops at the left wall", nil, ag, []game.Buttons{L, L, L, L, L}, flat(Amber, Green, 0, 5))
	steer(t, "stops at the right wall", nil, ag, []game.Buttons{R, R, R, R, R}, flat(Amber, Green, 6, 5))
	steer(t, "stopped by a virus", []string{"............G...", "................"}, flat(Amber, Green, 3, 14),
		[]game.Buttons{R, R}, flat(Amber, Green, 4, 14))
	steer(t, "turns clockwise, left half up", nil, ag, []game.Buttons{X}, upright(Amber, Green, 3, 5))
	steer(t, "turns twice, halves swapped", nil, ag, []game.Buttons{X, X}, Capsule{Colors: ag.Colors, Rot: 2, X: 3, Y: 5})
	steer(t, "up does nothing", nil, ag, []game.Buttons{U}, ag)
	steer(t, "Z turns back", nil, ag, []game.Buttons{Z}, Capsule{Colors: ag.Colors, Rot: 3, X: 3, Y: 5})
	steer(t, "stands up in the top row, a row down", nil, flat(Amber, Green, 3, 0), []game.Buttons{X},
		upright(Amber, Green, 3, 1))
	steer(t, "lies down off the right wall", nil, upright(Amber, Green, 7, 5), []game.Buttons{X},
		Capsule{Colors: ag.Colors, Rot: 2, X: 6, Y: 5})
	steer(t, "lies down off a neighbor", []string{"..........g.....", "................"},
		upright(Amber, Green, 4, 14), []game.Buttons{X}, Capsule{Colors: ag.Colors, Rot: 2, X: 3, Y: 14})
	steer(t, "boxed in, won't turn", []string{"......g...g.....", "......g...g....."},
		upright(Amber, Green, 4, 15), []game.Buttons{X}, upright(Amber, Green, 4, 15))
}

// move gives player 0 the board rows, the capsule and junk waiting (as
// color letters), holds the capsule down until it lands and everything it
// sets off has settled, and checks the bottom of the board, the viruses
// left, and the junk then waiting for player 1.
func move(t *testing.T, name string, rows []string, c Capsule, pending string, want []string, viruses int, sent string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g, _ := play(rows, c, pending)
		if got := bottom(g.P[0].Board, len(want)); !slices.Equal(got, want) {
			t.Errorf("board ends\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if got := g.P[0].Board.viruses() - 1; got != viruses || g.P[0].Viruses-1 != viruses {
			t.Errorf("%d viruses left (%d counted), want %d", got, g.P[0].Viruses-1, viruses)
		}
		if got := letters(g.P[1].Pending); got != sent {
			t.Errorf("sent %q, want %q", got, sent)
		}
	})
}

// play sets up player 0 as move does and plays out their move, returning
// the game after and the events along the way.  A virus is kept out of the
// way in the top right corner, so that clearing the rest doesn't end the
// round.
func play(rows []string, c Capsule, pending string) (*Game, []game.Event) {
	g := New(1)
	pl := &g.P[0]
	pl.Board = board(rows...)
	pl.Board[0][Cols-1] = Cell{Kind: Virus, Color: Violet}
	pl.Viruses = pl.Board.viruses()
	pl.Capsule = c
	for _, ch := range pending {
		pl.Pending = append(pl.Pending, uint8(strings.IndexRune(colorChars, ch)))
	}
	var events []game.Event
	for range 2000 {
		g.Step([2]game.Input{{Held: game.Down}})
		events = append(events, g.Events()...)
		if pl.Out || pl.Placed == 1 && pl.Live || g.result.Done {
			break
		}
	}
	return g, events
}

func letters(colors []uint8) string {
	var sb strings.Builder
	for _, c := range colors {
		sb.WriteByte(colorChars[c])
	}
	return sb.String()
}

func TestMoves(t *testing.T) {
	move(t, "lands on the floor", nil, flat(Amber, Green, 2, 3), "",
		[]string{"....a(g)........"}, 0, "")
	move(t, "lands upright on a virus", []string{"....V...........", "....V...........", "A..............."},
		upright(Amber, Green, 2, 3), "",
		[]string{"....an..........", "....gu..........", "....V...........", "....V...........", "A..............."}, 3, "")
	move(t, "four across clear, viruses too", []string{"A.A.A..........."}, flat(Amber, Green, 3, 3), "",
		[]string{"........g......."}, 0, "")
	move(t, "four down clear", []string{"g...............", "G..............."}, upright(Green, Green, 0, 3), "",
		[]string{"................", "................", "................", "................"}, 0, "")
	move(t, "a virus stays up, a half falls",
		[]string{"G...............", "a.A.A...........", "v.g.v.g........."}, flat(Amber, Green, 3, 3), "",
		[]string{"G...............", "................", "v.g.v.g.g......."}, 1, "")
	move(t, "a half falls into a chain, two lines send two",
		[]string{"......a.........", "A.A.A.g.G.G....."}, upright(Violet, Green, 6, 3), "",
		[]string{"................", "............v..."}, 0, "ga")
	move(t, "two lines at once send two",
		[]string{"G.G.G...........", "A.A.A..........."}, upright(Green, Amber, 3, 3), "",
		[]string{"................", "................"}, 0, "ga")
	move(t, "a pair falls together, a lone half after it",
		[]string{"..a(g)..........", "V.v.v...........", "a.g.a.g........."}, upright(Amber, Violet, 3, 3), "",
		[]string{"................", "..a(g)a.........", "a.g.a.g........."}, 0, "")
}

// TestJunkDrops checks that junk waiting drops in once a player's move
// settles, a loose half to a column, and that both bottles get it in the
// same columns.
func TestJunkDrops(t *testing.T) {
	g := New(1)
	for p := range g.P {
		g.P[p].Board = Board{}
		g.P[p].Capsule = flat(Amber, Amber, 0, 15)
		g.P[p].Pending = []uint8{Green, Violet, Green}
	}
	for range 200 {
		g.Step([2]game.Input{})
	}
	for p := range g.P {
		halves := 0
		for _, row := range g.P[p].Board {
			for _, c := range row {
				if c.Kind == Half && (c.Link == Alone || c.Color == Amber) {
					halves++
				}
			}
		}
		if halves != 5 || len(g.P[p].Pending) != 0 {
			t.Errorf("player %d has %d halves in, %d still waiting; want 5 in, none waiting", p, halves, len(g.P[p].Pending))
		}
	}
	if g.P[0].Board != g.P[1].Board {
		t.Errorf("junk landed differently:\n%s\n\n%s",
			strings.Join(bottom(g.P[0].Board, 2), "\n"), strings.Join(bottom(g.P[1].Board, 2), "\n"))
	}
}

// dealt checks that the round from seed starts both players alike, and
// deals them the same capsules.
func dealt(t *testing.T, seed uint64) {
	t.Helper()
	g := New(seed)
	if g.P[0].Board != g.P[1].Board || g.P[0].Viruses != Viruses {
		t.Errorf("seed %d: bottles differ, or don't hold %d viruses", seed, Viruses)
	}
	for range 3 * 60 * game.TickHz / 4 {
		if g.P[0].Capsule != g.P[1].Capsule {
			t.Fatalf("seed %d: capsules differ at tick %d: %+v, %+v", seed, g.Tick, g.P[0].Capsule, g.P[1].Capsule)
		}
		g.Step([2]game.Input{{Held: game.Down}, {Held: game.Down}})
	}
}

// infected checks the viruses the round from seed starts with: as many as
// there should be, low in the bottle, none with another of its color two
// cells away across or down, and so no lines to start with.
func infected(t *testing.T, seed uint64) {
	t.Helper()
	b := New(seed).start
	if n := b.viruses(); n != Viruses {
		t.Errorf("seed %d: %d viruses, want %d", seed, n, Viruses)
	}
	for y, row := range b {
		for x, c := range row {
			if c.Kind != Virus {
				continue
			}
			if y < VirusTop {
				t.Errorf("seed %d: virus at row %d, above row %d", seed, y, VirusTop)
			}
			b[y][x] = Cell{}
			if !b.allowed(Spot{x, y}, c.Color) {
				t.Errorf("seed %d: virus at %d,%d has its color two cells away", seed, x, y)
			}
			b[y][x] = c
		}
	}
	if _, lines := b.matches(); len(lines) > 0 {
		t.Errorf("seed %d: starts with lines", seed)
	}
}

func TestDealing(t *testing.T) {
	for seed := range uint64(30) {
		dealt(t, seed)
		infected(t, seed)
	}
}

// ending sets how many viruses each player has left and when they got
// there, then plays one quiet tick at tick, and checks the result.  A
// player whose name is in out has their spawn point blocked, and their
// capsule just about to lock.
func ending(t *testing.T, name string, tick int, viruses, reached [2]int, out [2]bool, want game.Result) {
	t.Helper()
	g := New(1)
	// Columns 3 and 4, where capsules come in, filled to the top without
	// a line.
	blocked := make([]string, Rows)
	for y := range blocked {
		blocked[y] = "......a.g......."
		if y%2 == 1 {
			blocked[y] = "......g.a......."
		}
	}
	for p := range g.P {
		pl := &g.P[p]
		pl.Viruses, pl.Reached = viruses[p], reached[p]
		if out[p] {
			pl.Board = board(blocked...)
			pl.Capsule = flat(Violet, Violet, 0, Rows-1)
			pl.fall = StartFall
		}
	}
	g.Tick = tick - 1
	g.Step([2]game.Input{})
	if got := g.Result(); got != want {
		t.Errorf("%s: result %+v, want %+v", name, got, want)
	}
}

func TestEndings(t *testing.T) {
	none := [2]bool{}
	ending(t, "playing on", 100, [2]int{3, 2}, [2]int{50, 60}, none, game.Ongoing)
	ending(t, "left purged", 100, [2]int{0, 2}, [2]int{50, 60}, none, game.Win(0))
	ending(t, "right purged", 100, [2]int{3, 0}, [2]int{50, 60}, none, game.Win(1))
	ending(t, "both purged at once", 100, [2]int{0, 0}, [2]int{99, 99}, none, game.Tie)
	ending(t, "left tops out", 100, [2]int{3, 2}, [2]int{50, 60}, [2]bool{true, false}, game.Win(1))
	ending(t, "right tops out", 100, [2]int{3, 2}, [2]int{50, 60}, [2]bool{false, true}, game.Win(0))
	ending(t, "both top out", 100, [2]int{3, 2}, [2]int{50, 60}, [2]bool{true, true}, game.Tie)
	ending(t, "purged as the other tops out", 100, [2]int{0, 2}, [2]int{50, 60}, [2]bool{false, true}, game.Win(0))
	ending(t, "limit: fewer viruses wins", Limit, [2]int{3, 2}, [2]int{50, 60}, none, game.Win(1))
	ending(t, "limit: level, first there wins", Limit, [2]int{2, 2}, [2]int{70, 60}, none, game.Win(1))
	ending(t, "limit: level and together", Limit, [2]int{2, 2}, [2]int{60, 60}, none, game.Tie)
}

// moveEvents plays a move as move does, and checks the events reported
// along the way, each written as kind:player@x,y, where x and y are in
// cells from the bottle's top left corner.
func moveEvents(t *testing.T, name string, rows []string, c Capsule, pending string, want []string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		_, events := play(rows, c, pending)
		var got []string
		for _, ev := range events {
			got = append(got, fmt.Sprintf("%s:%d@%g,%g", ev.Kind, ev.Player,
				(ev.X-bottleX(ev.Player))/Square, (ev.Y-Top)/Square))
		}
		if !slices.Equal(got, want) {
			t.Errorf("events %v, want %v", got, want)
		}
	})
}

func TestEvents(t *testing.T) {
	full := make([]string, Rows)
	for y := range full {
		full[y] = "......a.g......."
		if y%2 == 1 {
			full[y] = "......g.a......."
		}
	}
	moveEvents(t, "lands", nil, flat(Amber, Green, 2, 3), "",
		[]string{"bounce:0@3,15.5"})
	moveEvents(t, "clears a line with viruses", []string{"A.A.A..........."}, flat(Amber, Green, 3, 3), "",
		[]string{"bounce:0@4,15.5", "cleared:0@2,15.5", "score:0@1.5,15.5"})
	// Seed 1's junk stream drops the first two halves in columns 3 and 1.
	moveEvents(t, "junk drops in", nil, flat(Amber, Green, 0, 3), "va",
		[]string{"bounce:0@1,15.5", "hit:0@2.5,0.5"})
	moveEvents(t, "tops out", full, flat(Amber, Green, 0, 3), "",
		[]string{"bounce:0@1,15.5", "destroyed:0@4,0.5"})
}

// cpuPlays gives a Hard CPU player 0 the board rows and the capsule, lets
// it play the capsule, and checks the bottom of the board after.
func cpuPlays(t *testing.T, name string, rows []string, c Capsule, want []string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		pl := &g.P[0]
		pl.Board = board(rows...)
		pl.Viruses = pl.Board.viruses()
		pl.Capsule = c
		cpu := Info.CPU(g, 0, game.Hard, 1)
		for range 2000 {
			g.Step([2]game.Input{cpu.Think(g)})
			if pl.Placed == 1 && pl.Live || g.result.Done {
				break
			}
		}
		if got := bottom(pl.Board, len(want)); !slices.Equal(got, want) {
			t.Errorf("board ends\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})
}

func TestCPU(t *testing.T) {
	cpuPlays(t, "finishes a column", []string{"..........V.....", "..........V.....", "..........V....."},
		flat(Violet, Violet, 3, 0), []string{"................", "................", "................"})
	cpuPlays(t, "finishes a row", []string{"..G.G..........."}, flat(Green, Green, 3, 0),
		[]string{"................"})
}

func TestCPURounds(t *testing.T) {
	gametest.CheckRounds(t, Info, 100, [2]int{game.Normal, game.Normal}, 0.1)
	gametest.CheckRounds(t, Info, 100, [2]int{game.Hard, game.Easy}, 0.1)
}

func TestSolo(t *testing.T) {
	gametest.CheckSolo(t, Info, 100, game.Normal, 0.5, 0)
}

func TestUntimed(t *testing.T) {
	gametest.CheckUntimed(t, Info, 20, Limit)
}
