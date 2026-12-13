package partition

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"testing"

	"cybermat/game"
	"cybermat/game/gametest"
)

// boxWith is a game in which both boxes start with walls right across
// them, each written "x=N" for a column or "y=N" for a row, and with balls.
// Player 1 does nothing in any of these.
func boxWith(walls []string, balls []Ball) *Game {
	var gr Grid
	for _, w := range walls {
		n, _ := strconv.Atoi(w[2:])
		for i := range max(Cols, Rows) {
			if w[0] == 'x' && i < Rows {
				gr[i][n] = true
			}
			if w[0] == 'y' && i < Cols {
				gr[n][i] = true
			}
		}
	}
	g := New(1)
	g.start, g.open = gr, Rows*Cols-gr.count()
	g.need = int(math.Ceil(float64(g.open) * WinShare))
	for p := range g.P {
		g.P[p] = Player{Grid: gr, Balls: append([]Ball(nil), balls...), CX: Cols / 2, CY: Rows / 2, Horiz: true}
	}
	return g
}

// still is a ball sitting still in the middle of cell x, y.
func still(x, y int) Ball { return Ball{X: float64(x) + 0.5, Y: float64(y) + 0.5} }

// buildAt has player 0 start a wall at cell x, y in a box made by boxWith,
// then runs ticks more, and checks the wall's halves' states, how many
// cells player 0 has captured, and whether they're stunned, and the events
// along the way, each written kind:player.
func buildAt(t *testing.T, name string, walls []string, balls []Ball, x, y int, horiz bool, ticks int,
	states [2]int, captured int, stunned bool, events []string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := boxWith(walls, balls)
		pl := &g.P[0]
		pl.CX, pl.CY, pl.Horiz = x, y, horiz
		var got []string
		var w *Wall
		for i := range ticks + 1 {
			var in [2]game.Input
			if i == 0 {
				in[0].Pressed = game.A
			}
			g.Step(in)
			if i == 0 {
				w = pl.Wall
			}
			for _, ev := range g.Events() {
				got = append(got, fmt.Sprintf("%s:%d", ev.Kind, ev.Player))
			}
		}
		if w == nil {
			t.Fatalf("no wall was started")
		}
		if st := [2]int{w.Halves[0].State, w.Halves[1].State}; st != states {
			t.Errorf("halves %v, want %v", st, states)
		}
		if pl.Captured != captured {
			t.Errorf("captured %d, want %d", pl.Captured, captured)
		}
		if (pl.Stun > 0) != stunned {
			t.Errorf("stun %d, want stunned %v", pl.Stun, stunned)
		}
		if !slices.Equal(got, events) {
			t.Errorf("events %v, want %v", got, events)
		}
	})
}

func TestWalls(t *testing.T) {
	apart := []Ball{still(3, 3), still(3, 20)}
	none := []string{}
	// A horizontal wall at column 10 has 11 cells to the left, 14 to the
	// right: 53 and 68 ticks to build.
	buildAt(t, "both halves growing", none, apart, 10, 12, true, 40,
		[2]int{Growing, Growing}, 0, false, []string{"fire:0"})
	buildAt(t, "one half built", none, apart, 10, 12, true, 60,
		[2]int{Built, Growing}, 11, false, []string{"fire:0"})
	buildAt(t, "both built, nothing enclosed", none, apart, 10, 12, true, 70,
		[2]int{Built, Built}, Cols, false, []string{"fire:0"})
	buildAt(t, "vertical, stopped by a wall", []string{"y=20"}, []Ball{still(3, 3), still(20, 3), still(3, 23)}, 10, 5, false, 80,
		[2]int{Built, Built}, 20, false, []string{"fire:0"})
	buildAt(t, "a ball breaks the right half", none, append(apart, still(18, 12)), 10, 12, true, 70,
		[2]int{Built, Broken}, 11, true, []string{"fire:0", "hit:0"})
	buildAt(t, "a ball breaks both halves", none, []Ball{still(8, 12), still(13, 12)}, 10, 12, true, 70,
		[2]int{Broken, Broken}, 0, true, []string{"fire:0", "hit:0", "hit:0"})
	buildAt(t, "captures the side with no ball", none, []Ball{still(3, 3), still(10, 5)}, 10, 12, true, 70,
		[2]int{Built, Built}, Cols*(Rows-12), false, []string{"fire:0", "cleared:0"})
	buildAt(t, "captures a pocket off a wall", []string{"x=16"}, append(apart, still(20, 3)), 20, 12, true, 20,
		[2]int{Built, Built}, 7+7*(Rows-13), false, []string{"fire:0", "cleared:0"})
}

