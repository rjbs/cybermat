package gorillas

import (
	"math"
	"math/rand/v2"

	"circuitduel/game"
)

type skill struct {
	guess float64 // standard deviation of the first throw's power, as a share
	noise float64 // standard deviation added to each correction, as a share
	react int     // ticks from ready and aimed to throwing
}

var skills = []skill{
	game.Easy:   {guess: 0.2, noise: 0.07, react: 90},
	game.Normal: {guess: 0.15, noise: 0.04, react: 60},
	game.Hard:   {guess: 0.12, noise: 0.02, react: 30},
}

// The CPU aims the way a person might: it picks an angle, throws with
// roughly the power that would reach the opponent in still air, and after
// each miss nudges its power by how far long or short the charge landed.
// A charge stopped short by a tall building sends the angle up instead.
//
// What it learns is kept as a factor on the still-air power, so a change
// of angle keeps most of what it has learned about the wind.
type CPU struct {
	player int
	skill  skill
	rng    *rand.Rand
	angle  float64
	factor float64
	seen   int // how many of its own charges it has corrected for
	wait   int
}

func newCPU(g *Game, player int, sk skill, rng *rand.Rand) *CPU {
	return &CPU{
		player: player, skill: sk, rng: rng,
		angle:  45 + rng.Float64()*15,
		factor: 1 + rng.NormFloat64()*sk.guess,
		wait:   sk.react,
	}
}

func (c *CPU) Think(gg game.Game) game.Input {
	g := gg.(*Game)
	if g.Landed[c.player] != c.seen {
		c.seen = g.Landed[c.player]
		c.correct(g)
	}

	t := g.Throwers[c.player]
	power := max(MinPower, min(MaxPower, c.factor*stillAir(g, c.player, c.angle)))
	var in game.Input
	switch d := c.angle - t.Angle; {
	case d > AngleRate/2:
		in.Held |= Raise(c.player)
	case d < -AngleRate/2:
		in.Held |= Lower(c.player)
	}
	switch d := power - t.Power; {
	case d > PowerRate/2:
		in.Held |= game.Up
	case d < -PowerRate/2:
		in.Held |= game.Down
	}
	if in.Held != 0 || !g.Ready(c.player) {
		c.wait = c.skill.react
		return in
	}
	if c.wait--; c.wait <= 0 {
		in.Pressed = game.A
	}
	return in
}

// correct adjusts the aim after a charge has landed.  What it goes by is
// how far long or short the charge was where it came down past the
// opponent's height, as a person would judge it, not where it finally
// struck: a charge that sails over the opponent's head and falls into a
// low street lands far beyond, but was only a little long.
func (c *CPU) correct(g *Game) {
	hx, _ := g.Hand(c.player)
	ox, oy := g.Middle(1 - c.player)
	reach := math.Abs(ox - hx)
	x, rising := crossing(g.Trails[c.player], oy)
	long := (x - ox) * Dir(c.player)

	if long < -HitRadius && rising {
		// Struck something on the way up: throw higher.
		c.angle = min(70, c.angle+8+c.rng.Float64()*4)
	} else {
		// Reach goes about as the square of power, so half the shortfall,
		// damped, is the change to make.
		c.factor *= 1 - max(-0.15, min(0.15, 0.8*long/(2*reach)))
	}
	c.factor *= 1 + c.rng.NormFloat64()*c.skill.noise
}

// crossing finds the x where a charge's path first came down through
// height y.  If it never did, it gives the x where the path ended, and
// whether the charge was still rising then.
func crossing(trail [][2]int, y float64) (x float64, rising bool) {
	for i := 1; i < len(trail); i++ {
		a, b := trail[i-1], trail[i]
		ay, by := float64(a[1]), float64(b[1])
		if ay < y && by >= y {
			f := (y - ay) / (by - ay)
			return float64(a[0]) + f*float64(b[0]-a[0]), false
		}
	}
	n := len(trail)
	if n < 2 {
		return float64(trail[n-1][0]), true
	}
	return float64(trail[n-1][0]), trail[n-1][1] <= trail[n-2][1]
}

// stillAir is the launch speed that would carry player p's charge from
// their hand to the opponent's middle at angle degrees, with no wind and
// nothing in the way.
func stillAir(g *Game, p int, angle float64) float64 {
	hx, hy := g.Hand(p)
	ox, oy := g.Middle(1 - p)
	reach := math.Abs(ox - hx)
	drop := oy - hy
	a := angle * math.Pi / 180
	cos := math.Cos(a)
	// From x = v cos(a) t and y = -v sin(a) t + Gravity t²/2, the y at
	// which the charge crosses the opponent's x.
	return math.Sqrt(Gravity * reach * reach / (2 * cos * cos * (drop + reach*math.Tan(a))))
}
