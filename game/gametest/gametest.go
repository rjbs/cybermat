// Package gametest has checks every minigame should pass.
package gametest

import (
	"encoding/json"
	"testing"

	"cybermat/game"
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

// Round is one CPU round recorded for checking a game's renderer: the
// setup, views from across the round including its last, and everything
// the game reported happening.
type Round struct {
	Game   string       `json:"game"`
	Setup  any          `json:"setup"`
	Views  []any        `json:"views"`
	Events []game.Event `json:"events"`
}

// Sample plays a round of info's game between two Normal CPUs and records
// it, keeping about every keep'th view.
func Sample(info game.Info, seed uint64, keep int) Round {
	g := info.New(seed, game.Options{Behind: -1})
	var cpus [2]game.CPU
	for p := range cpus {
		cpus[p] = info.CPU(g, p, game.Normal, seed+uint64(p)+1)
	}
	r := Round{Game: info.Key, Setup: game.SetupOf(g), Views: []any{g.View()}}
	for tick := 1; tick <= info.Limit; tick++ {
		var in [2]game.Input
		for p, c := range cpus {
			in[p] = c.Think(g)
		}
		g.Step(in)
		r.Events = append(r.Events, game.EventsOf(g)...)
		done := g.Result().Done
		if done || tick%keep == 0 || tick == info.Limit {
			r.Views = append(r.Views, g.View())
		}
		if done {
			break
		}
	}
	return r
}

// CheckRounds plays CPU rounds over seeds 1 through n and fails if
// replaying a seed gives a different result, if more than maxTieShare of
// the rounds end tied, or if a round's views, setup or events won't
// encode.  It logs how the rounds went, for tuning.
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

	if _, err := json.Marshal(Sample(info, 1, 1)); err != nil {
		t.Errorf("%s: round won't encode: %v", info.Key, err)
	}
}

// PlaySolo runs a solo round of info's game, the way the series would,
// with player 0 a CPU of the given skill, or idle if skill is negative,
// and seat 1 empty.  It returns whether player 0 won and how many ticks it
// took.  A round still going at the limit is lost, as it would be in play.
func PlaySolo(info game.Info, seed uint64, skill int) (bool, int) {
	return playSolo(info, seed, skill, false, info.Limit)
}

// playSolo runs a solo round as PlaySolo does, untimed or not, for at most
// ticks ticks.  A round still going at the end is lost.
func playSolo(info game.Info, seed uint64, skill int, untimed bool, ticks int) (bool, int) {
	g := info.New(seed, game.Options{Behind: -1, Solo: true, Untimed: untimed})
	var cpu game.CPU
	if skill >= 0 {
		cpu = info.CPU(g, 0, skill, seed+1)
	}
	for tick := 1; tick <= ticks; tick++ {
		var in [2]game.Input
		if cpu != nil {
			in[0] = cpu.Think(g)
		}
		g.Step(in)
		if r := g.Result(); r.Done {
			return r.Winner == 0, tick
		}
	}
	return false, ticks
}

// CheckSolo plays solo rounds of info's game over seeds 1 through n, once
// with a CPU of the given skill and once with no one at the controls.  It
// fails if the CPU wins less than minWin of its rounds, if no one wins
// more than maxIdle of theirs, or if replaying a seed gives a different
// result.
func CheckSolo(t *testing.T, info game.Info, n, skill int, minWin, maxIdle float64) {
	t.Helper()
	if !info.Solo {
		t.Fatalf("%s: has no solo round", info.Key)
	}
	for _, who := range []int{skill, -1} {
		won, ticks := 0, 0
		for seed := uint64(1); seed <= uint64(n); seed++ {
			w, took := PlaySolo(info, seed, who)
			if again, took2 := PlaySolo(info, seed, who); again != w || took2 != took {
				t.Fatalf("seed %d: solo replay gave %v in %d ticks, first %v in %d", seed, again, took2, w, took)
			}
			if w {
				won++
			}
			ticks += took
		}
		share := float64(won) / float64(n)
		t.Logf("%s solo, skill %d: won %d of %d, mean %.1fs", info.Key, who, won, n, float64(ticks)/float64(n)/game.TickHz)
		if who >= 0 && share < minWin {
			t.Errorf("%s solo: the CPU won %.0f%%, want at least %.0f%%", info.Key, share*100, minWin*100)
		}
		if who < 0 && share > maxIdle {
			t.Errorf("%s solo: no one won %.0f%%, want at most %.0f%%", info.Key, share*100, maxIdle*100)
		}
	}
}

// CheckUntimed plays solo rounds of info's game over seeds 1 through n
// with no one at the controls, once with the clock, limit ticks long, and
// once without.  Where the timed round lasts until its clock, the untimed
// one must still be going after it; where the timed round ends sooner, the
// untimed one must end just the same.
func CheckUntimed(t *testing.T, info game.Info, n, limit int) {
	t.Helper()
	timedOut := 0
	for seed := uint64(1); seed <= uint64(n); seed++ {
		won, took := playSolo(info, seed, -1, false, limit+1)
		uwon, utook := playSolo(info, seed, -1, true, limit+60)
		switch {
		case took >= limit:
			timedOut++
			if utook <= limit {
				t.Errorf("seed %d: the untimed round ended at tick %d, by the clock at %d", seed, utook, limit)
			}
		case uwon != won || utook != took:
			t.Errorf("seed %d: untimed, %v at tick %d; timed, %v at %d", seed, uwon, utook, won, took)
		}
	}
	t.Logf("%s untimed: %d of %d idle rounds would have run out the clock", info.Key, timedOut, n)
}
