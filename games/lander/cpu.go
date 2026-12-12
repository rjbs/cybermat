package lander

import (
	"math"
	"math/rand/v2"

	"circuitduel/game"
)

type skill struct {
	delay   int     // ticks from reading the lander to the controls responding
	aim     float64 // standard deviation of where it thinks the pad's center is
	blur    float64 // standard deviation of its read of the lander's velocity
	descent float64 // the fastest it lets itself fall
	brake   float64 // share of the engine's spare push it plans to brake with
	touch   float64 // the descent rate it means to touch down at
	slide   float64 // the fastest it lets itself drift sideways
	lean    float64 // the most it will tilt to steer
}

var skills = []skill{
	game.Easy:   {delay: 14, aim: 15, blur: 0.08, descent: 0.8, brake: 0.3, touch: 0.3, slide: 0.6, lean: 30 * math.Pi / 180},
	game.Normal: {delay: 8, aim: 8, blur: 0.04, descent: 1.3, brake: 0.45, touch: 0.33, slide: 0.9, lean: 40 * math.Pi / 180},
	game.Hard:   {delay: 3, aim: 3, blur: 0.015, descent: 2.0, brake: 0.6, touch: 0.36, slide: 1.3, lean: 50 * math.Pi / 180},
}

// Clearance is how far above the highest ground between it and the pad
// the CPU keeps while it's still traveling.
const clearance = 30.0

// margin is how high above the ground the CPU means to have slowed to its
// touchdown speed.
const margin = 8.0

type CPU struct {
	player int
	skill  skill
	rng    *rand.Rand
	target float64 // where it means to put the lander down
	duty   float64 // engine demand carried over from earlier ticks
	// queue holds the commands worked out but not yet carried out.
	queue []command
}

// command is what the CPU wants done with the lander on one tick, in the
// game's frame.
type command struct {
	turn int // +1 clockwise, -1 counterclockwise
	fire bool
}

func newCPU(g *Game, player int, sk skill, seed uint64) *CPU {
	c := &CPU{player: player, skill: sk, rng: rand.New(rand.NewPCG(seed, 2))}
	pad := g.Pad
	c.target = (pad.X0+pad.X1)/2 + c.rng.NormFloat64()*sk.aim
	// No two pilots are quite alike, even of the same skill.
	c.skill.descent *= 0.85 + 0.3*c.rng.Float64()
	c.skill.brake *= 0.85 + 0.3*c.rng.Float64()
	return c
}

// Think works out what to do now, and does what it worked out
// skill.delay ticks ago: a pilot's reaction time.
func (c *CPU) Think(gg game.Game) game.Input {
	c.queue = append(c.queue, c.steer(gg.(*Game)))
	if len(c.queue) <= c.skill.delay {
		return game.Input{}
	}
	cmd := c.queue[0]
	c.queue = c.queue[1:]

	// Player 1's half is mirrored, so its turns are too.
	cw, ccw := game.Right, game.Left
	if c.player == 1 {
		cw, ccw = ccw, cw
	}
	var in game.Input
	switch cmd.turn {
	case 1:
		in.Held |= cw
	case -1:
		in.Held |= ccw
	}
	if cmd.fire {
		in.Held |= game.Up
	}
	return in
}

// steer is a velocity controller.  From where the lander is, it picks the
// velocity it wants: sideways, toward its target and slowing as it gets
// there; downward, as fast as it could still brake from at its chosen
// rate, but only to a safe height above the ground in the way until it's
// over the pad.  The difference from the velocity it has is the push it
// wants, which sets the angle to lean to, and the engine runs for that
// share of the time.
//
// It works in the game's frame, the left half's, and says which way to
// turn there: +1 clockwise, -1 counterclockwise.
func (c *CPU) steer(g *Game) command {
	l := g.Landers[c.player]
	sk := c.skill
	vx := l.VX + c.rng.NormFloat64()*sk.blur
	vy := l.VY + c.rng.NormFloat64()*sk.blur

	// The lander will have turned as already commanded by the time this
	// command takes effect, so lean from there.
	angle := l.Angle
	for _, q := range c.queue {
		angle += float64(q.turn) * Turn
	}
	angle = max(-MaxTilt, min(MaxTilt, angle))

	dx := c.target - l.X
	// Sideways, it aims to arrive with no speed left, braking with a
	// share of what a lean to its limit can give, and creeps the last few
	// units.
	reach := 0.4 * Gravity * math.Tan(sk.lean)
	wantVX := math.Copysign(min(sk.slide, math.Abs(dx)*0.02, math.Sqrt(2*reach*math.Abs(dx))), dx)

	// Downward, it aims for the highest ground between it and its
	// target, keeping clear of it by less the closer it gets and the slower it
	// slides.  It brakes to land on a curve that leaves it a share of
	// the engine's spare push, and climbs back if it's below the floor.
	clear := clearance * max(0, min(1, max((math.Abs(dx)-4)/30, (math.Abs(vx)-0.15)/0.2)))
	floor := g.peak(l.X, c.target) - clear
	over := clear == 0
	h := floor - (l.Y + FootDrop)
	var wantVY float64
	if h <= 0 {
		wantVY = max(-0.6, h*0.03)
	} else {
		room := sk.brake * (Thrust - Gravity)
		wantVY = min(sk.descent, math.Sqrt(sk.touch*sk.touch+2*room*max(0, h-margin)))
	}

	// The push wanted from the engine, per tick: sideways (+ is right)
	// and upward.
	push := (wantVX - vx) * 0.05
	lift := max(0, Gravity-(wantVY-vy)*0.15)

	lean := math.Atan2(push, max(lift, Gravity/2))
	// Close to the ground it straightens up to land.
	below := min(g.GroundY(l.X-12), g.GroundY(l.X), g.GroundY(l.X+12)) - (l.Y + FootDrop)
	most := sk.lean * max(0, min(1, (below-10)/30))
	lean = max(-most, min(most, lean))
	var cmd command
	switch {
	case angle < lean-Turn/2:
		cmd.turn = 1
	case angle > lean+Turn/2:
		cmd.turn = -1
	}

	// The engine runs for as much of the wanted push as lies along the
	// lander.  While traveling it may lift more than wanted, to steer,
	// but never enough to climb.
	sin, cos := math.Sincos(l.Angle)
	along := push*sin + lift*cos
	upto := lift
	if !over {
		upto = max(lift, Gravity)
	}
	demand := max(0, min(along, upto/max(0.3, cos))) / Thrust
	c.duty = min(1.5, c.duty+min(1, demand))
	if c.duty >= 1 {
		c.duty--
		cmd.fire = true
	}
	return cmd
}

// peak is the height of the highest ground between x0 and x1, with a
// lander's width to spare at either end.
func (g *Game) peak(x0, x1 float64) float64 {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	x0, x1 = x0-16, x1+16
	top := min(g.GroundY(x0), g.GroundY(x1))
	for _, pt := range g.Terrain {
		if pt[0] > x0 && pt[0] < x1 {
			top = min(top, pt[1])
		}
	}
	return top
}
