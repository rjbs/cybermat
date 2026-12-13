package ricochet

import (
	"math"
	"testing"

	"cybermat/game"
	"cybermat/game/gametest"
)

// bare is a round from seed 1 with player 0's wall emptied but for the
// given bricks, each {column, row, kind}, and one more in the top left
// corner so that it isn't cleared, and its ball in flight at (x, y) going
// (vx, vy), rather than resting.
func bare(bricks [][3]int, x, y, vx, vy float64) *Game {
	g := New(1)
	pl := &g.P[0]
	pl.Wall = Wall{}
	pl.Wall[0][0] = One
	for _, b := range bricks {
		pl.Wall[b[1]][b[0]] = uint8(b[2])
	}
	pl.Left = pl.Wall.left()
	pl.Resting = false
	pl.Balls = []Ball{{X: x, Y: y, VX: vx, VY: vy}}
	return g
}

// slides holds each of holds in turn, a tick each, on player 0's paddle
// from the middle, and checks where it ends up.
func slides(t *testing.T, name string, holds []game.Buttons, want float64) {
	t.Helper()
	g := New(1)
	for _, b := range holds {
		g.Step([2]game.Input{{Held: b}})
	}
	if got := g.P[0].PadX; math.Abs(got-want) > 1e-9 {
		t.Errorf("%s: paddle at %.3f, want %.3f", name, got, want)
	}
}

func repeat(b game.Buttons, n int) []game.Buttons {
	out := make([]game.Buttons, n)
	for i := range out {
		out[i] = b
	}
	return out
}

func TestPaddle(t *testing.T) {
	L, R := game.Left, game.Right
	mid := Half / 2
	slides(t, "a tap moves it slowly", []game.Buttons{R}, mid+PadMin)
	slides(t, "held, it speeds up", repeat(R, 3), mid+3*PadMin+3*(PadMax-PadMin)/PadRamp)
	slides(t, "held long, it stops at the wall", repeat(R, 100), FieldR-PadW/2)
	slides(t, "turning back starts slow again", append(repeat(L, 10), R), mid-PadMin*10-45*(PadMax-PadMin)/PadRamp+PadMin)
	slides(t, "let go, it starts slow again", append(repeat(L, 10), 0, L), mid-PadMin*11-45*(PadMax-PadMin)/PadRamp)
}

// rebound drops a ball straight down onto player 0's paddle, off from its
// centre, and checks the angle it leaves at, in degrees right of straight
// up.
func rebound(t *testing.T, name string, off, want float64) {
	t.Helper()
	g := bare(nil, Half/2+off, PadY-30, 0, BallStart)
	for range 20 {
		g.Step([2]game.Input{})
		if b := g.P[0].Balls; len(b) > 0 && b[0].VY < 0 {
			got := math.Atan2(b[0].VX, -b[0].VY) * 180 / math.Pi
			if math.Abs(got-want) > 0.01 {
				t.Errorf("%s: leaves at %.2f°, want %.2f°", name, got, want)
			}
			return
		}
	}
	t.Errorf("%s: never came back up", name)
}

func TestRebounds(t *testing.T) {
	reach := PadW/2 + BallR
	rebound(t, "dead centre goes nearly straight up", 0, 7)
	rebound(t, "halfway right goes half the most right", reach/2, 31)
	rebound(t, "halfway left goes left", -reach/2, -31)
	rebound(t, "the very edge goes the most", reach, 62)
	rebound(t, "near the centre is kept off straight up", -2, -7)
}

// strikes sends a ball straight up into a brick of kind at the bottom of
// player 0's wall, lets it bounce back, and checks what's left of the
// brick, written with cellChars, and the bricks left to break.
func strikes(t *testing.T, name string, kind int, want byte, left int) {
	t.Helper()
	x, y := brickCenter(6, Rows-1)
	g := bare([][3]int{{6, Rows - 1, kind}}, x+3, y+60, 0, -BallStart)
	for range 30 {
		g.Step([2]game.Input{})
		if b := g.P[0].Balls; len(b) > 0 && b[0].VY > 0 {
			break
		}
	}
	pl := &g.P[0]
	if got := cellChars[pl.Wall[Rows-1][6]]; got != want || pl.Left != left {
		t.Errorf("%s: brick %q with %d left, want %q with %d", name, got, pl.Left, want, left)
	}
	if b := pl.Balls; len(b) == 0 || b[0].VY <= 0 {
		t.Errorf("%s: ball didn't bounce back", name)
	}
}

func TestBricks(t *testing.T) {
	strikes(t, "a brick breaks", One, '.', 1)
	strikes(t, "a two-hit brick cracks", Two, 'x', 2)
	strikes(t, "a cracked brick breaks", Cracked, '.', 1)
	strikes(t, "junk breaks", Junk, '.', 1)
	strikes(t, "a solid brick stands", Solid, '#', 1)
}

