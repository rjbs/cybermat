// Package momentum is Momentum, a gem-collecting race after Inertia, from
// Simon Tatham's Portable Puzzle Collection.
//
// Each player has a board of their own, side by side, laid out alike: the
// same walls, stops, mines and gems, and the ball at the same start.  The
// ball moves in any of eight directions and, once moving, slides until a
// wall or the edge is in its way or it comes onto a stop.  It picks up
// every gem it passes over.  A ball that passes over a mine is destroyed
// and, after a moment, put back where its last move began, with the gems
// it had kept.  First to collect every gem wins; at the limit, whoever has
// more wins, or failing that whoever got to that many first.
//
// Alone, a player has every gem to collect before a shorter limit, and
// Lives balls to do it with: the last of them lost to a mine loses the round.
package momentum

import (
	"math"
	"math/rand/v2"
	"strings"

	"cybermat/game"
)

// A board is Cols by Rows cells, Gems of them with gems on.
const (
	Cols, Rows = 10, 8
	Gems       = 10

	// Each cell of a new board is a wall, a stop or a mine with these
	// chances, and otherwise empty.
	WallChance = 0.14
	StopChance = 0.12
	MineChance = 0.09

	// A board is redrawn unless the fewest moves that collect every gem
	// from the start is in this range.
	MinMoves, MaxMoves = 10, 17

	// A sliding ball covers SlideStep of a cell's CellSteps a tick: 24
	// cells a second.
	CellSteps = 5
	SlideStep = 2

	// ChordTicks is how long after the first arrow pressed a move waits
	// for a second arrow to join it and make it a diagonal.
	ChordTicks = 5

	RespawnTicks = 75 // after hitting a mine

	Limit = 45 * game.TickHz

	// A solo player has Lives balls, and SoloLimit ticks to collect
	// every gem with them: there's no one to race, so the clock is the
	// rival.
	Lives     = 3
	SoloLimit = 24 * game.TickHz
)

// The boards are drawn Cell pixels to a cell, BoardTop pixels down the
// play area and BoardInset pixels in from its sides.  Only at and the
// setup turn cells into pixels.
const (
	W          = 960.0 // the play area's width
	Cell       = 40.0
	BoardTop   = 150.0
	BoardInset = 50.0
)

var Info = game.Info{
	Key:      "momentum",
	Name:     "Momentum",
	Goal:     "Collect!",
	Controls: "arrows roll the ball; two arrows together roll it diagonally",
	Original: "Inertia (Simon Tatham's Portable Puzzle Collection)",
	HowTo:    "Roll your ball in any of eight directions; once moving, it slides until a wall stops it or it comes onto a stop. Collect every gem it passes over, and avoid the mines: passing over one wrecks the ball and puts it back where the move began. First to collect every gem wins. Alone, collect them all with three balls before a shorter clock runs out.",
	About:    "Inertia is one of the puzzles in Simon Tatham's Portable Puzzle Collection, a free set of small one-player logic games that runs on many platforms and in web browsers. Each level is a grid of gems, mines, walls and stopping squares, and the challenge is to plan slides that collect every gem without crossing a mine. Tatham's version is based on an earlier game by Ben Olmstead.",
	Limit:    Limit,
	Solo:     true,
	Halves:   true,
	New: func(seed uint64, opt game.Options) game.Game {
		g := New(seed)
		g.untimed = opt.Untimed
		if opt.Solo {
			g.goSolo()
		}
		return g
	},
	CPU: func(g game.Game, player, skill int, seed uint64) game.CPU {
		return &CPU{player: player, skill: skills[skill], rng: rand.New(rand.NewPCG(seed, 2)), wait: -1}
	},
}

// What fills a cell of the layout, each written in the setup as the
// character at its place in Kinds.  The start is a stop.
const (
	Blank = iota
	Wall
	Stop
	Mine
)

const Kinds = ".#o*"

// The eight directions, clockwise from north, and the step each takes.
const (
	N = iota
	NE
	E
	SE
	S
	SW
	WW
	NW
)

var steps = [8][2]int{{0, -1}, {1, -1}, {1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}}

