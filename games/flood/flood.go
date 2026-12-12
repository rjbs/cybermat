// Package flood is Floodgate, a territory tug of war after Flood (Simon
// Tatham's Portable Puzzle Collection) played two at a time, as in Filler.
//
// One grid of colored cells is shared.  Player 0 holds the region joined
// to the top left corner, player 1 the bottom right.  Flooding with a
// color turns a player's whole territory that color, and it takes in every
// unowned cell of that color joined to it.  Nobody may flood with their
// own color or the opponent's.  Floods are real-time, a short cooldown
// apart.  Holding more than half the board wins; so does holding more
// once no cell is left unowned, or at the limit, where level counts go to
// whoever reached theirs first.
package flood

import (
	"math/rand/v2"
	"slices"
	"strings"

	"cybermat/game"
)

const (
	Cols, Rows = 20, 13
	Colors     = 6
	Total      = Cols * Rows
	Need       = Total/2 + 1 // cells that win outright

	Cooldown = 36 // ticks from one flood to the next a player may make

	// A flood taking in at least BigCapture cells at once is marked.
	BigCapture = 10

	Limit = 45 * game.TickHz
)

// The grid is drawn Cell pixels to a cell, its top left at GridX, GridY in
// the play area.  Each player's palette of colors is a column of swatches
// beside their own corner of the grid: player 0's at the left, level with
// its top, player 1's at the right, level with its bottom.  Events are
// placed by these, and the renderer is sent them in the setup.
const (
	W         = 960.0 // the play area's width
	Cell      = 32.0
	GridX     = (W - Cols*Cell) / 2
	GridY     = 110.0
	Swatch    = 44.0
	SwatchGap = 10.0
	PanelGap  = 30.0 // between the grid and a palette
)

var Info = game.Info{
	Key:      "flood",
	Name:     "Floodgate",
	Goal:     "Spread!",
	Controls: "arrows pick a color, Space floods with it",
	Limit:    Limit,
	New:      func(seed uint64, _ game.Options) game.Game { return New(seed) },
	CPU: func(g game.Game, player, skill int, seed uint64) game.CPU {
		return &CPU{player: player, skill: skills[skill], rng: rand.New(rand.NewPCG(seed, 2))}
	},
}

// twin is the color that a cell's mirror image across the board has.
// Colors come in pairs, so that the two corners always start different
// colors, but the board is still the same from either side.
func twin(c uint8) uint8 { return c ^ 1 }

// order is the order of the colors in each player's palette.  Player 1's
// is player 0's twinned, so their selectors face the same choices.
var order = func() (o [2][Colors]uint8) {
	for i := range Colors {
		o[0][i] = uint8(i)
		o[1][i] = twin(uint8(i))
	}
	return o
}()

type spot struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// corners is where each player's territory starts.
var corners = [2]spot{{0, 0}, {Cols - 1, Rows - 1}}

var steps = [4]spot{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}

func inside(x, y int) bool { return x >= 0 && x < Cols && y >= 0 && y < Rows }

// Board is the grid: each cell's color, and its owner, 0, 1, or -1 for
// nobody.  All of a player's cells are always that player's color.
type Board struct {
	Cells [Rows][Cols]uint8
	Owner [Rows][Cols]int8
}

// capture is the unowned cells of color c that player p would take in by
// flooding with it: those joined to p's territory through cells of that
// color.
func (b *Board) capture(p int, c uint8) []spot {
	var seen [Rows][Cols]bool
	var got []spot
	for y := range Rows {
		for x := range Cols {
			if b.Owner[y][x] != int8(p) {
				continue
			}
			for _, d := range steps {
				nx, ny := x+d.X, y+d.Y
				if inside(nx, ny) && !seen[ny][nx] && b.Owner[ny][nx] < 0 && b.Cells[ny][nx] == c {
					seen[ny][nx] = true
					got = append(got, spot{nx, ny})
				}
			}
		}
	}
	for i := 0; i < len(got); i++ {
		s := got[i]
		for _, d := range steps {
			nx, ny := s.X+d.X, s.Y+d.Y
			if inside(nx, ny) && !seen[ny][nx] && b.Owner[ny][nx] < 0 && b.Cells[ny][nx] == c {
				seen[ny][nx] = true
				got = append(got, spot{nx, ny})
			}
		}
	}
	return got
}

// take turns player p's territory color c and gives them cells.
func (b *Board) take(p int, c uint8, cells []spot) {
	for y := range Rows {
		for x := range Cols {
			if b.Owner[y][x] == int8(p) {
				b.Cells[y][x] = c
			}
		}
	}
	for _, s := range cells {
		b.Owner[s.Y][s.X] = int8(p)
		b.Cells[s.Y][s.X] = c
	}
}

