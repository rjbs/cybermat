// Package stackdown is Stackdown, a versus falling-block puzzle after Tetris
// (1984) and its two-player versions.
//
// Each player has a well, already part full of junk, and both are dealt the
// same pieces.  Clearing two or more lines at once pushes junk up from the
// bottom of the other well.  A player whose next piece has no room to
// appear, or whose stack is pushed out the top, loses.  At the limit, the
// lower stack wins.
package stackdown

import (
	"math/rand/v2"
	"slices"
	"strings"

	"cybermat/game"
)

const (
	Cols, Rows = 10, 20

	StartJunk = 7 // rows of junk each well starts with

	// Gravity starts at a row every StartFall ticks and speeds up by a
	// tick every FallSpeedup ticks, to no faster than MinFall.
	StartFall   = 20
	FallSpeedup = 150
	MinFall     = 4
	SoftFall    = 2 // ticks per row while soft dropping

	LockDelay = 20 // ticks a landed piece may still slide before it locks

	// A held direction moves once, then again after AutoDelay ticks and
	// every AutoRepeat ticks after that.
	AutoDelay  = 10
	AutoRepeat = 2

	FlashTicks = 45
	Limit      = 40 * game.TickHz
)

// Wells are drawn Square pixels to a square, WellTop pixels down the play
// area and WellInset pixels in from its sides.  Events are placed by these,
// and the renderer is sent them in the setup.
const (
	W         = 960.0 // the play area's width
	Square    = 26.0
	WellTop   = 30.0
	WellInset = 170.0
)

// SoloLines is how many lines a solo player must clear to win.
const SoloLines = 10

// junkFor is how many rows of junk clearing n lines at once sends.
var junkFor = [5]int{0, 0, 1, 2, 4}

var Info = game.Info{
	Key:      "stackdown",
	Name:     "Stackdown",
	Goal:     "Survive!",
	Controls: "←/→ move, X turn, Z turn back, ↓ soft drop, ↑ hard drop",
	Original: "Tetris (Alexey Pajitnov, 1984)",
	HowTo:    "Falling pieces drop into your well, which starts part full of junk, and you and your rival get the same pieces. Fill a row to clear it, and clear two or more rows at once to push junk up into the other well. If your next piece has no room, or junk pushes your stack out the top, you lose; at the limit, the lower stack wins. Alone, clear ten lines before you top out.",
	About:    "Tetris was created by Alexey Pajitnov in 1984 at the Soviet Academy of Sciences in Moscow, on an Electronika 60 computer. Its seven falling shapes made it one of the best-selling games ever, above all as the game bundled with the Game Boy in 1989, whose link cable let two players send each other rising lines of junk.",
	Limit:    Limit,
	Solo:     true,
	Halves:   true,
	New: func(seed uint64, opt game.Options) game.Game {
		g := New(seed)
		g.untimed = opt.Untimed
		g.solo = opt.Solo
		return g
	},
	CPU: func(g game.Game, player, skill int, seed uint64) game.CPU {
		return &CPU{player: player, skill: skills[skill], rng: rand.New(rand.NewPCG(seed, 2))}
	},
}

const (
	Empty = iota
	Block // locked from a player's own pieces
	Junk  // pushed up by the opponent, or there from the start
)

// Board is a well's settled squares, indexed [row][column], row 0 at the top.
type Board [Rows][Cols]uint8

// fits says whether the piece is inside the well and clear of the board.
func (b *Board) fits(p Piece) bool {
	for _, c := range p.Cells() {
		if c.X < 0 || c.X >= Cols || c.Y < 0 || c.Y >= Rows || b[c.Y][c.X] != Empty {
			return false
		}
	}
	return true
}

// drop is p moved straight down as far as it will go.
func (b *Board) drop(p Piece) Piece {
	for {
		down := p
		down.Y++
		if !b.fits(down) {
			return p
		}
		p = down
	}
}

