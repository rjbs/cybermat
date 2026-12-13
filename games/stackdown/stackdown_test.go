package stackdown

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"cybermat/game"
	"cybermat/game/gametest"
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
		g.Step([2]game.Input{{Pressed: game.Up}})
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
func turn(t *testing.T, name string, press game.Buttons, rows []string, p, want Piece) {
	t.Helper()
	g := New(1)
	g.P[0].Board = board(rows...)
	g.P[0].Piece = p
	g.Step([2]game.Input{{Pressed: press}})
	if got := g.P[0].Piece; got.Rot != want.Rot || got.X != want.X {
		t.Errorf("%s: piece turned to %+v, want %+v", name, got, want)
	}
}

func TestTurns(t *testing.T) {
	turn(t, "in place", game.B, nil, Piece{Kind: 2, X: 4, Y: 5}, Piece{Kind: 2, Rot: 1, X: 4})
	turn(t, "Z turns back", game.A, nil, Piece{Kind: 2, X: 4, Y: 5}, Piece{Kind: 2, Rot: 3, X: 4})
	turn(t, "up doesn't turn", game.Up, nil, Piece{Kind: 2, X: 4, Y: 5}, Piece{Kind: 2, X: 4})
	// Upright, the tee fills its box's middle and right columns; at the
	// left wall it turns into all three only by moving right a column.
	turn(t, "kicked off the left wall", game.B, nil, Piece{Kind: 2, Rot: 1, X: -1, Y: 5}, Piece{Kind: 2, Rot: 2, X: 0})
	turn(t, "kicked off the right wall", game.B, nil, Piece{Kind: 0, Rot: 1, X: 7, Y: 5}, Piece{Kind: 0, Rot: 2, X: 6})
	turn(t, "blocked", game.B, []string{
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
	g.Step([2]game.Input{{Pressed: game.Up}, {Pressed: game.Up}})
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

// slamEvents gives player 0 the board rows, the piece and junk waiting,
// slams the piece down, and checks the events of that tick, each written
// as kind:player@row, where row is how far down the well, in squares, it
// was placed.
func slamEvents(t *testing.T, name string, rows []string, p Piece, junk int, want []string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		g.P[0].Board = board(rows...)
		g.P[0].Piece = p
		g.P[0].Pending = junk
		g.Step([2]game.Input{{Pressed: game.Up}})
		var got []string
		for _, ev := range g.Events() {
			if ev.X != wellX(ev.Player)+Cols/2*Square {
				t.Errorf("%s event at x %g, not the middle of the well", ev.Kind, ev.X)
			}
			got = append(got, fmt.Sprintf("%s:%d@%g", ev.Kind, ev.Player, (ev.Y-WellTop)/Square))
		}
		if !slices.Equal(got, want) {
			t.Errorf("events %v, want %v", got, want)
		}
	})
}

func TestEvents(t *testing.T) {
	bar := Piece{Kind: 0, Rot: 1, X: -1} // upright, filling column 1
	tower := make([]string, Rows-2)
	for i := range tower {
		tower[i] = "x........."
	}
	slamEvents(t, "lock, no clear", []string{"xxxx.xxxxx"}, Piece{Kind: 1, X: 0}, 0,
		[]string{"bounce:0@18"})
	slamEvents(t, "one line", []string{"g.gggggggg"}, bar, 0,
		[]string{"cleared:0@19.5"})
	slamEvents(t, "two lines apart", []string{"g.gggggggg", "x.x.......", "x.xxxxxxxx"}, bar, 0,
		[]string{"cleared:0@18.5"})
	slamEvents(t, "junk rises", nil, Piece{Kind: 1, X: 7}, 2,
		[]string{"bounce:0@19", "hit:0@18"})
	slamEvents(t, "junk pushes the stack out", tower, Piece{Kind: 1, X: 7}, 3,
		[]string{"bounce:0@19", "hit:0@17", "destroyed:0@2"})
}

func TestCPURounds(t *testing.T) {
	gametest.CheckRounds(t, Info, 100, [2]int{game.Normal, game.Normal}, 0.25)
	gametest.CheckRounds(t, Info, 100, [2]int{game.Hard, game.Easy}, 0.25)
}

func TestSolo(t *testing.T) {
	gametest.CheckSolo(t, Info, 100, game.Normal, 0.6, 0)
}

// soloEnding sets up a solo round with player 0's board rows, lines
// already cleared, and a square landed at the right about to lock, with
// seat 1's well full to the top; it runs one quiet tick at tick, and
// checks the result and that nothing was sent to seat 1.
func soloEnding(t *testing.T, name string, tick int, rows []string, lines int, want game.Result) {
	t.Helper()
	g := Info.New(1, game.Options{Behind: -1, Solo: true}).(*Game)
	g.P[0].Board = board(rows...)
	g.P[0].Piece = g.P[0].Board.drop(Piece{Kind: 1, X: 7})
	g.P[0].lock = LockDelay
	g.P[0].Lines = lines
	for y := range g.P[1].Board {
		g.P[1].Board[y] = junkRow(0)
	}
	g.Tick = tick - 1
	g.Step([2]game.Input{})
	if got := g.Result(); got != want {
		t.Errorf("%s: result %+v, want %+v", name, got, want)
	}
	if g.P[1].Pending != 0 {
		t.Errorf("%s: sent %d junk rows to the empty seat", name, g.P[1].Pending)
	}
}

func TestSoloEndings(t *testing.T) {
	short := []string{"x.........", "x........."}
	double := []string{"xxxxxxx..x", "xxxxxxx..x"}
	full := make([]string, Rows)
	for i := range full {
		full[i] = "...xxxx..."
	}
	soloEnding(t, "still playing", 100, short, 0, game.Ongoing)
	soloEnding(t, "clearing short of the goal", 100, double, SoloLines-3, game.Ongoing)
	soloEnding(t, "clearing to the goal", 100, double, SoloLines-2, game.Win(0))
	soloEnding(t, "topped out", 100, full, 0, game.Beaten)
	soloEnding(t, "limit", Limit, short, SoloLines-1, game.Beaten)
}

func TestUntimed(t *testing.T) {
	gametest.CheckUntimed(t, Info, 20, Limit)
}