// catches drops a capsule of kind onto player 0's paddle while their ball
// is in flight, or resting if resting is set, and checks the paddle's
// width, the balls in play, and whether they have the laser.
func catches(t *testing.T, name string, kind int, resting bool, width float64, balls int, laser bool) {
	t.Helper()
	g := bare(nil, 100, 300, 2, -5)
	pl := &g.P[0]
	if resting {
		pl.Balls, pl.Resting = nil, true
	}
	pl.Capsules = []Capsule{{X: pl.PadX + 20, Y: PadY - CapH/2 - 1, Kind: kind}}
	g.Step([2]game.Input{})
	if pl.Width() != width || len(pl.Balls) != balls || (pl.LaserFor > 0) != laser || len(pl.Capsules) != 0 {
		t.Errorf("%s: width %g, %d balls, laser %v, %d capsules; want %g, %d, %v, none",
			name, pl.Width(), len(pl.Balls), pl.LaserFor > 0, len(pl.Capsules), width, balls, laser)
	}
}

func TestCapsules(t *testing.T) {
	catches(t, "wide", Wide, false, WideW, 1, false)
	catches(t, "multi-ball splits in three", Multi, false, PadW, 3, false)
	catches(t, "multi-ball launches a resting ball", Multi, true, PadW, 3, false)
	catches(t, "laser", Laser, false, PadW, 1, true)
}

// shoots gives player 0 the laser, or not, with a brick of kind above
// the paddle's left end, taps Z and waits, and checks what's left of the
// brick.
func shoots(t *testing.T, name string, laser bool, kind int, want byte) {
	t.Helper()
	x, _ := brickCenter(6, 4)
	g := bare([][3]int{{6, 4, kind}}, FieldR-20, 300, 0, -BallStart)
	pl := &g.P[0]
	pl.PadX = x + PadW/2 - 4
	if laser {
		pl.LaserFor = LaserTicks
	}
	g.Step([2]game.Input{{Pressed: game.A}})
	for range 40 {
		g.Step([2]game.Input{})
	}
	if got := cellChars[pl.Wall[4][6]]; got != want {
		t.Errorf("%s: brick %q, want %q", name, got, want)
	}
}

func TestLaser(t *testing.T) {
	shoots(t, "breaks a brick", true, One, '.')
	shoots(t, "cracks a two-hit brick", true, Two, 'x')
	shoots(t, "stops at a solid one", true, Solid, '#')
	shoots(t, "without it, Z does nothing", false, One, 'o')
}

// sends has player 0 break a brick having broken before bricks already,
// and checks how many junk bricks player 1's wall then holds, and how many
// more bricks they have to break.
func sends(t *testing.T, name string, solo bool, before, junk int) {
	t.Helper()
	x, y := brickCenter(6, Rows-1)
	g := bare([][3]int{{6, Rows - 1, One}}, x, y+40, 0, -BallStart)
	g.solo = solo
	g.P[0].Broken = before
	was := g.P[1].Left
	for range 20 {
		g.Step([2]game.Input{})
	}
	got := 0
	for _, row := range g.P[1].Wall {
		for _, c := range row {
			if c == Junk {
				got++
			}
		}
	}
	if got != junk || g.P[1].Left-was != junk {
		t.Errorf("%s: %d junk bricks, %d more to break; want %d", name, got, g.P[1].Left-was, junk)
	}
}

func TestJunk(t *testing.T) {
	sends(t, "the brick that makes JunkEvery sends one", false, JunkEvery-1, 1)
	sends(t, "the one before doesn't", false, JunkEvery-2, 0)
	sends(t, "nor the one after", false, JunkEvery, 0)
	sends(t, "none is sent in a solo round", true, JunkEvery-1, 0)
}

// TestDrops checks that both players are dealt the same capsules: the
// same brick broken on each side lets fall the same one.
func TestDrops(t *testing.T) {
	for seed := uint64(1); seed <= 20; seed++ {
		g := New(seed)
		for i := range 40 {
			cx, cy := i%Cols, i/Cols
			for p := range g.P {
				g.P[p].Wall[cy][cx] = One
				g.hit(p, cx, cy)
			}
		}
		a, b := g.P[0].Capsules, g.P[1].Capsules
		if len(a) != len(b) {
			t.Fatalf("seed %d: %d capsules and %d", seed, len(a), len(b))
		}
		for i := range a {
			if a[i] != b[i] {
				t.Errorf("seed %d: capsule %d is %+v and %+v", seed, i, a[i], b[i])
			}
		}
	}
}

