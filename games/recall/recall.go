// Package recall is Recall, a memory-matching race after the N-Mark Spade
// card game in Super Mario Bros. 3 (Nintendo, 1988), itself the old card
// game Concentration.
//
// Each player has their own grid of face-down cards: the same pairs, but
// shuffled differently for each, so that watching the other board teaches
// nothing about your own.  A player turns one card up, then another.  A
// pair is taken and scores; two that differ stay up a moment to be
// remembered, then turn back down.  Turning a card takes time, and so does
// a miss, so guessing loses to remembering.  The first to take every pair
// wins; at the limit, whoever has more pairs wins, and level counts go to
// whoever got there first.
//
// Alone, a player is shown their whole board face up for a moment to
// memorize, then it turns down, and they must take every pair with no
// more than a few misses, before the clock runs out if there is one.
package recall

import (
	"math/rand/v2"

	"cybermat/game"
)

const (
	Cols, Rows = 4, 4
	Cards      = Cols * Rows
	Pairs      = Cards / 2

	// FlipTicks is how long a card takes to turn over either way.  A
	// player can't turn another card while one of theirs is turning up.
	FlipTicks = 15
	// MatchShow is how long a pair just found stays up before it's taken.
	MatchShow = 24
	// MissShow is how long two cards that don't match stay up before they
	// turn back down.
	MissShow = 54

	// A held direction moves the cursor once, then again after AutoDelay
	// ticks and every AutoRepeat ticks after that.
	AutoDelay  = 12
	AutoRepeat = 6

	Limit = 45 * game.TickHz

	// Preview is how long a solo player's board is shown face up before
	// it turns down, and Mistakes how many misses they may make: the
	// last one loses.
	Preview  = 3 * game.TickHz
	Mistakes = 3
)

// The boards are drawn with cards CardW by CardH pixels and Gap apart,
// BoardTop pixels down the play area, side by side about its middle.
// Events are placed by these, and the renderer is sent them in the setup.
const (
	W        = 960.0 // the play area's width
	CardW    = 76.0
	CardH    = 100.0
	Gap      = 12.0
	BoardTop = 96.0
	Middle   = 100.0 // between the boards
)

var Info = game.Info{
	Key:      "recall",
	Name:     "Recall",
	Goal:     "Match!",
	Controls: "arrows move, Z turns a card",
	Original: "the N-Mark Spade game in Super Mario Bros. 3 (Nintendo, 1988)",
	HowTo:    "Turn up two cards at a time on your own grid. A matching pair is yours; two that differ stay up a moment, then turn back down, so remember them. Your rival has the same pairs shuffled differently, so watching their board won't help, and every miss costs time. First to take every pair wins. Alone, you see the whole board for a moment first, then must clear it before your third miss.",
	About:    "In Super Mario Bros. 3, an N-Mark Spade panel on the world map opens a bonus game: a grid of face-down cards to turn over two at a time, a matched pair winning the item pictured, such as a mushroom, a fire flower or a star. Two misses end it. The game is Concentration, the old card game also called Memory or Pairs.",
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
		return &CPU{player: player, skill: skills[skill], rng: rand.New(rand.NewPCG(seed, 2))}
	},
}

// The states a card can be in.  A card is Rising or Falling while it turns
// up or down.
const (
	Down = iota
	Rising
	Up
	Falling
	Taken
)

var stateNames = [...]string{Down: "down", Rising: "rising", Up: "up", Falling: "falling", Taken: "taken"}

// Card is one card on a board: its face, which of Pairs it shows, and its
// state, T ticks since it entered it.
type Card struct {
	Face  int
	State int
	T     int
}

// The stages of a player's turn.  A player may turn a card over only when
// Ready, with no card up, or Open, with one.
const (
	Ready  = iota
	First  // the first card is turning up
	Open   // the first card is up
	Second // the second card is turning up
	Match  // the two are up and alike, about to be taken
	Miss   // the two are up and differ, about to turn back down
	Hide   // the two are turning back down
)

type Player struct {
	Cards  [Cards]Card // row by row from the top left
	CX, CY int         // the cursor
	Stage  int
	Wait   int    // ticks left in the stage, for those that end on their own
	Picks  [2]int // the cards turned this turn
	Pairs  int
	At     int    // the tick Pairs was reached
	held   [4]int // ticks each direction has been held
}

type Game struct {
	Tick   int
	P      [2]Player
	result game.Result
	events []game.Event // what happened in the last Step
	// solo is set when only player 0 plays: their board starts face up
	// for Preview ticks, and they have mistakes misses left to make.
	solo     bool
	mistakes int
	untimed  bool // set for a solo round with no clock (Options.Untimed)
}

// New deals each player the same pairs, in a different order.
func New(seed uint64) *Game {
	rng := rand.New(rand.NewPCG(seed, 1))
	g := &Game{}
	var faces [2][Cards]int
	for p := range faces {
		for {
			for i, k := range rng.Perm(Cards) {
				faces[p][i] = k / 2
			}
			if p == 0 || faces[1] != faces[0] {
				break
			}
		}
	}
	for p := range g.P {
		for i := range g.P[p].Cards {
			g.P[p].Cards[i].Face = faces[p][i]
		}
	}
	return g
}

