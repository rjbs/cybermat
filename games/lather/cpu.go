package lather

import (
	"math"
	"math/rand/v2"

	"cybermat/game"
)

type skill struct {
	react  int     // ticks it looks at a newly loaded bubble before aiming, at least
	dawdle int     // most ticks more it may take, at random
	angles int     // candidate angles it tries, spread from MinAim to MaxAim
	wobble float64 // standard deviation of its aim, in degrees
}

var skills = []skill{
	game.Easy:   {react: 30, dawdle: 30, angles: 20, wobble: 4},
	game.Normal: {react: 18, dawdle: 16, angles: 40, wobble: 3},
	game.Hard:   {react: 24, dawdle: 12, angles: 321, wobble: 0.3},
}

type CPU struct {
	player int
	skill  skill
	rng    *rand.Rand

	bubble int // which of its bubbles the current plan is for, counting from 1
	wait   int
	aim    float64 // where it means to aim; NaN until it has looked
}

// Think waits a moment over each newly loaded bubble, picks where to send
// it, then turns the launcher there, finely as it closes in, and fires.
func (c *CPU) Think(gg game.Game) game.Input {
	g := gg.(*Game)
	pl := &g.P[c.player]
	if pl.Out || pl.Flying {
		return game.Input{}
	}
	if pl.Shots+1 != c.bubble {
		c.bubble, c.aim = pl.Shots+1, math.NaN()
		c.wait = c.skill.react + c.rng.IntN(c.skill.dawdle+1)
	}
	if c.wait > 0 {
		c.wait--
		return game.Input{}
	}
	if math.IsNaN(c.aim) {
		lower := 0
		if (pl.Shots+1)%DropEvery == 0 {
			lower = 1
		}
		c.aim = best(&pl.Board, pl.Aim, pl.Drop, lower, pl.Cur, c.skill.angles)
		c.aim = max(MinAim, min(MaxAim, c.aim+c.rng.NormFloat64()*c.skill.wobble))
	}

	var in game.Input
	off := c.aim - pl.Aim
	switch {
	case math.Abs(off) <= Turn/3*0.55:
		if pl.Wait == 0 {
			in.Pressed = game.A
		}
		return in
	case off > 0:
		in.Held = game.Left
	default:
		in.Held = game.Right
	}
	if math.Abs(off) < 1.5*Turn {
		in.Held |= game.B
	}
	return in
}

// best is the angle to send a bubble of colour at from the launcher, now
// at aim, the ceiling down drop rows and about to come down lower more.
// It tries n angles spread evenly across the launcher's reach.  Runs of
// neighbouring angles land in the same spot; it rates each run's spot, and
// aims at the middle of the best, liking a wide run, as the surest to hit,
// and a near one, as the quickest to turn to.
func best(b *Board, aim float64, drop, lower int, color uint8, n int) float64 {
	step := (MaxAim - MinAim) / float64(n-1)
	pick, top := 90.0, math.Inf(-1)
	var run struct {
		spot     Spot
		ok       bool
		from, to float64
		score    float64
	}
	end := func() {
		mid := (run.from + run.to) / 2
		s := run.score + 0.6*min(6, run.to-run.from) - 0.03*math.Abs(mid-aim)
		if s > top {
			pick, top = mid, s
		}
	}
	for i := range n {
		deg := MinAim + step*float64(i)
		shot := aimed(LaunchX, deg, color)
		spot, _, ok := b.fly(shot, drop)
		if i > 0 && ok == run.ok && spot == run.spot {
			run.to = deg
			continue
		}
		if i > 0 {
			end()
		}
		run.spot, run.ok, run.from, run.to = spot, ok, deg, deg
		run.score = rate(b, drop, lower, spot, ok, color)
	}
	end()
	return pick
}

// rate says how good it would be for a bubble of colour to stick at spot,
// or if ok isn't set, to find nowhere to stick.
// It likes popping, and more, bringing bubbles down, which sends junk.
// Failing that, it likes setting a bubble beside its own colour, and
// dislikes building low, and above all crossing the line.
func rate(b *Board, drop, lower int, spot Spot, ok bool, color uint8) float64 {
	if !ok {
		return -1e6
	}
	after := *b
	popped, fell := after.stick(spot, color)
	score := 0.0
	if len(popped) > 0 {
		score += 10*float64(len(popped)) + 14*float64(len(fell)) + 10*float64(max(0, len(fell)-FreeDrops))
		if after.count() == 0 {
			score += 1000
		}
	} else {
		for _, n := range neighbours(spot) {
			switch {
			case !after.inside(n) || after.at(n) == Empty:
			case after.at(n) == color:
				score += 4
			default:
				score -= 1
			}
		}
	}
	deepest := -1
	for r := range after {
		for c := range width(r) {
			if after[r][c] != Empty {
				deepest = r
			}
		}
	}
	if room := Rows - drop - lower - deepest - 1; room < 0 {
		score -= 1e5
	} else if room < 4 {
		score -= float64(4-room) * 6
	}
	return score
}
