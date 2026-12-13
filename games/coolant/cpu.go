package coolant

import (
	"math/rand/v2"

	"cybermat/game"
)

type skill struct {
	think int     // ticks spent looking at a new piece before moving
	move  int     // ticks between presses
	blur  float64 // standard deviation of the error in judging a placement
}

var skills = []skill{
	game.Easy:   {think: 12, move: 8, blur: 3},
	game.Normal: {think: 12, move: 6, blur: 1.5},
	game.Hard:   {think: 4, move: 4, blur: 0.5},
}

// IdleLook is how long a CPU with nothing useful to do waits before
// looking again.
const IdleLook = 30

// QuotaBonus is how much better than any other a piece is judged that
// takes a solo pipe to its quota.
const QuotaBonus = 50.0

// Slack is how much worse than the best kind a piece may be judged and
// still be laid on the pipe, and SoloSlack the same in a solo round,
// where a long pipe needn't be the longest and any that holds will do.
const (
	Slack     = 4.0
	SoloSlack = 8.0
)

type CPU struct {
	player int
	skill  skill
	rng    *rand.Rand

	piece   int // which piece of the queue the plan is for, counting from 1
	wait    int
	planned bool
	idle    bool
	target  spot
}

// Think decides where each new piece should go once it has had a look at
// it: on the end of its pipe, if the piece fits there well enough, or
// somewhere out of the way if not.  Then it steers the cursor there a
// press at a time and lays the piece.
func (c *CPU) Think(gg game.Game) game.Input {
	g := gg.(*Game)
	pl := &g.P[c.player]
	if pl.Spilled || g.Rush {
		return game.Input{}
	}
	if pl.Next+1 != c.piece {
		c.piece, c.wait, c.planned = pl.Next+1, c.skill.think/2+c.rng.IntN(c.skill.think+1), false
	}
	if c.wait > 0 {
		c.wait--
		return game.Input{}
	}
	if c.planned && !c.idle && !g.placeable(c.player, c.target.X, c.target.Y) {
		c.planned = false
	}
	if !c.planned {
		c.target, c.idle = c.plan(g)
		c.planned = true
	}
	if c.idle {
		c.planned, c.wait = false, IdleLook
		return game.Input{}
	}

	var press game.Buttons
	switch t := c.target; {
	case pl.CX < t.X:
		press = game.Right
	case pl.CX > t.X:
		press = game.Left
	case pl.CY < t.Y:
		press = game.Down
	case pl.CY > t.Y:
		press = game.Up
	case pl.Busy > 0:
		return game.Input{}
	default:
		press = game.A
	}
	c.wait = c.skill.move - 1
	return game.Input{Pressed: press}
}

// link is a cell on a pipe and the side the coolant comes into it by.
type link struct {
	X, Y int
	In   Dir
}

// run is where a player's pipe leads from where the coolant is now: the
// pieces already laid that it will go through, in order, then the head,
// the cell it reaches next.  The head is open if a piece could be laid
// there to carry the pipe on; if not, the pipe is bound to spill there.
type run struct {
	ahead []link
	head  link
	open  bool
}

// follow traces the pipe on grid from flow f, in the layout of g.
func (g *Game) follow(grid *Grid, f Flow) run {
	var r run
	type channel struct {
		x, y int
		ch   uint8
	}
	seen := map[channel]bool{}
	if f.In != 0 {
		ch, _, _ := through(grid[f.Y][f.X].Kind, f.In)
		seen[channel{f.X, f.Y, ch}] = true
	}
	x, y, out := f.X, f.Y, f.Out
	for {
		step := steps[out]
		x, y = x+step[0], y+step[1]
		r.head = link{x, y, out.opposite()}
		if !inside(x, y) || g.Layout[y][x] != Open {
			return r
		}
		cell := grid[y][x]
		ch, next, ok := through(cell.Kind, r.head.In)
		if !ok {
			r.open = cell.Full == 0 && (f.In == 0 || x != f.X || y != f.Y)
			return r
		}
		if cell.Full&ch != 0 || seen[channel{x, y, ch}] {
			return r
		}
		seen[channel{x, y, ch}] = true
		r.ahead = append(r.ahead, r.head)
		out = next
	}
}

// plan picks where to lay the next piece, or says there's no use laying
// any.
func (c *CPU) plan(g *Game) (spot, bool) {
	pl := &g.P[c.player]
	r := g.follow(&pl.Grid, pl.Flow)
	// A pipe headed nowhere can be turned by replacing the last piece of
	// it the coolant hasn't reached.
	if !r.open && len(r.ahead) > 0 {
		r.head, r.ahead, r.open = r.ahead[len(r.ahead)-1], r.ahead[:len(r.ahead)-1], true
	}
	if !r.open {
		return spot{}, true
	}
	head := spot{r.head.X, r.head.Y}

	kind := g.next(pl.Next)
	mine, fits := c.value(g, r, kind)
	best := mine
	for k := uint8(1); k < uint8(len(Kinds)); k++ {
		if v, ok := c.value(g, r, k); ok && (v > best || !fits) {
			best = v
		}
	}
	slack := Slack
	if g.solo {
		slack = SoloSlack
	}
	if fits && (mine >= best-slack || c.hurried(g, r)) {
		return head, false
	}
	return c.dump(g, r), false
}

