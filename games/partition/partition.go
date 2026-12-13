// Package partition is Partition, an area-capture race after JezzBall
// (Microsoft Entertainment Pack, 1992).
//
// Each player has a box of their own, side by side, with the same walls and
// the same balls bouncing in it at the start.  A wall started at the
// crosshair grows both ways at once, each half until it meets a wall or the
// edge.  A ball that touches a half while it's still growing breaks that
// half and stuns its builder for a moment.  When a half is finished, every
// region with no ball in it is captured.  First to capture three quarters
// of the open area wins; at the limit, the larger share wins, or failing
// that whoever reached it first.
//
// Alone, a player wins by capturing three quarters before the limit, and
// has three hearts: each wall a ball breaks costs one, and losing the last
// loses the round.
package partition

import (
	"math"
	"math/rand/v2"
	"strings"

	"cybermat/game"
)

// The game is played in cells: a box is Cols by Rows of them, and balls
// and walls are measured in cells too.  Only at and the setup turn cells
// into pixels.
const (
	Cols, Rows = 24, 27

	BallR     = 0.4  // half the side of the square a ball bounces by
	BallSpeed = 0.25 // per tick along each axis: balls always fly diagonally
	WallSpeed = 0.2  // per tick, for each half of a wall

	CursorRepeat = 4 // ticks per cell the crosshair moves while held
	StunTicks    = 60

	WinShare = 0.75
	Limit    = 45 * game.TickHz

	Hearts = 3 // a solo player's, each lost to a broken wall
)

// The boxes are drawn Cell pixels to a cell, BoxTop pixels down the play
// area and BoxInset pixels in from its sides.
const (
	W        = 960.0 // the play area's width
	Cell     = 18.0
	BoxTop   = 70.0
	BoxInset = 24.0
)

var Info = game.Info{
	Key:      "partition",
	Name:     "Partition",
	Goal:     "Capture!",
	Controls: "arrows aim, X turns, Z builds a wall",
	Original: "JezzBall (Microsoft, 1992)",
	HowTo:    "Balls bounce around your box. Start a wall at your crosshair and it grows both ways until each half meets a wall; any region left with no ball in it is captured. A ball that touches a half while it's still growing breaks it and stuns you for a moment. First to capture three quarters of the open area wins. Alone, do it before the clock, with three hearts to lose.",
	About:    "JezzBall was a Windows game from one of Microsoft's Entertainment Packs. Atoms bounce around a box as you build walls across it, and a level is cleared by closing off three quarters of the area, while a wall struck by an atom before it's finished costs a life. Its simple, tense play made it a fixture on Windows PCs of the 1990s.",
	Limit:    Limit,
	Solo:     true,
	Halves:   true,
	New: func(seed uint64, opt game.Options) game.Game {
		g := New(seed)
		g.untimed = opt.Untimed
		if opt.Solo {
			g.solo, g.hearts = true, Hearts
		}
		return g
	},
	CPU: func(g game.Game, player, skill int, seed uint64) game.CPU {
		sk := skills[skill]
		if g.(*Game).solo {
			sk = sk.solo()
		}
		return &CPU{player: player, skill: sk, rng: rand.New(rand.NewPCG(seed, 2))}
	},
}

// Grid is a box's cells, indexed [row][column], true where filled: walls,
// built or there from the start, and captured area.
type Grid [Rows][Cols]bool

// solid says whether the cell at x, y is filled or outside the box.
func (gr *Grid) solid(x, y int) bool {
	return x < 0 || x >= Cols || y < 0 || y >= Rows || gr[y][x]
}

func (gr *Grid) count() int {
	n := 0
	for _, row := range gr {
		for _, c := range row {
			if c {
				n++
			}
		}
	}
	return n
}

// hex encodes gr a bit a cell, row by row, four cells to a hex digit with
// the leftmost cell the high bit.
func (gr *Grid) hex() string {
	var sb strings.Builder
	nibble, bits := 0, 0
	for _, row := range gr {
		for _, c := range row {
			nibble <<= 1
			if c {
				nibble |= 1
			}
			if bits++; bits == 4 {
				sb.WriteByte("0123456789abcdef"[nibble])
				nibble, bits = 0, 0
			}
		}
	}
	if bits > 0 {
		sb.WriteByte("0123456789abcdef"[nibble<<(4-bits)])
	}
	return sb.String()
}

