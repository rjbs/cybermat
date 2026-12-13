// Package lather is Lather, a bubble-shooting duel after Puzzle Bobble
// (Taito, 1994).
//
// Each player has their own half of the screen and the same wall of
// bubbles hanging from the ceiling, and both are dealt the same bubbles,
// each in a colour still on their own board.  From a launcher at the
// bottom they fire bubbles that bank off the side walls and stick where
// they touch.  Three or more of a colour together pop, and anything left
// hanging falls; every bubble a shot brings down past the first two is
// sent to the other board.  The ceiling comes down a row every few shots.
//
// The first to clear their board wins, and a player with a bubble past
// the line loses.  At the limit, fewer bubbles left wins, then whoever got
// down to that many first.
package lather

import (
	"math"
	"math/rand/v2"

	"cybermat/game"
)

// Each half is measured in the client's play-area units, from its own top
// left; player 1's half is drawn Half to the right of player 0's.
const (
	W, H = 960.0, 580.0
	Half = W / 2

	Cols = 8    // bubbles across an even row; odd rows hold one fewer
	Rows = 12   // rows from the ceiling to the line, before it comes down
	R    = 20.0 // a bubble's radius

	FieldL   = Half/2 - Cols*R // the side walls' inner faces
	FieldR   = Half/2 + Cols*R
	FieldTop = 30.0 // the ceiling, before it comes down

	LaunchX = Half / 2
	LaunchY = 520.0

	StartRows = 5  // rows of bubbles each board starts with
	Pop       = 3  // bubbles of a colour together that pop
	Clump     = 30 // the chance, in percent, a bubble of the wall copies a neighbour

	// The aim turns Turn degrees a tick, a third of that while B is held,
	// between MinAim and MaxAim; 90 is straight up.
	Turn           = 1.5
	MinAim, MaxAim = 10.0, 170.0

	// A shot moves ShotSpeed a tick, in steps no longer than Sub, and
	// stops when it comes within Touch of a bubble's centre, a little
	// less than a bubble's width, so it can slip past a corner.
	ShotSpeed = 15.0
	Sub       = 3.0
	Touch     = 1.7 * R

	Reload    = 10                  // ticks after one shot settles before the next can go
	AutoFire  = 5 * game.TickHz     // ticks a bubble waits before it fires itself
	DropEvery = 8                   // shots between the ceiling coming down
	FreeDrops = 2                   // bubbles a shot may drop before it sends any
	MaxJunk   = 8                   // most junk bubbles waiting for a player
	Draws     = 512                 // bubbles dealt before the sequence repeats
	Limit     = 45 * game.TickHz    // a duel's length, and a solo round's clock
	Recent    = game.TickHz * 3 / 4 // ticks the last pops and falls are shown going

	FlashTicks = 45
)

// RowH is how far apart rows are, packed as they are.
var RowH = R * math.Sqrt(3)

