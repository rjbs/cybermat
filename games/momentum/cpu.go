package momentum

import (
	"math/rand/v2"

	"cybermat/game"
)

type skill struct {
	think, spread int     // ticks it looks before each move: think, and up to spread more
	plans         bool    // it follows the quickest route to every gem, not the nearest gem
	slip          float64 // the chance of a move made without thinking, safe but anywhere
	blunder       float64 // the chance of rolling onto a mine, where there's one to roll onto
	sloppy        bool    // it presses a diagonal's arrows a tick or two apart
}

var skills = []skill{
	game.Easy:   {think: 70, spread: 60, slip: 0.2, blunder: 0.06, sloppy: true},
	game.Normal: {think: 50, spread: 40, plans: true, slip: 0.12},
	game.Hard:   {think: 30, spread: 20, plans: true},
}

type CPU struct {
	player int
	skill  skill
	rng    *rand.Rand

	wait   int          // ticks left before moving, or -1 if not yet counting
	second game.Buttons // a diagonal's second arrow, still to press
	route  []int        // the moves it has planned
	expect state        // and where it expects the ball to be when it makes the next
}

var arrows = [8]game.Buttons{
	N: game.Up, NE: game.Up | game.Right, E: game.Right, SE: game.Down | game.Right,
	S: game.Down, SW: game.Down | game.Left, WW: game.Left, NW: game.Up | game.Left,
}

// Think waits for the ball to come to rest, looks for a moment, and then
// presses the arrows for its next move: both at once for a diagonal, or,
// sloppily, one and then the other.
func (c *CPU) Think(gg game.Game) game.Input {
	g := gg.(*Game)
	pl := &g.P[c.player]
	if c.second != 0 {
		b := c.second
		c.second = 0
		return game.Input{Held: b, Pressed: b}
	}
	if !pl.Ready() {
		c.wait = -1
		return game.Input{}
	}
	if c.wait < 0 {
		c.wait = c.skill.think + c.rng.IntN(c.skill.spread+1)
	}
	if c.wait > 0 {
		c.wait--
		return game.Input{}
	}
	c.wait = -1
	b := arrows[c.choose(g, pl)]
	if c.skill.sloppy && b&(game.Up|game.Down) != 0 && b&(game.Left|game.Right) != 0 {
		first := b & (game.Up | game.Down)
		if c.rng.IntN(2) == 0 {
			first = b & (game.Left | game.Right)
		}
		c.second = b &^ first
		b = first
	}
	return game.Input{Held: b, Pressed: b}
}

// choose picks the direction of the next move: now and then a mine or a
// move at random, as the CPU's skill has it, and otherwise along its
// route, or towards the nearest gem.
func (c *CPU) choose(g *Game, pl *Player) int {
	here := spot{pl.X, pl.Y}
	var safe, fatal []int
	for d := range steps {
		switch m := g.Move(here, d); {
		case m.safe():
			safe = append(safe, d)
		case m.Fatal:
			fatal = append(fatal, d)
		}
	}
	if len(fatal) > 0 && c.rng.Float64() < c.skill.blunder {
		return fatal[c.rng.IntN(len(fatal))]
	}
	if len(safe) == 0 {
		return N
	}
	if c.rng.Float64() < c.skill.slip {
		c.route = nil
		return safe[c.rng.IntN(len(safe))]
	}
	if !c.skill.plans {
		return c.nearest(g, here, pl.Left)
	}
	now := pack(here, pl.Left)
	if len(c.route) == 0 || c.expect != now {
		c.route, _ = g.route(here, pl.Left, c.skill.think+c.skill.spread/2)
	}
	if len(c.route) == 0 {
		return c.nearest(g, here, pl.Left)
	}
	d := c.route[0]
	c.route = c.route[1:]
	m := g.Move(here, d)
	c.expect = pack(m.end(), pl.Left&^m.Gems)
	return d
}

// nearest is the first move of the fewest that collect at least one of
// the gems in left, starting from s; of moves that are as few, it takes
// the one collecting most.  There's always one, as generate makes boards.
func (c *CPU) nearest(g *Game, s spot, left uint16) int {
	first := map[spot]int{s: -1}
	ring := []spot{s}
	for len(ring) > 0 {
		var next []spot
		pick, most := -1, 0
		for _, at := range ring {
			for d := range steps {
				m := g.Move(at, d)
				if !m.safe() {
					continue
				}
				dir := first[at]
				if dir < 0 {
					dir = d
				}
				if n := popcount(m.Gems & left); n > most {
					pick, most = dir, n
				}
				if _, seen := first[m.end()]; !seen {
					first[m.end()] = dir
					next = append(next, m.end())
				}
			}
		}
		if pick >= 0 {
			return pick
		}
		ring = next
	}
	return N
}

func popcount(x uint16) int {
	n := 0
	for ; x != 0; x &= x - 1 {
		n++
	}
	return n
}