// place sets p's cells as blocks, then removes any full rows, returning how
// many it removed.
func (b *Board) place(p Piece) int {
	for _, c := range p.Cells() {
		b[c.Y][c.X] = Block
	}
	cleared := 0
	for y := Rows - 1; y >= 0; y-- {
		full := true
		for _, v := range b[y] {
			full = full && v != Empty
		}
		if full {
			cleared++
			continue
		}
		b[y+cleared] = b[y]
	}
	for y := range cleared {
		b[y] = [Cols]uint8{}
	}
	return cleared
}

// completes is the rows, top to bottom, that placing p would fill.
func (b *Board) completes(p Piece) []int {
	after := *b
	for _, c := range p.Cells() {
		after[c.Y][c.X] = Block
	}
	var rows []int
	for y, row := range after {
		if !slices.Contains(row[:], Empty) {
			rows = append(rows, y)
		}
	}
	return rows
}

// raise pushes everything up n rows and fills the bottom with junk rows,
// each with one gap chosen by rng.  It reports whether anything was pushed
// out of the top.
func (b *Board) raise(n int, rng *rand.Rand) (overflow bool) {
	n = min(n, Rows)
	for y := range n {
		overflow = overflow || b[y] != [Cols]uint8{}
	}
	copy(b[:], b[n:])
	for y := Rows - n; y < Rows; y++ {
		b[y] = junkRow(rng.IntN(Cols))
	}
	return overflow
}

func junkRow(gap int) [Cols]uint8 {
	var row [Cols]uint8
	for x := range row {
		if x != gap {
			row[x] = Junk
		}
	}
	return row
}

// height is how many rows have anything in them, and squares how many
// squares are filled.
func (b *Board) height() (rows, squares int) {
	for _, row := range b {
		n := 0
		for _, v := range row {
			if v != Empty {
				n++
			}
		}
		if n > 0 {
			rows++
		}
		squares += n
	}
	return rows, squares
}

// Player is one well and the piece falling in it.
type Player struct {
	Board Board
	Piece Piece
	Next  int // index in the shared sequence of the piece after this one
	// Pending is junk the opponent has sent that will rise when this
	// player's current piece locks.
	Pending int
	Placed  int // pieces locked so far
	Lines   int // lines cleared so far
	Out     bool

	Sent  int // rows sent by the last clear that sent any
	Flash int // ticks left to show Sent

	fall, lock int
	held       [2]int // ticks left and right have been held
}

type Game struct {
	pieces *rand.Rand
	// Each well has its own junk stream, seeded alike, so both are sent
	// the same gaps in the same order.
	junk   [2]*rand.Rand
	seq    []int
	Tick   int
	P      [2]Player
	result game.Result
	events []game.Event // what happened in the last Step
	// solo is set when only player 0 plays: clear SoloLines lines before
	// topping out or the limit, with no junk sent or coming in.
	solo    bool
	untimed bool // set for a solo round with no clock (Options.Untimed)
}

func New(seed uint64) *Game {
	g := &Game{pieces: rand.New(rand.NewPCG(seed, 1))}
	for p := range g.junk {
		g.junk[p] = rand.New(rand.NewPCG(seed, 3))
	}
	start := rand.New(rand.NewPCG(seed, 4))
	var b Board
	b.raise(StartJunk, start)
	for p := range g.P {
		g.P[p].Board = b
		g.spawn(p)
	}
	return g
}

// kind is the ith piece of the sequence both players are dealt: each run of
// seven is all seven kinds, shuffled.
func (g *Game) kind(i int) int {
	for len(g.seq) <= i {
		for _, k := range g.pieces.Perm(Kinds) {
			g.seq = append(g.seq, k)
		}
	}
	return g.seq[i]
}

// fallTicks is how many ticks a piece takes to fall a row on its own.
func (g *Game) fallTicks() int {
	return max(MinFall, StartFall-g.Tick/FallSpeedup)
}

func (g *Game) spawn(p int) {
	pl := &g.P[p]
	pl.Piece = spawnPiece(g.kind(pl.Next))
	pl.Next++
	// Deal the following kind now, so View never has to draw from the rng.
	g.kind(pl.Next)
	pl.fall, pl.lock = 0, 0
	if !pl.Board.fits(pl.Piece) {
		pl.Out = true
	}
}

