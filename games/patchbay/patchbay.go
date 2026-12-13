// Package patchbay is Patchbay, a wiring race after Net, from Simon Tatham's
// Portable Puzzle Collection.
//
// Each player has a board of their own, side by side, dealt alike: a grid
// of tiles, each with stubs of wire running from its centre to some of its
// sides, and a source in the middle.  The tiles were cut from a tree of
// wire spanning the whole grid and then each turned at random.  Players
// move a cursor and turn tiles to join them up again, and every tile wired
// back to the source lights.  First to light every tile wins; at the
// limit, whoever has more lit wins, or failing that whoever got to that
// many first.
//
// Alone, a player lights every tile to win, before a shorter clock than
// the duel's unless the round is untimed.
package patchbay

import (
	"math/rand/v2"
	"strings"

	"cybermat/game"
)

const (
	Cols, Rows = 5, 5
	Tiles      = Cols * Rows

	// A new board is dealt again unless at least MinWrong of its tiles
	// need turning.
	MinWrong = 16

	// A held direction moves the cursor once, then again after AutoDelay
	// ticks and every AutoRepeat ticks after that.
	AutoDelay  = 12
	AutoRepeat = 5

	SpinTicks = 6 // a turned tile is drawn turning for this long

	Limit = 40 * game.TickHz

	// A solo player has SoloLimit ticks to light every tile: there's no
	// one to race, so the clock is the opponent, and a shorter one.
	SoloLimit = 25 * game.TickHz
)

// The boards are drawn Cell pixels to a cell, BoardTop pixels down the
// play area and BoardInset pixels in from its sides.  Events are placed by
// these, and the renderer is sent them in the setup.
const (
	W          = 960.0 // the play area's width
	Cell       = 64.0
	BoardTop   = 140.0
	BoardInset = 100.0
)

var Info = game.Info{
	Key:      "patchbay",
	Name:     "Patchbay",
	Goal:     "Connect!",
	Controls: "arrows move · Z turns right · X turns left · light every tile",
	Original: "Net (Simon Tatham's Portable Puzzle Collection)",
	HowTo:    "Your board is a grid of tiles, each carrying stubs of wire, with a source in the middle. The tiles were cut from one network spanning the grid, then each turned at random. Move your cursor and turn tiles to join them up again; every tile wired back to the source lights. First to light every tile wins. Alone, light the whole board before a shorter clock runs out.",
	About:    "Net is one of the puzzles in Simon Tatham's Portable Puzzle Collection, a free set of small one-player logic games that runs on many platforms and in web browsers. Every tile of the grid holds a piece of a network, scrambled by rotation, and you turn the tiles until every one is connected to the center. The same puzzle has appeared elsewhere under other names, such as NetWalk.",
	Limit:    Limit,
	Solo:     true,
	Halves:   true,
	New: func(seed uint64, opt game.Options) game.Game {
		g := New(seed)
		g.solo, g.untimed = opt.Solo, opt.Untimed
		return g
	},
	CPU: func(g game.Game, player, skill int, seed uint64) game.CPU {
		return &CPU{player: player, skill: skills[skill], rng: rand.New(rand.NewPCG(seed, 2)), target: -1}
	},
}

// The sides of a tile, as bits of a mask of the sides its wires run to.
const (
	North uint8 = 1 << iota
	East
	South
	West
)

// steps is the step across each side, in bit order.
var steps = [4][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}

// turn is mask turned k quarter turns clockwise.
func turn(mask uint8, k int) uint8 {
	k &= 3
	return (mask<<k | mask>>(4-k)) & 15
}

func inside(x, y int) bool { return x >= 0 && x < Cols && y >= 0 && y < Rows }

// Board is the mask of each tile, by index, y*Cols+x.
type Board [Tiles]uint8

