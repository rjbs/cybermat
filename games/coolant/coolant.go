// Package coolant is Coolant, a pipe-laying race after Pipe Dream
// (The Assembly Line, 1989), published
// in North America by Lucasfilm Games.
//
// Each player has a grid with a coolant source in it, laid out alike, and
// both are dealt the same pipe pieces in the same order.  After a
// countdown, coolant flows from each source a piece at a time, faster as
// the round goes on, and a player's run ends when it reaches an open end
// with nothing to take it.  The longer run wins: whoever has filled more
// pieces, a cross filled both ways counting twice.  Level runs go to the
// player with fewer pieces left dry on the grid.
package coolant

import (
	"math/rand/v2"
	"strings"

	"cybermat/game"
)

const (
	Cols, Rows = 7, 7

	Blocks = 3 // cells blocked on each grid, the same on both

	Countdown = 7 * game.TickHz // before coolant flows

	// Coolant takes StartFill ticks to fill the first piece, and a tick
	// less for every FillSpeedup ticks it has been flowing, down to MinFill.
	StartFill   = 75
	FillSpeedup = 30
	MinFill     = 24

	// ReplaceDelay is how long a player can't place after putting a piece
	// over one that was already there.
	ReplaceDelay = 30

	// A held direction moves the cursor once, then again after AutoDelay
	// ticks and every AutoRepeat ticks after that.
	AutoDelay  = 12
	AutoRepeat = 5

	QueueLen = 210 // pieces dealt before the queue repeats
	Shown    = 5   // pieces of the queue a player sees

	Limit = 45 * game.TickHz
)

// A solo player must lay a pipe SoloQuota pieces long, a cross run
// through both ways counting twice, before the coolant spills or the
// clock runs out.  As soon as the pipe laid reaches that far, the piece
// that meets the quota becomes a reservoir and the coolant rushes along
// to it, RushFill ticks a piece; the reservoir takes PoolFill ticks to
// fill, and the round is won PoolHold ticks after that.
const (
	SoloQuota = 13
	RushFill  = 4
	PoolFill  = 45
	PoolHold  = 20
)

// The grids are drawn Cell pixels to a cell, GridTop pixels down the play
// area, with each player's queue of pieces beside the outer side of their
// grid.  Events are placed by these, and the renderer is sent them in the
// setup.
const (
	W         = 960.0 // the play area's width
	Cell      = 46.0
	GridTop   = 130.0
	GridInset = 124.0 // from each side of the play area to a grid
	Preview   = 40.0  // the size a queued piece is drawn
	QueueGap  = 26.0  // between a grid and its queue
)

