package circuitduel

import (
	"testing"

	"cybermat/game"
	"cybermat/game/gametest"
	"cybermat/games/circuitduel/engine"
)

// Ties are common in Circuit Duel; see the thread on an odd cell count.
func TestCPURounds(t *testing.T) {
	gametest.CheckRounds(t, Info, 100, [2]int{game.Normal, game.Normal}, 0.5)
	gametest.CheckRounds(t, Info, 100, [2]int{game.Hard, game.Easy}, 0.5)
}

// firesAfter starts a round, has each player tap in turn the buttons
// given for them (one tap per tick, then idle), and checks how many fire
// events each player made within a second.
func firesAfter(t *testing.T, name string, taps [2][]game.Buttons, want [2]int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1, 0)
		g.Step([2]game.Input{{Held: game.A, Pressed: game.A}, {}})
		if g.E.Phase != engine.Play {
			t.Fatalf("phase %s after the chooser started", g.E.Phase)
		}
		var got [2]int
		for tick := 0; tick < game.TickHz; tick++ {
			var in [2]game.Input
			for p := range in {
				if tick < len(taps[p]) {
					in[p] = game.Input{Held: taps[p][tick], Pressed: taps[p][tick]}
				}
			}
			g.Step(in)
			for _, ev := range g.Events() {
				if ev.Kind == game.Fire {
					got[ev.Player]++
				}
			}
		}
		if got != want {
			t.Errorf("fires %v, want %v", got, want)
		}
	})
}

func TestFires(t *testing.T) {
	firesAfter(t, "nobody fires", [2][]game.Buttons{}, [2]int{0, 0})
	firesAfter(t, "one shot", [2][]game.Buttons{{game.A}}, [2]int{1, 0})
	firesAfter(t, "moved, then fired", [2][]game.Buttons{nil, {game.Down, 0, game.Down, 0, game.A}}, [2]int{0, 1})
}
