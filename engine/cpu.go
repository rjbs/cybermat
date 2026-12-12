package engine

import "math/rand/v2"

type Skill struct {
	Think   int     // ticks between decisions
	Noise   float64 // misjudgment in scoring a row
	Spacing int     // ticks of round to leave per unspent shot
}

var Skills = map[string]Skill{
	"easy":   {Think: 18, Noise: 1.6, Spacing: 45},
	"normal": {Think: 9, Noise: 0.6, Spacing: 28},
	"hard":   {Think: 3, Noise: 0.05, Spacing: 12},
}

// CPU plays one player by issuing the same commands a human's client would.
type CPU struct {
	Player int
	skill  Skill
	rng    *rand.Rand
	wait   int
}

func NewCPU(player int, skill string, seed uint64) *CPU {
	sk, ok := Skills[skill]
	if !ok {
		sk = Skills["normal"]
	}
	return &CPU{
		Player: player,
		skill:  sk,
		rng:    rand.New(rand.NewPCG(seed, seed^0xc2b2ae3d27d4eb4f)),
		wait:   sk.Think,
	}
}

// Act is called once per tick, before Step.
func (c *CPU) Act(g *Game) {
	if g.Phase != Play {
		return
	}
	s := g.side(c.Player)
	if s.Pending() || s.Shots == 0 {
		return
	}
	if c.wait--; c.wait > 0 {
		return
	}
	c.wait = c.skill.Think
	if row, ok := c.choose(g); ok {
		g.Fire(c.Player, row)
	}
}

// choose scores each edge row by what firing there would add to the center,
// given what's already live and latched, then decides whether now is the
// moment to spend a shot.
//
// Two kinds of gain are weighed differently.  A pulse's claim is temporary,
// and late ones are the hardest to answer, so for those it holds shots back
// unless a row is very good or time is running out.  A latch's claim lasts
// the round, so a row that newly trips a latch is worth more and worth
// taking now, before the opponent can.  Cells the opponent has latched are
// lost for good: the best a pulse can do there is stall, so they're ignored.
//
// A row that feeds one input of an AND gate is worth nothing alone, so each
// row is also scored as the first of a pair of shots: what it adds on top
// of the best partner row.  Once it's fired, the partner scores in full on
// the next decision, since the first pulse is then live at the edge.
func (c *CPU) choose(g *Game) (int, bool) {
	si := g.SideOf[c.Player]
	s := g.Sides[si]
	me, them := si, 1-si
	layout := g.Layouts[si]
	remaining := RoundTicks - g.Elapsed()

	sources := s.Power[0]
	bounds, _ := layout.Propagate(sources, s.Latched)
	base := bounds[Stages]
	basePerm := permanent(layout, s.Latched)
	theirPerm := permanent(g.Layouts[them], g.Sides[them].Latched)
	claims := g.claims()

	score := func(rows ...int) (v float64, latches bool) {
		with := sources
		for _, r := range rows {
			with[r] |= Own
		}
		bounds, latched := layout.Propagate(with, s.Latched)
		after := bounds[Stages]
		perm := permanent(layout, latched)

		for cell := range after {
			cur := g.Cells[cell]
			lockedAway := theirPerm[cell]&Own != 0

			if gained := perm[cell] &^ basePerm[cell]; gained != 0 {
				latches = true
				if gained&Own != 0 && !lockedAway {
					if cur != me {
						v += 2.2
					} else {
						v += 1.5
					}
				}
				if gained&Theirs != 0 {
					v -= 2.5
				}
				continue
			}

			gained := after[cell] &^ base[cell]
			if gained&Own != 0 && !lockedAway {
				switch {
				case cur != me:
					v += 1
				case claims[cell][them]:
					v += 0.9
				case !claims[cell][me]:
					v += 0.15
				}
			}
			if gained&Theirs != 0 {
				if cur == me {
					v -= 1.2
				} else {
					v -= 0.3
				}
			}
		}
		return v, latches
	}

	var open []int
	var single [Rows]float64
	var latching [Rows]bool
	for r := 0; r < Rows; r++ {
		travel := RowDistance(r, s.Cursor) * MoveTicks
		if g.PortBusy(si, r) || remaining < travel+Stages*StageDelay+2 {
			continue
		}
		open = append(open, r)
		single[r], latching[r] = score(r)
	}

	best, bestScore, bestLatches := -1, -1e9, false
	for _, r := range open {
		v := single[r]
		if s.Shots >= 2 {
			for _, q := range open {
				if q == r {
					continue
				}
				pair, _ := score(r, q)
				v = max(v, 0.75*(pair-single[q]))
			}
		}
		v += (c.rng.Float64() - 0.5) * 2 * c.skill.Noise
		v -= float64(RowDistance(r, s.Cursor)*MoveTicks) * 0.013
		if v > bestScore {
			best, bestScore, bestLatches = r, v, latching[r]
		}
	}

	slack := remaining - s.Shots*c.skill.Spacing
	eager := bestLatches || bestScore >= 2.5 || slack <= 0 || (remaining < 90 && bestScore > 0)
	return best, best >= 0 && bestScore > 0.5 && eager
}

// permanent gives the power that a side's latches alone deliver to the
// center: what it will hold for the rest of the round no matter what.
func permanent(l Layout, latched [Stages][Rows]Power) [Rows]Power {
	bounds, _ := l.Propagate([Rows]Power{}, latched)
	return bounds[Stages]
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
