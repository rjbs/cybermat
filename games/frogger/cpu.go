package frogger

import (
	"math/rand/v2"

	"circuitduel/game"
)

type skill struct {
	react int // ticks between looks at the field, plus up to half again
	look  int // ticks a spot must stay safe to be worth hopping to
	// slip is the chance, at any look, of trusting a glance of only a few
	// ticks instead.
	slip float64
}

var skills = []skill{
	game.Easy:   {react: 16, look: 30, slip: 0.1},
	game.Normal: {react: 10, look: 22, slip: 0.05},
	game.Hard:   {react: 3, look: 20, slip: 0},
}

// glance is how far ahead a slipping CPU looks.
const glance = 3

// horizon is how far ahead a CPU plans when it can't hop forward now.
const horizon = 60

type CPU struct {
	player int
	skill  skill
	rng    *rand.Rand
	wait   int
}

// Think looks at the field every few ticks, whenever its frog is ready to
// hop, and picks a hop by plan.
func (c *CPU) Think(gg game.Game) game.Input {
	g := gg.(*Game)
	f := g.Frogs[c.player]
	if c.wait > 0 {
		c.wait--
	}
	if f.Out > 0 || f.Cool > 1 || c.wait > 0 {
		return game.Input{}
	}
	c.wait = c.skill.react + c.rng.IntN(c.skill.react/2+2)
	look := c.skill.look
	if c.rng.Float64() < c.skill.slip {
		look = glance
	}
	b := plan(g, f, look)
	return game.Input{Held: b, Pressed: b}
}

// lasts is how many of the next n ticks a frog put at row r and x for the
// step after tick t would stay in, riding whatever it's on, stopping at
// the first tick it would be out.
func (g *Game) lasts(r int, x float64, t, n int) int {
	v := g.drift(r)
	for j := 1; j <= n; j++ {
		if g.out(r, x+v*float64(j), t+j) {
			return j - 1
		}
	}
	return n
}

// plan picks a frog's next hop, with what happens on the field known
// exactly, as it is, to `look` ticks ahead.
//
// Forward is taken whenever the row ahead will stay safe for look ticks.
// Otherwise, each other choice (stay, step aside, or back down) is played
// out: the frog makes it, rides along, and the soonest tick at which a hop
// forward from there would be safe is that choice's cost.  Backing down
// costs extra, as it gives up a row.  The cheapest choice wins.  If none
// leads forward within the horizon, the frog makes whatever choice keeps
// it in longest.
func plan(g *Game, f Frog, look int) game.Buttons {
	t := g.Tick
	if r, x, _ := hopTo(f.Row, f.X, game.Up); g.lasts(r, x, t, look) == look {
		return game.Up
	}

	best, cost := game.Buttons(0), horizon*4
	var lasting game.Buttons
	longest := -1
	for _, b := range []game.Buttons{0, game.Left, game.Right, game.Down, game.Up} {
		r, x, ok := hopTo(f.Row, f.X, b)
		if b == 0 {
			r, x, ok = f.Row, f.X, true
		}
		if !ok {
			continue
		}
		if n := g.lasts(r, x, t, horizon); n > longest {
			lasting, longest = b, n
		}
		if b == game.Up {
			continue
		}

		soonest, extra := 2, 0
		if b != 0 {
			soonest = 1 + HopCool
		}
		if b == game.Down {
			extra = 3 * HopCool
		}
		// The frog's in through the tick before it hops at d, and the
		// hop itself must then be safe.
		v := g.drift(r)
		for d := 1; d <= horizon && d+extra < cost; d++ {
			pre := x + v*float64(d-1)
			if d > 1 && g.out(r, pre, t+d-1) {
				break
			}
			if d < soonest {
				continue
			}
			if g.lasts(r+1, pre, t+d-1, look) == look {
				best, cost = b, d+extra
				break
			}
		}
	}
	if cost < horizon*4 {
		return best
	}
	return lasting
}