type spot struct {
	X int `json:"x"`
	Y int `json:"y"`
}

func inside(x, y int) bool { return x >= 0 && x < Cols && y >= 0 && y < Rows }

// Slide is where a move from some cell in some direction takes the ball:
// the cells it passes into, in order, the last where it ends up.  It ends
// on a mine if Fatal, on a stop if Stopped, and otherwise against a wall
// or the edge.  Gems is the gems it passes over, as a set of their
// indices.  A move with no path goes nowhere.
type Slide struct {
	Path    []spot
	Fatal   bool
	Stopped bool
	Gems    uint16
}

// Board is what's fixed for the round, and the same for both players.
type Board struct {
	Layout [Rows][Cols]uint8
	Start  spot
	Gems   []spot
	gemAt  [Rows][Cols]int8 // the index of the gem in each cell, or -1
	moves  [Rows][Cols][8]Slide
}

func newBoard(layout [Rows][Cols]uint8, start spot, gems []spot) *Board {
	b := &Board{Layout: layout, Start: start, Gems: gems}
	for y := range b.gemAt {
		for x := range b.gemAt[y] {
			b.gemAt[y][x] = -1
		}
	}
	for i, s := range gems {
		b.gemAt[s.Y][s.X] = int8(i)
	}
	for y := range Rows {
		for x := range Cols {
			for d := range steps {
				b.moves[y][x][d] = b.slide(x, y, d)
			}
		}
	}
	return b
}

func (b *Board) slide(x, y, d int) Slide {
	var s Slide
	for {
		x, y = x+steps[d][0], y+steps[d][1]
		if !inside(x, y) || b.Layout[y][x] == Wall {
			return s
		}
		s.Path = append(s.Path, spot{x, y})
		if i := b.gemAt[y][x]; i >= 0 {
			s.Gems |= 1 << i
		}
		switch b.Layout[y][x] {
		case Mine:
			s.Fatal = true
			return s
		case Stop:
			s.Stopped = true
			return s
		}
	}
}

// Move is where a move from s in direction d takes the ball.
func (b *Board) Move(s spot, d int) Slide { return b.moves[s.Y][s.X][d] }

// safe says whether a move goes somewhere and survives it.
func (sl Slide) safe() bool { return len(sl.Path) > 0 && !sl.Fatal }

func (sl Slide) end() spot { return sl.Path[len(sl.Path)-1] }

// reach is every cell the ball can come to rest in from s by safe moves,
// s included.
func (b *Board) reach(s spot) map[spot]bool {
	seen := map[spot]bool{s: true}
	todo := []spot{s}
	for len(todo) > 0 {
		at := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		for d := range steps {
			if m := b.Move(at, d); m.safe() && !seen[m.end()] {
				seen[m.end()] = true
				todo = append(todo, m.end())
			}
		}
	}
	return seen
}

// generate lays out a board.  A layout is kept only if wherever the ball
// can get to from the start, it can get back from, so that no move strands
// it, however foolish; and if there are enough empty cells along safe
// moves to put the gems in.  The gems are put in some of those, and the
// board is kept if the fewest moves that collect them all is reasonable.
func generate(rng *rand.Rand) *Board {
	for {
		var layout [Rows][Cols]uint8
		for y := range Rows {
			for x := range Cols {
				switch r := rng.Float64(); {
				case r < WallChance:
					layout[y][x] = Wall
				case r < WallChance+StopChance:
					layout[y][x] = Stop
				case r < WallChance+StopChance+MineChance:
					layout[y][x] = Mine
				}
			}
		}
		start := spot{rng.IntN(Cols), rng.IntN(Rows)}
		layout[start.Y][start.X] = Stop
		b := newBoard(layout, start, nil)

		reach := b.reach(start)
		var open []spot
		passed := map[spot]bool{}
		trapped := false
		for y := range Rows {
			for x := range Cols {
				s := spot{x, y}
				if !reach[s] {
					continue
				}
				if !b.reach(s)[start] {
					trapped = true
				}
				for d := range steps {
					m := b.Move(s, d)
					if !m.safe() {
						continue
					}
					for _, c := range m.Path {
						if !passed[c] && layout[c.Y][c.X] == Blank {
							passed[c] = true
							open = append(open, c)
						}
					}
				}
			}
		}
		if trapped || len(open) < Gems*3/2 {
			continue
		}
		var gems []spot
		for _, i := range rng.Perm(len(open))[:Gems] {
			gems = append(gems, open[i])
		}
		b = newBoard(layout, start, gems)
		if r, ok := b.route(start, b.all(), 1<<16); ok && len(r) >= MinMoves && len(r) <= MaxMoves {
			return b
		}
	}
}