// regions labels each open cell of gr with a region number from 1, open
// cells that touch side by side sharing a region, and returns the labels
// and each region's size, indexed by label.
func (gr *Grid) regions() (*[Rows][Cols]int16, []int) {
	var label [Rows][Cols]int16
	sizes := []int{0}
	var queue [][2]int
	for y := range Rows {
		for x := range Cols {
			if gr[y][x] || label[y][x] != 0 {
				continue
			}
			id := int16(len(sizes))
			sizes = append(sizes, 0)
			label[y][x] = id
			queue = append(queue[:0], [2]int{x, y})
			for len(queue) > 0 {
				c := queue[len(queue)-1]
				queue = queue[:len(queue)-1]
				sizes[id]++
				for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
					nx, ny := c[0]+d[0], c[1]+d[1]
					if !gr.solid(nx, ny) && label[ny][nx] == 0 {
						label[ny][nx] = id
						queue = append(queue, [2]int{nx, ny})
					}
				}
			}
		}
	}
	return &label, sizes
}

// enclose fills every region of gr that none of balls is in, and returns
// how many cells it filled and the sums of their x and y, for finding
// their middle.
func (gr *Grid) enclose(balls []Ball) (n int, sx, sy float64) {
	label, sizes := gr.regions()
	live := make([]bool, len(sizes))
	for _, b := range balls {
		b.cells(func(x, y int) { live[label[y][x]] = true })
	}
	for y := range Rows {
		for x := range Cols {
			if id := label[y][x]; id != 0 && !live[id] {
				gr[y][x] = true
				n++
				sx += float64(x) + 0.5
				sy += float64(y) + 0.5
			}
		}
	}
	return n, sx, sy
}

// Ball is a ball's center and velocity, in cells.  It bounces as a square
// BallR from its center to each side.
type Ball struct {
	X, Y, VX, VY float64
}

// cells calls f with every cell b overlaps that's inside the box.
func (b Ball) cells(f func(x, y int)) {
	for y := int(b.Y - BallR); float64(y) < b.Y+BallR; y++ {
		for x := int(b.X - BallR); float64(x) < b.X+BallR; x++ {
			if x >= 0 && x < Cols && y >= 0 && y < Rows {
				f(x, y)
			}
		}
	}
}

// move advances b a tick, bouncing off any solid cell or edge its leading
// side would cross into.  Each axis moves in turn, so a corner turns back
// whichever axis meets it.
//
// Only a cell newly entered counts.  A ball already overlapping a cell (as
// it may when the cell is filled under it) slides out of it rather than
// being trapped.
func (b *Ball) move(gr *Grid) {
	if c, ok := entered(b.X, b.VX); !ok || !span(b.Y, func(r int) bool { return gr.solid(c, r) }) {
		b.X += b.VX
	} else {
		b.VX = -b.VX
	}
	if r, ok := entered(b.Y, b.VY); !ok || !span(b.X, func(c int) bool { return gr.solid(c, r) }) {
		b.Y += b.VY
	} else {
		b.VY = -b.VY
	}
}

// entered is the column (or row) that a ball at p would newly reach by
// moving v along that axis, if it would reach one.
func entered(p, v float64) (int, bool) {
	if v > 0 {
		was, now := math.Ceil(p+BallR), math.Ceil(p+v+BallR)
		return int(now) - 1, now > was
	}
	was, now := math.Floor(p-BallR), math.Floor(p+v-BallR)
	return int(now), now < was
}

// span says whether solid holds for any of the rows (or columns) a ball
// centered at p across the other axis overlaps.
func span(p float64, solid func(int) bool) bool {
	for i := int(math.Floor(p - BallR)); float64(i) < p+BallR; i++ {
		if solid(i) {
			return true
		}
	}
	return false
}

// The states of a half wall.
const (
	Growing = iota
	Built
	Broken
)

// Half is one of a wall's two halves.  Len runs from the middle of the
// wall's start cell to the half's tip, in cells.
type Half struct {
	Len   float64
	State int
}

// Wall is the wall a player is building, started at cell X, Y.  Halves[0]
// grows toward lower x (or y), Halves[1] toward higher.
type Wall struct {
	X, Y   int
	Horiz  bool
	Halves [2]Half
}

func (w *Wall) step(h int) (dx, dy int) {
	if w.Horiz {
		return 2*h - 1, 0
	}
	return 0, 2*h - 1
}

// reach is how many cells half h has to fill, from its start cell to the
// last before something solid.
func (w *Wall) reach(gr *Grid, h int) int {
	dx, dy := w.step(h)
	n := 1
	for !gr.solid(w.X+n*dx, w.Y+n*dy) {
		n++
	}
	return n
}