type Player struct {
	Color uint8 // of their territory
	Sel   uint8 // the color their selector is on
	Cool  int   // ticks left before they may flood again
	Count int   // cells held
	Since int   // the tick they came to hold Count cells
}

type Game struct {
	Board
	Tick   int
	P      [2]Player
	result game.Result
	events []game.Event // what happened in the last Step
}

// New colors the board at random, with each cell's mirror image through
// the center the twin of its color, and gives each player the region
// joined to their corner.
func New(seed uint64) *Game {
	rng := rand.New(rand.NewPCG(seed, 1))
	g := &Game{}
	for i := range Total / 2 {
		x, y := i%Cols, i/Cols
		c := uint8(rng.IntN(Colors))
		g.Cells[y][x] = c
		g.Cells[Rows-1-y][Cols-1-x] = twin(c)
	}
	for y := range Rows {
		for x := range Cols {
			g.Owner[y][x] = -1
		}
	}
	for p, s := range corners {
		c := g.Cells[s.Y][s.X]
		g.Owner[s.Y][s.X] = int8(p)
		got := g.capture(p, c)
		g.take(p, c, got)
		g.P[p] = Player{Color: c, Sel: order[p][0], Count: 1 + len(got)}
	}
	g.settle()
	return g
}

// allowed says whether player p may flood with color c: it's neither
// their color nor the opponent's.
func (g *Game) allowed(p int, c uint8) bool {
	return c != g.P[p].Color && c != g.P[1-p].Color
}

// shift moves player p's selector by dir places along their palette, to
// the nearest allowed color that way, wrapping around.
func (g *Game) shift(p, dir int) {
	pl := &g.P[p]
	i := 0
	for order[p][i] != pl.Sel {
		i++
	}
	for range Colors {
		i = (i + dir + Colors) % Colors
		if g.allowed(p, order[p][i]) {
			pl.Sel = order[p][i]
			return
		}
	}
}

// settle moves any selector left on a color that's no longer allowed on to
// the next that is.
func (g *Game) settle() {
	for p := range g.P {
		if !g.allowed(p, g.P[p].Sel) {
			g.shift(p, 1)
		}
	}
}

func (g *Game) Step(in [2]game.Input) {
	g.events = g.events[:0]
	if g.result.Done {
		return
	}
	g.Tick++

	var floods [2]bool
	for p := range g.P {
		if in[p].Tapped(game.Up) || in[p].Tapped(game.Left) {
			g.shift(p, -1)
		}
		if in[p].Tapped(game.Down) || in[p].Tapped(game.Right) {
			g.shift(p, 1)
		}
		pl := &g.P[p]
		if pl.Cool > 0 {
			pl.Cool--
		}
		floods[p] = pl.Cool == 0 && in[p].Tapped(game.A) && g.allowed(p, pl.Sel)
	}

	// Both players' floods are worked out from the board as it was before
	// either.  Two can only reach the same cell by flooding with the same
	// color, and then each reaches the whole of every region the other
	// does, so those regions are fought over and go to neither.
	var got [2][]spot
	for p := range g.P {
		if floods[p] {
			got[p] = g.capture(p, g.P[p].Sel)
		}
	}
	if floods[0] && floods[1] && g.P[0].Sel == g.P[1].Sel {
		var both [Rows][Cols]int
		for _, cells := range got {
			for _, s := range cells {
				both[s.Y][s.X]++
			}
		}
		for p := range got {
			got[p] = slices.DeleteFunc(got[p], func(s spot) bool { return both[s.Y][s.X] == 2 })
		}
	}
	for p := range g.P {
		if !floods[p] {
			continue
		}
		pl := &g.P[p]
		pl.Color, pl.Cool = pl.Sel, Cooldown
		g.take(p, pl.Color, got[p])
		if len(got[p]) > 0 {
			pl.Count += len(got[p])
			pl.Since = g.Tick
		}
		x, y := g.centroid(p, got[p])
		g.event(game.Fire, p, x, y)
		if len(got[p]) >= BigCapture {
			g.event(game.Cleared, p, x, y)
		}
	}
	g.settle()
	g.result = g.decide()
}

// centroid is the middle of cells, counted in cells from the grid's top
// left corner, or of player p's corner cell if there are none.
func (g *Game) centroid(p int, cells []spot) (x, y float64) {
	if len(cells) == 0 {
		return float64(corners[p].X) + 0.5, float64(corners[p].Y) + 0.5
	}
	for _, s := range cells {
		x += float64(s.X) + 0.5
		y += float64(s.Y) + 0.5
	}
	return x / float64(len(cells)), y / float64(len(cells))
}

