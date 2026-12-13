// Package lightline is Lightline, a light-cycle duel after the light cycles
// in Tron (Bally Midway, 1982).
//
// Each player rides a cycle across a grid, leaving a solid trail behind.
// Running into a wall, either trail, or the other cycle's head loses; if
// both crash on the same step, the round is a tie.  The cycles speed up as
// the round goes on, and after fifteen seconds a wall closes in from the
// edge one ring of cells at a time, so that sooner or later someone must
// crash.
package lightline

import (
	"cybermat/game"
)

// The grid's cells are Cell units square in the client's play area.
const (
	Cols, Rows = 96, 58
	Cell       = 10

	// Speeds are in hundredths of a cell per second.  The cycles start at
	// StartSpeed and gain a cell per second every SpeedUpTicks.
	StartSpeed   = 2000
	SpeedUpTicks = 3 * game.TickHz

	// The wall closes ring 0, the cells along the edge, at CloseStart, and
	// another ring every CloseEvery ticks after.  Rings is how many there
	// are before the grid is filled.
	CloseStart = 15 * game.TickHz
	CloseEvery = 40
	Rings      = min(Cols, Rows) / 2

	Limit = 40 * game.TickHz
)

var Info = game.Info{
	Key:      "lightline",
	Name:     "Lightline",
	Goal:     "Outlast!",
	Controls: "↑/↓/←/→ turn your cycle",
	Original: "Tron (Bally Midway, 1982)",
	HowTo:    "Your cycle never stops, and leaves a solid wall of light behind it. Running into a wall, either trail, or the other cycle loses, so steer to make your rival crash first; if you both crash at once, it's a tie. The cycles speed up as the round goes on, and after fifteen seconds the arena's edge starts closing in, one ring at a time.",
	About:    "Tron was Bally Midway's 1982 arcade game based on the Disney film of the same year. It strung together four sub-games drawn from the movie, one of them the light-cycle race, in which each rider trails a wall and tries to box the other in. The light-cycle duel has been copied countless times since.",
	Limit:    Limit,
	New:      func(seed uint64, _ game.Options) game.Game { return New(seed) },
	CPU: func(g game.Game, player, skill int, seed uint64) game.CPU {
		return newCPU(player, skill, seed)
	},
}

// Dir is a heading on the grid.
type Dir int

const (
	North Dir = iota
	East
	South
	West
)

var (
	dx = [4]int{0, 1, 0, -1}
	dy = [4]int{-1, 0, 1, 0}
)

func (d Dir) reverse() Dir { return (d + 2) % 4 }

// What a grid cell holds.
const (
	empty uint8 = iota
	trail0
	trail1
	wall
)

type Cycle struct {
	X, Y int
	Dir  Dir
	// Queue holds turns tapped but not yet taken, at most two: one is
	// taken on each step.
	Queue []Dir
	// Corners are the cells where the trail turned, starting with where
	// the cycle started; the trail runs through them to the head.
	Corners [][2]int
	Dead    bool
}

type Game struct {
	Tick  int
	Steps int // how many times the cycles have moved
	// Grid holds each cell's contents, row by row.
	Grid   [Cols * Rows]uint8
	Cycles [2]Cycle
	Closed int // rings of wall closed in from the edge
	// travel accumulates speed every tick; the cycles step each time it
	// passes a whole cell.
	travel int
	result game.Result
	events []game.Event // what happened in the last Step
}

// travelPerCell is a cell's worth of travel: speeds are per second, and
// travel accumulates once per tick.
const travelPerCell = 100 * game.TickHz

// New starts the cycles point-symmetric about the grid's center, heading
// toward each other's half.  Nothing in the round is random, so the seed
// goes unused.
func New(seed uint64) *Game {
	g := &Game{}
	g.place(0, 12, 18, East)
	g.place(1, Cols-1-12, Rows-1-18, West)
	return g
}

// place puts player p's cycle at (x, y), heading d, with a fresh trail.
func (g *Game) place(p, x, y int, d Dir) {
	g.Cycles[p] = Cycle{X: x, Y: y, Dir: d, Corners: [][2]int{{x, y}}}
	g.Grid[index(x, y)] = trail0 + uint8(p)
}

func index(x, y int) int { return y*Cols + x }

// center is where in the play area the middle of cell column or row c
// lies.
func center(c int) float64 { return float64(c*Cell) + Cell/2 }

func inside(x, y int) bool { return x >= 0 && x < Cols && y >= 0 && y < Rows }

// ring is how far in from the grid's edge a cell lies: 0 for the cells
// along the edge.
func ring(x, y int) int { return min(x, y, Cols-1-x, Rows-1-y) }

// Speed is the cycles' speed at tick t, in hundredths of a cell per
// second.
func Speed(t int) int { return StartSpeed + t*100/SpeedUpTicks }

// ringsClosedBy is how many rings of wall have closed by tick t.
func ringsClosedBy(t int) int {
	if t < CloseStart {
		return 0
	}
	return min(Rings, (t-CloseStart)/CloseEvery+1)
}

