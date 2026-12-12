package stack

import (
	"strings"
	"testing"

	"circuitduel/game"
	"circuitduel/game/gametest"
)

// board builds a board whose bottom rows are rows, top to bottom: '.' is
// empty, 'x' a block and 'g' junk.
func board(rows ...string) Board {
	var b Board
	for i, row := range rows {
		y := Rows - len(rows) + i
		for x, ch := range row {
			b[y][x] = uint8(strings.IndexRune(".xg", ch))
		}
	}
	return b
}

// bottom is the last n rows of b, in board's notation.
func bottom(b Board, n int) []string {
	var rows []string
	for _, row := range b[Rows-n:] {
		var sb strings.Builder
		for _, c := range row {
			sb.WriteByte(".xg"[c])
		}
		rows = append(rows, sb.String())
	}
	return rows
}

// slam gives player 0 the board rows and the piece, slams the piece down,
// and checks the bottom of the board after and how much junk player 1 then
// has waiting.
func slam(t *testing.T, name string, rows []string, p Piece, want []string, junk int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		g.P[0].Board = board(rows...)
		g.P[0].Piece = p
		g.Step([2]game.Input{{Pressed: game.B}})
		if got := bottom(g.P[0].Board, len(want)); strings.Join(got, "/") != strings.Join(want, "/") {
			t.Errorf("board ends\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if g.P[1].Pending != junk {
			t.Errorf("sent %d junk rows, want %d", g.P[1].Pending, junk)
		}
	})
}

func TestClears(t *testing.T) {
	bar := func(x int) Piece { return Piece{Kind: 0, Rot: 1, X: x} } // upright, filling column x+2
	slam(t, "no clear",
		[]string{"xxxx.xxxxx"}, Piece{Kind: 1, X: 0},
		[]string{"xx........", "xx........", "xxxx.xxxxx"}, 0)
	slam(t, "one line sends nothing",
		[]string{"gggg.ggggg"}, bar(2),
		[]string{"....x.....", "....x.....", "....x....."}, 0)
	slam(t, "two lines send one",
		[]string{"g.gggggggg", "x.xxxxxxxx"}, bar(-1),
		[]string{".x........", ".x........"}, 1)
	slam(t, "three lines send two",
		[]string{"ggggggggg.", "ggggggggg.", "ggggggggg."}, bar(7),
		[]string{".........x"}, 2)
	slam(t, "four lines send four",
		[]string{"xxx.xxxxxx", "ggg.gggggg", "ggg.gggggg", "xxx.xxxxxx"}, bar(1),
		[]string{"..........", ".........."}, 4)
}

// turn gives player 0 the board rows and the piece, turns it once, and
// checks where it ends up.
func turn(t *testing.T, name string, rows []string, p, want Piece) {
	t.Helper()
	g := New(1)
	g.P[0].Board = board(rows...)
	g.P[0].Piece = p
	g.Step([2]game.Input{{Pressed: game.Up}})
	if got := g.P[0].Piece; got.Rot != want.Rot || got.X != want.X {
		t.Errorf("%s: piece turned to %+v, want %+v", name, got, want)
	}
}

func TestTurns(t *testing.T) {
	turn(t, "in place", nil, Piece{Kind: 2, X: 4, Y: 5}, Piece{Kind: 2, Rot: 1, X: 4})
	// Upright, the tee fills its box's middle and right columns; at the
	// left wall it turns into all three only by moving right a column.
	turn(t, "kicked off the left wall", nil, Piece{Kind: 2, Rot: 1, X: -1, Y: 5}, Piece{Kind: 2, Rot: 2, X: 0})
	turn(t, "kicked off the right wall", nil, Piece{Kind: 0, Rot: 1, X: 7, Y: 5}, Piece{Kind: 0, Rot: 2, X: 6})
	turn(t, "blocked", []string{
		"xxx.xxxxxx",
		"xxx.xxxxxx",
		"xxx.xxxxxx",
		"xxx.xxxxxx",
	}, Piece{Kind: 0, Rot: 1, X: 1, Y: 16}, Piece{Kind: 0, Rot: 1, X: 1})
}

// ending sets each player's board, then runs one quiet tick at tick, and
// checks the result.  Each player has a square landed at the right, about
// to lock.
func ending(t *testing.T, name string, tick int, rows [2][]string, want game.Result) {
	t.Helper()
	g := New(1)
	for p := range g.P {
		g.P[p].Board = board(rows[p]...)
		g.P[p].Piece = g.P[p].Board.drop(Piece{Kind: 1, X: 7})
		g.P[p].lock = LockDelay
	}
	g.Tick = tick - 1
	g.Step([2]game.Input{})
	if got := g.Result(); got != want {
		t.Errorf("%s: result %+v, want %+v", name, got, want)
	}
}

func TestEndings(t *testing.T) {
	short := []string{"x.........", "x........."}
	tall := []string{"x.........", "x.........", "x........."}
	wide := []string{"x.........", "xx........"}
	// Every piece appears overlapping the middle four columns.
	full := make([]string, Rows)
	for i := range full {
		full[i] = "...xxxx..."
	}
	ending(t, "both still playing", 100, [2][]string{short, short}, game.Ongoing)
	ending(t, "left tops out", 100, [2][]string{full, short}, game.Win(1))
	ending(t, "right tops out", 100, [2][]string{short, full}, game.Win(0))
	ending(t, "both top out", 100, [2][]string{full, full}, game.Tie)
	ending(t, "limit: lower stack wins", Limit, [2][]string{short, tall}, game.Win(0))
	ending(t, "limit: fewer squares wins", Limit, [2][]string{wide, short}, game.Win(1))
	ending(t, "limit: level", Limit, [2][]string{short, short}, game.Tie)
}

// TestJunk checks that junk sent waits until the receiver's piece locks,
// then rises with one gap a row, and that both wells get the same gaps.
func TestJunk(t *testing.T) {
	g := New(1)
	for p := range g.P {
		g.P[p].Board = Board{}
		g.P[p].Pending = 3
	}
	g.Step([2]game.Input{{Pressed: game.B}, {Pressed: game.B}})
	for p := range g.P {
		if g.P[p].Pending != 0 {
			t.Errorf("player %d still has %d junk waiting", p, g.P[p].Pending)
		}
		for _, row := range bottom(g.P[p].Board, 3) {
			if strings.Count(row, "g") != Cols-1 {
				t.Errorf("player %d junk row %q, want one gap", p, row)
			}
		}
	}
	if a, b := bottom(g.P[0].Board, 3), bottom(g.P[1].Board, 3); strings.Join(a, "/") != strings.Join(b, "/") {
		t.Errorf("junk differs between wells: %v and %v", a, b)
	}
}

func TestCPURounds(t *testing.T) {
	gametest.CheckRounds(t, Info, 100, [2]int{game.Normal, game.Normal}, 0.25)
	gametest.CheckRounds(t, Info, 100, [2]int{game.Hard, game.Easy}, 0.25)
}
