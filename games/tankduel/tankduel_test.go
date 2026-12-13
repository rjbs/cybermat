package tankduel

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"cybermat/game"
	"cybermat/game/gametest"
)

var fire = [2]game.Input{{Held: game.A, Pressed: game.A}, {}}

// afterShot places the tanks at a and b, has player 0 fire, and runs for
// ticks with nobody touching the controls.  The score should then be want.
func afterShot(t *testing.T, name string, a, b Tank, ticks int, want [2]int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		g.Tanks = [2]Tank{a, b}
		g.Step(fire)
		for range ticks {
			g.Step([2]game.Input{})
		}
		if g.Score != want {
			t.Errorf("score %v, want %v", g.Score, want)
		}
	})
}

func TestHits(t *testing.T) {
	at := func(x, y float64, h int) Tank { return Tank{X: x, Y: y, Heading: h} }
	afterShot(t, "straight shot", at(100, 60, 0), at(600, 60, 8), 120, [2]int{1, 0})
	afterShot(t, "blocked by the center block", at(400, 290, 0), at(600, 290, 8), 120, [2]int{0, 0})
	afterShot(t, "out of range", at(40, 60, 0), at(920, 60, 8), 120, [2]int{0, 0})
	afterShot(t, "aimed away", at(100, 60, 8), at(700, 60, 8), 120, [2]int{0, 0})
	afterShot(t, "off the wall behind", at(200, 60, 8), at(400, 60, 8), 120, [2]int{1, 0})
	afterShot(t, "back off the far wall", at(800, 520, 0), at(700, 520, 8), 120, [2]int{1, 0})
}

// eventsAfterShot places the tanks at a and b with the score at score,
// has player 0 fire, and runs for ticks with nobody touching the controls,
// checking the events reported along the way, each written as kind:player.
func eventsAfterShot(t *testing.T, name string, a, b Tank, score [2]int, ticks int, want []string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		g.Tanks, g.Score = [2]Tank{a, b}, score
		var got []string
		for i := range ticks + 1 {
			if i == 0 {
				g.Step(fire)
			} else {
				g.Step([2]game.Input{})
			}
			for _, ev := range g.Events() {
				got = append(got, fmt.Sprintf("%s:%d", ev.Kind, ev.Player))
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("events %v, want %v", got, want)
		}
	})
}

func TestEvents(t *testing.T) {
	at := func(x, y float64, h int) Tank { return Tank{X: x, Y: y, Heading: h} }
	level, ahead := [2]int{0, 0}, [2]int{2, 0}
	eventsAfterShot(t, "straight shot", at(100, 60, 0), at(600, 60, 8), level, 120, []string{"fire:0", "hit:1"})
	eventsAfterShot(t, "off the wall behind", at(200, 60, 8), at(400, 60, 8), level, 120, []string{"fire:0", "bounce:0", "hit:1"})
	eventsAfterShot(t, "out of range", at(40, 60, 0), at(920, 60, 8), level, 120, []string{"fire:0"})
	eventsAfterShot(t, "the winning hit", at(100, 60, 0), at(600, 60, 8), ahead, 120, []string{"fire:0", "destroyed:1"})
	eventsAfterShot(t, "up and down the arena", at(100, 60, 12), at(900, 520, 8), level, 120, []string{"fire:0", "bounce:0", "bounce:0"})
}

// afterDriving places the tanks at a and b, holds the given buttons for
// ticks, and checks where tank 0 ends up, give or take one tick's drive.
func afterDriving(t *testing.T, name string, a, b Tank, held [2]game.Buttons, ticks int, x, y float64, heading int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		g.Tanks = [2]Tank{a, b}
		for range ticks {
			g.Step([2]game.Input{{Held: held[0]}, {Held: held[1]}})
		}
		tk := g.Tanks[0]
		if math.Abs(tk.X-x) > DriveSpeed || math.Abs(tk.Y-y) > DriveSpeed || tk.Heading != heading {
			t.Errorf("tank at (%.1f, %.1f) heading %d, want (%.1f, %.1f) heading %d",
				tk.X, tk.Y, tk.Heading, x, y, heading)
		}
	})
}

func TestDriving(t *testing.T) {
	at := func(x, y float64, h int) Tank { return Tank{X: x, Y: y, Heading: h} }
	far := at(900, 520, 8)
	afterDriving(t, "forward", at(100, 60, 0), far, [2]game.Buttons{game.Up}, 10, 124, 60, 0)
	afterDriving(t, "back up", at(100, 60, 0), far, [2]game.Buttons{game.Down}, 10, 90, 60, 0)
	afterDriving(t, "turn right", at(100, 60, 0), far, [2]game.Buttons{game.Right}, 2*TurnDelay+1, 100, 60, 3)
	afterDriving(t, "turn left wraps", at(100, 60, 0), far, [2]game.Buttons{game.Left}, 1, 100, 60, 15)
	afterDriving(t, "stops at the wall", at(100, 60, 12), far, [2]game.Buttons{game.Up}, 60, 100, Wall+TankR, 12)
	afterDriving(t, "stops at a block", at(100, 165, 0), far, [2]game.Buttons{game.Up}, 60, 180-TankR, 165, 0)
	afterDriving(t, "stops at the other tank", at(100, 60, 0), at(200, 60, 8), [2]game.Buttons{game.Up}, 60, 200-2*TankR, 60, 0)
	afterDriving(t, "head on, both stop", at(100, 60, 0), at(200, 60, 8), [2]game.Buttons{game.Up, game.Up}, 60, 150-TankR, 60, 0)
}