// hurried says whether the coolant will reach the head of the pipe before
// there's time to put a piece aside and lay another there.
func (c *CPU) hurried(g *Game, r run) bool {
	pl := &g.P[c.player]
	left := (pl.Flow.Dur - pl.Flow.T) + len(r.ahead)*g.fillTicks()
	if g.Tick < Countdown {
		left += Countdown - g.Tick
	}
	trip := 2*(abs(pl.CX-r.head.X)+abs(pl.CY-r.head.Y)) + 6
	return left < trip*c.skill.move+c.skill.think
}

// value is how good a piece of kind k would be at the head of the pipe r,
// with some error: how many pieces it adds to the pipe, counting any
// already lying beyond it that it joins up, and, if the pipe goes on from
// there, how much room the pipe has to go on into.  ok is false if the
// piece can't take the coolant at all.
func (c *CPU) value(g *Game, r run, k uint8) (v float64, ok bool) {
	h := r.head
	_, out, ok := through(k, h.In)
	if !ok {
		return 0, false
	}
	grid := g.P[c.player].Grid
	grid[h.Y][h.X] = Pipe{Kind: k}
	on := g.follow(&grid, Flow{X: h.X, Y: h.Y, In: h.In, Out: out})
	v = 1 + float64(len(on.ahead))
	if g.solo && g.P[0].Filled+len(g.path())+int(v) >= SoloQuota {
		v += QuotaBonus
	} else if on.open {
		v++
		taken := map[spot]bool{{h.X, h.Y}: true}
		f := g.P[c.player].Flow
		taken[spot{f.X, f.Y}] = true
		for _, run := range [][]link{r.ahead, on.ahead} {
			for _, l := range run {
				taken[spot{l.X, l.Y}] = true
			}
		}
		v += float64(g.room(&grid, spot{on.head.X, on.head.Y}, taken))
	}
	return v + c.rng.NormFloat64()*c.skill.blur, true
}

// room counts the cells a pipe could still be laid through from start,
// going around those taken.
func (g *Game) room(grid *Grid, start spot, taken map[spot]bool) int {
	return len(g.reach(grid, start, taken))
}

// reach is the cells a pipe could still be laid through from start, going
// around those taken.
func (g *Game) reach(grid *Grid, start spot, taken map[spot]bool) map[spot]bool {
	seen := map[spot]bool{start: true}
	todo := []spot{start}
	for len(todo) > 0 {
		s := todo[0]
		todo = todo[1:]
		for _, step := range steps {
			n := spot{s.X + step[0], s.Y + step[1]}
			if seen[n] || taken[n] || !inside(n.X, n.Y) || g.Layout[n.Y][n.X] != Open || grid[n.Y][n.X].Full != 0 {
				continue
			}
			seen[n] = true
			todo = append(todo, n)
		}
	}
	return seen
}

// dump picks a cell to put an unwanted piece in: empty, best somewhere
// the pipe can no longer reach, or else away from its head and against
// walls, where it's least likely to need to go; and not too far to walk
// the cursor to.
func (c *CPU) dump(g *Game, r run) spot {
	pl := &g.P[c.player]
	taken := map[spot]bool{}
	f := pl.Flow
	taken[spot{f.X, f.Y}] = true
	for _, l := range r.ahead {
		taken[spot{l.X, l.Y}] = true
	}
	reach := g.reach(&pl.Grid, spot{r.head.X, r.head.Y}, taken)
	taken[spot{r.head.X, r.head.Y}] = true
	var pick spot
	top, first := 0.0, true
	for y := range Rows {
		for x := range Cols {
			s := spot{x, y}
			if taken[s] || !g.placeable(c.player, x, y) {
				continue
			}
			score := 2*float64(abs(x-r.head.X)+abs(y-r.head.Y)) - float64(abs(x-pl.CX)+abs(y-pl.CY)) + c.rng.NormFloat64()*2
			for _, step := range steps {
				if nx, ny := x+step[0], y+step[1]; !inside(nx, ny) || g.Layout[ny][nx] != Open {
					score += 1.5
				}
			}
			if !reach[s] {
				score += 20
			}
			if pl.Grid[y][x].Kind != Empty {
				score -= 100
			}
			if first || score > top {
				pick, top, first = s, score, false
			}
		}
	}
	return pick
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