// goSolo makes g a round for player 0 alone, their cards turned up to be
// memorized.
func (g *Game) goSolo() {
	g.solo, g.mistakes = true, Mistakes
	for i := range g.P[0].Cards {
		g.P[0].Cards[i].State = Up
	}
}

func (g *Game) Step(in [2]game.Input) {
	g.events = g.events[:0]
	if g.result.Done {
		return
	}
	g.Tick++
	if g.solo && g.Tick == Preview {
		for i := range g.P[0].Cards {
			if c := &g.P[0].Cards[i]; c.State == Up {
				*c = Card{Face: c.Face, State: Falling}
			}
		}
	}
	for p := range g.P {
		if g.solo && p == 1 {
			continue
		}
		g.control(p, in[p])
		g.advance(p)
	}
	g.result = g.decide()
}

var cursorMoves = [4]struct {
	button game.Buttons
	dx, dy int
}{{game.Up, 0, -1}, {game.Down, 0, 1}, {game.Left, -1, 0}, {game.Right, 1, 0}}

// control moves player p's cursor, wrapping around the edges of the board,
// and turns the card under it, if they ask and may.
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
	i := pl.CY*Cols + pl.CX
	if !in.Tapped(game.A) || pl.Cards[i].State != Down {
		return
	}
	switch pl.Stage {
	case Ready:
		pl.Picks[0], pl.Stage = i, First
	case Open:
		pl.Picks[1], pl.Stage = i, Second
	default:
		return
	}
	pl.Cards[i] = Card{Face: pl.Cards[i].Face, State: Rising}
	pl.Wait = FlipTicks
	g.event(game.Fire, p, i)
}

// advance moves player p's cards along in their turning, and their turn
// along when its stage ends.
func (g *Game) advance(p int) {
	pl := &g.P[p]
	for i := range pl.Cards {
		c := &pl.Cards[i]
		c.T++
		switch {
		case c.State == Rising && c.T >= FlipTicks:
			c.State, c.T = Up, 0
		case c.State == Falling && c.T >= FlipTicks:
			c.State, c.T = Down, 0
		}
	}
	if pl.Wait == 0 {
		return
	}
	if pl.Wait--; pl.Wait > 0 {
		return
	}
	a, b := &pl.Cards[pl.Picks[0]], &pl.Cards[pl.Picks[1]]
	switch pl.Stage {
	case First:
		pl.Stage = Open
	case Second:
		if a.Face != b.Face {
			pl.Stage, pl.Wait = Miss, MissShow
			if g.solo {
				g.mistake(p)
			}
			return
		}
		pl.Stage, pl.Wait = Match, MatchShow
		pl.Pairs++
		pl.At = g.Tick
		x0, y0 := cardCenter(p, pl.Picks[0])
		x1, y1 := cardCenter(p, pl.Picks[1])
		g.events = append(g.events, game.Event{Kind: game.Score, Player: p, X: (x0 + x1) / 2, Y: (y0 + y1) / 2})
		if pl.Pairs == Pairs {
			g.events = append(g.events, game.Event{
				Kind: game.Cleared, Player: p,
				X: boardX(p) + boardW/2, Y: BoardTop + boardH/2,
			})
		}
	case Match:
		*a = Card{Face: a.Face, State: Taken}
		*b = Card{Face: b.Face, State: Taken}
		pl.Stage = Ready
	case Miss:
		*a = Card{Face: a.Face, State: Falling}
		*b = Card{Face: b.Face, State: Falling}
		pl.Stage, pl.Wait = Hide, FlipTicks
	case Hide:
		pl.Stage = Ready
	}
}

// mistake takes one of a solo player p's misses left, for the two cards
// they've just turned.
func (g *Game) mistake(p int) {
	g.mistakes--
	kind := game.Hit
	if g.mistakes == 0 {
		kind = game.Destroyed
	}
	x0, y0 := cardCenter(p, g.P[p].Picks[0])
	x1, y1 := cardCenter(p, g.P[p].Picks[1])
	g.events = append(g.events, game.Event{Kind: kind, Player: p, X: (x0 + x1) / 2, Y: (y0 + y1) / 2})
}

// decide ends the round once someone has every pair, or at the limit.
// Alone, player 0 wins by taking every pair, and loses by running out of
// misses or of time.
func (g *Game) decide() game.Result {
	if g.solo {
		switch {
		case g.P[0].Pairs == Pairs:
			return game.Win(0)
		case g.mistakes == 0 || g.timeUp(Limit):
			return game.Beaten
		}
		return game.Ongoing
	}
	if g.P[0].Pairs < Pairs && g.P[1].Pairs < Pairs && g.Tick < Limit {
		return game.Ongoing
	}
	return g.compare()
}

