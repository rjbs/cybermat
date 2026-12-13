package bastion

import (
	"math"
	"testing"

	"cybermat/game"
	"cybermat/game/gametest"
)

// quiet is a game with no attack coming, for setting up a scene by hand.
// A missile due long after the limit keeps the round from ending as soon
// as it starts.
func quiet() *Game {
	g := New(1)
	for p := range g.P {
		g.P[p].Due = []launch{{At: 10 * Limit}}
	}
	return g
}

// aimFor holds buttons for ticks from the middle of player 0's half and
// checks how far the crosshair went.
func aimFor(t *testing.T, name string, held game.Buttons, ticks int, wantDX, wantDY float64) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := quiet()
		x0, y0 := g.P[0].CX, g.P[0].CY
		for range ticks {
			g.Step([2]game.Input{{Held: held}})
		}
		dx, dy := g.P[0].CX-x0, g.P[0].CY-y0
		if math.Abs(dx-wantDX) > 0.05 || math.Abs(dy-wantDY) > 0.05 {
			t.Errorf("moved (%.2f, %.2f), want (%.2f, %.2f)", dx, dy, wantDX, wantDY)
		}
	})
}

func TestAim(t *testing.T) {
	aimFor(t, "a tap creeps", game.Right, 1, CrossMin, 0)
	aimFor(t, "speeds up while held", game.Left, 3, -(3*CrossMin + 3*(CrossMax-CrossMin)/CrossRamp), 0)
	aimFor(t, "full speed after the ramp", game.Down, CrossRamp+2,
		0, (CrossRamp+2)*CrossMin+(CrossMax-CrossMin)*(float64(CrossRamp-1)/2+2))
	aimFor(t, "diagonal is no faster", game.Up|game.Right, 1, CrossMin/math.Sqrt2, -CrossMin/math.Sqrt2)
	aimFor(t, "stops at the top", game.Up, 200, 0, CrossTop-H/2)
}

// fireFrom puts player 0's crosshair at x with the bases standing and
// stocked as given, presses button, and checks which base fired, or -1,
// and whether player 0 alone was told the shot was denied.
func fireFrom(t *testing.T, name string, x float64, bases [2]bool, ammo [2]int, button game.Buttons, want int, wantDenied bool) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := quiet()
		pl := &g.P[0]
		pl.CX, pl.Bases, pl.Ammo = x, bases, ammo
		g.Step([2]game.Input{{Pressed: button}})
		got := -1
		for b := range ammo {
			if pl.Ammo[b] < ammo[b] {
				got = b
			}
		}
		if got != want {
			t.Errorf("fired from base %d, want %d", got, want)
		}
		if want >= 0 && (len(pl.Shots) != 1 || math.Abs(pl.Shots[0].X-BaseX[want]) > ShotSpeed) {
			t.Errorf("shots %+v, want one from base %d", pl.Shots, want)
		}
		denied := false
		for _, ev := range g.Events() {
			if ev.Kind == game.Denied {
				denied = ev.Player == 0 && ev.Sees(0) && !ev.Sees(1)
			}
		}
		if denied != wantDenied {
			t.Errorf("denied %v, want %v", denied, wantDenied)
		}
	})
}

func TestFire(t *testing.T) {
	up, full := [2]bool{true, true}, [2]int{5, 5}
	fireFrom(t, "A, the left base", 100, up, full, game.A, 0, false)
	fireFrom(t, "A, the left base even aiming right", 400, up, full, game.A, 0, false)
	fireFrom(t, "B, the right base", 400, up, full, game.B, 1, false)
	fireFrom(t, "B, the right base even aiming left", 100, up, full, game.B, 1, false)
	fireFrom(t, "A, the left base empty", 100, up, [2]int{0, 5}, game.A, -1, true)
	fireFrom(t, "B, the right base razed", 400, [2]bool{true, false}, full, game.B, -1, true)
	fireFrom(t, "B, the right base razed, A still fires", 400, [2]bool{true, false}, full, game.A, 0, false)
	fireFrom(t, "nothing left", 100, [2]bool{true, false}, [2]int{0, 5}, game.A, -1, true)
}

// blastAt sets a full-grown blast at (bx, by) on player 0's half and a
// missile hanging at (mx, my), steps, and checks whether it was destroyed.
func blastAt(t *testing.T, name string, bx, by, mx, my float64, want bool) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := quiet()
		pl := &g.P[0]
		pl.Blasts = []Blast{{X: bx, Y: by, Age: BlastGrow}}
		pl.Missiles = []Missile{{ID: 1, X: mx, Y: my, TX: mx}}
		g.Step([2]game.Input{})
		if got := len(pl.Missiles) == 0; got != want {
			t.Errorf("destroyed %v, want %v", got, want)
		}
	})
}

