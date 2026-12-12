package patchbay

import (
	"math/rand/v2"

	"cybermat/game"
)

type skill struct {
	look   int     // ticks spent working out how a tile goes before turning it
	scan   int     // ticks spent choosing the next tile to go to
	move   int     // ticks between presses
	slip   float64 // chance of turning a tile the wrong way
	wander float64 // standard deviation, in cells, of misjudging which tile is nearest
	// stray is how many cells further a tile that can't yet be wired to
	// the source may be and still be gone to first.
	stray float64
}

var skills = []skill{
	game.Easy:   {look: 46, scan: 24, move: 10, slip: 0.15, wander: 2, stray: 1.5},
	game.Normal: {look: 32, scan: 16, move: 8, slip: 0.08, wander: 1, stray: 3},
	game.Hard:   {look: 18, scan: 10, move: 6, slip: 0.03, wander: 0.4, stray: 4},
}

type CPU struct {
	player int
	skill  skill
	rng    *rand.Rand

	wait    int
	target  int // the tile it's making for, or -1
	studied bool
}

// Think goes to the nearest tile that isn't turned to match the tree the
// board was cut from, by its own reckoning of nearest, wrapping around the
// edges as the cursor does, and preferring one that would light when put
// right.  It looks at the tile a while and turns it the
// shorter way into place, now and then the wrong way, which it then sees
// and puts right.  A straight tile is in place either way up.
func (c *CPU) Think(gg game.Game) game.Input {
	g := gg.(*Game)
	pl := &g.P[c.player]
	if pl.Solved != 0 {
		return game.Input{}
	}
	if c.wait > 0 {
		c.wait--
		return game.Input{}
	}
	if c.target < 0 || g.mask(c.player, c.target) == g.Answer[c.target] {
		c.target, c.studied = c.pick(g), false
		c.wait = c.jitter(c.skill.scan)
		return game.Input{}
	}

	tx, ty := c.target%Cols, c.target/Cols
	var press game.Buttons
	switch {
	case pl.CX != tx:
		press = game.Left
		if fwd := (tx - pl.CX + Cols) % Cols; fwd <= Cols-fwd {
			press = game.Right
		}
	case pl.CY != ty:
		press = game.Up
		if fwd := (ty - pl.CY + Rows) % Rows; fwd <= Rows-fwd {
			press = game.Down
		}
	case !c.studied:
		c.studied = true
		c.wait = c.jitter(c.skill.look)
		return game.Input{}
	default:
		press = game.A
		if turn(g.mask(c.player, c.target), 3) == g.Answer[c.target] {
			press = game.B
		}
		if c.rng.Float64() < c.skill.slip {
			press ^= game.A | game.B
			c.wait = c.jitter(c.skill.look / 2)
		}
	}
	c.wait += c.skill.move - 1
	return game.Input{Pressed: press}
}

// jitter is about n ticks, give or take half.
func (c *CPU) jitter(n int) int {
	return n/2 + c.rng.IntN(n+1)
}

// pick is the tile out of place that seems nearest the cursor, counting
// those that wouldn't light if put right as further off, or -1 if there's
// none.
func (c *CPU) pick(g *Game) int {
	pl := &g.P[c.player]
	best, top := -1, 0.0
	for i := range Tiles {
		if g.mask(c.player, i) == g.Answer[i] {
			continue
		}
		d := float64(wrapped(i%Cols-pl.CX, Cols)+wrapped(i/Cols-pl.CY, Rows)) + c.rng.NormFloat64()*c.skill.wander
		if !c.ready(g, i) {
			d += c.skill.stray
		}
		if best < 0 || d < top {
			best, top = i, d
		}
	}
	return best
}

// ready says whether tile i would light if it were turned into place:
// it's lit already, or a lit tile in place has its wire to it.
func (c *CPU) ready(g *Game, i int) bool {
	pl := &g.P[c.player]
	if pl.Lit&(1<<i) != 0 {
		return true
	}
	x, y := i%Cols, i/Cols
	for d, step := range steps {
		nx, ny := x+step[0], y+step[1]
		if !inside(nx, ny) {
			continue
		}
		j := ny*Cols + nx
		if pl.Lit&(1<<j) != 0 && g.mask(c.player, j) == g.Answer[j] && g.Answer[j]&turn(1<<d, 2) != 0 {
			return true
		}
	}
	return false
}

// wrapped is how many steps it takes to go d along a line of n that wraps
// around.
func wrapped(d, n int) int {
	d = (d%n + n) % n
	return min(d, n-d)
}