// startWith has player 0 press A with the crosshair at x, y in a box made
// by boxWith, stunned for stun ticks, and checks whether a wall starts.
func startWith(t *testing.T, name string, walls []string, x, y, stun int, want bool) {
	t.Helper()
	g := boxWith(walls, []Ball{still(3, 3)})
	g.P[0].CX, g.P[0].CY, g.P[0].Stun = x, y, stun
	g.Step([2]game.Input{{Pressed: game.A}})
	if got := g.P[0].Wall != nil; got != want {
		t.Errorf("%s: started %v, want %v", name, got, want)
	}
}

func TestStarting(t *testing.T) {
	startWith(t, "open cell", nil, 10, 12, 0, true)
	startWith(t, "on a wall", []string{"x=10"}, 10, 12, 0, false)
	startWith(t, "stunned", nil, 10, 12, 5, false)
	startWith(t, "stun just over", nil, 10, 12, 1, true)
}

// bounce runs ball b alone for ticks in a box made by boxWith, and checks
// where it ends up and its velocity.
func bounce(t *testing.T, name string, walls []string, b Ball, ticks int, want Ball) {
	t.Helper()
	g := boxWith(walls, []Ball{b})
	for range ticks {
		g.Step([2]game.Input{})
	}
	got := g.P[0].Balls[0]
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-6 }
	if !near(got.X, want.X) || !near(got.Y, want.Y) || got.VX != want.VX || got.VY != want.VY {
		t.Errorf("%s: ball %+v, want %+v", name, got, want)
	}
}

func TestBounces(t *testing.T) {
	s := BallSpeed
	// Moving right from 8.5, the ball's side would cross into column 10
	// on its fifth move, at 9.5 + 0.25 + BallR.
	bounce(t, "off a wall", []string{"x=10"}, Ball{X: 8.5, Y: 5.5, VX: s}, 20,
		Ball{X: 9.5 - 15*s, Y: 5.5, VX: -s})
	bounce(t, "through open space", nil, Ball{X: 8.5, Y: 5.5, VX: s}, 20,
		Ball{X: 8.5 + 20*s, Y: 5.5, VX: s})
	bounce(t, "off the top edge", nil, Ball{X: 8.5, Y: 1.5, VY: -s}, 10,
		Ball{X: 8.5, Y: 0.5 + 5*s, VY: s})
	bounce(t, "into the box's corner", nil, Ball{X: 0.5 + 2*s, Y: 0.5 + 2*s, VX: -s, VY: -s}, 4,
		Ball{X: 0.5 + s, Y: 0.5 + s, VX: s, VY: s})
	bounce(t, "into walls' corner", []string{"x=4", "y=4"}, Ball{X: 3.5 - 2*s, Y: 3.5 - 2*s, VX: s, VY: s}, 4,
		Ball{X: 3.5 - s, Y: 3.5 - s, VX: -s, VY: -s})
}

// aim holds held for ticks, tapping taps on the first, from the middle of
// an open box, and checks where the crosshair ends up and which way it
// builds.
func aim(t *testing.T, name string, held, taps game.Buttons, ticks int, want [2]int, horiz bool) {
	t.Helper()
	g := boxWith(nil, []Ball{still(3, 3)})
	for i := range ticks {
		in := game.Input{Held: held}
		if i == 0 {
			in.Pressed = taps
		}
		g.Step([2]game.Input{in})
	}
	pl := g.P[0]
	if got := [2]int{pl.CX, pl.CY}; got != want || pl.Horiz != horiz {
		t.Errorf("%s: crosshair %v horiz %v, want %v horiz %v", name, got, pl.Horiz, want, horiz)
	}
}