var buttonDirs = []struct {
	b game.Buttons
	d Dir
}{{game.Up, North}, {game.Right, East}, {game.Down, South}, {game.Left, West}}

func (g *Game) Step(in [2]game.Input) {
	g.events = g.events[:0]
	if g.result.Done {
		return
	}
	g.Tick++
	for p := range g.Cycles {
		for _, bd := range buttonDirs {
			if in[p].Tapped(bd.b) {
				g.Cycles[p].turn(bd.d)
			}
		}
	}

	g.travel += Speed(g.Tick)
	if g.travel >= travelPerCell {
		g.travel -= travelPerCell
		g.move()
	}
	if n := ringsClosedBy(g.Tick); n > g.Closed {
		g.close(n)
	}
	for p, c := range g.Cycles {
		if c.Dead {
			g.events = append(g.events, game.Event{Kind: game.Destroyed, Player: p, X: center(c.X), Y: center(c.Y)})
		}
	}

	switch d := g.Cycles; {
	case d[0].Dead && d[1].Dead:
		g.result = game.Tie
	case d[0].Dead:
		g.result = game.Win(1)
	case d[1].Dead:
		g.result = game.Win(0)
	}
}

// turn queues a turn toward d, judged against the heading the cycle will
// have by then.  Going on straight or reversing isn't a turn.
func (c *Cycle) turn(d Dir) {
	last := c.Dir
	if n := len(c.Queue); n > 0 {
		last = c.Queue[n-1]
	}
	if d == last || d == last.reverse() || len(c.Queue) >= 2 {
		return
	}
	c.Queue = append(c.Queue, d)
}

// move steps both cycles a cell, each taking its next queued turn first.
// Both move at once, so a cycle crashes if the cell it enters was already
// filled before this step or if the other cycle enters the same cell.
func (g *Game) move() {
	g.Steps++
	var next [2][2]int
	for p := range g.Cycles {
		c := &g.Cycles[p]
		if len(c.Queue) > 0 {
			c.Dir = c.Queue[0]
			c.Queue = c.Queue[1:]
			c.Corners = append(c.Corners, [2]int{c.X, c.Y})
		}
		next[p] = [2]int{c.X + dx[c.Dir], c.Y + dy[c.Dir]}
		x, y := next[p][0], next[p][1]
		c.Dead = !inside(x, y) || g.Grid[index(x, y)] != empty
	}
	if next[0] == next[1] {
		g.Cycles[0].Dead, g.Cycles[1].Dead = true, true
	}
	for p := range g.Cycles {
		if c := &g.Cycles[p]; !c.Dead {
			c.X, c.Y = next[p][0], next[p][1]
			g.Grid[index(c.X, c.Y)] = trail0 + uint8(p)
		}
	}
}

// close fills the grid with wall out to n rings in, crashing any cycle
// whose head is caught in it.
func (g *Game) close(n int) {
	for y := range Rows {
		for x := range Cols {
			if ring(x, y) < n {
				g.Grid[index(x, y)] = wall
			}
		}
	}
	for p := range g.Cycles {
		if c := &g.Cycles[p]; ring(c.X, c.Y) < n {
			c.Dead = true
		}
	}
	g.Closed = n
}

func (g *Game) Result() game.Result { return g.result }

// Events reports each cycle that crashed in the last Step, where its head
// came to rest.  The round ends with the first crash, so none is reported
// twice.
func (g *Game) Events() []game.Event { return g.events }

// setup is what the renderer draws by, all round.
type setup struct {
	Cols int `json:"cols"`
	Rows int `json:"rows"`
	Cell int `json:"cell"`
}

func (g *Game) Setup() any { return setup{Cols: Cols, Rows: Rows, Cell: Cell} }

type view struct {
	// Trails are each cycle's trail as a line through cells, from where
	// it started through each corner to its head.
	Trails [2][][2]int `json:"trails"`
	Dead   [2]bool     `json:"dead"`
	Closed int         `json:"closed"`
	// Warn is set while the next ring of wall is about to close.
	Warn bool `json:"warn"`
	// Clock counts down to the wall's first closing, then to its last.
	Clock [2]int `json:"clock"`
}

const warnTicks = game.TickHz / 2

func (g *Game) View() any {
	v := view{Closed: g.Closed}
	for p, c := range g.Cycles {
		t := make([][2]int, 0, len(c.Corners)+1)
		v.Trails[p] = append(append(t, c.Corners...), [2]int{c.X, c.Y})
		v.Dead[p] = c.Dead
	}
	if g.Closed < Rings {
		v.Warn = ringsClosedBy(g.Tick+warnTicks) > g.Closed
	}
	if g.Tick < CloseStart {
		v.Clock = [2]int{g.Tick, CloseStart}
	} else {
		v.Clock = [2]int{g.Tick - CloseStart, (Rings - 1) * CloseEvery}
	}
	return v
}