// rect is what half h covers when it's l long: x0, y0, x1, y1, in cells.
func (w *Wall) rect(h int, l float64) (x0, y0, x1, y1 float64) {
	along, across := float64(w.X), float64(w.Y)
	if !w.Horiz {
		along, across = across, along
	}
	lo, hi := along+0.5, along+0.5+l
	if h == 0 {
		lo, hi = along+0.5-l, along+0.5
	}
	if w.Horiz {
		return lo, across, hi, across + 1
	}
	return across, lo, across + 1, hi
}

// touches says whether ball b overlaps the rectangle x0, y0, x1, y1, grown
// by margin all round.
func (b Ball) touches(x0, y0, x1, y1, margin float64) bool {
	r := BallR + margin
	return b.X+r > x0 && b.X-r < x1 && b.Y+r > y0 && b.Y-r < y1
}

// Player is one box and what its player is doing in it.
type Player struct {
	Grid  Grid
	Balls []Ball
	Wall  *Wall // being built, or nil
	// CX and CY are the crosshair's cell; Horiz is which way it builds.
	CX, CY int
	Horiz  bool
	Stun   int // ticks left before another wall can be started

	Captured int // cells filled since the start
	At       int // the tick Captured last went up

	held int // ticks a direction has been held
}

type Game struct {
	Tick   int
	P      [2]Player
	start  Grid // as both boxes began
	open   int  // cells open at the start
	need   int  // cells to capture to win
	result game.Result
	events []game.Event // what happened in the last Step
	// solo is set when only player 0 plays: they win by capturing enough
	// before the limit, and lose when a ball has broken their walls
	// hearts times.
	solo    bool
	untimed bool // set for a solo round with no clock (Options.Untimed)
	hearts  int
}

func New(seed uint64) *Game {
	rng := rand.New(rand.NewPCG(seed, 1))
	gr := startWalls(rng)
	balls := startBalls(&gr, 3+rng.IntN(2), rng)
	g := &Game{start: gr, open: Rows*Cols - gr.count()}
	g.need = int(math.Ceil(float64(g.open) * WinShare))
	for p := range g.P {
		g.P[p] = Player{
			Grid: gr, Balls: append([]Ball(nil), balls...),
			CX: Cols / 2, CY: Rows / 2, Horiz: true,
		}
	}
	return g
}

// startWalls puts up one wall right across the box, a third to two thirds
// of the way, and a stub in from an edge at right angles to it, stopping
// short of anything it would meet.
func startWalls(rng *rand.Rand) Grid {
	var gr Grid
	horiz := rng.IntN(2) == 0
	if horiz {
		y := Rows/3 + rng.IntN(Rows/3+1)
		for x := range Cols {
			gr[y][x] = true
		}
	} else {
		x := Cols/3 + rng.IntN(Cols/3+1)
		for y := range Rows {
			gr[y][x] = true
		}
	}

	x, y, dx, dy := 0, 0, 0, 1
	if horiz {
		x = 2 + rng.IntN(Cols-4)
		if rng.IntN(2) == 0 {
			y, dy = Rows-1, -1
		}
	} else {
		y, dx, dy = 2+rng.IntN(Rows-4), 1, 0
		if rng.IntN(2) == 0 {
			x, dx = Cols-1, -1
		}
	}
	for n := 3 + rng.IntN(6); n > 0 && !gr.solid(x+2*dx, y+2*dy) && !gr[y][x]; n-- {
		gr[y][x] = true
		x, y = x+dx, y+dy
	}
	return gr
}

// startBalls places n balls in gr's open regions in turn, largest region
// first, so that no region starts empty, each at the middle of a cell with
// room all round, flying off at random diagonals.
func startBalls(gr *Grid, n int, rng *rand.Rand) []Ball {
	label, sizes := gr.regions()
	var order []int16
	for id := 1; id < len(sizes); id++ {
		order = append(order, int16(id))
	}
	for i := 1; i < len(order); i++ {
		for j := i; j > 0 && sizes[order[j]] > sizes[order[j-1]]; j-- {
			order[j], order[j-1] = order[j-1], order[j]
		}
	}
	var balls []Ball
	for i := range n {
		id := order[i%len(order)]
		var spots [][2]int
		for y := range Rows {
			for x := range Cols {
				if label[y][x] == id && roomy(gr, x, y) {
					spots = append(spots, [2]int{x, y})
				}
			}
		}
		s := spots[rng.IntN(len(spots))]
		b := Ball{X: float64(s[0]) + 0.5, Y: float64(s[1]) + 0.5, VX: BallSpeed, VY: BallSpeed}
		if rng.IntN(2) == 0 {
			b.VX = -b.VX
		}
		if rng.IntN(2) == 0 {
			b.VY = -b.VY
		}
		balls = append(balls, b)
	}
	return balls
}