func TestAiming(t *testing.T) {
	mid := [2]int{Cols / 2, Rows / 2}
	aim(t, "a tap moves a cell", 0, game.Right, 1, [2]int{mid[0] + 1, mid[1]}, true)
	aim(t, "held, a cell every few ticks", game.Right, 0, 2*CursorRepeat+1, [2]int{mid[0] + 3, mid[1]}, true)
	aim(t, "diagonally", game.Left|game.Up, 0, CursorRepeat+1, [2]int{mid[0] - 2, mid[1] - 2}, true)
	aim(t, "stops at the edge", game.Down, 0, 200, [2]int{mid[0], Rows - 1}, true)
	aim(t, "turned", 0, game.B, 1, mid, false)
	aim(t, "turned while moving", game.Up, game.B, 1, [2]int{mid[0], mid[1] - 1}, false)
}

// decided gives the players captured cells, the second each got there, of
// 600 open with 450 needed, runs to tick, and checks the result.
func decided(t *testing.T, name string, captured, at [2]int, tick int, want game.Result) {
	t.Helper()
	g := boxWith(nil, []Ball{still(3, 3)})
	g.open, g.need = 600, 450
	for p := range g.P {
		g.P[p].Captured, g.P[p].At = captured[p], at[p]
	}
	g.Tick = tick - 1
	g.Step([2]game.Input{})
	if got := g.Result(); got != want {
		t.Errorf("%s: result %+v, want %+v", name, got, want)
	}
}

func TestResults(t *testing.T) {
	decided(t, "three quarters wins", [2]int{450, 300}, [2]int{90, 80}, 100, game.Win(0))
	decided(t, "just short plays on", [2]int{449, 300}, [2]int{90, 80}, 100, game.Ongoing)
	decided(t, "both there, more wins", [2]int{455, 470}, [2]int{100, 100}, 100, game.Win(1))
	decided(t, "the limit, more wins", [2]int{200, 300}, [2]int{900, 1200}, Limit, game.Win(1))
	decided(t, "the limit, level, first there wins", [2]int{300, 300}, [2]int{500, 400}, Limit, game.Win(1))
	decided(t, "the limit, level at once", [2]int{300, 300}, [2]int{400, 400}, Limit, game.Tie)
	decided(t, "before the limit, level plays on", [2]int{300, 300}, [2]int{500, 400}, Limit-1, game.Ongoing)
}

// beats plays n rounds between CPUs of the given skills and fails unless
// each seat wins at least least of them.
func beats(t *testing.T, skills [2]int, n int, least [2]int) {
	t.Helper()
	var wins [2]int
	for seed := uint64(1); seed <= uint64(n); seed++ {
		if r, _ := gametest.Play(Info, seed, skills); r.Winner >= 0 {
			wins[r.Winner]++
		}
	}
	if wins[0] < least[0] || wins[1] < least[1] {
		t.Errorf("skills %v: wins %v, want at least %v", skills, wins, least)
	}
}

func TestCPUs(t *testing.T) {
	beats(t, [2]int{game.Hard, game.Easy}, 100, [2]int{85, 0})
	beats(t, [2]int{game.Normal, game.Normal}, 100, [2]int{30, 30})
}

func TestCPURounds(t *testing.T) {
	gametest.CheckRounds(t, Info, 100, [2]int{game.Normal, game.Normal}, 0.05)
	gametest.CheckRounds(t, Info, 100, [2]int{game.Hard, game.Easy}, 0.05)
}

// clearedAt has player p build a whole horizontal wall across row y of an
// open box with balls, and checks where the capture is reported, in
// pixels.
func clearedAt(t *testing.T, name string, p int, balls []Ball, y int, wantX, wantY float64) {
	t.Helper()
	g := boxWith(nil, balls)
	g.P[p].CY = y
	var in [2]game.Input
	in[p].Pressed = game.A
	for i := 0; i < 200 && g.P[p].Captured == 0; i++ {
		g.Step(in)
		in = [2]game.Input{}
		for _, ev := range g.Events() {
			if ev.Kind == game.Cleared && (ev.Player != p || ev.X != wantX || ev.Y != wantY) {
				t.Errorf("%s: cleared:%d at %.0f, %.0f, want cleared:%d at %.0f, %.0f",
					name, ev.Player, ev.X, ev.Y, p, wantX, wantY)
			}
		}
	}
}

