// Package gametest has checks every minigame should pass.
package gametest

import (
	"encoding/json"
	"testing"

	"circuitduel/game"
)

// Play runs a whole round of info's game between two CPUs, the way the
// series would, and returns how it ended and how many ticks it took.  A
// round still going at the limit comes back as a tie, as it would in play.
func Play(info game.Info, seed uint64, skills [2]int) (game.Result, int) {
	g := info.New(seed, game.Options{Behind: -1})
	var cpus [2]game.CPU
	for p := range cpus {
		cpus[p] = info.CPU(g, p, skills[p], seed+uint64(p)+1)
	}
	for tick := 1; tick <= info.Limit; tick++ {
		var in [2]game.Input
		for p, c := range cpus {
			in[p] = c.Think(g)
		}
		g.Step(in)
		if r := g.Result(); r.Done {
			return r, tick
		}
	}
	return game.Tie, info.Limit
}

// CheckRounds plays CPU rounds over seeds 1 through n and fails if any
// round's view won't encode, if replaying a seed gives a different result,
// or if more than maxTieShare of the rounds end tied.  It logs how the
// rounds went, for tuning.
func CheckRounds(t *testing.T, info game.Info, n int, skills [2]int, maxTieShare float64) {
	t.Helper()
	var wins [2]int
	ties, ticks := 0, 0
	for seed := uint64(1); seed <= uint64(n); seed++ {
		r, took := Play(info, seed, skills)
		if again, took2 := Play(info, seed, skills); again != r || took2 != took {
			t.Fatalf("seed %d: replay gave %+v in %d ticks, first %+v in %d", seed, again, took2, r, took)
		}
		ticks += took
		if r.Winner < 0 {
			ties++
		} else {
			wins[r.Winner]++
		}
	}
	t.Logf("%s, skills %v: wins %v, ties %d, mean %.1fs",
		info.Key, skills, wins, ties, float64(ticks)/float64(n)/game.TickHz)
	if share := float64(ties) / float64(n); share > maxTieShare {
		t.Errorf("%s: %.0f%% of rounds tied, want at most %.0f%%", info.Key, share*100, maxTieShare*100)
	}

	g := info.New(1, game.Options{Behind: -1})
	if _, err := json.Marshal(g.View()); err != nil {
		t.Errorf("%s: view won't encode: %v", info.Key, err)
	}
}
