package bastion

import (
	"math"
	"math/rand/v2"

	"cybermat/game"
)

type skill struct {
	react  int     // ticks to settle on a new target after firing
	reread int     // ticks between fresh reads of where to aim
	miss   float64 // standard deviation of the aim, in units
	dead   float64 // how close the crosshair must be to fire
	picky  bool    // leaves alone missiles that can only hit ruins
}

var skills = []skill{
	game.Easy:   {react: 30, reread: 12, miss: 20, dead: 10},
	game.Normal: {react: 14, reread: 5, miss: 10, dead: 6, picky: true},
	game.Hard:   {react: 5, reread: 1, miss: 4, dead: 4, picky: true},
}

type CPU struct {
	player int
	skill  skill
	rng    *rand.Rand
	wait   int
	target int // missile ID being hunted, or 0
	err    [2]float64
	aim    [2]float64
	reread int
	// claimed is missiles already shot at, which are left to the shot.
	claimed map[int]bool
}

// Think picks the most pressing missile no shot is already meant for,
// steers the crosshair to where that missile will be when a shot from the
// near base could reach it, and fires once there.
func (c *CPU) Think(gg game.Game) game.Input {
	g := gg.(*Game)
	pl := &g.P[c.player]
	if c.claimed == nil {
		c.claimed = map[int]bool{}
	}
	var in game.Input
	if c.wait > 0 {
		c.wait--
		return in
	}
	m, ok := c.find(pl)
	if !ok {
		c.target = 0
		return in
	}
	if m.ID != c.target {
		c.target = m.ID
		c.err = [2]float64{c.rng.NormFloat64() * c.skill.miss, c.rng.NormFloat64() * c.skill.miss}
		c.reread = 0
	}
	if c.reread--; c.reread <= 0 {
		c.reread = c.skill.reread
		x, y := lead(pl, m)
		c.aim = [2]float64{x + c.err[0], y + c.err[1]}
	}

	dx, dy := c.aim[0]-pl.CX, c.aim[1]-pl.CY
	switch {
	case dx < -c.skill.dead:
		in.Held |= game.Left
	case dx > c.skill.dead:
		in.Held |= game.Right
	}
	switch {
	case dy < -c.skill.dead:
		in.Held |= game.Up
	case dy > c.skill.dead:
		in.Held |= game.Down
	}
	// It fires from the nearer base, or the other if that one can't.
	if b := pl.pickBase(pl.near()); in.Held == 0 && b >= 0 {
		in.Pressed = [2]game.Buttons{game.A, game.B}[b]
		c.claim(pl)
		c.target, c.wait = 0, c.skill.react
	}
	return in
}

// find is the missile to go after: of those worth a shot and not shot
// at, the one soonest to land.
func (c *CPU) find(pl *Player) (Missile, bool) {
	var best Missile
	soonest := math.Inf(1)
	for _, m := range pl.Missiles {
		if c.claimed[m.ID] || (c.skill.picky && !pl.standing(m.TX)) {
			continue
		}
		// Too low to reach in time is not worth chasing.
		if m.Y > Ground-CrossFloor-20 {
			continue
		}
		if t := (Ground - m.Y) / m.VY; t < soonest {
			best, soonest = m, t
		}
	}
	return best, !math.IsInf(soonest, 1)
}

// claim marks every missile the shot about to be fired should catch.
func (c *CPU) claim(pl *Player) {
	b := pl.pickBase(pl.near())
	t := math.Hypot(pl.CX-BaseX[b], pl.CY-(Ground-BaseH))/ShotSpeed + BlastGrow/2
	for _, m := range pl.Missiles {
		if math.Hypot(m.X+m.VX*t-pl.CX, m.Y+m.VY*t-pl.CY) < BlastR*0.75 {
			c.claimed[m.ID] = true
		}
	}
	c.claimed[c.target] = true
}

// lead is where to put the crosshair for m: where m will be once the
// crosshair has got there, a shot from the nearer base has flown there,
// and its blast has half swelled.
func lead(pl *Player, m Missile) (float64, float64) {
	x, y := m.X, m.Y
	for range 4 {
		travel := math.Hypot(x-pl.CX, y-pl.CY) / (CrossMax * 0.7)
		base := BaseX[0]
		if math.Abs(x-BaseX[1]) < math.Abs(x-BaseX[0]) {
			base = BaseX[1]
		}
		flight := math.Hypot(x-base, y-(Ground-BaseH)) / ShotSpeed
		t := travel + flight + BlastGrow/2
		x, y = m.X+m.VX*t, m.Y+m.VY*t
	}
	return max(0, min(Half, x)), max(CrossTop, min(Ground-CrossFloor, y))
}

// standing says whether a missile landing at x would hit anything still
// there.
func (pl *Player) standing(x float64) bool {
	for c, cx := range CityX {
		if pl.Cities[c] && math.Abs(x-cx) <= CityW/2 {
			return true
		}
	}
	for b, bx := range BaseX {
		if pl.Bases[b] && math.Abs(x-bx) <= BaseW/2 {
			return true
		}
	}
	return false
}