var Info = game.Info{
	Key:      "lather",
	Name:     "Lather",
	Goal:     "Pop!",
	Controls: "←/→ aim, hold X to aim finely · Z fire",
	Original: "Puzzle Bobble (Taito, 1994)",
	HowTo:    "Aim your launcher and fire bubbles up at the wall hanging from your ceiling; they bank off the sides and stick where they touch. Three or more of a colour together pop, and whatever is left hanging falls. Every bubble a shot drops past the first two lands on your rival's board. The ceiling comes down every eight shots, and a bubble past the line loses. First to clear the board wins. Alone, clear it before the line or the clock.",
	About:    "Puzzle Bobble was Taito's 1994 arcade spin-off of its Bubble Bobble, with that game's bubble dragons, Bub and Bob, cranking the launcher. Known in North America as Bust-a-Move, it has you fire coloured bubbles into a cluster that creeps down from the ceiling, popping three or more of a colour. Its versus mode, in which the bubbles you bring down are sent up into your rival's side, made it a long-lived favourite.",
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

type Player struct {
	Board Board
	Drop  int     // rows the ceiling has come down
	Aim   float64 // degrees anticlockwise from rightward
	// Cur is the bubble in the launcher and Next the one after it.  Each
	// was dealt from a draw, kept so that a bubble whose colour has gone
	// from the board can be dealt again from it.
	Cur, Next         uint8
	curDraw, nextDraw uint32
	Dealt             int // draws taken

	Flying bool // whether Shot is in the air
	Shot   Shot
	Wait   int // ticks before the launcher is loaded again
	Idle   int // ticks the loaded bubble has waited to be fired
	Shots  int // shots settled

	Left    int // bubbles on the board
	Reached int // the tick Left last went down
	// Pending is how many junk bubbles the opponent has sent, to stick
	// once this player's shot in the air, or their next, settles.
	Pending int
	Out     bool

	Sent  int // junk sent by the last shot that sent any
	Flash int // ticks left to show Sent

	// Popped and Fell are what the last shot to clear anything cleared,
	// at Settled, for the renderer to show going.
	Popped, Fell []Bubble
	Settled      int
	goneDrop     int // where the ceiling was then
}

type Game struct {
	draws [Draws]uint32
	start Board
	// Each board has its own junk stream, seeded alike, so both are sent
	// junk into the same columns in the same colours.
	junk   [2]*rand.Rand
	Tick   int
	P      [2]Player
	result game.Result
	events []game.Event
	// solo is set when only player 0 plays: clear the board before the
	// line or the limit, with no junk coming in.
	solo    bool
	untimed bool // set for a solo round with no clock (Options.Untimed)
}

func New(seed uint64) *Game {
	g := &Game{}
	deal := rand.New(rand.NewPCG(seed, 1))
	for i := range g.draws {
		g.draws[i] = deal.Uint32()
	}
	g.start = wall(rand.New(rand.NewPCG(seed, 4)))
	for p := range g.P {
		g.junk[p] = rand.New(rand.NewPCG(seed, 3))
		pl := &g.P[p]
		pl.Board = g.start
		pl.Left = pl.Board.count()
		pl.Aim = 90
		pl.curDraw, pl.nextDraw = g.draw(pl), g.draw(pl)
		pl.Cur, pl.Next = pl.Board.pick(pl.curDraw), pl.Board.pick(pl.nextDraw)
	}
	return g
}

// wall is the board both players start with: StartRows full rows, where
// each bubble has a Clump per cent chance to take the colour of one beside
// or above it, so that it comes in clumps.
func wall(rng *rand.Rand) Board {
	var b Board
	for r := range StartRows {
		for c := range width(r) {
			s := Spot{r, c}
			b[r][c] = uint8(rng.IntN(Colors)) + 1
			if rng.IntN(100) >= Clump {
				continue
			}
			var near []uint8
			ns := neighbours(s)
			for _, n := range ns[:4] {
				if b.inside(n) && b.at(n) != Empty {
					near = append(near, b.at(n))
				}
			}
			if len(near) > 0 {
				b[r][c] = near[rng.IntN(len(near))]
			}
		}
	}
	return b
}

// draw takes player pl's next draw from the sequence both are dealt.
func (g *Game) draw(pl *Player) uint32 {
	d := g.draws[pl.Dealt%Draws]
	pl.Dealt++
	return d
}

func (g *Game) Step(in [2]game.Input) {
	g.events = g.events[:0]
	if g.result.Done {
		return
	}
	g.Tick++
	// Junk sent this tick is delivered only after both players have moved,
	// so neither sees the other's first.
	var sent [2]int
	for p := range g.P {
		if g.solo && p == 1 {
			continue
		}
		pl := &g.P[p]
		if pl.Flash > 0 {
			pl.Flash--
		}
		if !pl.Out {
			sent[p] = g.advance(p, in[p])
		}
	}
	for p, n := range sent {
		if n > 0 && !g.solo {
			o := &g.P[1-p]
			o.Pending = min(MaxJunk, o.Pending+n)
			g.P[p].Sent, g.P[p].Flash = n, FlashTicks
		}
	}
	g.decide()
}

// advance plays a tick of player p's half: turning the launcher, and
// firing it or moving the shot in the air.  It returns how many junk
// bubbles the player sends.
func (g *Game) advance(p int, in game.Input) int {
	pl := &g.P[p]
	turn := 0.0
	if in.Holding(game.Left) {
		turn++
	}
	if in.Holding(game.Right) {
		turn--
	}
	if in.Holding(game.B) {
		turn /= 3
	}
	pl.Aim = max(MinAim, min(MaxAim, pl.Aim+turn*Turn))

	switch {
	case pl.Flying:
		return g.fly(p)
	case pl.Wait > 0:
		pl.Wait--
	default:
		if pl.Idle++; in.Tapped(game.A) || pl.Idle >= AutoFire {
			pl.Shot = aimed(LaunchX, pl.Aim, pl.Cur)
			pl.Flying = true
			g.event(game.Fire, p, LaunchX, LaunchY)
		}
	}
	return 0
}

// fly moves player p's shot a tick, and settles it if it stops.
func (g *Game) fly(p int) int {
	pl := &g.P[p]
	n := int(math.Ceil(ShotSpeed / Sub))
	for range n {
		bounced, stuck := pl.Board.advance(&pl.Shot, pl.Drop, 1/float64(n))
		if bounced {
			g.event(game.Bounce, p, pl.Shot.X, pl.Shot.Y)
		}
		if stuck {
			return g.settle(p)
		}
	}
	return 0
}

// pitches are the notes a bubble sticking sounds, by row, high at the top.
var pitches = [Rows + 1]float64{1047, 988, 880, 784, 698, 659, 587, 523, 494, 440, 392, 349, 330}

// settle sticks player p's shot where it stopped and resolves it: pops,
// falls, the ceiling, any junk waiting, and the line.  Then it loads the
// next bubble.  It returns how many junk bubbles the shot sends.
func (g *Game) settle(p int) int {
	pl := &g.P[p]
	pl.Flying = false
	spot, ok := pl.Board.snap(pl.Shot.X, pl.Shot.Y, pl.Drop)
	if !ok {
		g.lose(p)
		return 0
	}
	x, y := center(spot, pl.Drop)
	g.events = append(g.events, game.Event{Kind: game.Note, Player: p, X: x + float64(p)*Half, Y: y,
		Pitch: pitches[spot.R], Ticks: 5})
	popped, fell := pl.Board.stick(spot, pl.Shot.Color)
	send := max(0, len(fell)-FreeDrops)
	if len(popped) > 0 {
		pl.Popped, pl.Fell, pl.Settled, pl.goneDrop = popped, fell, g.Tick, pl.Drop
		x, y := g.middle(pl, popped)
		g.event(game.Cleared, p, x, y)
	}
	if send > 0 {
		x, y := g.middle(pl, fell)
		g.event(game.Score, p, x, y)
	}

	if pl.Shots++; pl.Shots%DropEvery == 0 {
		pl.Drop++
		g.events = append(g.events, game.Event{Kind: game.Note, Player: p,
			X: LaunchX + float64(p)*Half, Y: ceiling(pl.Drop), Pitch: 110, Ticks: 12})
	}
	if pl.Board.count() > 0 && pl.Pending > 0 {
		g.deliver(p)
	}
	g.count(p)
	if pl.Board.over(pl.Drop) {
		g.lose(p)
		return send
	}

	pl.curDraw, pl.Cur = pl.nextDraw, pl.Board.pick(pl.nextDraw)
	pl.nextDraw = g.draw(pl)
	pl.Next = pl.Board.pick(pl.nextDraw)
	pl.Wait, pl.Idle = Reload, 0
	return send
}

// deliver sticks the junk waiting for player p to their board, each as
// though shot straight up a column chosen by their junk stream, in a
// colour on their board.  Junk doesn't pop on landing.
func (g *Game) deliver(p int) {
	pl := &g.P[p]
	var landed []Bubble
	for range pl.Pending {
		c := g.junk[p].IntN(Cols)
		color := pl.Board.pick(g.junk[p].Uint32())
		x, _ := center(Spot{0, c}, 0)
		spot, _, ok := pl.Board.fly(Shot{X: x, Y: LaunchY, VY: -ShotSpeed}, pl.Drop)
		if !ok {
			break
		}
		pl.Board[spot.R][spot.C] = color
		landed = append(landed, Bubble{spot, color})
	}
	pl.Pending = 0
	if len(landed) > 0 {
		x, y := g.middle(pl, landed)
		g.event(game.Hit, p, x, y)
	}
}

// count brings player p's tally of bubbles up to date.
func (g *Game) count(p int) {
	pl := &g.P[p]
	n := pl.Board.count()
	if n < pl.Left {
		pl.Reached = g.Tick
	}
	pl.Left = n
}

// lose puts player p out.
func (g *Game) lose(p int) {
	g.P[p].Out = true
	g.event(game.Destroyed, p, LaunchX, LaunchY)
}

// middle is the centre of the bubbles on player pl's board.
func (g *Game) middle(pl *Player, bs []Bubble) (x, y float64) {
	for _, b := range bs {
		bx, by := center(b.Spot, pl.Drop)
		x += bx
		y += by
	}
	n := float64(len(bs))
	return x / n, y / n
}

func (g *Game) decide() {
	a, b := &g.P[0], &g.P[1]
	if g.solo {
		switch {
		case a.Left == 0:
			g.result = game.Win(0)
			g.event(game.Cleared, 0, LaunchX, ceiling(a.Drop)+R)
		case a.Out || g.timeUp(Limit):
			g.result = game.Beaten
		}
		return
	}
	clean := [2]bool{a.Left == 0, b.Left == 0}
	out := [2]bool{a.Out, b.Out}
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
	for p := range g.P {
		if clean[p] {
			g.event(game.Cleared, p, LaunchX, ceiling(g.P[p].Drop)+R)
		}
	}
}

// ahead decides a round that reaches the limit: fewer bubbles left wins,
// and failing that, whoever got down to that many first.
func (g *Game) ahead() game.Result {
	a, b := g.P[0], g.P[1]
	switch {
	case a.Left < b.Left || a.Left == b.Left && a.Reached < b.Reached:
		return game.Win(0)
	case b.Left < a.Left || b.Left == a.Left && b.Reached < a.Reached:
		return game.Win(1)
	}
	return game.Tie
}

// event notes that something happened to or by player p at (x, y) on
// their half.
func (g *Game) event(kind string, p int, x, y float64) {
	g.events = append(g.events, game.Event{Kind: kind, Player: p, X: x + float64(p)*Half, Y: y})
}

func (g *Game) Events() []game.Event { return g.events }

func (g *Game) Result() game.Result { return g.result }

// timeUp says whether a solo round's clock, limit ticks long, has run
// out.  A round with no clock never runs out.
func (g *Game) timeUp(limit int) bool {
	return !g.untimed && g.Tick >= limit
}

// setup is what the renderer draws by, all round.
type setup struct {
	W         float64 `json:"w"`
	H         float64 `json:"h"`
	Half      float64 `json:"half"`
	FieldL    float64 `json:"fieldL"`
	FieldR    float64 `json:"fieldR"`
	FieldTop  float64 `json:"fieldTop"`
	Cols      int     `json:"cols"`
	Rows      int     `json:"rows"`
	R         float64 `json:"r"`
	RowH      float64 `json:"rowH"`
	LaunchX   float64 `json:"launchX"`
	LaunchY   float64 `json:"launchY"`
	MinAim    float64 `json:"minAim"`
	MaxAim    float64 `json:"maxAim"`
	Colors    string  `json:"colors"` // the letters colours are written with, in order
	AutoFire  int     `json:"autoFire"`
	DropEvery int     `json:"dropEvery"`
	Recent    int     `json:"recent"`
	Flash     int     `json:"flashTicks"`
}

func (g *Game) Setup() any {
	return setup{
		W: W, H: H, Half: Half, FieldL: FieldL, FieldR: FieldR, FieldTop: FieldTop,
		Cols: Cols, Rows: Rows, R: R, RowH: RowH, LaunchX: LaunchX, LaunchY: LaunchY,
		MinAim: MinAim, MaxAim: MaxAim, Colors: colorChars[1:], AutoFire: AutoFire,
		DropEvery: DropEvery, Recent: Recent, Flash: FlashTicks,
	}
}

// half is one player's side, in its own coordinates.  Rows are the board
// top to bottom, written with colorChars, odd rows a character shorter
// and set half a bubble right.  The shot is [x, y], and popped and fell
// are [x, y, colour], colours as setup.colors indexes them.
type half struct {
	Rows    []string     `json:"rows"`
	Drop    int          `json:"drop"`
	Aim     float64      `json:"aim"`
	Cur     string       `json:"cur"`
	Next    string       `json:"next"`
	Shot    *[2]float64  `json:"shot,omitempty"`
	ShotC   string       `json:"shotColor,omitempty"`
	Loaded  bool         `json:"loaded"`
	Idle    int          `json:"idle"`
	Shots   int          `json:"shots"`
	Left    int          `json:"left"`
	Pending int          `json:"pending"`
	Sent    int          `json:"sent"`
	Flash   int          `json:"flash"`
	Out     bool         `json:"out"`
	Popped  [][3]float64 `json:"popped,omitempty"`
	Fell    [][3]float64 `json:"fell,omitempty"`
	Ago     int          `json:"ago"` // ticks since popped and fell went
}

type view struct {
	Halves [2]half `json:"halves"`
	Solo   bool    `json:"solo,omitempty"`
}

// tenth rounds a place or angle to a tenth, which is all the renderer
// needs and keeps the view small.
func tenth(x float64) float64 { return math.Round(x*10) / 10 }

// gone writes bubbles that left the board with the ceiling down drop rows
// for the view.
func gone(bs []Bubble, drop int) [][3]float64 {
	out := make([][3]float64, len(bs))
	for i, b := range bs {
		x, y := center(b.Spot, drop)
		out[i] = [3]float64{x, y, float64(b.Color) - 1}
	}
	return out
}

func (g *Game) View() any {
	v := view{Solo: g.solo}
	for p := range g.P {
		pl := &g.P[p]
		h := half{
			Rows: pl.Board.rows(), Drop: pl.Drop, Aim: tenth(pl.Aim),
			Cur: string(colorChars[pl.Cur]), Next: string(colorChars[pl.Next]),
			Loaded: !pl.Flying && pl.Wait == 0 && !pl.Out, Idle: pl.Idle, Shots: pl.Shots,
			Left: pl.Left, Pending: pl.Pending, Sent: pl.Sent, Flash: pl.Flash, Out: pl.Out,
			Ago: g.Tick - pl.Settled,
		}
		if pl.Flying {
			h.Shot = &[2]float64{tenth(pl.Shot.X), tenth(pl.Shot.Y)}
			h.ShotC = string(colorChars[pl.Shot.Color])
		}
		if h.Ago < Recent {
			h.Popped, h.Fell = gone(pl.Popped, pl.goneDrop), gone(pl.Fell, pl.goneDrop)
		}
		v.Halves[p] = h
	}
	return v
}