// all is the set of every gem on the board.
func (b *Board) all() uint16 { return uint16(1)<<len(b.Gems) - 1 }

type Player struct {
	X, Y int // the cell the ball is in, or was last at the middle of
	// Move is the direction the ball is sliding, or -1 if it's at rest;
	// Step is how far along the slide's path it is, and Prog how far,
	// in CellSteps, past the middle of the cell it's in.
	Move, Step, Prog int
	// Home is where the ball last set off from, and goes back to when
	// destroyed.  Dead counts down the ticks till then.
	Home spot
	Dead int
	Left uint16 // the gems not yet collected
	Got  int
	At   int // the tick Got last went up
	// Lives is how many balls a solo player has left, this one included;
	// in a duel there's no end to them, and it's 0.
	Lives int

	// A move is decided by chord, the arrows pressed in the chordT ticks
	// since the first of them, and waits in Queued, if the ball is busy,
	// till it can be made.  Queued is -1 if there's none.
	chord  game.Buttons
	chordT int
	Queued int
	haul   int // gems collected in the current slide
}

// resting says whether the ball is still and alive.
func (pl *Player) resting() bool { return pl.Move < 0 && pl.Dead == 0 }

// Ready says whether the ball is resting with no move begun or
// waiting.
func (pl *Player) Ready() bool { return pl.resting() && pl.chord == 0 && pl.Queued < 0 }

type Game struct {
	*Board
	Tick    int
	P       [2]Player
	result  game.Result
	events  []game.Event // what happened in the last Step
	solo    bool         // whether only player 0 rolls, against the clock
	untimed bool         // set for a solo round with no clock (Options.Untimed)
}

func New(seed uint64) *Game {
	return newGame(generate(rand.New(rand.NewPCG(seed, 1))))
}

func newGame(b *Board) *Game {
	g := &Game{Board: b}
	for p := range g.P {
		g.P[p] = Player{X: b.Start.X, Y: b.Start.Y, Move: -1, Home: b.Start, Left: b.all(), Queued: -1}
	}
	return g
}

// goSolo readies a solo round: player 0 alone, with Lives balls.
func (g *Game) goSolo() {
	g.solo = true
	g.P[0].Lives = Lives
}

func (g *Game) Step(in [2]game.Input) {
	g.events = g.events[:0]
	if g.result.Done {
		return
	}
	g.Tick++
	for p := range g.P {
		if g.solo && p == 1 {
			continue
		}
		pl := &g.P[p]
		if pl.Dead > 0 {
			if pl.Dead--; pl.Dead == 0 {
				pl.X, pl.Y = pl.Home.X, pl.Home.Y
			}
			continue
		}
		g.control(p, in[p])
		if pl.resting() && pl.Queued >= 0 {
			g.start(p, pl.Queued)
			pl.Queued = -1
		}
		if pl.Move >= 0 {
			g.roll(p)
		}
	}
	g.result = g.decide()
}

// chordDirs is the direction of each pair of arrows, by the vertical one
// (none, Up, Down) and the horizontal one (none, Left, Right).
var chordDirs = [3][3]int{{-1, WW, E}, {N, NW, NE}, {S, SW, SE}}