// lit is the set of tiles on b joined to the tile at src by wires that
// meet, as bits by index.
func (b *Board) lit(src int) uint32 {
	on := uint32(1) << src
	todo := []int{src}
	for len(todo) > 0 {
		i := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		x, y := i%Cols, i/Cols
		for d, step := range steps {
			side := uint8(1) << d
			nx, ny := x+step[0], y+step[1]
			if b[i]&side == 0 || !inside(nx, ny) {
				continue
			}
			j := ny*Cols + nx
			if b[j]&turn(side, 2) == 0 || on&(1<<j) != 0 {
				continue
			}
			on |= 1 << j
			todo = append(todo, j)
		}
	}
	return on
}

func count(set uint32) int {
	n := 0
	for ; set != 0; set &= set - 1 {
		n++
	}
	return n
}

type Player struct {
	Turns  [Tiles]uint8 // quarter turns clockwise from the tile as dealt
	CX, CY int          // the cursor
	Lit    uint32       // the tiles joined to the source
	Count  int          // how many there are
	// CountAt is the tick Count last changed, and Solved the tick every
	// tile was lit, or 0.
	CountAt, Solved int
	// The tile last turned, which way (1 clockwise, -1 back), and how many
	// ticks are left of drawing it turning.
	SpinAt, SpinDir, Spin int
	held                  [4]int // ticks each direction has been held
}

type Game struct {
	Dealt  Board // each tile as dealt, the same for both players
	Answer Board // each tile as it was cut from the tree
	SX, SY int   // the source
	Tick   int
	P      [2]Player
	// solo is set when only player 0 plays: they win by lighting every
	// tile, and lose if the clock runs out first.
	solo    bool
	untimed bool // set for a solo round with no clock (Options.Untimed)
	result  game.Result
	events  []game.Event // what happened in the last Step
}

// New cuts a board from a random tree with the source at the centre,
// over and over until it has only the one way of wiring it up, and turns
// its tiles at random, over and over until enough are wrong.
func New(seed uint64) *Game {
	rng := rand.New(rand.NewPCG(seed, 1))
	g := &Game{SX: Cols / 2, SY: Rows / 2}
	src := g.source()
	for try := 0; ; try++ {
		answer, ok := grow(rng, src)
		if !ok {
			continue
		}
		g.Answer = answer
		if try >= MaxTries || solutions(&answer, src, 2) == 1 {
			break
		}
	}
	for {
		wrong := 0
		for i, m := range g.Answer {
			g.Dealt[i] = turn(m, rng.IntN(4))
			if g.Dealt[i] != m {
				wrong++
			}
		}
		if wrong >= MinWrong && g.Dealt.lit(src) != 1<<Tiles-1 {
			break
		}
	}
	for p := range g.P {
		pl := &g.P[p]
		pl.CX, pl.CY = g.SX, g.SY
		pl.Lit = g.Dealt.lit(src)
		pl.Count = count(pl.Lit)
	}
	return g
}

// MaxTries is how many trees New cuts looking for a board with one way of
// wiring it before it settles for the last.
const MaxTries = 500

func (g *Game) source() int { return g.SY*Cols + g.SX }

// grow makes a random tree spanning the grid from src, a branch at a
// time, each from a tile already on the tree to one not, and gives the
// wires of each tile.  No tile gets wires on all four sides, since such a
// tile can't be turned wrong.  ok is false if the tree gets stuck before
// it spans the grid.
func grow(rng *rand.Rand, src int) (b Board, ok bool) {
	var on [Tiles]bool
	on[src] = true
	type branch struct{ from, side int }
	for n := 1; n < Tiles; n++ {
		var can []branch
		for i := range Tiles {
			if !on[i] || count(uint32(b[i])) >= 3 {
				continue
			}
			for d, step := range steps {
				x, y := i%Cols+step[0], i/Cols+step[1]
				if inside(x, y) && !on[y*Cols+x] {
					can = append(can, branch{i, d})
				}
			}
		}
		if len(can) == 0 {
			return b, false
		}
		br := can[rng.IntN(len(can))]
		side := uint8(1) << br.side
		j := br.from + steps[br.side][1]*Cols + steps[br.side][0]
		b[br.from] |= side
		b[j] |= turn(side, 2)
		on[j] = true
	}
	return b, true
}

