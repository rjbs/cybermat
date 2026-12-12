package simon

import (
	"math"
	"math/rand/v2"

	"cybermat/game"
)

type skill struct {
	// span is the length of sequence this player gets wrong half the
	// time, and spread how gradually that chance climbs around it.
	span, spread float64
	// press is the mean ticks between presses, and jitter how far either
	// way one may stray from it.  The first press of a sequence takes
	// start ticks more.
	press, jitter, start int
}

var skills = []skill{
	game.Easy:   {span: 6.5, spread: 0.9, press: 24, jitter: 8, start: 14},
	game.Normal: {span: 9, spread: 0.9, press: 18, jitter: 6, start: 10},
	game.Hard:   {span: 11, spread: 0.9, press: 13, jitter: 4, start: 6},
}

type CPU struct {
	player int
	skill  skill
	rng    *rand.Rand
	// round is one more than the sequence round it has planned for, so
	// that 0 is none yet.
	round int
	slip  int // the note it will get wrong, or -1
	wait  int
}

// Think repeats the sequence a note at a time, reading it from the game
// rather than listening, but remembering it imperfectly: as each sequence
// begins, it decides whether this one is too long for it, the likelier
// the longer it is, and if so at which note it will slip.
func (c *CPU) Think(gg game.Game) game.Input {
	g := gg.(*Game)
	pl := &g.P[c.player]
	if g.Phase != Repeating || pl.Done || pl.Out {
		return game.Input{}
	}
	if c.round != g.Round+1 {
		c.round = g.Round + 1
		c.slip = -1
		if c.rng.Float64() < c.failChance(g.Len) {
			c.slip = c.rng.IntN(g.Len)
		}
		c.wait = c.skill.start + c.gap()
	}
	if c.wait--; c.wait > 0 {
		return game.Input{}
	}
	c.wait = c.gap()
	pad := g.seq[pl.Progress]
	if pl.Progress == c.slip {
		pad = (pad + 1 + c.rng.IntN(Pads-1)) % Pads
	}
	return game.Input{Held: padButtons[pad], Pressed: padButtons[pad]}
}

// failChance is how likely this CPU is to get a sequence of n notes
// wrong: a logistic curve, even at its span.
func (c *CPU) failChance(n int) float64 {
	return 1 / (1 + math.Exp((c.skill.span-float64(n))/c.skill.spread))
}

func (c *CPU) gap() int {
	return c.skill.press - c.skill.jitter + c.rng.IntN(2*c.skill.jitter+1)
}
