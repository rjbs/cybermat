package engine

import "testing"

type tally struct {
	wins          [2]int
	ties, unspent int
}

func playCPUs(skills [2]string, rounds int) tally {
	var t tally
	for seed := uint64(1); seed <= uint64(rounds); seed++ {
		g := New(Options{Seed: seed, Shots: [2]int{5, 5}})
		cpus := [2]*CPU{NewCPU(0, skills[0], seed*7), NewCPU(1, skills[1], seed*13)}
		for g.Phase != Done {
			for _, c := range cpus {
				c.Act(g)
			}
			g.Step()
		}
		t.unspent += g.Sides[0].Shots + g.Sides[1].Shots
		if w := g.Result.WinnerPlayer; w >= 0 {
			t.wins[w]++
		} else {
			t.ties++
		}
	}
	return t
}

// The stronger CPU should take at least minShare of the decided rounds, and
// both should spend nearly all their shots.
func checkMatchup(t *testing.T, strong, weak string, minShare float64) {
	t.Helper()
	t.Run(strong+" vs "+weak, func(t *testing.T) {
		const rounds = 200
		r := playCPUs([2]string{strong, weak}, rounds)
		t.Logf("%s %d, %s %d, ties %d, unspent shots/round %.2f",
			strong, r.wins[0], weak, r.wins[1], r.ties, float64(r.unspent)/rounds)
		if share := float64(r.wins[0]) / float64(r.wins[0]+r.wins[1]); share < minShare {
			t.Errorf("%s won only %.0f%% of decided rounds", strong, share*100)
		}
		if float64(r.unspent)/rounds > 2 {
			t.Errorf("too many shots left unspent")
		}
	})
}

func TestCPU(t *testing.T) {
	checkMatchup(t, "hard", "easy", 0.65)
	checkMatchup(t, "normal", "easy", 0.65)
	checkMatchup(t, "hard", "normal", 0.53)
}