// solutions counts the ways, up to limit, of turning the tiles of b so
// that every one is joined to src.  It tries each tile's distinct turns in
// reading order, keeping only those whose wires meet their neighbours'
// already placed and run off no edge.  Once every wire meets another, a
// board of a tree's tiles has as many joins as a tree, so it is a tree
// just when it's all joined up.
func solutions(b *Board, src, limit int) int {
	var cur Board
	n := 0
	var place func(i int)
	place = func(i int) {
		if n >= limit {
			return
		}
		if i == Tiles {
			if cur.lit(src) == 1<<Tiles-1 {
				n++
			}
			return
		}
		x, y := i%Cols, i/Cols
		var tried [16]bool
		for k := range 4 {
			m := turn(b[i], k)
			if tried[m] {
				continue
			}
			tried[m] = true
			switch {
			case y == 0 && m&North != 0, y == Rows-1 && m&South != 0,
				x == 0 && m&West != 0, x == Cols-1 && m&East != 0:
				continue
			case x > 0 && (cur[i-1]&East != 0) != (m&West != 0):
				continue
			case y > 0 && (cur[i-Cols]&South != 0) != (m&North != 0):
				continue
			}
			cur[i] = m
			place(i + 1)
		}
	}
	place(0)
	return n
}

// mask is the wires of tile i on player p's board as it stands.
func (g *Game) mask(p, i int) uint8 {
	return turn(g.Dealt[i], int(g.P[p].Turns[i]))
}

// board is player p's board as it stands.
func (g *Game) board(p int) Board {
	var b Board
	for i := range b {
		b[i] = g.mask(p, i)
	}
	return b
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
		if pl.Spin > 0 {
			pl.Spin--
		}
		if pl.Solved == 0 {
			g.control(p, in[p])
		}
	}
	g.result = g.decide()
}

var cursorMoves = [4]struct {
	button game.Buttons
	dx, dy int
}{{game.Up, 0, -1}, {game.Down, 0, 1}, {game.Left, -1, 0}, {game.Right, 1, 0}}

// control moves player p's cursor, wrapping around the edges, and turns
// the tile under it if they ask.
func (g *Game) control(p int, in game.Input) {
	pl := &g.P[p]
	for i, m := range cursorMoves {
		if in.Holding(m.button) || in.Tapped(m.button) {
			pl.held[i]++
		} else {
			pl.held[i] = 0
		}
		auto := pl.held[i] > AutoDelay && (pl.held[i]-AutoDelay)%AutoRepeat == 0
		if in.Tapped(m.button) || auto {
			pl.CX = (pl.CX + m.dx + Cols) % Cols
			pl.CY = (pl.CY + m.dy + Rows) % Rows
		}
	}
	if in.Tapped(game.A) {
		g.rotate(p, 1)
	}
	if in.Tapped(game.B) {
		g.rotate(p, -1)
	}
}

// rotate turns the tile under player p's cursor a quarter turn, clockwise
// if dir is 1 and back if -1, and lights the board again.
func (g *Game) rotate(p, dir int) {
	pl := &g.P[p]
	i := pl.CY*Cols + pl.CX
	pl.Turns[i] = uint8((int(pl.Turns[i]) + dir + 4) % 4)
	pl.SpinAt, pl.SpinDir, pl.Spin = i, dir, SpinTicks
	g.event(game.Bounce, p, float64(pl.CX)+0.5, float64(pl.CY)+0.5)
	b := g.board(p)
	pl.Lit = b.lit(g.source())
	if n := count(pl.Lit); n != pl.Count {
		pl.Count, pl.CountAt = n, g.Tick
	}
	if pl.Count == Tiles {
		pl.Solved = g.Tick
		g.event(game.Cleared, p, Cols/2.0, Rows/2.0)
	}
}

// decide ends the round once someone has lit every tile, or at the limit:
// more lit wins, then getting to that many first.
func (g *Game) decide() game.Result {
	if g.solo {
		return g.decideSolo()
	}
	a, b := &g.P[0], &g.P[1]
	switch {
	case a.Solved == 0 && b.Solved == 0 && g.Tick < Limit:
		return game.Ongoing
	case a.Count != b.Count:
		return game.Win(boolInt(b.Count > a.Count))
	case a.CountAt != b.CountAt:
		return game.Win(boolInt(b.CountAt < a.CountAt))
	}
	return game.Tie
}

