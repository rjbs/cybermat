package gridlock

import (
	"math"
	"slices"
	"testing"

	"cybermat/game"
	"cybermat/game/gametest"
)

const never = 1 << 30

// Lengths round the lanes, and a quarter of each, to place cars by.
var (
	L0, L1, L2 = Track[0].Len, Track[1].Len, Track[2].Len
	Q2, Q3     = Track[2].Quarter(), Track[3].Quarter()
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

// cw and ccw are cars going each way round on lane l at s.
func cw(l int, s float64) Car  { return Car{Lane: l, S: s, Dir: 1} }
func ccw(l int, s float64) Car { return Car{Lane: l, S: s, Dir: -1} }

func with(c Car, f func(*Car)) Car { f(&c); return c }
func gas(g int) func(*Car)         { return func(c *Car) { c.Gas = g } }
func want(w int) func(*Car)        { return func(c *Car) { c.Want = w } }
func ghost(c *Car)                 { c.Ghost = never }

// parked is a car out of the way for good.
var parked = Car{Lane: Lanes - 1, S: 0, Dir: 1, Stall: never}

// world is a world with the cars given and every dot there.
func world(a, b Car) *World {
	return &World{Cars: [2]Car{a, b}, Dots: full()}
}

// at says where lane l's arc length s should be, and which way clockwise
// heads there.
func at(t *testing.T, name string, l int, s, wantX, wantY, wantHeading float64) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		x, y, h := Point(l, s)
		if !near(x, wantX) || !near(y, wantY) || !near(wrap(h, 2*math.Pi), wrap(wantHeading, 2*math.Pi)) {
			t.Errorf("(%.2f, %.2f) heading %.3f, want (%.2f, %.2f) heading %.3f", x, y, h, wantX, wantY, wantHeading)
		}
	})
}

func TestTrack(t *testing.T) {
	at(t, "the top junction", 0, 0, CX, CY-OuterH, 0)
	at(t, "the right junction", 0, L0/4, CX+OuterW, CY, math.Pi/2)
	at(t, "the bottom junction", 0, L0/2, CX, CY+OuterH, math.Pi)
	at(t, "the left junction", 0, 3*L0/4, CX-OuterW, CY, -math.Pi/2)
	at(t, "all the way round", 0, L0, CX, CY-OuterH, 0)
	at(t, "an inner lane's right junction", 2, Q2, CX+OuterW-2*Gap, CY, math.Pi/2)
	at(t, "along the top", 1, 100, CX+100, CY-OuterH+Gap, 0)
	at(t, "half way round a corner", 0, OuterW-Round+math.Pi/4*Round,
		CX+OuterW-Round+Round/math.Sqrt2, CY-OuterH+Round-Round/math.Sqrt2, math.Pi/4)
}

// TestContinuous checks that every lane runs smoothly all the way round,
// with no jump from one quarter to the next.
func TestContinuous(t *testing.T) {
	for l := range Lanes {
		px, py, _ := Point(l, 0)
		for s := 0.5; s <= Track[l].Len; s += 0.5 {
			x, y, _ := Point(l, s)
			if d := math.Hypot(x-px, y-py); d > 0.5+1e-6 || d < 0.49 {
				t.Fatalf("lane %d: a step of 0.5 at %.1f moves %.3f", l, s, d)
			}
			px, py = x, y
		}
	}
}

// TestMirrored checks that the board is fair: each car starts as the
// other's mirror image across the track's upright middle, and so does
// every dot.
func TestMirrored(t *testing.T) {
	x0, y0, h0 := Start(0).Pos()
	x1, y1, h1 := Start(1).Pos()
	if !near(x0+x1, 2*CX) || !near(y0, y1) || !near(math.Cos(h0), -math.Cos(h1)) || !near(math.Sin(h0), math.Sin(h1)) {
		t.Errorf("starts (%.1f, %.1f, %.2f) and (%.1f, %.1f, %.2f) aren't mirrored", x0, y0, h0, x1, y1, h1)
	}
	for l, ln := range Track {
		for i := range ln.Dots {
			ax, ay, _ := Point(l, ln.DotAt(i))
			bx, by, _ := Point(l, ln.DotAt(ln.Dots-1-i))
			if !near(ax+bx, 2*CX) || !near(ay, by) {
				t.Errorf("lane %d dot %d isn't mirrored", l, i)
			}
		}
	}
}