func TestClearedAt(t *testing.T) {
	// Rows 13 to 26 captured: their middle is 20 cells down, 12 across.
	clearedAt(t, "left box", 0, []Ball{still(3, 3)}, 12, BoxInset+12*Cell, BoxTop+20*Cell)
	clearedAt(t, "right box", 1, []Ball{still(3, 3)}, 12, W-BoxInset-12*Cell, BoxTop+20*Cell)
}

func TestSolo(t *testing.T) {
	gametest.CheckSolo(t, Info, 100, game.Normal, 0.6, 0)
}

// soloBreak has player 0, alone with hearts left, start a horizontal wall
// at row 12 of an open box with balls, waits for it to finish or break,
// and checks the hearts left, the result and the events, each written
// kind:player.
func soloBreak(t *testing.T, name string, hearts int, balls []Ball, wantHearts int, want game.Result, events []string) {
	t.Helper()
	g := boxWith(nil, balls)
	g.solo, g.hearts = true, hearts
	g.P[0].CX, g.P[0].CY = 10, 12
	var got []string
	in := [2]game.Input{{Pressed: game.A}}
	for i := 0; i == 0 || g.P[0].Wall != nil && !g.Result().Done; i++ {
		g.Step(in)
		in = [2]game.Input{}
		for _, ev := range g.Events() {
			got = append(got, fmt.Sprintf("%s:%d", ev.Kind, ev.Player))
		}
	}
	if g.hearts != wantHearts || g.Result() != want || !slices.Equal(got, events) {
		t.Errorf("%s: hearts %d, result %+v, events %v; want %d, %+v, %v",
			name, g.hearts, g.Result(), got, wantHearts, want, events)
	}
}

// soloDecided gives player 0, alone, captured cells of 600 open with 450
// needed and hearts left, runs to tick, and checks the result.
func soloDecided(t *testing.T, name string, captured, hearts, tick int, want game.Result) {
	t.Helper()
	g := boxWith(nil, []Ball{still(3, 3)})
	g.solo, g.hearts = true, hearts
	g.open, g.need = 600, 450
	g.P[0].Captured = captured
	g.P[1].Captured = 600
	g.Tick = tick - 1
	g.Step([2]game.Input{})
	if got := g.Result(); got != want {
		t.Errorf("%s: result %+v, want %+v", name, got, want)
	}
}

func TestSoloRules(t *testing.T) {
	apart := []Ball{still(3, 3), still(3, 20)}
	soloBreak(t, "a built wall keeps every heart", 3, apart, 3, game.Ongoing, []string{"fire:0"})
	soloBreak(t, "a broken half costs a heart", 3, append(apart, still(18, 12)), 2, game.Ongoing,
		[]string{"fire:0", "hit:0"})
	soloBreak(t, "both halves broken cost one", 3, []Ball{still(8, 12), still(13, 12)}, 2, game.Ongoing,
		[]string{"fire:0", "hit:0", "hit:0"})
	soloBreak(t, "the last heart lost", 1, append(apart, still(18, 12)), 0, game.Beaten,
		[]string{"fire:0", "hit:0", "destroyed:0"})

	soloDecided(t, "three quarters wins", 450, 3, 100, game.Win(0))
	soloDecided(t, "just short plays on", 449, 1, 100, game.Ongoing)
	soloDecided(t, "the limit loses", 449, 3, Limit, game.Beaten)
	soloDecided(t, "there at the limit wins", 450, 3, Limit, game.Win(0))
}

// TestSoloLeavesPlayerOneOut checks that, alone, player 1's box stays as
// it began, its balls still and its crosshair unmoved, whatever its input.
func TestSoloLeavesPlayerOneOut(t *testing.T) {
	g := Info.New(7, game.Options{Solo: true}).(*Game)
	before := g.P[1]
	for range 100 {
		g.Step([2]game.Input{{}, {Held: game.Left, Pressed: game.A}})
	}
	if g.P[1].CX != before.CX || g.P[1].Wall != nil || !slices.Equal(g.P[1].Balls, before.Balls) {
		t.Errorf("player 1 moved: %+v", g.P[1])
	}
}

func TestUntimed(t *testing.T) {
	gametest.CheckUntimed(t, Info, 20, Limit)
}
