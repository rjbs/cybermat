package updraft

import (
	"math"
	"math/rand/v2"

	"cybermat/game"
)

type skill struct {
	react int     // ticks between fresh reads of the other rider
	miss  float64 // standard deviation of the read of its height
	lead  float64 // ticks ahead it reckons where the other rider will be
	// margin is how far above the other rider it climbs before closing
	// in, and strike how far above it aims once it's close.
	margin, strike float64
	// rest is the fewest ticks between its flaps, and jitter how many more
	// it may wait on top of that.
	rest, jitter int
	flee         float64 // how near a higher rider has to be to run from
	lava         float64 // how far above the lava it flaps to save itself
}

var skills = []skill{
	game.Easy:   {react: 24, miss: 20, margin: 20, strike: 6, rest: 14, jitter: 8, flee: 0, lava: 70},
	game.Normal: {react: 10, miss: 8, lead: 8, margin: 40, strike: 14, rest: 9, jitter: 4, flee: 140, lava: 80},
	game.Hard:   {react: 4, miss: 3, lead: 16, margin: 50, strike: 18, rest: 6, jitter: 2, flee: 200, lava: 110},
}

// Ceiling is as high as a CPU tries to keep itself: above it, it's near
// enough the top of the arena that it can climb no further, and fights
// where it is.
const Ceiling = RiderH + 40

type CPU struct {
	player int
	skill  skill
	rng    *rand.Rand
	wait   int
	rest   int     // ticks until it will flap again
	seenX  float64 // where it last read the other rider to be
	seenY  float64
}

// Think steers by a fresh read of the other rider every few ticks.  It
// climbs to be well above the other before closing in, then comes at it
// from a little above, which wins the clash; while the other is above and
// near, it runs and climbs instead.  It holds a height by flapping
// whenever it's sinking faster than it wants to, no oftener than its
// rhythm allows, and over the lava it flaps whatever else it wants.
// While the other rider is gone, it holds the middle of the arena.
func (c *CPU) Think(gg game.Game) game.Input {
	g := gg.(*Game)
	me, them := g.Riders[c.player], g.Riders[1-c.player]
	var in game.Input
	if me.Down > 0 {
		c.wait = 0
		return in
	}
	if c.rest > 0 {
		c.rest--
	}
	if c.wait--; c.wait <= 0 {
		c.wait = c.skill.react
		c.seenX = them.X + them.VX*c.skill.lead
		c.seenY = them.Y + them.VY*c.skill.lead + c.rng.NormFloat64()*c.skill.miss
	}

	wantY := 260.0
	steer := 0.0
	if them.Down == 0 {
		dx := Across(me.X, c.seenX)
		above := c.seenY - me.Y // how far it's above the other
		topped := me.Y < Ceiling
		switch {
		case above < -Level && math.Abs(dx) < c.skill.flee && !topped:
			wantY = c.seenY - c.skill.margin
			steer = -sign(dx)
		case math.Abs(dx) > 3*Reach:
			wantY = c.seenY - c.skill.margin
			steer = sign(dx)
		default:
			wantY = c.seenY - c.skill.strike
			steer = sign(dx)
		}
		// While it's not yet above, it doesn't close faster than it can
		// climb.
		if above < c.skill.strike/2 && math.Abs(dx) < 2*c.skill.margin+Reach && steer == sign(dx) && !topped {
			steer = 0
		}
	}
	wantY = max(Ceiling-20, min(LavaY-c.skill.lava, wantY))
	// Standing on a ledge over where it wants to be, it keeps walking the
	// way it faces until it steps off, rather than dither above.
	if me.Ground && wantY > me.Y+RiderH {
		steer = float64(me.Face)
	}

	switch {
	case steer < 0:
		in.Held |= game.Left
	case steer > 0:
		in.Held |= game.Right
	}

	// It flaps if it's sinking faster than closing on its height calls
	// for, or if it's headed for the lava with nothing underfoot.
	wantVY := max(-MaxRise*0.8, min(2.5, (wantY-me.Y)*0.05))
	falling := !me.Ground && me.Y+me.VY*20 > LavaY-c.skill.lava && !overGround(me.X, me.Y)
	if c.rest == 0 && (me.VY > wantVY && (!me.Ground || wantY < me.Y-RiderH) || falling) {
		in.Held |= game.A
		in.Pressed |= game.A
		c.rest = c.skill.rest + c.rng.IntN(c.skill.jitter+1)
	}
	return in
}

// overGround says whether a rider at (x, y) would come down on a ledge if
// it fell straight.
func overGround(x, y float64) bool {
	for _, l := range Ledges {
		if x > l.X0+RiderW/2 && x < l.X1-RiderW/2 && y <= l.Y {
			return true
		}
	}
	return false
}

func sign(x float64) float64 {
	switch {
	case x < 0:
		return -1
	case x > 0:
		return 1
	}
	return 0
}
