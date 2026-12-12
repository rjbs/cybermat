package pong

import (
	"math"
	"math/rand/v2"

	"circuitduel/game"
)

type skill struct {
	react int     // ticks between fresh reads of where the ball will arrive
	miss  float64 // standard deviation of the read, in court units
	dead  float64 // how close to the target counts as there
}

var skills = []skill{
	game.Easy:   {react: 14, miss: 46, dead: 14},
	game.Normal: {react: 8, miss: 22, dead: 8},
	game.Hard:   {react: 3, miss: 9, dead: 5},
}

type CPU struct {
	player int
	skill  skill
	rng    *rand.Rand
	wait   int
	target float64
}

// Think heads for where the ball will cross this CPU's paddle, bouncing
// off the walls on the way, as read every few ticks with some error.
// While the ball heads away, it drifts back to center.
func (c *CPU) Think(gg game.Game) game.Input {
	g := gg.(*Game)
	if c.wait--; c.wait <= 0 {
		c.wait = c.skill.react
		c.target = H / 2
		b := g.Ball
		coming := (c.player == 0 && b.VX < 0) || (c.player == 1 && b.VX > 0)
		if g.Serve == 0 && coming {
			// Faster balls are harder to read.
			blur := c.skill.miss * math.Hypot(b.VX, b.VY) / ServeSpeed
			c.target = arrival(b, PadX(c.player)) + c.rng.NormFloat64()*blur
		}
	}
	var in game.Input
	switch d := c.target - g.Pads[c.player]; {
	case d < -c.skill.dead:
		in.Held = game.Up
	case d > c.skill.dead:
		in.Held = game.Down
	}
	return in
}

// arrival is the y at which the ball, as it moves now, reaches x.
func arrival(b Ball, x float64) float64 {
	if b.VX == 0 {
		return b.Y
	}
	y := b.Y + b.VY*(x-b.X)/b.VX
	// Unfold the bounces: the court's height, reflected.
	lo, span := BallSize/2, H-BallSize
	y = math.Mod(y-lo, 2*span)
	if y < 0 {
		y += 2 * span
	}
	if y > span {
		y = 2*span - y
	}
	return y + lo
}
