// Package antivirus is Antivirus, a versus capsule-matching puzzle after
// Dr. Mario (Nintendo, 1990).
//
// Each player has a bottle seeded with the same viruses, in three colors,
// and both are dealt the same two-colored capsules.  Four or more of a
// color in a line, across or down, viruses and capsule halves alike, are
// cleared, and any half left without support falls, perhaps to clear
// more.  Clearing two or more lines with one capsule drops that many loose
// halves into the other bottle.  The first to clear every virus wins; a
// player whose next capsule has no room to enter loses.  At the limit,
// fewer viruses left wins, then whoever got down to that many first.
package antivirus

import (
	"math/rand/v2"

	"cybermat/game"
)

const (
	Cols, Rows = 8, 16

	Viruses  = 6 // in each bottle at the start
	VirusTop = 8 // viruses are placed only in the rows from here down

	QueueLen = 128 // capsules dealt before the sequence repeats

	// Gravity starts at a row every StartFall ticks and speeds up by a
	// tick every FallSpeedup ticks, to no faster than MinFall.
	StartFall   = 18
	FallSpeedup = 400
	MinFall     = 10
	SoftFall    = 2 // ticks per row while dropping fast

	// A held direction moves once, then again after AutoDelay ticks and
	// every AutoRepeat ticks after that.
	AutoDelay  = 10
	AutoRepeat = 2

	ClearTicks  = 18 // lines about to clear flash this long
	SettleTicks = 4  // loose halves fall a row this often

	MaxJunk    = 4 // most loose halves waiting to drop on a player
	FlashTicks = 45
	Limit      = 50 * game.TickHz
)

// Bottles are drawn Square pixels to a cell, Top pixels down the play area
// and Inset pixels in from its sides.  Events are placed by these, and the
// renderer is sent them in the setup.
const (
	W      = 960.0 // the play area's width
	Square = 30.0
	Top    = 50.0
	Inset  = 190.0
)

