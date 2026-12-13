package recall

import (
	"math"
	"math/rand/v2"

	"cybermat/game"
)

type skill struct {
	think int // ticks spent looking before choosing a card
	move  int // ticks between presses
	// recall is how long, in seconds, a card seen is remembered before
	// it's even odds that it has been forgotten.
	recall float64
	// glance is the chance that a card shown face up while a solo board is
	// memorized is taken in.
	glance float64
}

var skills = []skill{
	game.Easy:   {think: 20, move: 8, recall: 8, glance: 0.4},
	game.Normal: {think: 16, move: 7, recall: 20, glance: 0.55},
	game.Hard:   {think: 10, move: 5, recall: 180, glance: 0.85},
}

type CPU struct {
	player int
	skill  skill
	rng    *rand.Rand

	// known is the faces of cards seen and not yet forgotten, each
	// recorded as one more than the face, so that 0 is a card unknown.
	known   [Cards]int
	looked  bool // whether it has looked since it was last locked out
	glanced bool // whether it has taken in a solo board shown to memorize
	wait    int
	planned bool
	target  int
}

// Think plays as a person would, from what's on its board for anyone to
// see.  It remembers the faces of cards it has seen turned up, forgetting
// each as time passes, the more so the less skilled it is.  Each time it
// may turn a card, it looks a moment, chooses one, steers the cursor
// there a press at a time, and turns it: one of a pair it knows if it
// knows one, the partner of the card already up if it knows that, and
// otherwise one it doesn't know.  Alone, it takes in only some of the
// board it's shown to memorize, as a person would.
func (c *CPU) Think(gg game.Game) game.Input {
	g := gg.(*Game)
	b := g.board(c.player)
	if g.solo && g.Tick < Preview+FlipTicks {
		c.memorize(b)
	} else {
		c.look(b)
	}
	if b.Locked {
		c.planned, c.looked = false, false
		return game.Input{}
	}
	if !c.looked {
		c.looked = true
		c.wait = c.skill.think/2 + c.rng.IntN(c.skill.think+1)
	}
	if c.wait > 0 {
		c.wait--
		return game.Input{}
	}
	if !c.planned || b.Cards[c.target].State != "down" {
		c.target, c.planned = c.plan(b), true
	}

	var press game.Buttons
	tx, ty := c.target%Cols, c.target/Cols
	switch dx, dy := (tx-b.Cursor.X+Cols)%Cols, (ty-b.Cursor.Y+Rows)%Rows; {
	case dx > 0 && dx <= Cols/2:
		press = game.Right
	case dx > 0:
		press = game.Left
	case dy > 0 && dy <= Rows/2:
		press = game.Down
	case dy > 0:
		press = game.Up
	default:
		press = game.A
		c.planned = false
	}
	c.wait = c.skill.move - 1
	return game.Input{Pressed: press}
}

// look takes in board b: the face of every card turned far enough to
// show it is remembered, the taken are put out of mind, and any other card
// remembered may be forgotten.
func (c *CPU) look(b playerView) {
	forget := 1 - math.Exp2(-1/(c.skill.recall*game.TickHz))
	for i, card := range b.Cards {
		switch {
		case card.State == "taken":
			c.known[i] = 0
		case card.State == "rising" && card.T < FlipTicks/2:
		case card.Face >= 0:
			c.known[i] = card.Face + 1
		case c.known[i] > 0 && c.rng.Float64() < forget:
			c.known[i] = 0
		}
	}
}

// memorize takes in board b, shown face up to memorize, the first time
// it's seen: each card's face is remembered only by chance.
func (c *CPU) memorize(b playerView) {
	if c.glanced {
		return
	}
	c.glanced = true
	for i, card := range b.Cards {
		if card.Face >= 0 && c.rng.Float64() < c.skill.glance {
			c.known[i] = card.Face + 1
		}
	}
}

// upCard is the card up on board b, waiting for its partner to be
// chosen, or -1 if there's none.
func upCard(b playerView) int {
	for i, card := range b.Cards {
		if card.State == "up" || card.State == "rising" {
			return i
		}
	}
	return -1
}

// plan chooses the next card to turn on board b.
func (c *CPU) plan(b playerView) int {
	down := func(i int) bool { return b.Cards[i].State == "down" }
	if up := upCard(b); up >= 0 {
		for i, f := range c.known {
			if i != up && down(i) && f == b.Cards[up].Face+1 {
				return i
			}
		}
	} else {
		best, far := -1, math.Inf(1)
		for i, f := range c.known {
			for j, g := range c.known {
				if i != j && f > 0 && f == g && down(i) && down(j) {
					if d := c.distance(b, i); d < far {
						best, far = i, d
					}
				}
			}
		}
		if best >= 0 {
			return best
		}
	}
	if i := c.nearest(b, func(i int) bool { return down(i) && c.known[i] == 0 }); i >= 0 {
		return i
	}
	return c.nearest(b, down)
}

// nearest is the card on board b closest to the cursor for which ok
// holds, give or take, or -1 if there's none.
func (c *CPU) nearest(b playerView, ok func(int) bool) int {
	best, far := -1, math.Inf(1)
	for i := range b.Cards {
		if ok(i) {
			if d := c.distance(b, i) + c.rng.Float64()*1.5; d < far {
				best, far = i, d
			}
		}
	}
	return best
}

// distance is how many presses it takes to move the cursor on board b to
// card i.
func (c *CPU) distance(b playerView, i int) float64 {
	dx := abs(i%Cols - b.Cursor.X)
	dy := abs(i/Cols - b.Cursor.Y)
	return float64(min(dx, Cols-dx) + min(dy, Rows-dy))
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