// compare is the result if the round ended now: more pairs wins, then
// having reached that many first.
func (g *Game) compare() game.Result {
	a, b := &g.P[0], &g.P[1]
	switch {
	case a.Pairs > b.Pairs || a.Pairs == b.Pairs && a.At < b.At:
		return game.Win(0)
	case b.Pairs > a.Pairs || b.Pairs == a.Pairs && b.At < a.At:
		return game.Win(1)
	}
	return game.Tie
}

func (g *Game) Result() game.Result { return g.result }

// timeUp says whether a solo round's clock, limit ticks long, has run
// out.  An untimed round's never does.
func (g *Game) timeUp(limit int) bool {
	return !g.untimed && g.Tick >= limit
}

const (
	boardW = Cols*CardW + (Cols-1)*Gap
	boardH = Rows*CardH + (Rows-1)*Gap
)

// boardX is where the left edge of player p's board is in the play area.
func boardX(p int) float64 {
	if p == 0 {
		return W/2 - Middle/2 - boardW
	}
	return W/2 + Middle/2
}

// cardCenter is where the middle of card i of player p's board is.
func cardCenter(p, i int) (x, y float64) {
	col, row := i%Cols, i/Cols
	return boardX(p) + float64(col)*(CardW+Gap) + CardW/2, BoardTop + float64(row)*(CardH+Gap) + CardH/2
}

// event notes that something happened to or by player p at card i.
func (g *Game) event(kind string, p, i int) {
	x, y := cardCenter(p, i)
	g.events = append(g.events, game.Event{Kind: kind, Player: p, X: x, Y: y})
}

func (g *Game) Events() []game.Event { return g.events }

// setup is what the renderer draws by, all round.  It holds nothing of
// the cards' faces.
type setup struct {
	Cols      int        `json:"cols"`
	Rows      int        `json:"rows"`
	Pairs     int        `json:"pairs"`
	CardW     float64    `json:"cardW"`
	CardH     float64    `json:"cardH"`
	Gap       float64    `json:"gap"`
	Top       float64    `json:"top"`
	BoardX    [2]float64 `json:"boardX"`
	FlipTicks int        `json:"flipTicks"`
	MatchShow int        `json:"matchShow"`
	MissShow  int        `json:"missShow"`
	// Preview is how long a solo player's board is shown before it
	// turns down; it's left out when two play.
	Preview int `json:"preview,omitempty"`
}

func (g *Game) Setup() any {
	s := setup{
		Cols: Cols, Rows: Rows, Pairs: Pairs,
		CardW: CardW, CardH: CardH, Gap: Gap, Top: BoardTop,
		BoardX:    [2]float64{boardX(0), boardX(1)},
		FlipTicks: FlipTicks, MatchShow: MatchShow, MissShow: MissShow,
	}
	if g.solo {
		s.Preview = Preview
	}
	return s
}

type spot struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// cardView is a card as a player sees it: its state, ticks into it, and
// its face, or -1 while it's down.  A card turning up is sent with its
// face from the start, though it's drawn only from halfway: by then it's
// been chosen, and can't be taken back.
type cardView struct {
	State string `json:"s"`
	T     int    `json:"t"`
	Face  int    `json:"f"`
}

type playerView struct {
	Cards  []cardView `json:"cards"`
	Cursor spot       `json:"cursor"`
	Pairs  int        `json:"pairs"`
	// Locked is set while the player can't turn a card.  Shown is
	// "match" or "miss" while two cards are up to be judged, and Wait the
	// ticks left of that.
	Locked bool   `json:"locked"`
	Shown  string `json:"shown"`
	Wait   int    `json:"wait"`
}

// view is both boards.  In a solo round, it also gives player 0's misses
// left of Of, and while their board is shown to be memorized, the ticks
// left of that.
type view struct {
	Players  [2]playerView `json:"players"`
	Solo     bool          `json:"solo,omitempty"`
	Mistakes int           `json:"mistakes,omitempty"`
	Of       int           `json:"of,omitempty"`
	Memorize int           `json:"memorize,omitempty"`
}

func (g *Game) View() any {
	v := view{Players: [2]playerView{g.board(0), g.board(1)}}
	if g.solo {
		v.Solo, v.Mistakes, v.Of = true, g.mistakes, Mistakes
		v.Memorize = max(0, Preview-g.Tick)
	}
	return v
}

// board is player p's board as anyone may see it.  It's all a CPU gets to
// see, too.
func (g *Game) board(p int) playerView {
	pl := &g.P[p]
	w := playerView{
		Cursor: spot{pl.CX, pl.CY},
		Pairs:  pl.Pairs,
		Locked: pl.Stage != Ready && pl.Stage != Open || g.solo && g.Tick < Preview+FlipTicks,
	}
	for _, c := range pl.Cards {
		v := cardView{State: stateNames[c.State], T: c.T, Face: -1}
		if c.State != Down {
			v.Face = c.Face
		}
		w.Cards = append(w.Cards, v)
	}
	switch pl.Stage {
	case Match:
		w.Shown, w.Wait = "match", pl.Wait
	case Miss:
		w.Shown, w.Wait = "miss", pl.Wait
	}
	return w
}