// control gathers player p's arrows into a move.  The first arrow pressed
// opens a chord, and any arrow pressed in the next ChordTicks ticks joins
// it.  The chord is decided as soon as it holds a vertical and a
// horizontal arrow, which is a diagonal, or else when its time is up.  So
// a lone arrow moves ChordTicks ticks after it's pressed, and two pressed
// near enough together move diagonally, whichever came first.  Opposite
// arrows cancel each other, so Up and Down together are nothing.  The move
// is queued, to be made when the ball is next at rest; a later one
// replaces it.
func (g *Game) control(p int, in game.Input) {
	pl := &g.P[p]
	arrows := in.Pressed & (game.Up | game.Down | game.Left | game.Right)
	if pl.chord == 0 && arrows == 0 {
		return
	}
	if pl.chord == 0 {
		pl.chordT = 0
	}
	pl.chord |= arrows
	pl.chordT++
	v, h := axis(pl.chord, game.Up, game.Down), axis(pl.chord, game.Left, game.Right)
	if (v == 0 || h == 0) && pl.chordT <= ChordTicks {
		return
	}
	if d := chordDirs[v][h]; d >= 0 {
		pl.Queued = d
	}
	pl.chord = 0
}

// axis is which of a pair of opposite arrows b holds: 0 for neither or
// both, 1 for the first, 2 for the second.
func axis(b, first, second game.Buttons) int {
	switch b & (first | second) {
	case first:
		return 1
	case second:
		return 2
	}
	return 0
}

// start sets player p's ball sliding in direction d, if it can go that
// way at all.
func (g *Game) start(p, d int) {
	pl := &g.P[p]
	here := spot{pl.X, pl.Y}
	if len(g.Move(here, d).Path) == 0 {
		return
	}
	pl.Move, pl.Step, pl.Prog, pl.Home, pl.haul = d, 0, 0, here, 0
}

// roll moves player p's ball along its slide for a tick, and deals with
// each cell it reaches the middle of.  Only the first gem of a slide is
// reported, so that a slide through a row of them makes one sound.
func (g *Game) roll(p int) {
	pl := &g.P[p]
	if pl.Prog += SlideStep; pl.Prog < CellSteps {
		return
	}
	pl.Prog -= CellSteps
	sl := g.Move(pl.Home, pl.Move)
	c := sl.Path[pl.Step]
	pl.X, pl.Y = c.X, c.Y
	pl.Step++
	if i := g.gemAt[c.Y][c.X]; i >= 0 && pl.Left&(1<<i) != 0 {
		if pl.haul++; pl.haul == 1 {
			g.event(game.Score, p, float64(c.X)+0.5, float64(c.Y)+0.5)
		}
		pl.Left &^= 1 << i
		pl.Got, pl.At = pl.Got+1, g.Tick
	}
	if pl.Step < len(sl.Path) {
		return
	}
	d := pl.Move
	pl.Move, pl.Prog = -1, 0
	switch {
	case sl.Fatal:
		pl.Dead, pl.Queued, pl.chord = RespawnTicks, -1, 0
		if g.solo {
			pl.Lives--
		}
		g.event(game.Destroyed, p, float64(c.X)+0.5, float64(c.Y)+0.5)
	case !sl.Stopped:
		g.event(game.Bounce, p, float64(c.X)+0.5+float64(steps[d][0])/2, float64(c.Y)+0.5+float64(steps[d][1])/2)
	}
}

// decide ends the round once someone has every gem, or at the limit: more
// gems wins, then getting to that many first.
func (g *Game) decide() game.Result {
	a, b := g.P[0], g.P[1]
	all := len(g.Gems)
	if g.solo {
		return g.decideSolo()
	}
	switch {
	case a.Got < all && b.Got < all && g.Tick < Limit:
		return game.Ongoing
	case a.Got != b.Got:
		return game.Win(boolInt(b.Got > a.Got))
	case a.At != b.At:
		return game.Win(boolInt(b.At < a.At))
	}
	return game.Tie
}

