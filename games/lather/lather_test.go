package lather

import (
	"math"
	"slices"
	"strings"
	"testing"

	"cybermat/game"
	"cybermat/game/gametest"
)

// column is the middle of an even row's column c, across the field.
func column(c int) float64 {
	x, _ := center(Spot{0, c}, 0)
	return x
}

// squeeze is rows as Board.rows writes them, without the spaces that set
// odd rows in.
func squeeze(rows []string) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = strings.ReplaceAll(r, " ", "")
	}
	return out
}

// fire gives player 0 the board rows and sends a bubble of colour up from
// the launcher's height at x, at aim degrees, then plays until it has
// settled.  It returns the game after and the events along the way.
func fire(rows []string, x, aim float64, color byte) (*Game, []game.Event) {
	g := New(1)
	pl := &g.P[0]
	pl.Board = parse(rows...)
	pl.Left = pl.Board.count()
	pl.Shot = aimed(x, aim, uint8(strings.IndexByte(colorChars, color)))
	pl.Flying = true
	var events []game.Event
	for pl.Flying && !pl.Out {
		g.Step([2]game.Input{})
		events = append(events, g.Events()...)
	}
	return g, events
}

// shoots fires a bubble as fire does, and checks player 0's board after,
// how many times the shot bounced off a wall, and how much junk it sent
// player 1.
func shoots(t *testing.T, name string, rows []string, x, aim float64, color byte, want []string, bounces, sent int) {
	t.Helper()
	g, events := fire(rows, x, aim, color)
	if got := g.P[0].Board.rows(); !slices.Equal(got, squeeze(want)) {
		t.Errorf("%s: board ends\n%s\nwant\n%s", name, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	n := 0
	for _, ev := range events {
		if ev.Kind == game.Bounce && ev.Player == 0 {
			n++
		}
	}
	if n != bounces {
		t.Errorf("%s: bounced %d times, want %d", name, n, bounces)
	}
	if got := g.P[1].Pending; got != sent {
		t.Errorf("%s: sent %d junk, want %d", name, got, sent)
	}
}

// fiveFall is a board where a bubble of orange shot up column 2 pops
// three and leaves five hanging.
var fiveFall = []string{"oo.....w", " g......", "yy......", " b......", "b......."}

func TestShots(t *testing.T) {
	shoots(t, "sticks to the ceiling", []string{"w......."}, column(5), 90, 'o',
		[]string{"w....o.."}, 0, 0)
	shoots(t, "snaps under a bubble, the nearer side", []string{"..g....w"}, column(2)-10, 90, 'o',
		[]string{"..g....w", " .o....."}, 0, 0)
	// Up at 60° from the middle, the shot meets the right wall about
	// halfway up, then comes back to the ceiling nearer column 4 than 3.
	shoots(t, "banks off a wall", []string{"w......."}, LaunchX, 60, 'o',
		[]string{"w...o..."}, 1, 0)
	// At 30° it crosses three times, leaving the right wall last.
	shoots(t, "banks to and fro", []string{"w......."}, LaunchX, 30, 'o',
		[]string{"w...o..."}, 3, 0)
	shoots(t, "two of a colour stay", []string{"o......w"}, column(1), 90, 'o',
		[]string{"oo.....w"}, 0, 0)
	shoots(t, "three of a colour pop", []string{"oo.....w"}, column(2), 90, 'o',
		[]string{".......w"}, 0, 0)
	shoots(t, "two fall, sending nothing", []string{"oo.....w", " g......", "y......."}, column(2), 90, 'o',
		[]string{".......w"}, 0, 0)
	shoots(t, "three fall, sending one", []string{"oo.....w", " g......", "yy......"}, column(2), 90, 'o',
		[]string{".......w"}, 0, 1)
	shoots(t, "five fall, sending three", fiveFall, column(2), 90, 'o',
		[]string{".......w"}, 0, 3)
	shoots(t, "what's still held stays", []string{"oo....ww", " g....b.", "yy...b.."}, column(2), 90, 'o',
		[]string{"......ww", " .....b.", ".....b.."}, 0, 1)
}

// deals checks the colour a draw of r comes to for a board of rows.
func deals(t *testing.T, name string, rows []string, r uint32, want byte) {
	t.Helper()
	b := parse(rows...)
	if got := colorChars[b.pick(r)]; got != want {
		t.Errorf("%s: dealt %q, want %q", name, got, want)
	}
}

func TestDealing(t *testing.T) {
	deals(t, "every colour on the board", []string{"oygbw..."}, 7, 'g')
	deals(t, "two colours left", []string{"y......b"}, 7, 'b')
	deals(t, "the other of the two", []string{"y......b"}, 8, 'y')
	deals(t, "one colour left", []string{"..w....."}, 12345, 'w')
	deals(t, "an empty board, from every colour", nil, 7, 'g')
}

// TestDealtAlike checks that both players start each round alike: the
// same wall, StartRows deep, and the same bubbles to fire.
func TestDealtAlike(t *testing.T) {
	for seed := range uint64(30) {
		g := New(seed)
		a, b := &g.P[0], &g.P[1]
		if a.Board != b.Board || a.Cur != b.Cur || a.Next != b.Next {
			t.Errorf("seed %d: the players start differently", seed)
		}
		if rows := a.Board.rows(); len(rows) != StartRows || strings.Contains(strings.Join(rows, ""), ".") {
			t.Errorf("seed %d: the wall is\n%s", seed, strings.Join(rows, "\n"))
		}
	}
}

// reloads fires a bubble as fire does, with the next bubble dealt from a
// draw of next, and checks the colour then loaded.
func reloads(t *testing.T, name string, rows []string, color byte, next uint32, want byte) {
	t.Helper()
	g := New(1)
	pl := &g.P[0]
	pl.Board = parse(rows...)
	pl.nextDraw = next
	pl.Shot = aimed(column(2), 90, uint8(strings.IndexByte(colorChars, color)))
	pl.Flying = true
	for pl.Flying {
		g.Step([2]game.Input{})
	}
	if got := colorChars[pl.Cur]; got != want {
		t.Errorf("%s: loaded %q, want %q", name, got, want)
	}
}

func TestReloading(t *testing.T) {
	reloads(t, "the next bubble, as it was dealt", []string{"oo.y.g.w"}, 'b', 0, 'o')
	reloads(t, "a colour gone is dealt again", []string{"oo.y.g.w"}, 'o', 0, 'y')
	reloads(t, "dealt again from what's left", []string{"oo.y.g.w"}, 'o', 2, 'w')
}

// ceilings has player 0 settle a shot with shots already fired, and
// checks how far the ceiling has come down after.
func ceilings(t *testing.T, name string, shots, want int) {
	t.Helper()
	g := New(1)
	g.P[0].Shots = shots
	g.P[0].Drop = shots / DropEvery
	g.Step([2]game.Input{{Pressed: game.A}})
	for g.P[0].Flying {
		g.Step([2]game.Input{})
	}
	if got := g.P[0].Drop; got != want {
		t.Errorf("%s: ceiling down %d rows, want %d", name, got, want)
	}
}

func TestCeiling(t *testing.T) {
	ceilings(t, "the first shot", 0, 0)
	ceilings(t, "the eighth shot brings it down", DropEvery-1, 1)
	ceilings(t, "the ninth doesn't", DropEvery, 1)
	ceilings(t, "the sixteenth does again", 2*DropEvery-1, 2)
}

// chain is a board with a line of bubbles hanging down the left wall,
// depth rows deep, in colours that don't pop.
func chain(depth int) []string {
	rows := make([]string, depth)
	for r := range rows {
		rows[r] = string("wb"[r%2]) + strings.Repeat(".", width(r)-1)
	}
	rows[0] = rows[0][:Cols-1] + "y"
	return rows
}

// overflows has player 0, the ceiling down drop rows and shots already
// fired, fire a bubble up the left wall under a chain depth rows deep, and
// checks the result.
func overflows(t *testing.T, name string, depth, drop, shots int, want game.Result) {
	t.Helper()
	g := New(1)
	pl := &g.P[0]
	pl.Board = parse(chain(depth)...)
	pl.Drop, pl.Shots = drop, shots
	pl.Shot = aimed(column(0), 90, Orange)
	pl.Flying = true
	for pl.Flying {
		g.Step([2]game.Input{})
	}
	if got := g.Result(); got != want {
		t.Errorf("%s: result %+v, want %+v", name, got, want)
	}
}

func TestLine(t *testing.T) {
	overflows(t, "the last row before the line", Rows-1, 0, 0, game.Ongoing)
	overflows(t, "past the line", Rows, 0, 0, game.Win(1))
	overflows(t, "past the line, the ceiling down", Rows-1, 1, DropEvery, game.Win(1))
	overflows(t, "pushed past by the ceiling", Rows-1, 0, DropEvery-1, game.Win(1))
}

// arrives has each player, with pending junk bubbles waiting, fire a
// bubble that pops nothing, and checks how many more bubbles they have
// after, and that they were sent alike.
func arrives(t *testing.T, name string, pending, more int) {
	t.Helper()
	g := New(1)
	rows := []string{"wwbbwwbb"}
	for p := range g.P {
		pl := &g.P[p]
		pl.Board = parse(rows...)
		pl.Left = pl.Board.count()
		pl.Pending = pending
		pl.Shot = aimed(column(1), 90, Orange)
		pl.Flying = true
	}
	for g.P[0].Flying {
		g.Step([2]game.Input{})
	}
	a, b := &g.P[0], &g.P[1]
	if got := a.Board.count() - len(rows[0]); got != more || a.Left-len(rows[0]) != more || a.Pending != 0 {
		t.Errorf("%s: %d more bubbles (%d counted), %d waiting; want %d, none", name, got, a.Left-len(rows[0]), a.Pending, more)
	}
	if a.Board != b.Board {
		t.Errorf("%s: junk landed differently:\n%s\n\n%s", name,
			strings.Join(a.Board.rows(), "\n"), strings.Join(b.Board.rows(), "\n"))
	}
}

func TestJunkArrives(t *testing.T) {
	arrives(t, "none waiting", 0, 1)
	arrives(t, "one", 1, 2)
	arrives(t, "a few", 5, 6)
}

// piles has player 0's shot send junk to player 1, with waiting already
// waiting for them, in a duel or alone, and checks how many then wait.
func piles(t *testing.T, name string, solo bool, waiting, want int) {
	t.Helper()
	g := New(1)
	g.solo = solo
	g.P[1].Pending = waiting
	pl := &g.P[0]
	pl.Board = parse(fiveFall...)
	pl.Shot = aimed(column(2), 90, Orange)
	pl.Flying = true
	for pl.Flying {
		g.Step([2]game.Input{})
	}
	if got := g.P[1].Pending; got != want {
		t.Errorf("%s: %d junk waiting, want %d", name, got, want)
	}
}

func TestJunkSent(t *testing.T) {
	piles(t, "sent", false, 0, 3)
	piles(t, "added to what's waiting", false, 2, 5)
	piles(t, "no more than MaxJunk", false, MaxJunk-1, MaxJunk)
	piles(t, "none alone", true, 0, 0)
}

// turns holds each of holds in turn, a tick each, on player 0's launcher
// from straight up, and checks where it ends up aiming.
func turns(t *testing.T, name string, holds []game.Buttons, want float64) {
	t.Helper()
	g := New(1)
	for _, b := range holds {
		g.Step([2]game.Input{{Held: b}})
	}
	if got := g.P[0].Aim; math.Abs(got-want) > 1e-9 {
		t.Errorf("%s: aiming at %.3f°, want %.3f°", name, got, want)
	}
}

func repeat(b game.Buttons, n int) []game.Buttons {
	out := make([]game.Buttons, n)
	for i := range out {
		out[i] = b
	}
	return out
}

func TestAiming(t *testing.T) {
	L, R, X := game.Left, game.Right, game.B
	turns(t, "left turns anticlockwise", repeat(L, 10), 90+10*Turn)
	turns(t, "right turns clockwise", repeat(R, 10), 90-10*Turn)
	turns(t, "X slows it to a third", repeat(L|X, 9), 90+3*Turn)
	turns(t, "both at once cancel", repeat(L|R, 10), 90)
	turns(t, "it stops at the left", repeat(L, 100), MaxAim)
	turns(t, "it stops at the right", repeat(R, 100), MinAim)
}

// fires waits ticks with player 0 pressing only on the last, if press
// is set, and checks whether their bubble is in the air.
func fires(t *testing.T, name string, ticks int, press, want bool) {
	t.Helper()
	g := New(1)
	for i := range ticks {
		var in game.Input
		if press && i == ticks-1 {
			in.Pressed = game.A
		}
		g.Step([2]game.Input{in})
	}
	if got := g.P[0].Flying; got != want {
		t.Errorf("%s: in the air %v, want %v", name, got, want)
	}
}

func TestFiring(t *testing.T) {
	fires(t, "Z fires", 1, true, true)
	fires(t, "waiting, it holds", AutoFire-1, false, false)
	fires(t, "waiting too long, it fires itself", AutoFire, false, true)
}

// ending sets how many bubbles each player has left and when they got
// there, and which are out, then plays one quiet tick at tick, and checks
// the result.
func ending(t *testing.T, name string, tick int, left, reached [2]int, out [2]bool, want game.Result) {
	t.Helper()
	g := New(1)
	for p := range g.P {
		g.P[p].Left, g.P[p].Reached, g.P[p].Out = left[p], reached[p], out[p]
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
	ending(t, "left clears", 100, [2]int{0, 2}, [2]int{50, 60}, none, game.Win(0))
	ending(t, "right clears", 100, [2]int{3, 0}, [2]int{50, 60}, none, game.Win(1))
	ending(t, "both clear at once", 100, [2]int{0, 0}, [2]int{99, 99}, none, game.Tie)
	ending(t, "left crosses the line", 100, [2]int{3, 2}, [2]int{50, 60}, [2]bool{true, false}, game.Win(1))
	ending(t, "right crosses the line", 100, [2]int{3, 2}, [2]int{50, 60}, [2]bool{false, true}, game.Win(0))
	ending(t, "both cross at once", 100, [2]int{3, 2}, [2]int{50, 60}, [2]bool{true, true}, game.Tie)
	ending(t, "clears as the other crosses", 100, [2]int{0, 2}, [2]int{50, 60}, [2]bool{false, true}, game.Win(0))
	ending(t, "limit: fewer left wins", Limit, [2]int{3, 2}, [2]int{50, 60}, none, game.Win(1))
	ending(t, "limit: level, first there wins", Limit, [2]int{2, 2}, [2]int{70, 60}, none, game.Win(1))
	ending(t, "limit: level and together", Limit, [2]int{2, 2}, [2]int{60, 60}, none, game.Tie)
}

// soloEnding sets player 0's bubbles left, and whether they're out, in a
// solo round, timed or not, plays one quiet tick at tick, and checks the
// result.
func soloEnding(t *testing.T, name string, untimed bool, tick, left int, out bool, want game.Result) {
	t.Helper()
	g := Info.New(1, game.Options{Behind: -1, Solo: true, Untimed: untimed}).(*Game)
	g.P[0].Left, g.P[0].Out = left, out
	g.Tick = tick - 1
	g.Step([2]game.Input{})
	if got := g.Result(); got != want {
		t.Errorf("%s: result %+v, want %+v", name, got, want)
	}
}

func TestSoloEndings(t *testing.T) {
	soloEnding(t, "playing on", false, 100, 5, false, game.Ongoing)
	soloEnding(t, "cleared wins", false, 100, 0, false, game.Win(0))
	soloEnding(t, "crossing the line loses", false, 100, 5, true, game.Beaten)
	soloEnding(t, "the clock runs out", false, Limit, 5, false, game.Beaten)
	soloEnding(t, "cleared as the clock runs out", false, Limit, 0, false, game.Win(0))
	soloEnding(t, "untimed, no clock", true, Limit, 5, false, game.Ongoing)
	soloEnding(t, "untimed, the line still loses", true, Limit, 5, true, game.Beaten)
}

// TestSoloSeat checks that in a solo round seat 1 is left alone: its
// buttons do nothing and its board stays whole.
func TestSoloSeat(t *testing.T) {
	g := Info.New(1, game.Options{Behind: -1, Solo: true}).(*Game)
	start := g.P[1]
	for range 600 {
		g.Step([2]game.Input{{}, {Held: game.Left, Pressed: game.A}})
	}
	if pl := g.P[1]; pl.Aim != start.Aim || pl.Flying || pl.Shots != 0 || pl.Board != start.Board {
		t.Errorf("seat 1 turned, fired or changed")
	}
}

// cpuPlays gives a CPU of skill player 0's board rows and a bubble of
// colour, lets it fire, and checks the board after.
func cpuPlays(t *testing.T, name string, skill int, rows []string, color byte, want []string) {
	t.Helper()
	g := New(1)
	pl := &g.P[0]
	pl.Board = parse(rows...)
	pl.Left = pl.Board.count()
	pl.Cur = uint8(strings.IndexByte(colorChars, color))
	cpu := Info.CPU(g, 0, skill, 1)
	for pl.Shots == 0 && !g.Result().Done {
		g.Step([2]game.Input{cpu.Think(g)})
	}
	if got := pl.Board.rows(); !slices.Equal(got, squeeze(want)) {
		t.Errorf("%s: board ends\n%s\nwant\n%s", name, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestCPU(t *testing.T) {
	cpuPlays(t, "pops a pair", game.Hard, []string{"oo.ygbwy"}, 'o', []string{"...ygbwy"})
	cpuPlays(t, "brings down the most", game.Hard, []string{"oo.ybwoo", " g......", "gg......"}, 'o',
		[]string{"...ybwoo"})
}

func TestCPURounds(t *testing.T) {
	gametest.CheckRounds(t, Info, 100, [2]int{game.Normal, game.Normal}, 0.05)
	gametest.CheckRounds(t, Info, 100, [2]int{game.Hard, game.Easy}, 0.05)
}

func TestSolo(t *testing.T) {
	gametest.CheckSolo(t, Info, 100, game.Normal, 0.6, 0)
}

func TestUntimed(t *testing.T) {
	gametest.CheckUntimed(t, Info, 20, Limit)
}
