package ziggurat

import (
	"math"
	"math/rand/v2"

	"cybermat/game"
)

type skill struct {
	react int     // ticks it waits after landing before it hops again
	depth int     // how many hops ahead it plans
	miss  float64 // the chance a hop goes a random way, though not off the edge
	// wary is whether it reckons where hazards will have got to by the
	// time it lands, rather than only where they are now.
	wary  bool
	disc  bool // whether it rides a disc to get away from the chaser
	knock bool // whether it goes out of its way to knock the other player off
}

var skills = []skill{
	game.Easy:   {react: 14, depth: 2, miss: 0.15},
	game.Normal: {react: 5, depth: 3, miss: 0.04, wary: true, disc: true},
	game.Hard:   {react: 1, depth: 5, wary: true, disc: true, knock: true},
}

const (
	// fade is how much less a gain counts for each hop further off.
	fade = 0.85
	// What it reckons a fall and a hazard cost it, in cubes.
	fallCost  = 30.0
	sparkCost = 6.0
	catchCost = 14.0
	escape    = 6.0 // what a disc is worth with the chaser on its heels
	knockGain = 3.0
)

type CPU struct {
	player int
	skill  skill
	rng    *rand.Rand
	wait   int
}

// Think waits out its reaction time after each landing, and then picks
// the way to hop by looking a few hops ahead, or stays put a moment if
// every way is worse than waiting.
func (c *CPU) Think(gg game.Game) game.Input {
	g := gg.(*Game)
	me := g.Players[c.player]
	if !me.Standing() || me.Stun > 0 {
		c.wait = c.skill.react
		return game.Input{}
	}
	if c.wait > 0 {
		c.wait--
		return game.Input{}
	}
	d := c.choose(g, me)
	if d == None {
		c.wait = 3
		return game.Input{}
	}
	b := d.Button()
	return game.Input{Held: b, Pressed: b}
}

// choose is the way to hop from where the CPU stands, or None to stay a
// moment.
func (c *CPU) choose(g *Game, me Player) Dir {
	if c.rng.Float64() < c.skill.miss {
		var ok []Dir
		for d := range Dir(4) {
			if me.Cell.Step(d).On() {
				ok = append(ok, d)
			}
		}
		return ok[c.rng.IntN(len(ok))]
	}
	best, way := -c.danger(g, me.Cell, HopTicks)-0.5, None
	for d := range Dir(4) {
		v := c.walk(g, me.Cell, d, 0, c.skill.depth, g.Cubes) + c.rng.Float64()*0.01
		if v > best {
			best, way = v, d
		}
	}
	return way
}

// walk is what hopping way d from cell `from` is worth, k hops into the
// plan with left hops to go, with the cubes coloured as given: what the
// landing gains, less what it risks, and the best of the hops after.
func (c *CPU) walk(g *Game, from Cell, d Dir, k, left int, cubes [N]int) float64 {
	to := from.Step(d)
	arrive := (k+1)*(HopTicks+c.skill.react) - c.skill.react
	if !to.On() {
		for s, disc := range Discs {
			if to != disc || g.Discs[s] > arrive || !c.skill.disc {
				continue
			}
			if c.chased(g) {
				return escape
			}
			return 0
		}
		return -fallCost
	}
	v := c.paint(&cubes, to) - c.danger(g, to, arrive)
	if o := g.Players[1-c.player]; k == 0 && c.skill.knock && o.Standing() && o.Cell == to && o.Shield < arrive {
		v += knockGain
	}
	if left <= 1 {
		return v + fade*c.tail(to, cubes)
	}
	best := math.Inf(-1)
	for d := range Dir(4) {
		best = max(best, c.walk(g, to, d, k+1, left-1, cubes))
	}
	return v + fade*best
}

// paint is what landing on cell `to` gains the CPU, in how far ahead of
// its opponent it gets, and colours it in cubes as the landing would.
func (c *CPU) paint(cubes *[N]int, to Cell) float64 {
	i := to.Index()
	switch cubes[i] {
	case c.player:
		return 0
	case -1:
		cubes[i] = c.player
		return 1
	}
	if TakeHops > 1 {
		cubes[i] = -1
		return 1
	}
	cubes[i] = c.player
	return 2
}

// tail is a little for being near cubes still to be had, so that with
// nothing in reach it makes for some.
func (c *CPU) tail(at Cell, cubes [N]int) float64 {
	near := -1
	for r := range Rows {
		for col := 0; col <= r; col++ {
			cell := Cell{r, col}
			if cubes[cell.Index()] == c.player {
				continue
			}
			if d := Dist(at, cell); near < 0 || d < near {
				near = d
			}
		}
	}
	if near < 0 {
		return 0
	}
	return -0.1 * float64(near)
}

// chased says whether the chaser is after the CPU and close.
func (c *CPU) chased(g *Game) bool {
	me := g.Players[c.player]
	for _, h := range g.Hazards {
		if h.Kind == Chaser && h.Prey == c.player && h.Fall == 0 && Dist(h.Cell, me.Cell) <= 3 {
			return true
		}
	}
	return false
}

// hops is how many hops hazard h will have started, after the one it's
// on, within t ticks.
func hops(h Hazard, t int) int {
	var first int
	switch {
	case h.Drop > 0:
		first = h.Drop + rest(h.Kind)
	case h.Hop > 0:
		first = HazardHop - h.Hop + rest(h.Kind)
	default:
		first = h.Rest
	}
	if t < first {
		return 0
	}
	return 1 + (t-first)/(HazardHop+rest(h.Kind))
}

// danger is what the CPU risks standing on cell at t ticks from now,
// from sparks and the chaser.  Wary, it reckons where they can have got
// to by then; otherwise it only shuns where they are.
func (c *CPU) danger(g *Game, cell Cell, t int) float64 {
	risk := 0.0
	for _, h := range g.Hazards {
		if h.Fall > 0 {
			continue
		}
		n := 0
		if c.skill.wary {
			n = hops(h, t)
		}
		switch h.Kind {
		case Spark:
			row := cell[0] - h.Cell[0]
			if (row == n || row == n-1 || cell == h.At()) && cell[1] >= h.Cell[1] && cell[1]-h.Cell[1] <= max(row, 0) {
				risk += sparkCost
			}
		case Chaser:
			reach := 1
			if h.Prey == c.player || h.Prey < 0 {
				reach = n + 1
			}
			if Dist(h.Cell, cell) <= reach {
				risk += catchCost
			}
		}
	}
	return risk
}
