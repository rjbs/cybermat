package ricochet

import (
	"math"
	"math/rand/v2"

	"cybermat/game"
)

type skill struct {
	reread int     // ticks between fresh looks at the balls
	miss   float64 // standard deviation of where it judges a ball will land
	aim    float64 // the chance it steers a ball toward a brick, 0 to 1
	dead   float64 // how close the paddle must be to where it's going
	launch int     // ticks it waits before launching a resting ball
	greedy bool    // goes for capsules with less time in hand
}

var skills = []skill{
	game.Easy:   {reread: 9, miss: 16, dead: 8, launch: 40},
	game.Normal: {reread: 4, miss: 4, aim: 0.7, dead: 3, launch: 20},
	game.Hard:   {reread: 1, miss: 1.5, aim: 1, dead: 1.5, launch: 8, greedy: true},
}

type CPU struct {
	player int
	skill  skill
	rng    *rand.Rand

	look   int     // ticks to the next fresh look
	goal   float64 // where it's taking the paddle's centre
	err    float64 // its misjudgment of the ball it's following
	coming bool    // whether that ball was coming down at the last look
	aiming bool    // whether it's steering that ball toward a brick
	// off is where on the paddle it means to meet the ball, worked out
	// for the ball landing at land on a paddle width wide.
	off, land, width float64
}

// Think launches a resting ball after a moment, fires any laser, and
// otherwise takes the paddle to meet the ball soonest to come down, off
// centre to send it toward bricks.  With time in hand it fetches a
// capsule first.
func (c *CPU) Think(gg game.Game) game.Input {
	g := gg.(*Game)
	pl := &g.P[c.player]
	var in game.Input
	if pl.Resting && pl.Rest >= c.skill.launch {
		in.Pressed = game.A
	}
	if pl.LaserFor > 0 && pl.cool == 0 && len(pl.Balls) > 0 {
		in.Pressed = game.A
	}

	if c.look--; c.look <= 0 {
		c.look = c.skill.reread
		c.goal = c.plan(pl)
	}
	dx := c.goal - pl.PadX
	switch {
	case dx < -c.skill.dead:
		in.Held = game.Left
	case dx > c.skill.dead:
		in.Held = game.Right
	}
	return in
}

// plan is where the paddle's centre should go now.
func (c *CPU) plan(pl *Player) float64 {
	if len(pl.Balls) == 0 {
		return Half / 2
	}
	b, eta := soonest(pl.Balls)
	down := b.VY > 0
	if down && !c.coming {
		c.err = c.rng.NormFloat64() * c.skill.miss
		c.aiming = c.rng.Float64() < c.skill.aim
	}
	c.coming = down
	land := landing(b)

	// A capsule is worth fetching if the paddle can get under it and back
	// before the ball arrives.
	spare := 0.6
	if c.skill.greedy {
		spare = 0.9
	}
	for _, cp := range pl.Capsules {
		reach := (PadY - cp.Y) / CapFall
		trip := (math.Abs(cp.X-pl.PadX) + math.Abs(cp.X-land)) / (PadMax * 0.8)
		if reach > 0 && reach < eta*spare && trip < eta*spare {
			return cp.X
		}
	}

	if !down {
		// While the ball is going up, drift under it.
		return pl.PadX + (b.X-pl.PadX)*0.5
	}
	if !c.aiming {
		return land + c.err
	}
	if math.Abs(land-c.land) > 2 || pl.Width() != c.width {
		c.land, c.width, c.off = land, pl.Width(), aimOff(pl, land)
	}
	return land + c.err - c.off*(pl.Width()/2+BallR)
}

// soonest is the ball that will reach the paddle first, and in how many
// ticks.  A ball going up is reckoned to come back down from the top.
func soonest(balls []Ball) (Ball, float64) {
	best, eta := balls[0], math.Inf(1)
	for _, b := range balls {
		s := math.Abs(b.VY)
		t := (PadY - BallR - b.Y) / s
		if b.VY < 0 {
			t = (b.Y-FieldTop)/s + (PadY-FieldTop)/s
		}
		if t < eta {
			best, eta = b, t
		}
	}
	return best, eta
}

// landing is where b will be across when it reaches the paddle, if it
// meets nothing but the side walls.  A ball going up is followed as it is.
func landing(b Ball) float64 {
	if b.VY <= 0 {
		return b.X
	}
	x := b.X + b.VX*(PadY-BallR-b.Y)/b.VY
	lo, hi := FieldL+BallR, FieldR-BallR
	span := hi - lo
	u := math.Mod(x-lo, 2*span)
	if u < 0 {
		u += 2 * span
	}
	if u > span {
		u = 2*span - u
	}
	return lo + u
}

// aimOff is where on the paddle, -1 to 1, a ball landing at x should meet
// it to be sent at a brick it can break.  Of the spans of the paddle that
// would, it takes the middle of the widest, as the surest.
func aimOff(pl *Player, x float64) float64 {
	const steps = 45
	pw := pl.Width() / 2
	w := pw + BallR
	widest, best, run := 0, 0.0, 0
	for i := -steps; i <= steps+1; i++ {
		off := 0.9 * float64(i) / steps
		px := x - off*w
		if i <= steps && px >= FieldL+pw && px <= FieldR-pw && breaks(&pl.Wall, x, off) {
			run++
			continue
		}
		if run > widest {
			widest, best = run, 0.9*float64(2*i-run-1)/2/steps
		}
		run = 0
	}
	return best
}

// breaks says whether a ball leaving the paddle at x, off of the way to
// its edge, would first meet a brick it can break, following it off the
// walls but not back down past the wall's bottom.
func breaks(w *Wall, x, off float64) bool {
	const step = 3.0
	vx, vy := paddleBounce(off, step)
	y := PadY - BallR
	for range 600 {
		x, y = x+vx, y+vy
		switch {
		case x < FieldL+BallR:
			x, vx = 2*(FieldL+BallR)-x, -vx
		case x > FieldR-BallR:
			x, vx = 2*(FieldR-BallR)-x, -vx
		}
		if y < FieldTop+BallR {
			y, vy = 2*(FieldTop+BallR)-y, -vy
		}
		if vy > 0 && y > BrickTop+Rows*BrickH {
			return false
		}
		if cx, cy, ok := cellAt(x, y); ok && w[cy][cx] != Empty {
			return breakable(w[cy][cx])
		}
	}
	return false
}