func TestBlast(t *testing.T) {
	blastAt(t, "dead center", 200, 200, 200, 200, true)
	blastAt(t, "at the rim", 200, 200, 200+BlastR-1, 200, true)
	blastAt(t, "just outside", 200, 200, 200, 200+BlastR+1, false)
}

// sendsAcross has player 0 destroy missiles, some of them sent, and
// checks how many are on their way to player 1, and that they arrive.
func sendsAcross(t *testing.T, name string, sent []bool, want int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := quiet()
		pl := &g.P[0]
		pl.Blasts = []Blast{{X: 200, Y: 200, Age: BlastGrow}}
		for i, s := range sent {
			pl.Missiles = append(pl.Missiles, Missile{ID: i + 1, X: 200, Y: 200, TX: 200, Sent: s})
		}
		g.Step([2]game.Input{})
		if got := len(g.P[1].Due) - 1; got != want {
			t.Fatalf("%d on the way, want %d", got, want)
		}
		for range SendDelay {
			g.Step([2]game.Input{})
		}
		if got := len(g.P[1].Missiles); got != want {
			t.Errorf("%d arrived, want %d", got, want)
		}
		for _, m := range g.P[1].Missiles {
			if !m.Sent || m.Y > SendFall {
				t.Errorf("arrived as %+v, want sent and at the top", m)
			}
		}
	})
}

func TestSend(t *testing.T) {
	sendsAcross(t, "one destroyed", []bool{false}, 1)
	sendsAcross(t, "three at once", []bool{false, false, false}, 3)
	sendsAcross(t, "a sent one isn't returned", []bool{true, false}, 1)
}

// landAt drops a missile on player 0's ground at x and checks which
// cities and bases are left standing.
func landAt(t *testing.T, name string, x float64, cities [4]bool, bases [2]bool) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := quiet()
		pl := &g.P[0]
		pl.Missiles = []Missile{{ID: 1, X: x, Y: Ground - 0.5, TX: x, VY: 1}}
		g.Step([2]game.Input{})
		if pl.Cities != cities || pl.Bases != bases {
			t.Errorf("left cities %v bases %v, want %v %v", pl.Cities, pl.Bases, cities, bases)
		}
	})
}

func TestLanding(t *testing.T) {
	all, both := [4]bool{true, true, true, true}, [2]bool{true, true}
	landAt(t, "on a city", CityX[1]+5, [4]bool{true, false, true, true}, both)
	landAt(t, "on a base", BaseX[1]-5, all, [2]bool{true, false})
	landAt(t, "between", (CityX[1]+CityX[2])/2, all, both)
}

// side is one player's standing at the end: cities left, shots left,
// the tick their last city fell (0 if none has), missiles destroyed.
type side struct{ cities, ammo, lastLoss, downed int }

func (s side) player() *Player {
	pl := &Player{Bases: [2]bool{true, true}, Ammo: [2]int{s.ammo, 0}, LastLoss: s.lastLoss, Downed: s.downed}
	for c := range s.cities {
		pl.Cities[c] = true
	}
	return pl
}

func ranks(t *testing.T, name string, a, b side, want int) {
	t.Helper()
	if got := rank(a.player(), b.player()); got != (game.Result{Done: true, Winner: want}) {
		t.Errorf("%s: %+v, want winner %d", name, got, want)
	}
}

func TestRank(t *testing.T) {
	ranks(t, "more cities", side{3, 0, 900, 5}, side{2, 9, 0, 9}, 0)
	ranks(t, "then more shots", side{2, 3, 900, 5}, side{2, 4, 0, 5}, 1)
	ranks(t, "then a later last loss", side{2, 3, 900, 5}, side{2, 3, 800, 9}, 0)
	ranks(t, "never lost beats lost", side{4, 3, 0, 5}, side{4, 3, 0, 5}, -1)
	ranks(t, "then more destroyed", side{2, 3, 900, 5}, side{2, 3, 900, 6}, 1)
	ranks(t, "dead level", side{1, 0, 900, 5}, side{1, 0, 900, 5}, -1)
}

// TestRazedEnds checks that losing the last city ends the round at once.
func TestRazedEnds(t *testing.T) {
	g := quiet()
	g.P[1].Cities = [4]bool{false, false, false, true}
	g.P[1].Missiles = []Missile{{ID: 1, X: CityX[3], Y: Ground - 0.5, TX: CityX[3], VY: 1}}
	g.P[0].Missiles = []Missile{{ID: 2, X: 100, Y: 100, VY: 1}}
	g.Step([2]game.Input{})
	if r := g.Result(); r != game.Win(0) {
		t.Errorf("result %+v, want player 0 to win", r)
	}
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
