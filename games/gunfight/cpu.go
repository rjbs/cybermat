package gunfight

import (
	"math"
	"math/rand/v2"

	"circuitduel/game"
)

type skill struct {
	react   int     // ticks between fresh plans, and before an incoming shot is noticed
	read    float64 // standard deviation of the read of the opponent's y, when planning
	tol     float64 // how far from the opponent's center a shot may look to arrive and still be taken
	trigger float64 // chance per tick of taking a shot that looks good
	dodge   float64 // chance of trying to dodge each incoming shot
}

var skills = []skill{
	game.Easy:   {react: 30, read: 34, tol: 34, trigger: 0.06, dodge: 0.45},
	game.Normal: {react: 12, read: 14, tol: 22, trigger: 0.25, dodge: 0.9},
	game.Hard:   {react: 5, read: 5, tol: 14, trigger: 0.4, dodge: 0.97},
}

// Planning tries standing places this far apart.
const planStep = 12.0

type CPU struct {
	player int
	skill  skill
	rng    *rand.Rand
	wait   int
	// Where it means to stand and how it means to aim, as last planned.
	x, y float64
	aim  int
	// seen counts the opponent's shots it has noticed being fired, and
	// dodging says whether it will try to dodge the latest.
	seen    int
	dodging bool
}

func newCPU(g *Game, player int, sk skill, rng *rand.Rand) *CPU {
	m := g.Men[player]
	return &CPU{player: player, skill: sk, rng: rng, x: m.X, y: m.Y, aim: m.Aim}
}

// Think dodges an incoming bullet if it has noticed it and means to, and
// otherwise walks to the nearest place from which a straight or glancing
// shot would reach the opponent, as last read, through the cover.  It
// fires whenever its gun, as it points now, would hit the opponent where
// they stand.
func (c *CPU) Think(gg game.Game) game.Input {
	g := gg.(*Game)
	me, them := g.Men[c.player], g.Men[1-c.player]
	if g.fired[1-c.player] != c.seen {
		c.seen = g.fired[1-c.player]
		c.dodging = c.rng.Float64() < c.skill.dodge
	}
	if c.wait--; c.wait <= 0 {
		c.wait = c.skill.react
		c.plan(g)
	}

	x, y := c.x, c.y
	if b := g.Bullets[1-c.player]; b != nil && c.dodging && b.Age >= c.skill.react {
		if by, ok := flight(*b, &g.Cover, me.X); ok && math.Abs(by-me.Y) < clear {
			y = escape(by, me.Y)
		}
	}

	var in game.Input
	in.Held = steer(me.X, x, game.Left, game.Right) | steer(me.Y, y, game.Up, game.Down)
	if me.Aim != c.aim {
		in.Pressed |= game.B
	}
	if g.Bullets[c.player] == nil && me.Shots > 0 && c.rng.Float64() < c.skill.trigger {
		if by, ok := flight(Muzzle(me, c.player), &g.Cover, them.X); ok && math.Abs(by-them.Y) <= c.skill.tol {
			in.Pressed |= game.A
		}
	}
	return in
}

// A bullet arriving within clear of a gunfighter's center is worth
// dodging.
const clear = BodyH/2 + BulletR + 14

// escape is the nearest y to y0 that stands clear of a bullet arriving at
// by, without running into the top or bottom of the arena.
func escape(by, y0 float64) float64 {
	up, down := by-clear-2, by+clear+2
	switch {
	case up < EdgeY:
		return down
	case down > H-EdgeY:
		return up
	case y0-up < down-y0:
		return up
	}
	return down
}

// steer holds less or more to move from at toward to.
func steer(at, to float64, less, more game.Buttons) game.Buttons {
	switch d := to - at; {
	case d < -Speed/2:
		return less
	case d > Speed/2:
		return more
	}
	return 0
}

// plan picks where to stand and how to aim: of every place along its
// current line and each aim, the one nearest to hand (counting the taps to
// swing the gun around) from which a shot reaches the opponent's line
// close to where it reads the opponent to be.  If there's no such place,
// it wanders to a new spot to look from.  Once the confines widen, it
// presses forward.
func (c *CPU) plan(g *Game) {
	me, them := g.Men[c.player], g.Men[1-c.player]
	read := them.Y + c.rng.NormFloat64()*c.skill.read
	best := math.Inf(1)
	for aim := range 3 {
		swing := float64((aim-me.Aim+3)%3) * Speed * 4
		for y := EdgeY; y <= H-EdgeY; y += planStep {
			m := me
			m.Y, m.Aim = y, aim
			by, ok := flight(Muzzle(m, c.player), &g.Cover, them.X)
			if !ok || math.Abs(by-read) > BodyH/2 {
				continue
			}
			if cost := math.Abs(y-me.Y) + swing; cost < best {
				best, c.y, c.aim = cost, y, aim
			}
		}
	}
	if math.IsInf(best, 1) && math.Abs(c.y-me.Y) < planStep {
		c.x = Ahead(c.player, NearX+c.rng.Float64()*(g.Reach()-NearX))
		c.y = EdgeY + c.rng.Float64()*(H-2*EdgeY)
	}
	if g.Reach() > FarX {
		c.x = Ahead(c.player, g.Reach())
	}
}

// flight follows b as it would fly through the cover as it stands, until
// it crosses x, and gives its y there.  It's false if the cover or the end
// of the arena would stop the bullet first.
func flight(b Bullet, cover *Cover, x float64) (float64, bool) {
	for !b.gone() {
		was := b.X
		b.move()
		if (was-x)*(b.X-x) <= 0 {
			return b.Y, true
		}
		if _, _, ok := cover.Block(b.X, b.Y); ok {
			return 0, false
		}
	}
	return 0, false
}
