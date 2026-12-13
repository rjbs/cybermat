package partition

import (
	"math"
	"math/rand/v2"

	"cybermat/game"
)

type skill struct {
	think int // ticks spent choosing a wall
	pause int // ticks it waits on its mark before building
	// look is how much of a wall's growth it checks for balls, 0 to 1:
	// below 1, it misses balls that would arrive late.
	look   float64
	margin float64 // clearance it wants between a ball and a growing wall, in cells
	blur   float64 // standard deviation of its error in valuing a wall, as a fraction
	stride int     // it considers every stride'th cell
}

var skills = []skill{
	game.Easy:   {think: 50, pause: 25, look: 0.4, margin: 0, blur: 0.8, stride: 3},
	game.Normal: {think: 40, pause: 15, look: 0.8, margin: 0, blur: 0.4, stride: 2},
	game.Hard:   {think: 24, pause: 10, look: 1, margin: 0.2, blur: 0.1, stride: 1},
}

// solo is how a CPU plays alone, where a broken wall costs a heart: it
// looks further ahead for balls before it builds.
func (s skill) solo() skill {
	s.look = min(1, s.look+0.1)
	return s
}

// Horizon is how many ticks ahead a CPU follows the balls.
const Horizon = 300

// Patience is how many ticks a CPU waits on its mark for a ball to clear
// before choosing again.
const Patience = 30

type target struct {
	x, y  int
	horiz bool
}

type CPU struct {
	player int
	skill  skill
	rng    *rand.Rand

	target   *target
	building bool
	wait     int // ticks spent thinking, or on the mark
}

// Think chooses a wall, steers the crosshair to its cell and turns it the
// right way, then builds once a last look says the balls will miss it.
// It chooses afresh whenever a wall of its own is finished or broken, since
// that changes the box.
func (c *CPU) Think(gg game.Game) game.Input {
	g := gg.(*Game)
	pl := &g.P[c.player]
	if c.building && pl.Wall == nil {
		c.target, c.wait = nil, 0
	}
	c.building = pl.Wall != nil

	if c.target == nil || pl.Grid[c.target.y][c.target.x] {
		if c.wait++; c.wait < c.skill.think {
			return game.Input{}
		}
		c.target, c.wait = c.choose(g), 0
		if c.target == nil {
			return game.Input{}
		}
	}

	var in game.Input
	t := c.target
	switch {
	case t.x < pl.CX:
		in.Held |= game.Left
	case t.x > pl.CX:
		in.Held |= game.Right
	}
	switch {
	case t.y < pl.CY:
		in.Held |= game.Up
	case t.y > pl.CY:
		in.Held |= game.Down
	}
	if pl.Horiz != t.horiz {
		in.Pressed |= game.B
	}
	if in.Held != 0 || in.Pressed != 0 || pl.Wall != nil || pl.Stun > 0 {
		return in
	}
	if c.wait++; c.wait < c.skill.pause {
		return in
	}
	w := Wall{X: t.x, Y: t.y, Horiz: t.horiz}
	paths := predict(pl.Balls, &pl.Grid, Horizon)
	if hit := c.hits(&pl.Grid, paths, w, 0); !hit[0] && !hit[1] {
		in.Pressed |= game.A
		c.target, c.wait = nil, 0
	} else if c.wait > c.skill.pause+Patience {
		c.target, c.wait = nil, c.skill.think
	}
	return in
}

// predict is where each of balls will be for the next n ticks, in a box
// that stays as gr is: paths[t][i] is ball i after t ticks.
func predict(balls []Ball, gr *Grid, n int) [][]Ball {
	paths := make([][]Ball, n)
	now := append([]Ball(nil), balls...)
	for t := range paths {
		paths[t] = append([]Ball(nil), now...)
		for i := range now {
			now[i].move(gr)
		}
	}
	return paths
}