// decide ends the round when a player holds a majority, or the board is
// all owned, or at the limit.
func (g *Game) decide() game.Result {
	for p := range g.P {
		if g.P[p].Count >= Need {
			return game.Win(p)
		}
	}
	if g.P[0].Count+g.P[1].Count == Total || g.Tick >= Limit {
		return g.compare()
	}
	return game.Ongoing
}

// compare is the result if the round ended now: more cells wins, then
// having reached that many first.
func (g *Game) compare() game.Result {
	a, b := g.P[0], g.P[1]
	switch {
	case a.Count > b.Count || a.Count == b.Count && a.Since < b.Since:
		return game.Win(0)
	case b.Count > a.Count || a.Count == b.Count && b.Since < a.Since:
		return game.Win(1)
	}
	return game.Tie
}

func (g *Game) Result() game.Result { return g.result }

// event notes that something happened by player p at x, y on the grid,
// counted in cells from its top left corner.
func (g *Game) event(kind string, p int, x, y float64) {
	g.events = append(g.events, game.Event{Kind: kind, Player: p, X: GridX + x*Cell, Y: GridY + y*Cell})
}

func (g *Game) Events() []game.Event { return g.events }

// paletteAt is where the top left of player p's palette is.
func paletteAt(p int) (x, y float64) {
	if p == 0 {
		return GridX - PanelGap - Swatch, GridY
	}
	return GridX + Cols*Cell + PanelGap, GridY + Rows*Cell - (Colors*Swatch + (Colors-1)*SwatchGap)
}

// setup is what the renderer draws by, all round.  Colors are numbered 0
// to Colors-1; the renderer chooses how each looks.
type setup struct {
	Cols      int              `json:"cols"`
	Rows      int              `json:"rows"`
	Cell      float64          `json:"cell"`
	X         float64          `json:"x"`
	Y         float64          `json:"y"`
	Colors    int              `json:"colors"`
	Order     [2][Colors]uint8 `json:"order"`
	PaletteX  [2]float64       `json:"paletteX"`
	PaletteY  [2]float64       `json:"paletteY"`
	Swatch    float64          `json:"swatch"`
	SwatchGap float64          `json:"swatchGap"`
	Corners   [2]spot          `json:"corners"`
	Cooldown  int              `json:"cooldown"`
	Need      int              `json:"need"`
	Total     int              `json:"total"`
}

func (g *Game) Setup() any {
	s := setup{
		Cols: Cols, Rows: Rows, Cell: Cell, X: GridX, Y: GridY,
		Colors: Colors, Order: order,
		Swatch: Swatch, SwatchGap: SwatchGap,
		Corners: corners, Cooldown: Cooldown, Need: Need, Total: Total,
	}
	for p := range s.PaletteX {
		s.PaletteX[p], s.PaletteY[p] = paletteAt(p)
	}
	return s
}

type playerView struct {
	Color uint8 `json:"color"`
	Sel   uint8 `json:"sel"`
	Cool  int   `json:"cool"`
	Count int   `json:"count"`
	Gain  int   `json:"gain"` // cells flooding with Sel would take in now
}

type view struct {
	// Cells is the board's rows, top to bottom, each cell's color a digit.
	// Marks is the same shape: '0' or '1' for a cell a player owns;
	// for an unowned cell, 'a' if player 0's selected color would take it
	// in, 'b' if player 1's would, 'c' if both would, and '.' if neither.
	Cells   []string      `json:"cells"`
	Marks   []string      `json:"marks"`
	Players [2]playerView `json:"players"`
}

func (g *Game) View() any {
	var preview [Rows][Cols]byte
	v := view{}
	for p := range g.P {
		pl := g.P[p]
		got := g.capture(p, pl.Sel)
		for _, s := range got {
			preview[s.Y][s.X] |= 1 << p
		}
		v.Players[p] = playerView{Color: pl.Color, Sel: pl.Sel, Cool: pl.Cool, Count: pl.Count, Gain: len(got)}
	}
	for y := range Rows {
		var cells, marks strings.Builder
		for x := range Cols {
			cells.WriteByte('0' + g.Cells[y][x])
			switch o := g.Owner[y][x]; {
			case o >= 0:
				marks.WriteByte('0' + byte(o))
			case preview[y][x] != 0:
				marks.WriteByte('a' - 1 + preview[y][x])
			default:
				marks.WriteByte('.')
			}
		}
		v.Cells = append(v.Cells, cells.String())
		v.Marks = append(v.Marks, marks.String())
	}
	return v
}