var Info = game.Info{
	Key:      "antivirus",
	Name:     "Antivirus",
	Goal:     "Purge!",
	Controls: "←/→ move, X turn, Z turn back, ↓ drop",
	Original: "Dr. Mario (Nintendo, 1990)",
	HowTo:    "Drop two-colored capsules into your bottle, seeded with the same viruses as your rival's. Line up four or more of one color, across or down, to clear them, and loose halves fall to clear more. Clearing two or more lines with one capsule drops junk into the other bottle. Clear every virus first to win; you lose if a capsule can't get in. Alone, clear every virus before you top out.",
	About:    "Dr. Mario was released by Nintendo in 1990 for the NES and the Game Boy. Mario, as a doctor, throws two-colored vitamin capsules into a medicine bottle, matching four of a color to wipe out red, yellow and blue viruses. Its versus mode, in which combos drop extra halves onto your opponent, and its Fever and Chill music made it a lasting favorite.",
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

// Player is one bottle and what's happening in it.  After a capsule locks,
// the bottle resolves: lines flash, then vanish, then loose halves fall a
// row at a time, and if that lines up more, it goes around again.  Only
// once all is still does junk drop in and the next capsule enter.
type Player struct {
	Board   Board
	Capsule Capsule
	Live    bool // whether Capsule is in play
	Next    int  // index in the queue of the capsule after this one
	Placed  int  // capsules locked so far

	Viruses int // left
	Reached int // the tick Viruses last went down
	// Pending is the colors of the halves the opponent has sent, which
	// drop in once this player's current capsule has settled.
	Pending []uint8
	Out     bool

	Sent  int // halves sent by the last move that sent any
	Flash int // ticks left to show Sent

	doomed   Marks // cells about to clear, while clearing
	clearing int   // ticks left before the doomed cells go
	settling int   // ticks left before loose halves next fall a row
	lines    []uint8
	junkFall bool // whether what's settling is junk, which sends nothing
	fall     int
	held     [2]int // ticks left and right have been held
}

type Game struct {
	queue [QueueLen][2]uint8
	start Board
	// Each bottle has its own junk stream, seeded alike, so both are sent
	// junk into the same columns in the same order.
	junk   [2]*rand.Rand
	Tick   int
	P      [2]Player
	result game.Result
	events []game.Event // what happened in the last Step
	// solo is set when only player 0 plays: clear every virus before
	// topping out or the limit, with no junk coming in.
	solo    bool
	untimed bool // set for a solo round with no clock (Options.Untimed)
}

func New(seed uint64) *Game {
	g := &Game{}
	deal := rand.New(rand.NewPCG(seed, 1))
	for i := range g.queue {
		g.queue[i] = [2]uint8{uint8(deal.IntN(Colors)), uint8(deal.IntN(Colors))}
	}
	g.start = infect(rand.New(rand.NewPCG(seed, 4)), Viruses)
	for p := range g.junk {
		g.junk[p] = rand.New(rand.NewPCG(seed, 3))
	}
	for p := range g.P {
		g.P[p].Board = g.start
		g.P[p].Viruses = Viruses
		g.spawn(p)
	}
	return g
}

// fallTicks is how many ticks a capsule takes to fall a row on its own.
func (g *Game) fallTicks() int {
	return max(MinFall, StartFall-g.Tick/FallSpeedup)
}

// spawn brings player p's next capsule in, flat at the top middle, or
// tops them out if there's no room.
func (g *Game) spawn(p int) {
	pl := &g.P[p]
	pl.Capsule = Capsule{Colors: g.queue[pl.Next%QueueLen], X: Cols/2 - 1}
	pl.Next++
	pl.fall = 0
	if pl.Board.fits(pl.Capsule) {
		pl.Live = true
		return
	}
	pl.Out = true
	g.event(game.Destroyed, p, Cols/2, 0.5)
}

func (g *Game) Step(in [2]game.Input) {
	g.events = g.events[:0]
	if g.result.Done {
		return
	}
	g.Tick++
	// Junk sent this tick is delivered only after both players have moved,
	// so neither sees the other's clear first.
	var sent [2][]uint8
	for p := range g.P {
		if g.solo && p == 1 {
			continue
		}
		if g.P[p].Flash > 0 {
			g.P[p].Flash--
		}
		if !g.P[p].Out {
			sent[p] = g.advance(p, in[p])
		}
	}
	for p, s := range sent {
		if len(s) > 0 && !g.solo {
			o := &g.P[1-p]
			o.Pending = append(o.Pending, s...)[:min(MaxJunk, len(o.Pending)+len(s))]
			g.P[p].Sent, g.P[p].Flash = len(s), FlashTicks
		}
	}

	if g.solo {
		switch {
		case g.P[0].Viruses == 0:
			g.result = game.Win(0)
		case g.P[0].Out || g.timeUp(Limit):
			g.result = game.Beaten
		}
		return
	}
	clean := [2]bool{g.P[0].Viruses == 0, g.P[1].Viruses == 0}
	out := [2]bool{g.P[0].Out, g.P[1].Out}
	switch {
	case clean[0] && clean[1]:
		g.result = game.Tie
	case clean[0]:
		g.result = game.Win(0)
	case clean[1]:
		g.result = game.Win(1)
	case out[0] && out[1]:
		g.result = game.Tie
	case out[0]:
		g.result = game.Win(1)
	case out[1]:
		g.result = game.Win(0)
	case g.Tick >= Limit:
		g.result = g.ahead()
	}
}

// ahead decides a round that reaches the limit: fewer viruses left wins,
// and failing that, whoever got down to that many first.
func (g *Game) ahead() game.Result {
	a, b := g.P[0], g.P[1]
	switch {
	case a.Viruses < b.Viruses || a.Viruses == b.Viruses && a.Reached < b.Reached:
		return game.Win(0)
	case b.Viruses < a.Viruses || b.Viruses == a.Viruses && b.Reached < a.Reached:
		return game.Win(1)
	}
	return game.Tie
}

// advance moves player p's bottle on a tick: the capsule under control,
// or the clearing and settling after it locks.  It returns the colors of
// any junk the player sends.
func (g *Game) advance(p int, in game.Input) []uint8 {
	pl := &g.P[p]
	switch {
	case pl.Live:
		return g.control(p, in)
	case pl.clearing > 0:
		if pl.clearing--; pl.clearing == 0 {
			if killed := pl.Board.remove(&pl.doomed); len(killed) > 0 {
				pl.Viruses -= len(killed)
				pl.Reached = g.Tick
				x, y := centre(killed)
				g.event(game.Score, p, x, y)
			}
			pl.doomed = Marks{}
			pl.settling = SettleTicks
		}
	case pl.settling > 0:
		if pl.settling--; pl.settling == 0 {
			if pl.Board.settle() {
				pl.settling = SettleTicks
			} else {
				return g.check(p)
			}
		}
	}
	return nil
}

var sides = [2]struct {
	button game.Buttons
	dx     int
}{{game.Left, -1}, {game.Right, 1}}

// control applies one player's input to their capsule for a tick, then
// gravity.  A capsule that can't fall when its time comes locks.
func (g *Game) control(p int, in game.Input) []uint8 {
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

	every := g.fallTicks()
	if in.Holding(game.Down) {
		every = min(every, SoftFall)
	}
	if pl.fall++; pl.fall < every {
		return nil
	}
	pl.fall = 0
	down := pl.Capsule
	down.Y++
	if pl.Board.fits(down) {
		pl.Capsule = down
		return nil
	}
	return g.lock(p)
}

// kicks are the nudges tried, in order, to make room for a turn: in place,
// a column left (to lie flat against the right wall or a neighbor), or a
// row down (to stand up in the top row).
var kicks = [...]Spot{{0, 0}, {-1, 0}, {0, 1}}

// rotate turns the capsule by quarter turns clockwise, if it fits in place
// or nudged.
func (pl *Player) rotate(by int) {
	for _, k := range kicks {
		turned := pl.Capsule
		turned.Rot = (turned.Rot + by) % 4
		turned.X += k.X
		turned.Y += k.Y
		if pl.Board.fits(turned) {
			pl.Capsule = turned
			return
		}
	}
}

func (pl *Player) shift(dx int) {
	moved := pl.Capsule
	moved.X += dx
	if pl.Board.fits(moved) {
		pl.Capsule = moved
	}
}

// lock sets player p's capsule into their bottle and starts resolving it.
func (g *Game) lock(p int) []uint8 {
	pl := &g.P[p]
	cells := pl.Capsule.Cells()
	pl.Board.place(pl.Capsule)
	pl.Live = false
	pl.Placed++
	x, y := centre(cells[:])
	g.event(game.Bounce, p, x, y)
	return g.check(p)
}

// check looks for lines in player p's still bottle and starts them
// clearing, or if there are none, finishes the move.
func (g *Game) check(p int) []uint8 {
	pl := &g.P[p]
	doomed, lines := pl.Board.matches()
	if len(lines) == 0 {
		return g.finish(p)
	}
	pl.doomed = doomed
	pl.clearing = ClearTicks
	if !pl.junkFall {
		pl.lines = append(pl.lines, lines...)
	}
	var cells []Spot
	for y, row := range doomed {
		for x, d := range row {
			if d {
				cells = append(cells, Spot{x, y})
			}
		}
	}
	x, y := centre(cells)
	g.event(game.Cleared, p, x, y)
	return nil
}

// finish ends player p's move once their bottle is still: it works out
// the junk the move sends, drops in any junk waiting, and once that has
// settled too, deals the next capsule.  Junk takes the colors of the lines
// cleared, in the order they went.
func (g *Game) finish(p int) []uint8 {
	pl := &g.P[p]
	var send []uint8
	if len(pl.lines) >= 2 {
		send = pl.lines[:min(len(pl.lines), MaxJunk)]
	}
	pl.lines = nil
	pl.junkFall = false

	if len(pl.Pending) > 0 {
		var dropped []Spot
		cols := g.junk[p].Perm(Cols)
		for _, x := range cols {
			if len(dropped) == len(pl.Pending) {
				break
			}
			if s := (Spot{x, 0}); pl.Board.free(s) {
				*pl.Board.at(s) = Cell{Kind: Half, Color: pl.Pending[len(dropped)]}
				dropped = append(dropped, s)
			}
		}
		pl.Pending = nil
		if len(dropped) > 0 {
			x, y := centre(dropped)
			g.event(game.Hit, p, x, y)
			pl.junkFall = true
			pl.settling = SettleTicks
			return send
		}
	}
	g.spawn(p)
	return send
}

func (g *Game) Result() game.Result { return g.result }

// bottleX is where the left edge of player p's bottle is in the play area.
func bottleX(p int) float64 {
	if p == 0 {
		return Inset
	}
	return W - Inset - Cols*Square
}

// centre is the middle of the cells, in cells from the bottle's top left
// corner.
func centre(cells []Spot) (x, y float64) {
	for _, c := range cells {
		x += float64(c.X)
		y += float64(c.Y)
	}
	n := float64(len(cells))
	return x/n + 0.5, y/n + 0.5
}

// event notes that something happened to or by player p at x, y, counted
// in cells from their bottle's top left corner.
func (g *Game) event(kind string, p int, x, y float64) {
	g.events = append(g.events, game.Event{
		Kind: kind, Player: p,
		X: bottleX(p) + x*Square,
		Y: Top + y*Square,
	})
}

func (g *Game) Events() []game.Event { return g.events }

// setup is what the renderer draws by, all round.
type setup struct {
	Cols    int        `json:"cols"`
	Rows    int        `json:"rows"`
	Square  float64    `json:"square"`
	Top     float64    `json:"top"`
	BottleX [2]float64 `json:"bottleX"`
	// Colors are the letters the colors are written with, in order.
	Colors string `json:"colors"`
	// Start is both bottles as the round begins, as in a bottle's view.
	Start   []string `json:"start"`
	Viruses int      `json:"viruses"`
	// Queue is the capsules dealt, two color letters each, left half
	// first.  A bottle's view says which is next.
	Queue      string `json:"queue"`
	ClearTicks int    `json:"clearTicks"`
	FlashTicks int    `json:"flashTicks"`
}

func (g *Game) Setup() any {
	q := make([]byte, 0, 2*QueueLen)
	for _, c := range g.queue {
		q = append(q, colorChars[c[0]], colorChars[c[1]])
	}
	return setup{
		Cols: Cols, Rows: Rows, Square: Square, Top: Top,
		BottleX: [2]float64{bottleX(0), bottleX(1)},
		Colors:  colorChars, Start: g.start.rows(nil), Viruses: Viruses,
		Queue: string(q), ClearTicks: ClearTicks, FlashTicks: FlashTicks,
	}
}

// capsuleView is a falling capsule: where each half is, as [x, y], and
// its halves' color letters.
type capsuleView struct {
	Cells  [2][2]int `json:"cells"`
	Colors string    `json:"colors"`
}

type bottleView struct {
	// Rows are top to bottom, two characters a cell, as Board.rows writes
	// them.
	Rows    []string     `json:"rows"`
	Capsule *capsuleView `json:"capsule,omitempty"`
	Next    int          `json:"next"` // index in the setup's queue
	Pending string       `json:"pending"`
	Viruses int          `json:"viruses"`
	Sent    int          `json:"sent"`
	Flash   int          `json:"flash"`
	Out     bool         `json:"out"`
}

type view struct {
	Bottles [2]bottleView `json:"bottles"`
}

func (g *Game) View() any {
	var v view
	for p := range g.P {
		pl := &g.P[p]
		b := &v.Bottles[p]
		var doomed *Marks
		if pl.clearing > 0 {
			doomed = &pl.doomed
		}
		b.Rows = pl.Board.rows(doomed)
		if pl.Live {
			cv := &capsuleView{}
			for i, s := range pl.Capsule.Cells() {
				cv.Cells[i] = [2]int{s.X, s.Y}
				cv.Colors += string(colorChars[pl.Capsule.Colors[i]])
			}
			b.Capsule = cv
		}
		b.Next = pl.Next % QueueLen
		for _, c := range pl.Pending {
			b.Pending += string(colorChars[c])
		}
		b.Viruses, b.Sent, b.Flash, b.Out = pl.Viruses, pl.Sent, pl.Flash, pl.Out
	}
	return v
}

// timeUp says whether a solo round's clock, limit ticks long, has run
// out.  A round with no clock never runs out.
func (g *Game) timeUp(limit int) bool {
	return !g.untimed && g.Tick >= limit
}