// roomy says whether the cell at x, y and all eight around it are open.
func roomy(gr *Grid, x, y int) bool {
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			if gr.solid(x+dx, y+dy) {
				return false
			}
		}
	}
	return true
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
		g.control(p, in[p])
		pl := &g.P[p]
		for i := range pl.Balls {
			pl.Balls[i].move(&pl.Grid)
		}
		if pl.Wall != nil {
			g.grow(p)
		}
	}
	g.result = g.decide()
}

var arrows = [4]struct {
	button game.Buttons
	dx, dy int
}{{game.Left, -1, 0}, {game.Right, 1, 0}, {game.Up, 0, -1}, {game.Down, 0, 1}}

// control applies one player's input for a tick.  A held direction moves
// the crosshair a cell at once and another every CursorRepeat ticks.
func (g *Game) control(p int, in game.Input) {
	pl := &g.P[p]
	if pl.Stun > 0 {
		pl.Stun--
	}
	dx, dy := 0, 0
	for _, a := range arrows {
		if in.Holding(a.button) || in.Tapped(a.button) {
			dx, dy = dx+a.dx, dy+a.dy
		}
	}
	if dx != 0 || dy != 0 {
		if pl.held%CursorRepeat == 0 {
			pl.CX = max(0, min(Cols-1, pl.CX+dx))
			pl.CY = max(0, min(Rows-1, pl.CY+dy))
		}
		pl.held++
	} else {
		pl.held = 0
	}
	if in.Tapped(game.B) {
		pl.Horiz = !pl.Horiz
	}
	if in.Tapped(game.A) && pl.Wall == nil && pl.Stun == 0 && !pl.Grid[pl.CY][pl.CX] {
		pl.Wall = &Wall{X: pl.CX, Y: pl.CY, Horiz: pl.Horiz}
		g.event(game.Fire, p, float64(pl.CX)+0.5, float64(pl.CY)+0.5)
	}
}

// grow extends player p's wall a tick.  A half that a ball now touches is
// broken, stunning the player; one that reaches something solid is built,
// filling its cells, and then any region left with no ball is captured.
func (g *Game) grow(p int) {
	pl := &g.P[p]
	w := pl.Wall
	whole := w.Halves[0].State != Broken && w.Halves[1].State != Broken
	built := false
	for h := range w.Halves {
		hf := &w.Halves[h]
		if hf.State != Growing {
			continue
		}
		reach := w.reach(&pl.Grid, h)
		hf.Len = min(float64(reach)-0.5, hf.Len+WallSpeed)
		x0, y0, x1, y1 := w.rect(h, hf.Len)
		if b, ok := struck(pl.Balls, x0, y0, x1, y1); ok {
			hf.State = Broken
			pl.Stun = StunTicks
			g.event(game.Hit, p, max(x0, min(x1, b.X)), max(y0, min(y1, b.Y)))
			if g.solo && whole {
				g.loseHeart(p, b)
				whole = false
			}
			continue
		}
		if hf.Len >= float64(reach)-0.5 {
			hf.State = Built
			dx, dy := w.step(h)
			for i := range reach {
				pl.Grid[w.Y+i*dy][w.X+i*dx] = true
			}
			built = true
		}
	}
	if built {
		if n, sx, sy := pl.Grid.enclose(pl.Balls); n > 0 {
			g.event(game.Cleared, p, sx/float64(n), sy/float64(n))
		}
		if c := pl.Grid.count() - g.start.count(); c > pl.Captured {
			pl.Captured, pl.At = c, g.Tick
		}
	}
	if w.Halves[0].State != Growing && w.Halves[1].State != Growing {
		pl.Wall = nil
	}
}

// loseHeart takes a heart from a solo player whose wall ball b has just
// broken, blowing them up at b if it was their last.
func (g *Game) loseHeart(p int, b Ball) {
	if g.hearts--; g.hearts == 0 {
		g.event(game.Destroyed, p, b.X, b.Y)
	}
}

// struck is the first of balls touching the rectangle x0, y0, x1, y1.
func struck(balls []Ball, x0, y0, x1, y1 float64) (Ball, bool) {
	for _, b := range balls {
		if b.touches(x0, y0, x1, y1, 0) {
			return b, true
		}
	}
	return Ball{}, false
}