// loses sends player 0's last ball past the paddle, with lives balls left
// in a solo round or none in a duel, and checks the balls left after, the
// result, and whether a ball is back on the paddle LostDelay ticks later.
func loses(t *testing.T, name string, solo bool, lives, wantLives int, want game.Result, back bool) {
	t.Helper()
	g := bare(nil, FieldR-20, PadY+10, 0, BallStart)
	g.solo = solo
	pl := &g.P[0]
	pl.Lives = lives
	pl.LaserFor = LaserTicks
	destroyed := false
	for range 10 {
		g.Step([2]game.Input{})
		for _, ev := range g.Events() {
			destroyed = destroyed || ev.Kind == game.Destroyed
		}
	}
	if !destroyed || pl.Lives != wantLives || g.Result() != want || pl.LaserFor != 0 {
		t.Errorf("%s: destroyed %v, %d lives, %+v, laser %d; want destroyed, %d lives, %+v, laser gone",
			name, destroyed, pl.Lives, g.Result(), pl.LaserFor, wantLives, want)
	}
	for range LostDelay {
		g.Step([2]game.Input{})
	}
	if pl.Resting != back {
		t.Errorf("%s: ball back on the paddle %v, want %v", name, pl.Resting, back)
	}
}

func TestLosingBalls(t *testing.T) {
	loses(t, "a duel goes on", false, 0, 0, game.Ongoing, true)
	loses(t, "alone, a ball left goes on", true, 2, 1, game.Ongoing, true)
	loses(t, "alone, the last ball is beaten", true, 1, 0, game.Beaten, false)
}

// ending sets each player's bricks left and when they got there, then
// plays one quiet tick at tick, and checks the result.
func ending(t *testing.T, name string, tick int, left, reached [2]int, want game.Result) {
	t.Helper()
	g := New(1)
	for p := range g.P {
		g.P[p].Left, g.P[p].Reached = left[p], reached[p]
	}
	g.Tick = tick - 1
	g.Step([2]game.Input{})
	if got := g.Result(); got != want {
		t.Errorf("%s: result %+v, want %+v", name, got, want)
	}
}

func TestEndings(t *testing.T) {
	ending(t, "playing on", 100, [2]int{3, 2}, [2]int{50, 60}, game.Ongoing)
	ending(t, "left clears", 100, [2]int{0, 2}, [2]int{50, 60}, game.Win(0))
	ending(t, "right clears", 100, [2]int{3, 0}, [2]int{50, 60}, game.Win(1))
	ending(t, "both clear at once", 100, [2]int{0, 0}, [2]int{99, 99}, game.Tie)
	ending(t, "limit: fewer left wins", Limit, [2]int{3, 2}, [2]int{50, 60}, game.Win(1))
	ending(t, "limit: level, first there wins", Limit, [2]int{2, 2}, [2]int{70, 60}, game.Win(1))
	ending(t, "limit: level and together", Limit, [2]int{2, 2}, [2]int{60, 60}, game.Tie)
}

// soloEnding sets player 0's bricks left in a solo round, timed or not,
// plays one quiet tick at tick, and checks the result.
func soloEnding(t *testing.T, name string, untimed bool, tick, left int, want game.Result) {
	t.Helper()
	g := Info.New(1, game.Options{Behind: -1, Solo: true, Untimed: untimed}).(*Game)
	g.P[0].Left = left
	g.Tick = tick - 1
	g.Step([2]game.Input{})
	if got := g.Result(); got != want {
		t.Errorf("%s: result %+v, want %+v", name, got, want)
	}
}

func TestSoloEndings(t *testing.T) {
	soloEnding(t, "playing on", false, 100, 5, game.Ongoing)
	soloEnding(t, "cleared wins", false, 100, 0, game.Win(0))
	soloEnding(t, "the clock runs out", false, Limit, 5, game.Beaten)
	soloEnding(t, "cleared as the clock runs out", false, Limit, 0, game.Win(0))
	soloEnding(t, "untimed, no clock", true, Limit, 5, game.Ongoing)
}

// TestSoloSeat checks that in a solo round seat 1 is left alone: its
// buttons do nothing and its wall stays whole.
func TestSoloSeat(t *testing.T) {
	g := Info.New(1, game.Options{Behind: -1, Solo: true}).(*Game)
	start := g.P[1]
	for range 600 {
		g.Step([2]game.Input{{}, {Held: game.Right, Pressed: game.A}})
	}
	if pl := g.P[1]; pl.PadX != start.PadX || !pl.Resting || pl.Wall != start.Wall {
		t.Errorf("seat 1 moved, launched or changed")
	}
}

func TestLayouts(t *testing.T) {
	for i, l := range layouts {
		if len(l) != Rows {
			t.Errorf("layout %d: %d rows, want %d", i, len(l), Rows)
		}
		for _, row := range l {
			if len(row) != Cols {
				t.Errorf("layout %d: row %q isn't %d wide", i, row, Cols)
			}
		}
		w := parseWall(l)
		if n := w.left(); n < 40 || n > 60 {
			t.Errorf("layout %d: %d bricks, want 40 to 60", i, n)
		}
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
	gametest.CheckUntimed(t, Info, 20, Limit)
}