var Info = game.Info{
	Key:      "coolant",
	Name:     "Coolant",
	Goal:     "Route!",
	Controls: "arrows move, Z lays the next pipe",
	Original: "Pipe Dream (The Assembly Line, 1989)",
	HowTo:    "Lay pipe on your grid leading away from the coolant source, from the same pieces your rival is dealt. After a countdown the coolant starts to flow, faster as the round goes on, and your run ends when it reaches an open end. The longer run wins, a cross filled both ways counting twice. Alone, lay a pipe thirteen pieces long before the coolant spills.",
	About:    "Pipe Mania was developed by The Assembly Line and released in 1989 for home computers, and came to North America from Lucasfilm Games as Pipe Dream. You place randomly dealt pipe pieces on a grid to build a route for the oncoming flooz before it spills out. It was ported to many systems and widely imitated.",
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

// Dir is a side of a cell, or a set of them.
type Dir uint8

const (
	North Dir = 1 << iota
	East
	South
	West
)

var steps = map[Dir][2]int{North: {0, -1}, East: {1, 0}, South: {0, 1}, West: {-1, 0}}

func (d Dir) opposite() Dir {
	switch d {
	case North:
		return South
	case South:
		return North
	case East:
		return West
	}
	return East
}

// The kinds of piece, each written in the view and the queue as the
// character at its place in Kinds.
const (
	Empty = iota
	Horiz
	Vert
	NE
	NW
	SE
	SW
	Cross
)

const Kinds = ".-|LJr7+"

// opens is the sides each kind of piece is open on.
var opens = [len(Kinds)]Dir{
	Horiz: East | West, Vert: North | South,
	NE: North | East, NW: North | West, SE: South | East, SW: South | West,
	Cross: North | East | South | West,
}

// through is the channel of a piece of kind k that coolant entering from
// side in fills, and the side it leaves by.  A cross has two channels,
// across (1) and up and down (2); every other piece has just one.  ok is
// false if the piece isn't open on that side.
func through(k uint8, in Dir) (channel uint8, out Dir, ok bool) {
	if opens[k]&in == 0 {
		return 0, 0, false
	}
	if k == Cross {
		if in == East || in == West {
			return 1, in.opposite(), true
		}
		return 2, in.opposite(), true
	}
	return 1, opens[k] &^ in, true
}

// The layout of a grid is fixed for the round and the same for both
// players: each cell is open, blocked, or the source.
const (
	Open = iota
	Blocked
	Source
)

// Pipe is what's in a cell of a player's grid: a kind of piece, and which
// of its channels have been filled.
type Pipe struct {
	Kind uint8
	Full uint8
}

type Grid [Rows][Cols]Pipe

// Flow is where a player's coolant is: filling the piece at X, Y, having
// come in from side In and bound for side Out, T ticks along of Dur.  In
// is 0 while it waits at the source.  Once a run spills, its flow stays
// where it spilled from.
type Flow struct {
	X, Y    int
	In, Out Dir
	T, Dur  int
}

type Player struct {
	Grid    Grid
	CX, CY  int // the cursor
	Next    int // index in the queue of the piece to be placed next
	Busy    int // ticks left before the player may place again
	Flow    Flow
	Filled  int // pieces filled, a cross filled both ways counting twice
	Spilled bool
	held    [4]int // ticks each direction has been held
}

type Game struct {
	Layout [Rows][Cols]uint8
	SX, SY int // the source
	SOut   Dir // and the side its coolant leaves by
	Queue  string
	Tick   int
	P      [2]Player
	result game.Result
	events []game.Event // what happened in the last Step

	// solo is set when only player 0 plays, to lay a pipe SoloQuota
	// pieces long.  Once it's laid, Pool is the reservoir at its end, and
	// Rush is set; Poured is the tick the reservoir filled, or 0.
	solo    bool
	untimed bool // set for a solo round with no clock (Options.Untimed)
	Pool    link
	Rush    bool
	Poured  int
}

// New lays out a grid for both players: the source somewhere off the
// edges, pointing any way, and a few blocked cells, none in the way of the
// source's outlet.  The queue is shuffled runs of all seven kinds.
func New(seed uint64) *Game {
	rng := rand.New(rand.NewPCG(seed, 1))
	g := &Game{}
	g.SX, g.SY = 1+rng.IntN(Cols-2), 1+rng.IntN(Rows-2)
	g.SOut = Dir(1) << rng.IntN(4)
	g.Layout[g.SY][g.SX] = Source
	out := steps[g.SOut]
	for n := 0; n < Blocks; {
		x, y := rng.IntN(Cols), rng.IntN(Rows)
		if g.Layout[y][x] != Open || x == g.SX+out[0] && y == g.SY+out[1] {
			continue
		}
		g.Layout[y][x] = Blocked
		n++
	}
	var q strings.Builder
	for q.Len() < QueueLen {
		for _, k := range rng.Perm(len(Kinds) - 1) {
			q.WriteByte(Kinds[k+1])
		}
	}
	g.Queue = q.String()[:QueueLen]
	for p := range g.P {
		pl := &g.P[p]
		pl.CX, pl.CY = g.SX+out[0], g.SY+out[1]
		pl.Flow = Flow{X: g.SX, Y: g.SY, Out: g.SOut}
	}
	return g
}

// next is the kind of the ith piece dealt.
func (g *Game) next(i int) uint8 {
	return uint8(strings.IndexByte(Kinds, g.Queue[i%len(g.Queue)]))
}

// fillTicks is how long a piece entered now takes to fill.
func (g *Game) fillTicks() int {
	return max(MinFill, StartFill-(g.Tick-Countdown)/FillSpeedup)
}

func inside(x, y int) bool { return x >= 0 && x < Cols && y >= 0 && y < Rows }

// placeable says whether player p may lay a piece at x, y: it's an open
// cell, and the coolant hasn't reached anything there.
func (g *Game) placeable(p, x, y int) bool {
	pl := &g.P[p]
	if !inside(x, y) || g.Layout[y][x] != Open || pl.Grid[y][x].Full != 0 {
		return false
	}
	f := pl.Flow
	return f.In == 0 || f.X != x || f.Y != y
}

func (g *Game) Step(in [2]game.Input) {
	g.events = g.events[:0]
	if g.result.Done {
		return
	}
	g.Tick++
	if g.solo {
		g.stepSolo(in[0])
		return
	}
	for p := range g.P {
		if !g.P[p].Spilled {
			g.control(p, in[p])
		}
	}
	for p := range g.P {
		pl := &g.P[p]
		switch {
		case pl.Spilled || g.Tick < Countdown:
		case g.Tick == Countdown:
			g.event(game.Fire, p, float64(g.SX)+0.5, float64(g.SY)+0.5)
			g.advance(p)
		default:
			if pl.Flow.T++; pl.Flow.T >= pl.Flow.Dur {
				g.fill(p)
				g.advance(p)
			}
		}
	}
	g.result = g.decide()
}

var cursorMoves = [4]struct {
	button game.Buttons
	dx, dy int
}{{game.Up, 0, -1}, {game.Down, 0, 1}, {game.Left, -1, 0}, {game.Right, 1, 0}}

// control moves player p's cursor and lays their next piece, if they ask.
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
			pl.CX = max(0, min(Cols-1, pl.CX+m.dx))
			pl.CY = max(0, min(Rows-1, pl.CY+m.dy))
		}
	}
	if pl.Busy > 0 {
		pl.Busy--
		return
	}
	if !in.Tapped(game.A) || !g.placeable(p, pl.CX, pl.CY) {
		return
	}
	cell := &pl.Grid[pl.CY][pl.CX]
	x, y := float64(pl.CX)+0.5, float64(pl.CY)+0.5
	if cell.Kind != Empty {
		pl.Busy = ReplaceDelay
		g.event(game.Hit, p, x, y)
	} else {
		g.event(game.Bounce, p, x, y)
	}
	cell.Kind = g.next(pl.Next)
	pl.Next++
}

