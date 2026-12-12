package cycles

import (
	"math/rand/v2"
	"slices"

	"circuitduel/game"
)

type skill struct {
	// sight is how many cells clear ahead are enough to ride on without
	// thinking; 0 means every step is thought about.
	sight int
	// wander is the chance, on a step not thought about, of thinking
	// anyway.
	wander float64
	// horizon is how far ahead, in ticks, the closing wall is foreseen.
	horizon int
	// reach caps how many cells a flood fill counts; 0 is no cap.
	reach int
	// territory counts only the cells this cycle would reach before the
	// other, rather than all it could reach.
	territory bool
	// wary shies away from cells the other cycle could also enter next.
	wary bool
	// noise blurs each move's score, as a fraction of it.
	noise float64
	// blunder is the chance of taking any safe move instead of the best.
	blunder float64
}

var skills = []skill{
	game.Easy:   {sight: 2, wander: 0.04, horizon: 15, reach: 120, noise: 0.3, blunder: 0.06},
	game.Normal: {wander: 0, horizon: 50, wary: true, noise: 0.08, blunder: 0.01},
	game.Hard:   {horizon: 90, territory: true, wary: true, noise: 0.03},
}

type CPU struct {
	player int
	skill  skill
	rng    *rand.Rand
	steps  int // the game's step count when this CPU last looked

	// Scratch for flood fills.  A cell's distance in dist is valid only
	// where its mark is the latest fill's; in odist, where its omark is
	// ofill, the fill made from the other cycle.
	mark, omark [Cols * Rows]int
	dist, odist [Cols * Rows]int
	fill, ofill int
	queue       []int
	// open marks the cells a fill may cross: empty and not soon walled.
	open [Cols * Rows]bool
	// ostarts are where the other cycle can go next.  region is the latest
	// fill from a candidate move, and room how much it was worth.
	ostarts      []int
	region, room int
}

func newCPU(player, sk int, seed uint64) *CPU {
	return &CPU{player: player, skill: skills[sk], rng: rand.New(rand.NewPCG(seed, 2)), steps: -1}
}

const straightBias = 0.2

var dirButtons = [4]game.Buttons{North: game.Up, East: game.Right, South: game.Down, West: game.Left}

// Think picks a heading once per step: of going straight or turning
// either way, whichever leaves the most room, judged by a flood fill of
// the cells the cycle could still reach from there.  It taps that way if
// it isn't the way the cycle already goes.  The wall about to close is
// counted as closed already, so the cycle gets out of its way.  A lazy
// CPU, with some sight, rides on without thinking while the way ahead is
// clear.
func (c *CPU) Think(gg game.Game) game.Input {
	g := gg.(*Game)
	me := &g.Cycles[c.player]
	if g.Steps == c.steps || len(me.Queue) > 0 {
		return game.Input{}
	}
	c.steps = g.Steps
	closing := ringsClosedBy(g.Tick + c.skill.horizon)

	if c.skill.sight > 0 && c.clearAhead(g, me, closing) && c.rng.Float64() >= c.skill.wander {
		return game.Input{}
	}

	for i := range c.open {
		c.open[i] = g.Grid[i] == empty && rings[i] >= closing
	}
	op := &g.Cycles[1-c.player]
	c.ostarts = opponentStarts(g, op)
	c.ofill, c.region = 0, 0
	best, bestScore := me.Dir, -1.0
	var safe []Dir
	for _, d := range []Dir{me.Dir, (me.Dir + 1) % 4, (me.Dir + 3) % 4} {
		x, y := me.X+dx[d], me.Y+dy[d]
		if !inside(x, y) || g.Grid[index(x, y)] != empty {
			continue
		}
		safe = append(safe, d)
		score := c.score(g, x, y, op)
		if d == me.Dir {
			// On an open board every way leads to about the same room,
			// and noise alone would pick, so the cycle would zig-zag.
			// Favoring straight by more than the noise keeps it on a
			// line until turning really gains room, as a player rides.
			score *= 1 + straightBias
		}
		if score > bestScore {
			best, bestScore = d, score
		}
	}
	if len(safe) > 0 && c.rng.Float64() < c.skill.blunder {
		best = safe[c.rng.IntN(len(safe))]
	}
	if best == me.Dir {
		return game.Input{}
	}
	return game.Input{Held: dirButtons[best], Pressed: dirButtons[best]}
}