// steers has car c take one tick of input, and its gas and queued move
// should then be as wanted.
func steers(t *testing.T, name string, c Car, in game.Input, wantGas, wantWant int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		w := world(c, parked)
		w.Steer(0, in)
		if got := w.Cars[0]; got.Gas != wantGas || got.Want != wantWant {
			t.Errorf("gas %d want %d, want gas %d want %d", got.Gas, got.Want, wantGas, wantWant)
		}
	})
}

func press(b game.Buttons) game.Input { return game.Input{Held: b, Pressed: b} }
func hold(b game.Buttons) game.Input  { return game.Input{Held: b} }

func TestSteer(t *testing.T) {
	mid := cw(2, 100)
	steers(t, "↑ queues a move in", mid, press(game.Up), 0, 1)
	steers(t, "↓ a move out", mid, press(game.Down), 0, -1)
	steers(t, "only when pressed, not held", mid, hold(game.Up), 0, 0)
	steers(t, "the other way calls it off", with(mid, want(1)), press(game.Down), 0, 0)
	steers(t, "the same way again does nothing more", with(mid, want(1)), press(game.Up), 0, 1)
	steers(t, "nothing in from the innermost lane", cw(Lanes-1, 100), press(game.Up), 0, 0)
	steers(t, "nothing out from the outermost", cw(0, 100), press(game.Down), 0, 0)
	steers(t, "both at once is neither", mid, press(game.Up|game.Down), 0, 0)
	steers(t, "Space is the gas", mid, hold(game.A), 1, 0)
	steers(t, "Shift the brake", mid, hold(game.B), -1, 0)
	steers(t, "both cancel out", mid, hold(game.A|game.B), 0, 0)
	steers(t, "letting go cruises", with(mid, gas(1)), game.Input{}, 0, 0)
}

// drives runs car c alone, with every dot gone, for ticks.  It should
// then be on wantLane at wantS, with wantWant queued.
func drives(t *testing.T, name string, c Car, ticks, wantLane int, wantS float64, wantWant int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		w := world(c, parked)
		w.Dots = Dots{}
		for range ticks {
			w.Step()
		}
		if got := w.Cars[0]; got.Lane != wantLane || !near(got.S, wantS) || got.Want != wantWant {
			t.Errorf("lane %d at %.3f want %d, want lane %d at %.3f want %d", got.Lane, got.S, got.Want, wantLane, wantS, wantWant)
		}
	})
}

func TestDrive(t *testing.T) {
	drives(t, "cruising", cw(0, 100), 10, 0, 100+10*Cruise, 0)
	drives(t, "on the gas", with(cw(0, 100), gas(1)), 10, 0, 100+10*Fast, 0)
	drives(t, "braking", with(cw(0, 100), gas(-1)), 10, 0, 100+10*Slow, 0)
	drives(t, "counterclockwise", ccw(0, 100), 10, 0, 100-10*Cruise, 0)
	drives(t, "round past the start", cw(0, L0-10), 10, 0, 10*Cruise-10, 0)
	drives(t, "a move waits for a junction", with(cw(1, 100), want(1)), 10, 1, 100+10*Cruise, 1)
	drives(t, "and is made there", with(cw(0, L0-10), want(1)), 10, 1, 10*Cruise-10, 0)
	drives(t, "outward", with(cw(1, L1-10), want(-1)), 10, 0, 10*Cruise-10, 0)
	drives(t, "at a side junction", with(cw(2, Q2-5), want(1)), 10, 3, Q3+10*Cruise-5, 0)
	drives(t, "going the other way", with(ccw(1, 10), want(-1)), 10, 0, L0-(10*Cruise-10), 0)
	drives(t, "one lane at a time", with(cw(2, Q2-5), want(1)), 10+int(Q3/Cruise), 3, Q3+(10+float64(int(Q3/Cruise)))*Cruise-5, 0)
	drives(t, "stalled, it stays put", with(cw(0, 100), func(c *Car) { c.Stall = 20 }), 10, 0, 100, 0)
}