// fill completes the piece player p's coolant is in.
func (g *Game) fill(p int) {
	pl := &g.P[p]
	f := pl.Flow
	cell := &pl.Grid[f.Y][f.X]
	ch, _, _ := through(cell.Kind, f.In)
	cell.Full |= ch
	pl.Filled++
	if cell.Full == 3 {
		g.event(game.Score, p, float64(f.X)+0.5, float64(f.Y)+0.5)
	}
}

// advance sends player p's coolant on from the piece it has just filled,
// or the source, into the next; if nothing there takes it, it spills.
func (g *Game) advance(p int) {
	pl := &g.P[p]
	f := &pl.Flow
	step := steps[f.Out]
	x, y := f.X+step[0], f.Y+step[1]
	if inside(x, y) && g.Layout[y][x] == Open {
		cell := pl.Grid[y][x]
		if ch, out, ok := through(cell.Kind, f.Out.opposite()); ok && cell.Full&ch == 0 {
			*f = Flow{X: x, Y: y, In: f.Out.opposite(), Out: out, Dur: g.durAt(x, y)}
			return
		}
	}
	pl.Spilled = true
	g.event(game.Destroyed, p, float64(f.X)+0.5+float64(step[0])/2, float64(f.Y)+0.5+float64(step[1])/2)
}

// durAt is how long the piece at x, y, entered now, takes to fill: as
// fillTicks has it, unless the coolant is rushing to the reservoir.
func (g *Game) durAt(x, y int) int {
	switch {
	case !g.Rush:
		return g.fillTicks()
	case x == g.Pool.X && y == g.Pool.Y:
		return PoolFill
	}
	return RushFill
}

// stepSolo plays a tick of a solo round, player 0 alone: they lay pieces
// until their pipe reaches the quota, and then the coolant rushes to the
// reservoir at its end, without waiting for the countdown.  The round is
// won a moment after the reservoir fills, or when the clock runs out if
// it has, and lost if the coolant spills first or the clock runs out
// before.
func (g *Game) stepSolo(in game.Input) {
	pl := &g.P[0]
	if !pl.Spilled && !g.Rush {
		g.control(0, in)
		g.reserve()
	}
	f := &pl.Flow
	switch {
	case pl.Spilled || g.Poured > 0:
	case f.In == 0:
		if g.Rush || g.Tick >= Countdown {
			g.event(game.Fire, 0, float64(g.SX)+0.5, float64(g.SY)+0.5)
			g.advance(0)
		}
	default:
		if f.T++; f.T >= f.Dur {
			g.fill(0)
			if g.Rush && f.X == g.Pool.X && f.Y == g.Pool.Y {
				g.Poured = g.Tick
				g.event(game.Cleared, 0, float64(f.X)+0.5, float64(f.Y)+0.5)
			} else {
				g.advance(0)
			}
		}
	}
	switch {
	case g.Poured > 0 && (g.Tick >= g.Poured+PoolHold || g.timeUp(Limit)):
		g.result = game.Win(0)
	case pl.Spilled || g.timeUp(Limit):
		g.result = game.Beaten
	}
}