// clearAhead says whether the next sight cells straight ahead are open.
func (c *CPU) clearAhead(g *Game, me *Cycle, closing int) bool {
	x, y := me.X, me.Y
	for range c.skill.sight {
		x, y = x+dx[me.Dir], y+dy[me.Dir]
		if blocked(g, x, y, closing) {
			return false
		}
	}
	return true
}

// blocked says whether a cell is off the grid, filled, or will be walled
// by the time `closing` rings have closed.
func blocked(g *Game, x, y, closing int) bool {
	return !inside(x, y) || g.Grid[index(x, y)] != empty || ring(x, y) < closing
}

// score rates moving into (x, y): the room there, blurred by noise, with
// small preferences folded in.
func (c *CPU) score(g *Game, x, y int, op *Cycle) float64 {
	room := c.roomAt(index(x, y))
	if c.skill.reach > 0 {
		room = min(room, c.skill.reach)
	}
	score := float64(room)

	// Hugging walls and trails fills space without cutting it into
	// pockets, so among equals prefer the cell with more filled
	// neighbours.
	for d := range Dir(4) {
		if blocked(g, x+dx[d], y+dy[d], 0) {
			score += 0.5
		}
	}
	if !c.open[index(x, y)] {
		score /= 2
	}
	if c.skill.wary && abs(x-op.X)+abs(y-op.Y) == 1 {
		// Both entering the cell is a crash for both: better than a sure
		// loss, worse than nearly anything else.
		score /= 4
	}
	return score * (1 + c.skill.noise*c.rng.NormFloat64())
}

// roomAt counts the room a cycle would have in cell i: every open cell it
// could reach from there or, with territory, only those it could reach
// before the other cycle.
//
// Fills are the bulk of the CPU's work, so they're spared where the
// answer is already known.  Two moves into the same region reach the
// same cells, so one fill does for both; and a region the other cycle
// can't get into is all territory, so its distances needn't be compared.
func (c *CPU) roomAt(i int) int {
	if c.region > 0 && c.mark[i] == c.region {
		return c.room
	}
	c.region = c.flood([]int{i}, &c.mark, &c.dist)
	c.room = len(c.queue)
	if !c.skill.territory || !slices.ContainsFunc(c.ostarts, func(j int) bool { return c.mark[j] == c.region }) {
		return c.room
	}
	// Distances differ from move to move, so this region mustn't be
	// reused.
	c.region = 0
	mine := slices.Clone(c.queue)
	if c.ofill == 0 {
		c.ofill = c.flood(c.ostarts, &c.omark, &c.odist)
	}
	room := 0
	for _, j := range mine {
		if c.omark[j] != c.ofill || c.dist[j] < c.odist[j] {
			room++
		}
	}
	return room
}

// opponentStarts are the open cells the other cycle could enter next.
func opponentStarts(g *Game, op *Cycle) []int {
	var starts []int
	for d := range Dir(4) {
		if x, y := op.X+dx[d], op.Y+dy[d]; inside(x, y) && g.Grid[index(x, y)] == empty {
			starts = append(starts, index(x, y))
		}
	}
	return starts
}

// flood does a breadth-first fill from starts over open cells, marking
// each cell it reaches with a new fill number and writing its distance
// into dist, and returns that fill number.  The cells reached are left in
// c.queue.  The starts themselves count as reached even if the closing
// wall will take them, so a cycle on the ring about to close can still
// see its way inward.
func (c *CPU) flood(starts []int, mark, dist *[Cols * Rows]int) int {
	c.fill++
	c.queue = c.queue[:0]
	for _, s := range starts {
		if mark[s] != c.fill {
			mark[s], dist[s] = c.fill, 0
			c.queue = append(c.queue, s)
		}
	}
	for head := 0; head < len(c.queue); head++ {
		i := c.queue[head]
		for _, j := range neighbours[i] {
			if j >= 0 && c.open[j] && mark[j] != c.fill {
				mark[j], dist[j] = c.fill, dist[i]+1
				c.queue = append(c.queue, j)
			}
		}
	}
	return c.fill
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// rings holds each cell's ring, and neighbours each cell's four
// neighbours by heading, or -1 off the grid, so that flood fills needn't
// work them out again for every cell they cross.
var (
	rings      [Cols * Rows]int
	neighbours [Cols * Rows][4]int
)

func init() {
	for y := range Rows {
		for x := range Cols {
			i := index(x, y)
			rings[i] = ring(x, y)
			for d := range Dir(4) {
				neighbours[i][d] = -1
				if nx, ny := x+dx[d], y+dy[d]; inside(nx, ny) {
					neighbours[i][d] = index(nx, ny)
				}
			}
		}
	}
}