// collects runs car c alone for ticks over a full track, and it should
// then have taken want dots.
func collects(t *testing.T, name string, c Car, ticks, want int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		w := world(c, parked)
		for range ticks {
			w.Step()
		}
		if w.Count[0] != want || w.Dots.Left() != N-want {
			t.Errorf("took %d with %d left, want %d with %d left", w.Count[0], w.Dots.Left(), want, N-want)
		}
	})
}

func TestCollect(t *testing.T) {
	spacing := L0 / float64(Track[0].Dots)
	collects(t, "the dots it drives over", cw(0, 0), 60, int(60*Cruise/spacing+0.5))
	collects(t, "more on the gas", with(cw(0, 0), gas(1)), 60, int(60*Fast/spacing+0.5))
	collects(t, "the other way", ccw(0, 0), 60, int(60*Cruise/spacing+0.5))
	collects(t, "as a ghost too", with(cw(0, 0), ghost), 60, int(60*Cruise/spacing+0.5))
	collects(t, "and only once round", cw(Lanes-1, 0), int(2*Track[Lanes-1].Len/Cruise), Track[Lanes-1].Dots)
	collects(t, "none while stalled", with(cw(0, 0), func(c *Car) { c.Stall = 60 }), 60, 0)
}

// TestShared checks that a dot both cars reach in the same tick counts
// for both.
func TestShared(t *testing.T) {
	d := Track[0].DotAt(3)
	w := world(with(cw(0, d-1), ghost), with(ccw(0, d+1), ghost))
	w.Step()
	if w.Count != [2]int{1, 1} || w.Dots.Has(3) {
		t.Errorf("counts %v, dot there %v; want [1 1], gone", w.Count, w.Dots.Has(3))
	}
}

// meets runs cars a and b for ticks, and they should crash wantCrashes
// times, the first leaving them stalled for wantStall.
func meets(t *testing.T, name string, a, b Car, ticks, wantCrashes int, wantStall [2]int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		w := world(a, b)
		crashes, stall := 0, [2]int{}
		for range ticks {
			if w.Step().crash {
				if crashes == 0 {
					stall = [2]int{w.Cars[0].Stall, w.Cars[1].Stall}
				}
				crashes++
			}
		}
		if crashes != wantCrashes || stall != wantStall {
			t.Errorf("%d crashes stalling %v, want %d stalling %v", crashes, stall, wantCrashes, wantStall)
		}
	})
}

func TestCrash(t *testing.T) {
	none := [2]int{}
	even := [2]int{StallTicks, StallTicks}
	meets(t, "head on", cw(0, 100), ccw(0, 200), 40, 1, even)
	meets(t, "once, and not again as ghosts", cw(0, 100), ccw(0, 200), 400, 1, even)
	meets(t, "the gas stalls longer", with(cw(0, 100), gas(1)), ccw(0, 200), 40, 1, [2]int{StallFast, StallTicks})
	meets(t, "the brake less", cw(0, 100), with(ccw(0, 200), gas(-1)), 40, 1, [2]int{StallTicks, StallSlow})
	meets(t, "a lane apart, they pass", cw(0, 100), ccw(1, 200*L1/L0), 60, 0, none)
	meets(t, "a ghost passes through", with(cw(0, 100), ghost), ccw(0, 200), 60, 0, none)
	meets(t, "crossing into the other's lane", with(cw(0, L0-6), want(1)), ccw(1, 40), 30, 1, even)
	meets(t, "crossing behind it", with(cw(0, L0-6), want(1)), ccw(1, L1-40), 30, 0, none)
}

// decides plays the last tick of a round with the counts given, each
// reached at the tick given, and left dots still there, and it should
// end as wanted.
func decides(t *testing.T, name string, count, since [2]int, left int, tick int, want game.Result) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		g.Cars = [2]Car{parked, parked}
		g.Count, g.Since, g.Tick = count, since, tick-1
		g.Dots = Dots{}
		for i := range left {
			g.Dots.Put(i)
		}
		g.Step([2]game.Input{})
		if got := g.Result(); got != want {
			t.Errorf("result %+v, want %+v", got, want)
		}
	})
}