// decideSolo ends a solo round: every gem wins it, and the last ball lost,
// or the solo limit, loses it.
func (g *Game) decideSolo() game.Result {
	pl := g.P[0]
	switch {
	case pl.Got == len(g.Gems):
		return game.Win(0)
	case pl.Lives == 0 || g.timeUp(SoloLimit):
		return game.Beaten
	}
	return game.Ongoing
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (g *Game) Result() game.Result { return g.result }

// at is where x, y, counted in cells from the top left corner of player
// p's board, is in the play area.
func at(p int, x, y float64) (float64, float64) {
	return boardX(p) + x*Cell, BoardTop + y*Cell
}

// boardX is where the left edge of player p's board is.
func boardX(p int) float64 {
	if p == 0 {
		return BoardInset
	}
	return W - BoardInset - Cols*Cell
}

// event notes that something happened to or by player p at x, y on their
// board, counted in cells.
func (g *Game) event(kind string, p int, x, y float64) {
	px, py := at(p, x, y)
	g.events = append(g.events, game.Event{Kind: kind, Player: p, X: px, Y: py})
}

func (g *Game) Events() []game.Event { return g.events }

// setup is what the renderer draws by, all round.  The layout is a string
// a row, a character a cell as in Kinds; gems are listed in the order the
// view's sets of them number them.
type setup struct {
	Cols         int        `json:"cols"`
	Rows         int        `json:"rows"`
	Cell         float64    `json:"cell"`
	Top          float64    `json:"top"`
	BoardX       [2]float64 `json:"boardX"`
	Layout       []string   `json:"layout"`
	Start        spot       `json:"start"`
	Gems         []spot     `json:"gems"`
	Dirs         [8][2]int  `json:"dirs"`
	RespawnTicks int        `json:"respawnTicks"`
	Lives        int        `json:"lives,omitempty"` // a solo player's balls, in a solo round
}

func (g *Game) Setup() any {
	s := setup{
		Cols: Cols, Rows: Rows, Cell: Cell, Top: BoardTop,
		BoardX: [2]float64{boardX(0), boardX(1)},
		Start:  g.Start, Gems: g.Gems, Dirs: steps, RespawnTicks: RespawnTicks,
	}
	if g.solo {
		s.Lives = Lives
	}
	for _, row := range g.Layout {
		var sb strings.Builder
		for _, c := range row {
			sb.WriteByte(Kinds[c])
		}
		s.Layout = append(s.Layout, sb.String())
	}
	return s
}

type playerView struct {
	// X and Y are the ball's cell, counted from the board's top left,
	// fractional while it slides.
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Move int     `json:"move"` // the direction it's sliding, as setup.dirs orders them, or -1
	Home spot    `json:"home"` // where it will be put back if destroyed
	Dead int     `json:"dead"` // ticks till it's put back, 0 if it's whole
	// Left is the gems not yet collected, bit i for setup.gems[i].
	Left  uint16 `json:"left"`
	Got   int    `json:"got"`
	Lives int    `json:"lives,omitempty"` // balls left, in a solo round
}

type view struct {
	Players [2]playerView `json:"players"`
	Solo    bool          `json:"solo,omitempty"` // only player 0 is playing
	// Clock is the ticks gone and the ticks there are, in a solo round,
	// whose limit isn't the round's.
	Clock []int `json:"clock,omitempty"`
}

func (g *Game) View() any {
	v := view{Solo: g.solo}
	if g.solo {
		v.Clock = []int{g.Tick, SoloLimit}
	}
	for p := range g.P {
		pl := &g.P[p]
		x, y := float64(pl.X), float64(pl.Y)
		if pl.Move >= 0 {
			k := float64(pl.Prog) / CellSteps
			x += float64(steps[pl.Move][0]) * k
			y += float64(steps[pl.Move][1]) * k
		}
		v.Players[p] = playerView{
			X: round2(x), Y: round2(y), Move: pl.Move, Home: pl.Home, Dead: pl.Dead,
			Left: pl.Left, Got: pl.Got, Lives: pl.Lives,
		}
	}
	return v
}

func round2(x float64) float64 { return math.Round(x*100) / 100 }

// timeUp says whether a solo round's clock, limit ticks long, has run
// out.  A round with no clock never runs out.
func (g *Game) timeUp(limit int) bool {
	return !g.untimed && g.Tick >= limit
}