// path is the pieces player 0's coolant will fill from here, in order,
// along the pipe already laid: the one it's in, if any, then those it
// will go on through.  A cross run through both ways is there twice.
func (g *Game) path() []link {
	pl := &g.P[0]
	f := pl.Flow
	var p []link
	if f.In != 0 {
		p = append(p, link{f.X, f.Y, f.In})
	}
	return append(p, g.follow(&pl.Grid, f).ahead...)
}

// reserve marks the reservoir, once player 0's pipe reaches the quota, at
// the piece that meets it, and sets the coolant rushing there.
func (g *Game) reserve() {
	pl := &g.P[0]
	p := g.path()
	i := SoloQuota - pl.Filled - 1
	if i >= len(p) {
		return
	}
	i = max(i, 0)
	g.Pool, g.Rush = p[i], true
	g.event(game.Landed, 0, float64(g.Pool.X)+0.5, float64(g.Pool.Y)+0.5)
	if f := &pl.Flow; f.In != 0 {
		if i == 0 {
			f.T, f.Dur = 0, PoolFill
		} else {
			f.Dur = min(f.Dur, f.T+RushFill)
		}
	}
}

// toGo is how many more pieces a solo player's pipe needs to reach the
// quota.
func (g *Game) toGo() int {
	if g.Rush {
		return 0
	}
	return max(0, SoloQuota-g.P[0].Filled-len(g.path()))
}

// timeUp says whether a solo round's clock, limit ticks long, has run
// out.  A round with no clock never runs out.
func (g *Game) timeUp(limit int) bool {
	return !g.untimed && g.Tick >= limit
}

// Waste is how many pieces on player p's grid the coolant hasn't touched.
func (g *Game) Waste(p int) int {
	n := 0
	for _, row := range g.P[p].Grid {
		for _, c := range row {
			if c.Kind != Empty && c.Full == 0 {
				n++
			}
		}
	}
	return n
}

// decide ends the round once both runs have spilled, or one has and the
// other has already filled more, or at the limit.
func (g *Game) decide() game.Result {
	a, b := &g.P[0], &g.P[1]
	switch {
	case a.Spilled && b.Spilled, g.Tick >= Limit:
		return g.compare()
	case a.Spilled && b.Filled > a.Filled:
		return game.Win(1)
	case b.Spilled && a.Filled > b.Filled:
		return game.Win(0)
	}
	return game.Ongoing
}

// compare is the result if the round ended now: more pieces filled wins,
// then fewer left dry.
func (g *Game) compare() game.Result {
	f0, f1 := g.P[0].Filled, g.P[1].Filled
	w0, w1 := g.Waste(0), g.Waste(1)
	switch {
	case f0 > f1 || f0 == f1 && w0 < w1:
		return game.Win(0)
	case f1 > f0 || f1 == f0 && w1 < w0:
		return game.Win(1)
	}
	return game.Tie
}

func (g *Game) Result() game.Result { return g.result }

// gridX is where the left edge of player p's grid is in the play area.
func gridX(p int) float64 {
	if p == 0 {
		return GridInset
	}
	return W - GridInset - Cols*Cell
}

// queueX is where the left edge of player p's queue is.
func queueX(p int) float64 {
	if p == 0 {
		return GridInset - QueueGap - Preview
	}
	return W - GridInset + QueueGap
}

// event notes that something happened to or by player p at x, y on their
// grid, counted in cells from its top left corner.
func (g *Game) event(kind string, p int, x, y float64) {
	g.events = append(g.events, game.Event{
		Kind: kind, Player: p,
		X: gridX(p) + x*Cell,
		Y: GridTop + y*Cell,
	})
}

func (g *Game) Events() []game.Event { return g.events }

type spot struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// setup is what the renderer draws by, all round.  Sides of a cell are
// bits, as Dir has them, and dirs gives the step across each, in bit
// order.
type setup struct {
	Cols         int            `json:"cols"`
	Rows         int            `json:"rows"`
	Cell         float64        `json:"cell"`
	Top          float64        `json:"top"`
	GridX        [2]float64     `json:"gridX"`
	QueueX       [2]float64     `json:"queueX"`
	Preview      float64        `json:"preview"`
	Shown        int            `json:"shown"`
	Source       spot           `json:"source"`
	SourceOut    Dir            `json:"sourceOut"`
	Blocked      []spot         `json:"blocked"`
	Queue        string         `json:"queue"`
	Opens        map[string]Dir `json:"opens"`
	Dirs         [4][2]int      `json:"dirs"`
	Countdown    int            `json:"countdown"`
	ReplaceDelay int            `json:"replaceDelay"`
}

