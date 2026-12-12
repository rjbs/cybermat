package flood

import (
	"math/rand/v2"

	"cybermat/game"
)

type skill struct {
	look  int     // ticks between fresh looks at the board
	move  int     // ticks between taps
	rest  int     // the least ticks from one flood to the next
	dally int     // up to this many more, at random
	blur  float64 // standard deviation of the error in judging a color, in cells
	ahead float64 // weight on the best flood that could follow
	deny  float64 // weight against the best flood left to the opponent
}

var skills = []skill{
	game.Easy:   {look: 40, move: 10, rest: 66, dally: 40, blur: 3},
	game.Normal: {look: 20, move: 6, rest: 44, dally: 24, blur: 1, ahead: 0.5},
	game.Hard:   {look: 8, move: 4, rest: Cooldown, dally: 8, blur: 0.3, ahead: 0.6, deny: 0.6},
}

type CPU struct {
	player int
	skill  skill
	rng    *rand.Rand

	target uint8
	look   int // ticks until the next look at the board
	wait   int // until the next tap
	rest   int // until it may flood again
}

// Think picks a color every so often, walks the selector to it a tap at a
// time, and floods once the cooldown and its own pace allow.
func (c *CPU) Think(gg game.Game) game.Input {
	g := gg.(*Game)
	if g.result.Done {
		return game.Input{}
	}
	c.look--
	c.rest--
	if c.wait > 0 {
		c.wait--
		return game.Input{}
	}
	if c.look <= 0 || !g.allowed(c.player, c.target) {
		c.target, c.look = c.choose(g), c.skill.look
	}
	pl := &g.P[c.player]
	var press game.Buttons
	switch {
	case pl.Sel != c.target:
		press = c.toward(g)
	case pl.Cool > 0 || c.rest > 0:
		return game.Input{}
	default:
		press = game.A
		c.look = 0
		c.rest = c.skill.rest + c.rng.IntN(c.skill.dally+1)
	}
	c.wait = c.skill.move - 1
	return game.Input{Pressed: press}
}

// toward is the button that moves the selector toward the target the
// shorter way around the allowed colors.
func (c *CPU) toward(g *Game) game.Buttons {
	var allowed []uint8
	for _, col := range order[c.player] {
		if g.allowed(c.player, col) {
			allowed = append(allowed, col)
		}
	}
	at, to := 0, 0
	for i, col := range allowed {
		if col == g.P[c.player].Sel {
			at = i
		}
		if col == c.target {
			to = i
		}
	}
	if fwd := (to - at + len(allowed)) % len(allowed); fwd <= len(allowed)-fwd {
		return game.Down
	}
	return game.Up
}

// choose picks the color that looks best to flood with: the cells it
// takes in, with some error, and for the better players the best flood
// it would leave to follow it, and the best it would leave the opponent.
// Flooding with a color also keeps the opponent from it, which is how
// denial works.
func (c *CPU) choose(g *Game) uint8 {
	p, q := c.player, 1-c.player
	var pick uint8
	best, first := 0.0, true
	for _, col := range order[p] {
		if !g.allowed(p, col) {
			continue
		}
		b := g.Board
		got := b.capture(p, col)
		b.take(p, col, got)
		v := float64(len(got))
		if c.skill.ahead > 0 {
			v += c.skill.ahead * float64(bestGain(&b, p, col, g.P[q].Color))
		}
		if c.skill.deny > 0 {
			v -= c.skill.deny * float64(bestGain(&b, q, g.P[q].Color, col))
		}
		v += c.rng.NormFloat64() * c.skill.blur
		if first || v > best {
			pick, best, first = col, v, false
		}
	}
	return pick
}

// bestGain is the most cells player p, colored mine, could take in with
// one flood on b while the opponent is colored theirs.
func bestGain(b *Board, p int, mine, theirs uint8) int {
	most := 0
	for col := range uint8(Colors) {
		if col != mine && col != theirs {
			most = max(most, len(b.capture(p, col)))
		}
	}
	return most
}
