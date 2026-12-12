package gunfight

import (
	"fmt"
	"math"
	"math/bits"
	"slices"
	"testing"

	"cybermat/game"
	"cybermat/game/gametest"
)

func at(x, y float64, aim int) Gunman { return Gunman{X: x, Y: y, Aim: aim, Shots: Magazine} }

// stage is a new round with the gunfighters standing at men and only the
// given blocks of cover up.
func stage(men [2]Gunman, blocks [][2]int) *Game {
	g := New(1)
	g.Men = men
	g.Cover = Cover{}
	for _, b := range blocks {
		g.Cover[b[0]] |= 1 << b[1]
	}
	return g
}

// triggers is the input that has the players marked in fire pull the
// trigger.
func triggers(fire [2]bool) [2]game.Input {
	var in [2]game.Input
	for p := range in {
		if fire[p] {
			in[p].Pressed = game.A
		}
	}
	return in
}

// duel stands the gunfighters at men with only the given blocks of cover
// up, has the players marked in fire pull the trigger on the first tick,
// and runs until someone is hit or the shots are spent.  The result
// should be want, with wantBlocks blocks of cover left standing.
func duel(t *testing.T, name string, men [2]Gunman, blocks [][2]int, fire [2]bool, want game.Result, wantBlocks int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := stage(men, blocks)
		in := triggers(fire)
		for range 200 {
			g.Step(in)
			in = [2]game.Input{}
			if g.Result().Done {
				break
			}
		}
		if g.Result() != want {
			t.Errorf("result %+v, want %+v", g.Result(), want)
		}
		if n := standing(g.Cover); n != wantBlocks {
			t.Errorf("%d blocks standing, want %d", n, wantBlocks)
		}
	})
}

func standing(c Cover) int {
	n := 0
	for _, row := range c {
		n += bits.OnesCount16(row)
	}
	return n
}

func TestDuel(t *testing.T) {
	both, left := [2]bool{true, true}, [2]bool{true, false}
	wall := [][2]int{{14, 0}}
	duel(t, "level shot hits", [2]Gunman{at(200, 290, AimLevel), at(760, 290, AimLevel)}, nil, left, game.Win(0), 0)
	duel(t, "level shot misses", [2]Gunman{at(200, 100, AimLevel), at(760, 400, AimLevel)}, nil, left, game.Ongoing, 0)
	duel(t, "cover stops a shot and is chipped", [2]Gunman{at(200, 290, AimLevel), at(760, 290, AimLevel)}, wall, left, game.Ongoing, 0)
	duel(t, "glancing shot hits", [2]Gunman{at(200, 100, AimUp), at(760, 229, AimLevel)}, nil, left, game.Win(0), 0)
	duel(t, "glancing shot goes around cover", [2]Gunman{at(200, 100, AimUp), at(760, 229, AimLevel)}, wall, left, game.Win(0), 1)
	duel(t, "from the right, downward", [2]Gunman{at(200, 351, AimLevel), at(760, 480, AimDown)}, nil, [2]bool{false, true}, game.Win(1), 0)
	duel(t, "both hit at once", [2]Gunman{at(200, 290, AimLevel), at(760, 290, AimLevel)}, nil, both, game.Tie, 0)
}

// eventsOfDuel stages a duel as duel does and checks the events reported
// until someone is hit or the shots are spent, each written as
// kind:player.
func eventsOfDuel(t *testing.T, name string, men [2]Gunman, blocks [][2]int, fire [2]bool, want []string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := stage(men, blocks)
		in := triggers(fire)
		var got []string
		for range 200 {
			g.Step(in)
			in = [2]game.Input{}
			for _, ev := range g.Events() {
				got = append(got, fmt.Sprintf("%s:%d", ev.Kind, ev.Player))
			}
			if g.Result().Done {
				break
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("events %v, want %v", got, want)
		}
	})
}

func TestEvents(t *testing.T) {
	left := [2]bool{true, false}
	facing := [2]Gunman{at(200, 290, AimLevel), at(760, 290, AimLevel)}
	glancing := [2]Gunman{at(200, 100, AimUp), at(760, 229, AimLevel)}
	wall := [][2]int{{14, 0}}
	eventsOfDuel(t, "shot down", facing, nil, left, []string{"fire:0", "destroyed:1"})
	eventsOfDuel(t, "shot misses", [2]Gunman{at(200, 100, AimLevel), at(760, 400, AimLevel)}, nil, left, []string{"fire:0"})
	eventsOfDuel(t, "cover chipped", facing, wall, left, []string{"fire:0", "hit:-1"})
	eventsOfDuel(t, "glanced, then shot down", glancing, wall, left, []string{"fire:0", "bounce:0", "destroyed:1"})
	eventsOfDuel(t, "both shot down", facing, nil, [2]bool{true, true}, []string{"fire:0", "fire:1", "destroyed:1", "destroyed:0"})
}