func TestResult(t *testing.T) {
	decides(t, "more dots wins at the bell", [2]int{40, 41}, [2]int{9, 9}, 50, Duration, game.Win(1))
	decides(t, "level, the first to the count", [2]int{40, 40}, [2]int{30, 20}, 50, Duration, game.Win(1))
	decides(t, "whichever it was", [2]int{40, 40}, [2]int{20, 30}, 50, Duration, game.Win(0))
	decides(t, "level at the same moment is a tie", [2]int{40, 40}, [2]int{20, 20}, 50, Duration, game.Tie)
	decides(t, "not before the bell", [2]int{40, 41}, [2]int{9, 9}, 50, Duration-1, game.Ongoing)
	decides(t, "unless the dots are gone", [2]int{94, 93}, [2]int{9, 9}, 0, 600, game.Win(0))
}

// reports runs a game with cars a and b for ticks, and it should report
// the events of the kinds given, in order, leaving out notes.
func reports(t *testing.T, name string, a, b Car, ticks int, want []string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		g.Cars = [2]Car{a, b}
		var in [2]game.Input
		in[0].Held, in[1].Held = gasButton(a.Gas), gasButton(b.Gas)
		var got []string
		for range ticks {
			g.Step(in)
			for _, ev := range g.Events() {
				if ev.Kind != game.Note {
					got = append(got, ev.Kind)
				}
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("events %v, want %v", got, want)
		}
	})
}

func gasButton(g int) game.Buttons {
	return map[int]game.Buttons{1: game.A, -1: game.B}[g]
}

func TestEvents(t *testing.T) {
	reports(t, "a lane change bounces", with(cw(0, L0-6), want(1)), parked, 10, []string{game.Bounce})
	reports(t, "a crash is destruction", cw(0, 100), ccw(0, 200), 40, []string{game.Destroyed})
	reports(t, "dots only sound notes", cw(0, 100), parked, 60, nil)
}

// picks asks a CPU of skill sk, seated as player 0 in car me against
// them, with dots on only the lanes listed, what it will do, and it
// should queue wantWant with its gas at wantGas.
func picks(t *testing.T, name string, sk int, me, them Car, lanes []int, wantWant, wantGas int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		g.Cars = [2]Car{me, them}
		g.Dots = Dots{}
		for _, l := range lanes {
			for i := range Track[l].Dots {
				g.Dots.Put(Track[l].First + i)
			}
		}
		cpu := newCPU(0, sk, 1)
		cpu.skill.miss = 0
		pl := cpu.choose(&g.World)
		if pl.want[0] != wantWant || pl.gas != wantGas {
			t.Errorf("want %d gas %d, want want %d gas %d", pl.want[0], pl.gas, wantWant, wantGas)
		}
	})
}

func TestCPU(t *testing.T) {
	far := ccw(Lanes-1, Track[Lanes-1].Len/2)
	soon := cw(0, L0-30)
	picks(t, "goes in for dots", game.Normal, soon, far, []int{1}, 1, 1)
	picks(t, "or out", game.Normal, cw(2, L2-30), far, []int{1}, -1, 1)
	picks(t, "keeps to a lane with dots", game.Normal, soon, far, []int{0}, 0, 1)
	picks(t, "an easy one too", game.Easy, soon, far, []int{1}, 1, 1)
	picks(t, "swerves from a head-on crash", game.Normal, soon, ccw(0, 90), []int{0, 1}, 1, 1)
	picks(t, "brakes for one it can't swerve", game.Hard, cw(0, 200), ccw(0, 300), []int{0}, 0, -1)
	picks(t, "brakes to let the other by before crossing", game.Hard, with(cw(2, L2-30), want(-1)), ccw(1, 50), []int{1}, -1, -1)
}

func TestRounds(t *testing.T) {
	gametest.CheckRounds(t, Info, 100, [2]int{game.Normal, game.Normal}, 0.05)
	gametest.CheckRounds(t, Info, 100, [2]int{game.Hard, game.Easy}, 0.05)
}