// decideSolo ends a solo round: every tile lit wins it, and the clock
// running out loses it.
func (g *Game) decideSolo() game.Result {
	switch {
	case g.P[0].Solved != 0:
		return game.Win(0)
	case g.timeUp(SoloLimit):
		return game.Beaten
	}
	return game.Ongoing
}

// timeUp says whether a solo round's clock, limit ticks long, has run
// out.  An untimed round's never does.
func (g *Game) timeUp(limit int) bool {
	return !g.untimed && g.Tick >= limit
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (g *Game) Result() game.Result { return g.result }

// boardX is where the left edge of player p's board is.
func boardX(p int) float64 {
	if p == 0 {
		return BoardInset
	}
	return W - BoardInset - Cols*Cell
}

// event notes that something happened to or by player p at x, y on their
// board, counted in cells from its top left corner.
func (g *Game) event(kind string, p int, x, y float64) {
	g.events = append(g.events, game.Event{
		Kind: kind, Player: p,
		X: boardX(p) + x*Cell,
		Y: BoardTop + y*Cell,
	})
}

func (g *Game) Events() []game.Event { return g.events }

type spot struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// setup is what the renderer draws by, all round.  Tiles is each tile's
// wires as dealt, in reading order, a hex digit each: a mask of its sides,
// north, east, south and west from the low bit, with dirs giving the step
// across each.
type setup struct {
	Cols      int        `json:"cols"`
	Rows      int        `json:"rows"`
	Cell      float64    `json:"cell"`
	Top       float64    `json:"top"`
	BoardX    [2]float64 `json:"boardX"`
	Tiles     string     `json:"tiles"`
	Source    spot       `json:"source"`
	Dirs      [4][2]int  `json:"dirs"`
	SpinTicks int        `json:"spinTicks"`
}

func (g *Game) Setup() any {
	s := setup{
		Cols: Cols, Rows: Rows, Cell: Cell, Top: BoardTop,
		BoardX: [2]float64{boardX(0), boardX(1)},
		Source: spot{g.SX, g.SY}, Dirs: steps, SpinTicks: SpinTicks,
	}
	var sb strings.Builder
	for _, m := range g.Dealt {
		sb.WriteByte("0123456789abcdef"[m])
	}
	s.Tiles = sb.String()
	return s
}

type playerView struct {
	// Turns is each tile's quarter turns clockwise from as dealt, a digit
	// each in reading order, and Lit the tiles joined to the source, as
	// bits by index.
	Turns  string `json:"turns"`
	Lit    uint32 `json:"lit"`
	Count  int    `json:"count"`
	Cursor spot   `json:"cursor"`
	// Solved is the tick every tile was lit, or 0.
	Solved int `json:"solved"`
	// Spin is the tile last turned, which way, and how many ticks are left
	// of drawing it turning: [index, 1 or -1, ticks].
	Spin [3]int `json:"spin"`
}

type view struct {
	Tick    int           `json:"tick"`
	Players [2]playerView `json:"players"`
	Solo    bool          `json:"solo,omitempty"` // only player 0 is playing
	// Clock is the ticks gone and the ticks there are, in a timed solo
	// round, whose limit isn't the round's.
	Clock []int `json:"clock,omitempty"`
}

func (g *Game) View() any {
	v := view{Tick: g.Tick, Solo: g.solo}
	if g.solo && !g.untimed {
		v.Clock = []int{g.Tick, SoloLimit}
	}
	for p := range g.P {
		pl := &g.P[p]
		var turns strings.Builder
		for _, t := range pl.Turns {
			turns.WriteByte('0' + t)
		}
		v.Players[p] = playerView{
			Turns: turns.String(), Lit: pl.Lit, Count: pl.Count,
			Cursor: spot{pl.CX, pl.CY}, Solved: pl.Solved,
			Spin: [3]int{pl.SpinAt, pl.SpinDir, pl.Spin},
		}
	}
	return v
}