func (g *Game) Step(in [2]game.Input) {
	g.events = g.events[:0]
	if g.result.Done {
		return
	}
	g.Tick++
	// Junk sent this tick is delivered only after both players have moved,
	// so neither sees the other's clear first.
	var sent [2]int
	for p := range g.P {
		if g.solo && p == 1 {
			continue
		}
		if g.P[p].Flash > 0 {
			g.P[p].Flash--
		}
		if !g.P[p].Out {
			sent[p] = g.control(p, in[p])
			if g.P[p].Out {
				g.event(game.Destroyed, p, Cols/2, 2)
			}
		}
	}
	for p, n := range sent {
		if n > 0 && !g.solo {
			g.P[1-p].Pending += n
			g.P[p].Sent, g.P[p].Flash = n, FlashTicks
		}
	}

	if g.solo {
		switch {
		case g.P[0].Lines >= SoloLines:
			g.result = game.Win(0)
		case g.P[0].Out || g.timeUp(Limit):
			g.result = game.Beaten
		}
		return
	}
	switch out := [2]bool{g.P[0].Out, g.P[1].Out}; {
	case out[0] && out[1]:
		g.result = game.Tie
	case out[0]:
		g.result = game.Win(1)
	case out[1]:
		g.result = game.Win(0)
	case g.Tick >= Limit:
		g.result = g.lower()
	}
}

// lower decides a round that reaches the limit: the stack with fewer rows
// in use wins, or failing that the one with fewer squares.
func (g *Game) lower() game.Result {
	r0, s0 := g.P[0].Board.height()
	r1, s1 := g.P[1].Board.height()
	switch {
	case r0 < r1 || r0 == r1 && s0 < s1:
		return game.Win(0)
	case r1 < r0 || r1 == r0 && s1 < s0:
		return game.Win(1)
	}
	return game.Tie
}

var sides = [2]struct {
	button game.Buttons
	dx     int
}{{game.Left, -1}, {game.Right, 1}}

// control applies one player's input for a tick, then gravity.  It returns
// how many junk rows the player sends, if a piece locked and cleared lines.
func (g *Game) control(p int, in game.Input) int {
	pl := &g.P[p]
	if in.Tapped(game.B) {
		pl.rotate(1)
	}
	if in.Tapped(game.A) {
		pl.rotate(3)
	}
	for i, s := range sides {
		if in.Holding(s.button) || in.Tapped(s.button) {
			pl.held[i]++
		} else {
			pl.held[i] = 0
		}
		auto := pl.held[i] > AutoDelay && (pl.held[i]-AutoDelay)%AutoRepeat == 0
		if in.Tapped(s.button) || auto {
			pl.shift(s.dx)
		}
	}
	if in.Tapped(game.Up) {
		pl.Piece = pl.Board.drop(pl.Piece)
		return g.lockPiece(p)
	}

	every := g.fallTicks()
	if in.Holding(game.Down) {
		every = min(every, SoftFall)
	}
	down := pl.Piece
	down.Y++
	if pl.Board.fits(down) {
		pl.lock = 0
		if pl.fall++; pl.fall >= every {
			pl.Piece, pl.fall = down, 0
		}
		return 0
	}
	if pl.lock++; pl.lock >= LockDelay {
		return g.lockPiece(p)
	}
	return 0
}

// kicks are the sideways nudges tried, in order, to make room for a turn.
var kicks = [...]int{0, -1, 1}

// rotate turns the piece clockwise, if it fits in place or nudged a column
// either way.
// rotate turns the piece by quarter turns clockwise, if it fits in place
// or nudged.
func (pl *Player) rotate(by int) {
	for _, dx := range kicks {
		turned := pl.Piece
		turned.Rot = (turned.Rot + by) % 4
		turned.X += dx
		if pl.Board.fits(turned) {
			pl.Piece = turned
			return
		}
	}
}

func (pl *Player) shift(dx int) {
	moved := pl.Piece
	moved.X += dx
	if pl.Board.fits(moved) {
		pl.Piece = moved
	}
}