// decide ends the round once either player has captured enough, or at the
// limit: the larger capture wins, or with captures level, whoever reached
// theirs first.
func (g *Game) decide() game.Result {
	a, b := g.P[0], g.P[1]
	if g.solo {
		switch {
		case a.Captured >= g.need:
			return game.Win(0)
		case g.hearts == 0 || g.timeUp(Limit):
			return game.Beaten
		}
		return game.Ongoing
	}
	switch {
	case a.Captured < g.need && b.Captured < g.need && g.Tick < Limit:
		return game.Ongoing
	case a.Captured != b.Captured:
		return game.Win(boolInt(b.Captured > a.Captured))
	case a.At != b.At:
		return game.Win(boolInt(b.At < a.At))
	}
	return game.Tie
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (g *Game) Result() game.Result { return g.result }

// at is where the point x, y of player p's box, in cells, is in the play
// area, in pixels.
func at(p int, x, y float64) (float64, float64) {
	return boxX(p) + x*Cell, BoxTop + y*Cell
}

// boxX is where the left edge of player p's box is in the play area.
func boxX(p int) float64 {
	if p == 0 {
		return BoxInset
	}
	return W - BoxInset - Cols*Cell
}

// event notes that something happened to or by player p at x, y in their
// box, in cells.
func (g *Game) event(kind string, p int, x, y float64) {
	px, py := at(p, x, y)
	g.events = append(g.events, game.Event{Kind: kind, Player: p, X: px, Y: py})
}

func (g *Game) Events() []game.Event { return g.events }

// setup is what the renderer draws by, all round.
type setup struct {
	Cols  int        `json:"cols"`
	Rows  int        `json:"rows"`
	Cell  float64    `json:"cell"`
	Top   float64    `json:"top"`
	BoxX  [2]float64 `json:"boxX"`
	BallR float64    `json:"ballR"` // in cells
	// Start is the walls both boxes began with, encoded as the view's
	// filled cells are.
	Start     string `json:"start"`
	Open      int    `json:"open"` // cells that were open at the start
	Need      int    `json:"need"` // cells to capture to win
	StunTicks int    `json:"stunTicks"`
}

func (g *Game) Setup() any {
	return setup{
		Cols: Cols, Rows: Rows, Cell: Cell, Top: BoxTop,
		BoxX:  [2]float64{boxX(0), boxX(1)},
		BallR: BallR, Start: g.start.hex(),
		Open: g.open, Need: g.need, StunTicks: StunTicks,
	}
}

// wallView is a wall being built.  Len and State are its halves', toward
// lower x (or y) first; lengths are in cells from the middle of the start
// cell.
type wallView struct {
	X     int        `json:"x"`
	Y     int        `json:"y"`
	Horiz bool       `json:"horiz"`
	Len   [2]float64 `json:"len"`
	State [2]int     `json:"state"` // 0 growing, 1 built, 2 broken
}

type boxView struct {
	// Filled is the box's filled cells, row by row, a bit a cell, four
	// cells to a hex digit with the leftmost the high bit.
	Filled   string       `json:"filled"`
	Balls    [][2]float64 `json:"balls"` // centers, in cells
	Wall     *wallView    `json:"wall"`
	Cursor   [2]int       `json:"cursor"`
	Horiz    bool         `json:"horiz"`
	Stun     int          `json:"stun"`
	Captured int          `json:"captured"`
}

type view struct {
	Boxes [2]boxView `json:"boxes"`
	// Solo is set when only player 0 plays, with Hearts left of Hearts
	// in all.
	Solo   bool `json:"solo,omitempty"`
	Hearts int  `json:"hearts,omitempty"`
	Of     int  `json:"of,omitempty"`
}

// round2 is x to two places, which is all a renderer needs of a cell
// position, and keeps the view short.
func round2(x float64) float64 { return math.Round(x*100) / 100 }

func (g *Game) View() any {
	var v view
	if g.solo {
		v.Solo, v.Hearts, v.Of = true, g.hearts, Hearts
	}
	for p := range g.P {
		pl := &g.P[p]
		b := &v.Boxes[p]
		b.Filled = pl.Grid.hex()
		for _, ball := range pl.Balls {
			b.Balls = append(b.Balls, [2]float64{round2(ball.X), round2(ball.Y)})
		}
		if w := pl.Wall; w != nil {
			b.Wall = &wallView{
				X: w.X, Y: w.Y, Horiz: w.Horiz,
				Len:   [2]float64{round2(w.Halves[0].Len), round2(w.Halves[1].Len)},
				State: [2]int{w.Halves[0].State, w.Halves[1].State},
			}
		}
		b.Cursor = [2]int{pl.CX, pl.CY}
		b.Horiz, b.Stun, b.Captured = pl.Horiz, pl.Stun, pl.Captured
	}
	return v
}

// timeUp says whether a solo round's clock, limit ticks long, has run
// out.  A round with no clock never runs out.
func (g *Game) timeUp(limit int) bool {
	return !g.untimed && g.Tick >= limit
}