// hits says which halves of w, started delay ticks from now, a ball would
// touch while they grow, as far as this CPU looks.
func (c *CPU) hits(gr *Grid, paths [][]Ball, w Wall, delay int) [2]bool {
	var hit [2]bool
	for h := range w.Halves {
		end := float64(w.reach(gr, h)) - 0.5
		ticks := int(math.Ceil(end / WallSpeed))
		look := int(math.Ceil(float64(ticks) * c.skill.look))
		for j := 1; j <= look && delay+j < len(paths) && !hit[h]; j++ {
			x0, y0, x1, y1 := w.rect(h, min(end, float64(j)*WallSpeed))
			for _, b := range paths[delay+j] {
				if b.touches(x0, y0, x1, y1, c.skill.margin) {
					hit[h] = true
					break
				}
			}
		}
	}
	return hit
}

// line is the cells a whole wall would fill along a row (or column), from
// a to b, and what the box would be with them filled: its regions'
// labels and sizes.
type line struct {
	a, b  int
	label *[Rows][Cols]int16
	sizes []int
}

// choose is the wall that rates highest: the cells it would capture over
// the ticks until it's done, counting only the halves the CPU expects to
// survive, and a stun as time lost.
func (c *CPU) choose(g *Game) *target {
	pl := &g.P[c.player]
	paths := predict(pl.Balls, &pl.Grid, Horizon)
	busy := pl.Stun
	if w := pl.Wall; w != nil {
		for h, hf := range w.Halves {
			if hf.State == Growing {
				left := float64(w.reach(&pl.Grid, h)) - 0.5 - hf.Len
				busy = max(busy, int(math.Ceil(left/WallSpeed)))
			}
		}
	}

	lines := map[[3]int]*line{}
	var best *target
	top := 0.0
	for y := range Rows {
		for x := range Cols {
			if pl.Grid[y][x] || (x+y)%c.skill.stride != 0 {
				continue
			}
			moves := max(abs(x-pl.CX), abs(y-pl.CY))
			delay := max(busy, max(0, moves-1)*CursorRepeat+1) + c.skill.pause
			if delay >= Horizon {
				continue
			}
			for _, horiz := range [2]bool{true, false} {
				w := Wall{X: x, Y: y, Horiz: horiz}
				score := c.rate(&pl.Grid, paths, w, delay, lines)
				score *= math.Exp(c.rng.NormFloat64() * c.skill.blur)
				if score > top {
					best, top = &target{x, y, horiz}, score
				}
			}
		}
	}
	return best
}

// rate is how much wall w is worth started delay ticks from now, in cells
// captured per tick.
func (c *CPU) rate(gr *Grid, paths [][]Ball, w Wall, delay int, lines map[[3]int]*line) float64 {
	hit := c.hits(gr, paths, w, delay)
	reach := [2]int{w.reach(gr, 0), w.reach(gr, 1)}
	ticks := int(math.Ceil((float64(max(reach[0], reach[1])) - 0.5) / WallSpeed))
	cost := float64(delay + ticks + 20)
	gain := 0
	switch {
	case hit[0] && hit[1]:
	case hit[0] || hit[1]:
		gain = reach[boolInt(hit[0])]
		cost += StunTicks
	default:
		ln := lineFor(gr, w, reach, lines)
		gain = ln.b - ln.a + 1
		live := make([]bool, len(ln.sizes))
		for _, b := range paths[min(len(paths)-1, delay+ticks)] {
			b.cells(func(x, y int) { live[ln.label[y][x]] = true })
		}
		for id, size := range ln.sizes[1:] {
			if !live[id+1] {
				gain += size
			}
		}
	}
	return float64(gain) / cost
}

// lineFor is the line that wall w would fill when whole, from lines if
// it's there already.
func lineFor(gr *Grid, w Wall, reach [2]int, lines map[[3]int]*line) *line {
	along, across := w.X, w.Y
	if !w.Horiz {
		along, across = w.Y, w.X
	}
	a := along - reach[0] + 1
	key := [3]int{boolInt(w.Horiz), across, a}
	if ln, ok := lines[key]; ok {
		return ln
	}
	ln := &line{a: a, b: along + reach[1] - 1}
	after := *gr
	for i := ln.a; i <= ln.b; i++ {
		if w.Horiz {
			after[across][i] = true
		} else {
			after[i][across] = true
		}
	}
	ln.label, ln.sizes = after.regions()
	lines[key] = ln
	return ln
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