// lockPiece settles player p's piece, raises any junk waiting for them,
// and deals their next piece.  It reports the lock, or the lines it clears,
// and any junk risen.  It returns how many rows of junk the player's clear
// sends.
func (g *Game) lockPiece(p int) int {
	pl := &g.P[p]
	if rows := pl.Board.completes(pl.Piece); len(rows) > 0 {
		mid := 0.0
		for _, y := range rows {
			mid += float64(y)
		}
		g.event(game.Cleared, p, Cols/2, mid/float64(len(rows))+0.5)
	} else {
		mid := 0.0
		for _, c := range pl.Piece.Cells() {
			mid += float64(c.Y)
		}
		g.event(game.Bounce, p, Cols/2, mid/4+0.5)
	}
	cleared := pl.Board.place(pl.Piece)
	pl.Placed++
	pl.Lines += cleared
	if pl.Pending > 0 {
		g.event(game.Hit, p, Cols/2, float64(Rows-min(pl.Pending, Rows)))
		if pl.Board.raise(pl.Pending, g.junk[p]) {
			pl.Out = true
		}
		pl.Pending = 0
	}
	g.spawn(p)
	return junkFor[cleared]
}

func (g *Game) Result() game.Result { return g.result }

// wellX is where the left edge of player p's well is in the play area.
func wellX(p int) float64 {
	if p == 0 {
		return WellInset
	}
	return W - WellInset - Cols*Square
}

// event notes that something happened to or by player p at column x, row
// y of their well, counted in squares from the well's top left corner.
func (g *Game) event(kind string, p int, x, y float64) {
	g.events = append(g.events, game.Event{
		Kind: kind, Player: p,
		X: wellX(p) + x*Square,
		Y: WellTop + y*Square,
	})
}

func (g *Game) Events() []game.Event { return g.events }

// setup is what the renderer draws by, all round.
type setup struct {
	Cols       int        `json:"cols"`
	Rows       int        `json:"rows"`
	Square     float64    `json:"square"`
	Top        float64    `json:"top"`
	WellX      [2]float64 `json:"wellX"`
	FlashTicks int        `json:"flashTicks"`
}

func (g *Game) Setup() any {
	return setup{
		Cols: Cols, Rows: Rows, Square: Square, Top: WellTop,
		WellX: [2]float64{wellX(0), wellX(1)}, FlashTicks: FlashTicks,
	}
}

type wellView struct {
	// Rows are top to bottom, a character a square: '.' is empty, 'x' a
	// player's own block, 'g' junk.
	Rows    []string `json:"rows"`
	Piece   [4]Cell  `json:"piece"`
	Ghost   [4]Cell  `json:"ghost"`
	Next    [4]Cell  `json:"next"` // in the next piece's own box
	NextBox int      `json:"nextBox"`
	Pending int      `json:"pending"`
	Sent    int      `json:"sent"`
	Flash   int      `json:"flash"`
	Out     bool     `json:"out"`
}

type view struct {
	Wells [2]wellView `json:"wells"`
	// Solo is set in a solo round, and ToGo is then how many lines are
	// left to clear.
	Solo bool `json:"solo,omitempty"`
	ToGo int  `json:"toGo,omitempty"`
}

func (g *Game) View() any {
	var v view
	for p := range g.P {
		pl := &g.P[p]
		w := &v.Wells[p]
		for _, row := range pl.Board {
			var sb strings.Builder
			for _, c := range row {
				sb.WriteByte(".xg"[c])
			}
			w.Rows = append(w.Rows, sb.String())
		}
		w.Piece = pl.Piece.Cells()
		w.Ghost = pl.Board.drop(pl.Piece).Cells()
		next := g.kind(pl.Next)
		w.Next, w.NextBox = turns[next][0], shapes[next].n
		w.Pending, w.Sent, w.Flash, w.Out = pl.Pending, pl.Sent, pl.Flash, pl.Out
	}
	if g.solo {
		v.Solo, v.ToGo = true, max(0, SoloLines-g.P[0].Lines)
	}
	return v
}

// timeUp says whether a solo round's clock, limit ticks long, has run
// out.  A round with no clock never runs out.
func (g *Game) timeUp(limit int) bool {
	return !g.untimed && g.Tick >= limit
}