func (g *Game) Setup() any {
	s := setup{
		Cols: Cols, Rows: Rows, Cell: Cell, Top: GridTop,
		GridX: [2]float64{gridX(0), gridX(1)}, QueueX: [2]float64{queueX(0), queueX(1)},
		Preview: Preview, Shown: Shown,
		Source: spot{g.SX, g.SY}, SourceOut: g.SOut,
		Queue: g.Queue, Opens: map[string]Dir{},
		Countdown: Countdown, ReplaceDelay: ReplaceDelay,
	}
	for y, row := range g.Layout {
		for x, c := range row {
			if c == Blocked {
				s.Blocked = append(s.Blocked, spot{x, y})
			}
		}
	}
	for k := 1; k < len(Kinds); k++ {
		s.Opens[Kinds[k:k+1]] = opens[k]
	}
	for i := range s.Dirs {
		s.Dirs[i] = steps[Dir(1)<<i]
	}
	return s
}

type flowView struct {
	X   int     `json:"x"`
	Y   int     `json:"y"`
	In  Dir     `json:"in"` // 0 while at the source
	Out Dir     `json:"out"`
	K   float64 `json:"k"` // how full the piece is, 0 to 1
}

type playerView struct {
	// Rows are top to bottom, a character a cell, from Kinds.  Full is the
	// same shape, each cell's filled channels as a digit: 1 across, 2 up
	// and down (for a cross), 3 both; 1 for any other piece filled.
	Rows    []string `json:"rows"`
	Full    []string `json:"full"`
	Cursor  spot     `json:"cursor"`
	Next    int      `json:"next"`
	Busy    int      `json:"busy"`
	Flow    flowView `json:"flow"`
	Filled  int      `json:"filled"`
	Waste   int      `json:"waste"`
	Spilled bool     `json:"spilled"`
}

// poolView is a solo round's reservoir: its cell, the side the coolant
// comes into it by, and how full it is, 0 to 1.
type poolView struct {
	X  int     `json:"x"`
	Y  int     `json:"y"`
	In Dir     `json:"in"`
	K  float64 `json:"k"`
}

type view struct {
	// Countdown is the ticks left before coolant flows, 0 once it does.
	Countdown int           `json:"countdown"`
	Players   [2]playerView `json:"players"`
	// Solo is set in a solo round, with the quota of pieces to fill, and
	// ToGo, how many more the pipe needs to reach it.  Pool is the
	// reservoir once it's marked, and Rush is set from then on.
	Solo  bool      `json:"solo,omitempty"`
	Quota int       `json:"quota,omitempty"`
	ToGo  int       `json:"toGo,omitempty"`
	Pool  *poolView `json:"pool,omitempty"`
	Rush  bool      `json:"rush,omitempty"`
}

func (g *Game) View() any {
	v := view{Countdown: max(0, Countdown-g.Tick)}
	for p := range g.P {
		pl := &g.P[p]
		w := &v.Players[p]
		for _, row := range pl.Grid {
			var kinds, full strings.Builder
			for _, c := range row {
				kinds.WriteByte(Kinds[c.Kind])
				full.WriteByte('0' + c.Full)
			}
			w.Rows = append(w.Rows, kinds.String())
			w.Full = append(w.Full, full.String())
		}
		f := pl.Flow
		w.Flow = flowView{X: f.X, Y: f.Y, In: f.In, Out: f.Out}
		if f.Dur > 0 {
			w.Flow.K = float64(f.T) / float64(f.Dur)
		}
		w.Cursor, w.Next, w.Busy = spot{pl.CX, pl.CY}, pl.Next%len(g.Queue), pl.Busy
		w.Filled, w.Waste, w.Spilled = pl.Filled, g.Waste(p), pl.Spilled
	}
	if g.solo {
		v.Solo, v.Quota, v.ToGo, v.Rush = true, SoloQuota, g.toGo(), g.Rush
		if g.Rush {
			v.Countdown = 0
			pv := &poolView{X: g.Pool.X, Y: g.Pool.Y, In: g.Pool.In}
			switch f := g.P[0].Flow; {
			case g.Poured > 0:
				pv.K = 1
			case f.X == g.Pool.X && f.Y == g.Pool.Y && f.In == g.Pool.In:
				pv.K = float64(f.T) / float64(f.Dur)
			}
			v.Pool = pv
		}
	}
	return v
}