// afterHit has player 0 shoot player 1 point blank and then pushes buttons
// for player 1 for ticks.  Player 1 should end up still spinning or not,
// and pushed back at least shove units.
func afterHit(t *testing.T, name string, ticks int, spinning bool, shove float64) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		g.Tanks = [2]Tank{{X: 300, Y: 60}, {X: 360, Y: 60, Heading: 8}}
		g.Step(fire)
		for range ticks {
			g.Step([2]game.Input{{}, {Held: game.Up | game.A, Pressed: game.A}})
		}
		tk := g.Tanks[1]
		if (tk.Spin > 0) != spinning || tk.X-360 < shove {
			t.Errorf("spin %d at x %.1f; want spinning %v, shoved %.0f", tk.Spin, tk.X, spinning, shove)
		}
		if spinning && g.Shells[1] != nil {
			t.Errorf("fired while spinning")
		}
	})
}

func TestSpinOut(t *testing.T) {
	afterHit(t, "spinning, no control", SpinTicks/2, true, 20)
	afterHit(t, "back in control", SpinTicks+SpinEvery*SpinExtra+10, false, 20)
}

// afterScore sets the score and clock and steps once.  The result should
// then be want.
func afterScore(t *testing.T, name string, score [2]int, tick int, want game.Result) {
	t.Helper()
	g := New(1)
	g.Score, g.Tick = score, tick
	g.Step([2]game.Input{})
	if g.Result() != want {
		t.Errorf("%s: result %+v, want %+v", name, g.Result(), want)
	}
}

func TestResult(t *testing.T) {
	afterScore(t, "three hits", [2]int{1, 3}, 0, game.Win(1))
	afterScore(t, "early lead", [2]int{2, 1}, 0, game.Ongoing)
	afterScore(t, "lead after 30s", [2]int{2, 1}, LeadWins, game.Win(0))
	afterScore(t, "level after 30s", [2]int{1, 1}, LeadWins, game.Ongoing)
	afterScore(t, "level at the limit", [2]int{1, 1}, Limit, game.Tie)
}

func TestCPURounds(t *testing.T) {
	gametest.CheckRounds(t, Info, 100, [2]int{game.Normal, game.Normal}, 0.25)
	gametest.CheckRounds(t, Info, 100, [2]int{game.Hard, game.Easy}, 0.25)
}

// afterTrade faces two tanks off along a clear row and has player 1 fire,
// then player 0 lag ticks later (or earlier, if lag is negative).  The
// score once both shells are done should be want.
func afterTrade(t *testing.T, name string, lag int, want [2]int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		g.Tanks = [2]Tank{{X: 100, Y: 60}, {X: 600, Y: 60, Heading: 8}}
		for i := range 200 {
			var in [2]game.Input
			if i == 20+lag {
				in[0] = fire[0]
			}
			if i == 20 {
				in[1] = fire[0]
			}
			g.Step(in)
		}
		if g.Score != want {
			t.Errorf("score %v, want %v", g.Score, want)
		}
	})
}

func TestTrades(t *testing.T) {
	afterTrade(t, "same tick, both hit", 0, [2]int{1, 1})
	afterTrade(t, "player 1 first", 10, [2]int{0, 1})
	afterTrade(t, "player 0 first", -10, [2]int{1, 0})
}

// spinsOver hits player 1 point blank in rounds with each of n seeds and
// gathers how long each spin-out lasts.  They should all lie between lo
// and hi, and not all be the same.
func spinsOver(t *testing.T, n, lo, hi int) {
	t.Helper()
	seen := map[int]bool{}
	for seed := range uint64(n) {
		g := New(seed)
		g.Tanks = [2]Tank{{X: 300, Y: 60}, {X: 360, Y: 60, Heading: 8}}
		g.Step(fire)
		for range 30 {
			if g.Tanks[1].Spin > 0 {
				break
			}
			g.Step([2]game.Input{})
		}
		spin := g.Tanks[1].Spin
		if spin < lo || spin > hi {
			t.Errorf("seed %d: spin %d, want %d to %d", seed, spin, lo, hi)
		}
		seen[spin] = true
	}
	if len(seen) < 2 {
		t.Errorf("every spin-out lasted the same")
	}
}

func TestSpinLengths(t *testing.T) {
	spinsOver(t, 40, SpinTicks, SpinTicks+SpinEvery*SpinExtra)
}