// magazine has player 0 tap fire every few ticks, into a thick wall of
// cover close by, for the given ticks.  They should have fired wantFired shots, with wantShots
// left in the gun.
func magazine(t *testing.T, name string, every, ticks, wantFired, wantShots int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		g.Men = [2]Gunman{at(200, 100, AimLevel), at(760, 500, AimLevel)}
		g.Cover = Cover{5: 0xff}
		for i := range ticks {
			var in [2]game.Input
			if i%every == 0 {
				in[0].Pressed = game.A
			}
			g.Step(in)
		}
		if g.fired[0] != wantFired || g.Men[0].Shots != wantShots {
			t.Errorf("fired %d with %d left, want %d with %d left", g.fired[0], g.Men[0].Shots, wantFired, wantShots)
		}
	})
}

func TestMagazine(t *testing.T) {
	magazine(t, "one bullet in flight at a time", 1, 10, 1, 5)
	magazine(t, "six shots empty the gun", 40, 6*40, 6, 0)
	magazine(t, "can't fire while reloading", 40, 8*40-20, 6, Magazine)
	magazine(t, "reloaded gun fires again", 40, 9*40-20, 7, Magazine-1)
}

// walk stands player 0 at (x, H/2), early in the round or late (once the
// confines have widened), with only the given blocks of cover up, and has
// them hold the given buttons for ticks.  They should end up at wantX.
func walk(t *testing.T, name string, late bool, blocks [][2]int, x float64, hold game.Buttons, ticks int, wantX float64) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		if late {
			g.Tick = CrumbleAt + AdvanceTicks
		}
		g.Men[0] = at(x, H/2, AimLevel)
		g.Cover = Cover{}
		for _, b := range blocks {
			g.Cover[b[0]] |= 1 << b[1]
		}
		for range ticks {
			g.Step([2]game.Input{{Held: hold}})
		}
		if got := g.Men[0].X; math.Abs(got-wantX) > 0.01 {
			t.Errorf("at x %.2f, want %.2f", got, wantX)
		}
	})
}

func TestWalk(t *testing.T) {
	walk(t, "kept to your own third", false, nil, FarX-10, game.Right, 10, FarX)
	walk(t, "kept off your own end", false, nil, NearX+10, game.Left, 10, NearX)
	walk(t, "confines widen late", true, nil, FarX, game.Right, 60, FarX+Advance)
	walk(t, "cover blocks the way", true, [][2]int{{14, 0}}, 300, game.Right, 6, 307)
}

// cover checks that seed's cover is point-symmetric when laid out, and
// still is once it has crumbled for the given ticks with nobody
// shooting, when wantBlocks blocks should be left (or any number, if
// wantBlocks is negative).
func cover(t *testing.T, seed uint64, ticks, wantBlocks int) {
	t.Helper()
	g := New(seed)
	check := func(when string) {
		for r := range Rows {
			for c := range Cols {
				mr, mc := mirror(r, c)
				if (g.Cover[r]>>c)&1 != (g.Cover[mr]>>mc)&1 {
					t.Fatalf("seed %d %s: block %d,%d and its mirror differ", seed, when, r, c)
				}
			}
		}
	}
	check("at the start")
	for range ticks {
		g.Step([2]game.Input{})
	}
	check("after crumbling")
	if n := standing(g.Cover); wantBlocks >= 0 && n != wantBlocks {
		t.Errorf("seed %d: %d blocks standing, want %d", seed, n, wantBlocks)
	}
}

func TestCover(t *testing.T) {
	for seed := range uint64(20) {
		cover(t, seed, CrumbleAt+60, -1)
	}
	cover(t, 1, Limit-1, 0)
}

func TestCPURounds(t *testing.T) {
	gametest.CheckRounds(t, Info, 100, [2]int{game.Normal, game.Normal}, 0.25)
	gametest.CheckRounds(t, Info, 100, [2]int{game.Hard, game.Easy}, 0.25)
}
