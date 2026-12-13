// Package ziggurat is Ziggurat, a painting race after Q*bert (Gottlieb,
// 1982).
//
// Two hop-drones start at the bottom corners of a stepped pyramid of
// twenty-eight cubes and hop diagonally from cube to cube.  Landing on a
// blank cube paints its top your colour; landing on your opponent's cube
// wipes it blank, and a second landing makes it yours.  Hop off the edge
// and you fall, to come back at the top a second later with your cubes
// kept, unless there's a disc floating there to carry you up.  Land on
// your opponent and you knock them off.
//
// Neutral hazards drop in: sparks bounce down from the second row and
// stun whoever they touch; one chaser hunts whichever player is ahead,
// and sends whoever it catches back to the top; and a reverter hops
// down from the top wiping cubes blank, until it leaves or someone swats
// it.
//
// After thirty seconds, more cubes wins, and between equal counts, the
// player who reached that count first.  Owning all twenty-eight wins at
// once.
//
// Alone, a player must paint all twenty-eight before the clock runs out,
// with the reverter wiping them behind it and the chaser after no one
// else.  Falling off or being caught costs one of Lives lives, and losing
// the last loses the round.
package ziggurat

import (
	"math/rand/v2"

	"cybermat/game"
)

// The pyramid is drawn isometrically.  Cell (r, c) is row r from the top
// and c from the left of that row, 0 ≤ c ≤ r; the middle of its top face
// is at Pos.  Each top face is a rhombus 2A across and 2B tall, over
// sides Side tall, so each row is B+Side below the one above.
const (
	W, H = 960.0, 580.0

	Rows    = 7
	N       = Rows * (Rows + 1) / 2
	OX, OY  = 480.0, 100.0
	A, B    = 38.0, 22.0
	Side    = 44.0
	RowStep = B + Side

	// Each disc floats off the end of DiscRow, one on either side,
	// reached by hopping off the row below it, outward and up.
	DiscRow      = 3
	RideTicks    = 54  // how long a disc takes to carry its rider to the top
	DiscRecharge = 480 // how long a used disc takes to come back

	// A player's hop takes HopTicks; a hazard's, HazardHop, and then it
	// rests a while before the next.
	HopTicks     = 15
	HazardHop    = 16
	SparkRest    = 14
	ChaserRest   = 12
	RevertRest   = 16
	DropTicks    = 24 // how long a hazard takes to drop in from above
	FallOut      = 50 // how long a hazard falls before it's gone
	RespawnTicks = 60 // how long a player is out after falling or being caught
	ShieldTicks  = 45 // how long hazards and knocks pass through a player come back
	StunTicks    = 45

	// A falling body is thrown up at FallPop and outward at FallVX, and
	// falls at FallG, in units per tick.
	FallPop = 4.0
	FallVX  = 1.6
	FallG   = 0.5

	FirstSpark   = 90
	SparkGap     = 150
	SparkJitter  = 60
	MaxSparks    = 2
	FirstChaser  = 300
	ChaserGap    = 240
	FirstRevert  = 480
	RevertGap    = 360
	RevertJitter = 120

	// TakeHops is how many landings it takes to take an opponent's cube:
	// the first wipes it blank.
	TakeHops = 2

	Duration = 30 * game.TickHz
	Limit    = Duration

	// Lives is how many falls and catches a player alone can take; losing
	// the last loses the round.
	Lives = 3
)

var Info = game.Info{
	Key:      "ziggurat",
	Name:     "Ziggurat",
	Goal:     "Paint!",
	Controls: "two arrows hop: ↓+← down-left, ↑+→ up-right · hold one, tap the other",
	Original: "Q*bert (Gottlieb, 1982)",
	HowTo:    "Hop diagonally around a pyramid of twenty-eight cubes. Landing on a blank cube paints it your color; landing on your rival's wipes it, and a second landing takes it. Hop off the edge and you fall, unless a disc is there to carry you up. Mind the sparks, the chaser and the reverter. After thirty seconds more cubes wins; all twenty-eight wins at once. Alone, paint them all with three lives.",
	About:    "Q*bert was a 1982 Gottlieb arcade game created by Warren Davis and Jeff Lee. Its orange hero hops around a pyramid of cubes, changing their colors while dodging Coily the snake and bouncing balls, and can escape on spinning discs. Its isometric look, diagonal controls and comic-strip cursing made it a hit and an icon of the early 1980s.",
	Limit:    Limit,
	Solo:     true,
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

// Cell is a place on the pyramid, [row, column], or just off it.
type Cell [2]int

// On says whether c is a cube of the pyramid.
func (c Cell) On() bool { return c[0] >= 0 && c[0] < Rows && c[1] >= 0 && c[1] <= c[0] }

// Index is c's place in the list of cubes, row by row.
func (c Cell) Index() int { return c[0]*(c[0]+1)/2 + c[1] }

// Pos is the middle of c's top face in the play area.
func (c Cell) Pos() (x, y float64) {
	return OX + float64(2*c[1]-c[0])*A, OY + float64(c[0])*RowStep
}

// Step is the cell a hop in direction d from c comes down on.
func (c Cell) Step(d Dir) Cell {
	s := steps[d]
	return Cell{c[0] + s[0], c[1] + s[1]}
}

// Dir is a direction of hop, one of the pyramid's diagonals, each asked
// for by the two arrows that point its way: ↓ with ← for down and left.
type Dir int

const (
	UpRight Dir = iota
	DownRight
	DownLeft
	UpLeft
	None Dir = -1
)

var steps = [4][2]int{{-1, 0}, {1, 1}, {1, 0}, {-1, -1}}

var arrows = [4]game.Buttons{
	game.Up | game.Right, game.Down | game.Right, game.Down | game.Left, game.Up | game.Left,
}

// Button is the pair of arrows that hops in direction d.
func (d Dir) Button() game.Buttons { return arrows[d] }

// Discs are where the two discs float: beside the left and right ends of
// DiscRow.  Launch is the cube each is reached from, and the way to hop.
var (
	Discs  = [2]Cell{{DiscRow, -1}, {DiscRow, DiscRow + 1}}
	Launch = [2]Cell{{DiscRow + 1, 0}, {DiscRow + 1, DiscRow + 1}}
	Board  = [2]Dir{UpLeft, UpRight}
)

// Top is the cube at the peak, where players come back and the chaser and
// reverter come in.
var Top = Cell{0, 0}

// Start is player p's starting cube: a bottom corner.
func Start(p int) Cell {
	if p == 0 {
		return Cell{Rows - 1, 0}
	}
	return Cell{Rows - 1, Rows - 1}
}

type Player struct {
	// Cell is the cube it stands on, or is hopping to, which may be off
	// the pyramid; From is where it hopped from.  Once it falls, Cell is
	// where it went over and From is where the push came from.
	Cell Cell `json:"cell"`
	From Cell `json:"from"`
	Hop  int  `json:"hop"` // ticks into a hop, or 0 standing
	// Down counts down while it's out of play, after a fall or the
	// chaser; Fall counts up through a fall, and is 0 if it was caught.
	Down int `json:"down"`
	Fall int `json:"fall"`
	// Ride counts up while a disc carries it to the top.
	Ride   int `json:"ride"`
	Stun   int `json:"stun"`
	Shield int `json:"shield"`
	// queued is a hop asked for during the last one, to go when it lands.
	queued  Dir
	crashed bool
}

// Here says whether r is on the pyramid, in play: not out, and not on a
// disc.
func (r Player) Here() bool { return r.Down == 0 && r.Ride == 0 }

// Standing says whether r is on a cube and not hopping.
func (r Player) Standing() bool { return r.Here() && r.Hop == 0 }

// At is the cube r counts as being on, for touching hazards: the one it
// left until it's half way through a hop, then the one it's going to.
func (r Player) At() Cell { return at(r.Cell, r.From, r.Hop, HopTicks) }

func at(cell, from Cell, hop, ticks int) Cell {
	if hop > 0 && hop*2 < ticks {
		return from
	}
	return cell
}

type Kind string

const (
	Spark  Kind = "spark"
	Chaser Kind = "chaser"
	Revert Kind = "reverter"
)

type Hazard struct {
	ID   int  `json:"id"`
	Kind Kind `json:"kind"`
	Cell Cell `json:"cell"`
	From Cell `json:"from"`
	Hop  int  `json:"hop"`
	// Drop counts down as it comes down onto Cell from above, and Fall
	// counts up once it's gone off the edge.  It touches nothing during
	// either.
	Drop int `json:"drop"`
	Fall int `json:"fall"`
	Rest int `json:"rest"`
	// Prey is the player a chaser is after, or -1.
	Prey int `json:"prey"`
	// lure is set, to one more than the disc, once the player a chaser was
	// after got away on a disc: it makes for that disc's launch cube and
	// follows them off the edge.
	lure int
}

// At is the cube h counts as being on, as for a player.
func (h Hazard) At() Cell { return at(h.Cell, h.From, h.Hop, HazardHop) }

// Live says whether h can touch anyone.
func (h Hazard) Live() bool { return h.Drop == 0 && h.Fall == 0 }

func rest(k Kind) int {
	switch k {
	case Chaser:
		return ChaserRest
	case Revert:
		return RevertRest
	}
	return SparkRest
}

type Game struct {
	rng     *rand.Rand
	Tick    int
	Cubes   [N]int // -1 blank, or the player whose colour it is
	Count   [2]int
	Since   [2]int // the tick each count last changed
	Players [2]Player
	Hazards []Hazard
	Discs   [2]int // ticks till each disc is back, or 0 if it's there
	// The ticks when the next spark, chaser and reverter are due.
	NextSpark, NextChaser, NextRevert int
	ids                               int
	result                            game.Result
	events                            []game.Event
	// solo is set when player 0 paints alone, with Lives left to lose.
	solo    bool
	untimed bool // set for a solo round with no clock (Options.Untimed)
	Lives   int
}

func New(seed uint64) *Game {
	g := &Game{
		rng:        rand.New(rand.NewPCG(seed, 1)),
		NextSpark:  FirstSpark,
		NextChaser: FirstChaser,
		NextRevert: FirstRevert,
	}
	for i := range g.Cubes {
		g.Cubes[i] = -1
	}
	for p := range g.Players {
		s := Start(p)
		g.Players[p] = Player{Cell: s, From: s, queued: None}
		g.paint(p, s)
	}
	g.events = g.events[:0]
	return g
}

// goSolo readies a solo round: player 1 is benched off the pyramid, out
// of play for good, and its corner left blank.
func (g *Game) goSolo() {
	g.solo, g.Lives = true, Lives
	g.recolor(Start(1).Index(), -1)
	g.Players[1] = Player{Cell: Cell{-9, 0}, From: Cell{-9, 0}, Down: 1, queued: None}
}

// Color is whose colour cell c's top is, or -1 if it's blank.
func (g *Game) Color(c Cell) int { return g.Cubes[c.Index()] }

func (g *Game) Step(in [2]game.Input) {
	g.events = g.events[:0]
	if g.result.Done {
		return
	}
	g.Tick++
	for d := range g.Discs {
		if g.Discs[d] > 0 {
			g.Discs[d]--
		}
	}

	var landed [2]bool
	for p := range g.Players {
		if g.solo && p == 1 {
			continue
		}
		landed[p] = g.move(p, in[p])
	}
	r0, r1 := &g.Players[0], &g.Players[1]
	if landed[0] && landed[1] && r0.Cell == r1.Cell && r0.Cell.On() {
		// Both came down on the same cube at once: they clash and spring
		// back where they came from.
		x, y := r0.Cell.Pos()
		g.event(game.Bounce, -1, x, y)
		for p := range g.Players {
			r := &g.Players[p]
			r.Cell, r.From, r.Hop = r.From, r.Cell, 1
		}
	} else {
		for p := range g.Players {
			if landed[p] {
				g.land(p)
			}
		}
	}

	g.spawn()
	kept := g.Hazards[:0]
	for i := range g.Hazards {
		if g.hazard(&g.Hazards[i]) {
			kept = append(kept, g.Hazards[i])
		}
	}
	g.Hazards = kept
	g.touch()

	if g.solo {
		switch {
		case g.Count[0] == N:
			g.result = game.Win(0)
		case g.timeUp(Duration):
			g.result = game.Beaten
		}
		return
	}
	switch {
	case g.Count[0] == N:
		g.result = game.Win(0)
	case g.Count[1] == N:
		g.result = game.Win(1)
	case g.Tick >= Duration:
		if l := g.Leader(); l >= 0 {
			g.result = game.Win(l)
		} else {
			g.result = game.Tie
		}
	}
}

// arrow is the direction player p asks to hop in, if any: with fresh, a
// pair of arrows both held, one of them just pressed, so that holding ↓ and
// tapping ←, ←, → hops down-left, down-left, down-right; without, a pair
// held down.  One arrow alone asks for nothing.  Of several pairs at once,
// the first of up-right, down-right, down-left, up-left goes.
func arrow(in game.Input, fresh bool) Dir {
	for d, pair := range arrows {
		if in.Held&pair == pair && (!fresh || in.Tapped(pair)) {
			return Dir(d)
		}
	}
	return None
}

// move runs player p for a tick, and says whether it came down from a hop
// on this one, to be settled once both players have moved.
func (g *Game) move(p int, in game.Input) bool {
	r := &g.Players[p]
	if r.Shield > 0 {
		r.Shield--
	}
	switch {
	case r.Down > 0:
		g.out(p)
		return false
	case r.Ride > 0:
		r.Ride = min(r.Ride+1, RideTicks)
		if r.Ride == RideTicks && g.clear(p, Top) {
			r.Ride, r.Cell, r.From, r.Shield = 0, Top, Top, ShieldTicks
			g.paint(p, Top)
			x, y := Top.Pos()
			g.event(game.Landed, p, x, y)
		}
		return false
	}
	if r.Stun > 0 {
		r.Stun--
		r.queued = None
		if r.Hop == 0 {
			return false
		}
	} else if d := arrow(in, true); d != None && r.Hop > 0 {
		r.queued = d
	}
	if r.Hop > 0 {
		if r.Hop++; r.Hop >= HopTicks {
			r.Hop = 0
			return true
		}
		return false
	}
	d := r.queued
	if d == None {
		d = arrow(in, true)
	}
	if d == None {
		d = arrow(in, false)
	}
	r.queued = None
	if d != None {
		r.From, r.Cell, r.Hop = r.Cell, r.Cell.Step(d), 1
	}
	return false
}

// out runs player p while it's out of play: falling, then waiting to come
// back at the top.  If the top is taken, it comes back on its own side
// of the row below, or the other side, or waits for one to clear.
func (g *Game) out(p int) {
	r := &g.Players[p]
	if r.Fall > 0 {
		r.Fall++
		if x, y := r.fallPos(); y > H-10 && !r.crashed {
			r.crashed = true
			g.event(game.Destroyed, p, x, H-10)
		}
	}
	if r.Down > 1 {
		r.Down--
		return
	}
	if g.solo && g.Lives == 0 {
		g.result = game.Beaten
		return
	}
	near, far := Cell{1, 0}, Cell{1, 1}
	if p == 1 {
		near, far = far, near
	}
	for _, c := range []Cell{Top, near, far} {
		if g.clear(p, c) {
			*r = Player{Cell: c, From: c, Shield: ShieldTicks, queued: None}
			g.paint(p, c)
			x, y := c.Pos()
			g.event(game.Landed, p, x, y)
			return
		}
	}
}

// fallPos is where a falling player is now, Fall ticks after going over.
func (r Player) fallPos() (x, y float64) {
	return FallAt(r.Cell, r.From, r.Fall)
}

// FallAt is where something falling from cell, pushed from from, is t
// ticks after it went over: thrown up and outward, then dropping.
func FallAt(cell, from Cell, t int) (x, y float64) {
	x, y = cell.Pos()
	fx, _ := from.Pos()
	vx := FallVX
	if fx > x {
		vx = -FallVX
	}
	ft := float64(t)
	return x + vx*ft, y - FallPop*ft + FallG*ft*ft/2
}

// clear says whether player p can come down on cell c from above: the
// other player isn't on it or hopping to it, and no hazard is there or on
// its way.
func (g *Game) clear(p int, c Cell) bool {
	if o := g.Players[1-p]; o.Here() && (o.Cell == c || o.At() == c) {
		return false
	}
	for _, h := range g.Hazards {
		if h.Fall == 0 && (h.Cell == c || h.At() == c) {
			return false
		}
	}
	return true
}

// land settles player p coming down from a hop: off the edge it falls,
// unless there's a disc to catch it; on a cube, it paints it, and knocks
// off the other player if they're standing there.
func (g *Game) land(p int) {
	r := &g.Players[p]
	if !r.Cell.On() {
		for d, c := range Discs {
			if r.Cell == c && g.Discs[d] == 0 {
				g.Discs[d] = DiscRecharge
				r.Ride = 1
				x, y := c.Pos()
				g.event(game.Fire, p, x, y)
				g.lure(p, d)
				return
			}
		}
		g.fall(p, r.From)
		return
	}
	g.paint(p, r.Cell)
	if o := &g.Players[1-p]; o.Standing() && o.Cell == r.Cell && o.Shield == 0 {
		x, y := o.Cell.Pos()
		g.event(game.Hit, 1-p, x, y)
		g.fall(1-p, r.From)
	}
}

// fall sends player p over the edge from where it is, pushed from from.
func (g *Game) fall(p int, from Cell) {
	r := &g.Players[p]
	*r = Player{Cell: r.Cell, From: from, Down: RespawnTicks, Fall: 1, queued: None}
	g.lose()
}

// lose spends one of a solo player's lives; the round is lost once it's
// out of play with none left.
func (g *Game) lose() {
	if g.solo {
		g.Lives--
	}
}

// lure turns the chaser, if it was after player p, toward the launch cube
// of disc d, to follow p off the edge.
func (g *Game) lure(p, d int) {
	for i := range g.Hazards {
		if h := &g.Hazards[i]; h.Kind == Chaser && h.Prey == p {
			h.lure = d + 1
		}
	}
}

// paint is player p landing on cell c: a blank cube turns p's colour, and
// the other player's turns blank, or p's if it takes only one landing.
func (g *Game) paint(p int, c Cell) {
	i := c.Index()
	was := g.Cubes[i]
	now := p
	if was == 1-p && TakeHops > 1 {
		now = -1
	}
	if was == now {
		return
	}
	g.recolor(i, now)
	x, y := c.Pos()
	pitch := notes[c[0]]
	if now < 0 {
		pitch /= 2
	}
	g.events = append(g.events, game.Event{Kind: game.Note, Player: p, X: x, Y: y, Pitch: pitch, Ticks: 8})
}

// notes are the pitches a cube sounds when it's painted, by row: the
// pyramid is a pentatonic scale, highest at the top.
var notes = [Rows]float64{1175, 988, 880, 740, 659, 554, 494}

func (g *Game) recolor(i, now int) {
	was := g.Cubes[i]
	if was >= 0 {
		g.Count[was]--
		g.Since[was] = g.Tick
	}
	if now >= 0 {
		g.Count[now]++
		g.Since[now] = g.Tick
	}
	g.Cubes[i] = now
}

// Leader is the player who would win if the round ended now: more cubes,
// or of equal counts, the one that's held its count longer.  It's -1 if
// they're level in both.
func (g *Game) Leader() int {
	switch {
	case g.Count[0] != g.Count[1]:
		if g.Count[0] > g.Count[1] {
			return 0
		}
		return 1
	case g.Since[0] != g.Since[1]:
		if g.Since[0] < g.Since[1] {
			return 0
		}
		return 1
	}
	return -1
}

// spawn brings in the hazards that are due.  Sparks drop onto a random
// end of the second row; the chaser and reverter drop onto the top.
func (g *Game) spawn() {
	var have [3]int
	for _, h := range g.Hazards {
		switch h.Kind {
		case Spark:
			have[0]++
		case Chaser:
			have[1]++
		case Revert:
			have[2]++
		}
	}
	if g.Tick >= g.NextSpark && have[0] < MaxSparks {
		g.add(Spark, Cell{1, g.rng.IntN(2)})
		g.NextSpark = g.Tick + SparkGap + g.rng.IntN(SparkJitter)
	}
	if g.Tick >= g.NextChaser && have[1] == 0 {
		g.add(Chaser, Top)
	}
	if g.Tick >= g.NextRevert && have[2] == 0 {
		g.add(Revert, Top)
	}
}

func (g *Game) add(k Kind, c Cell) {
	g.ids++
	g.Hazards = append(g.Hazards, Hazard{ID: g.ids, Kind: k, Cell: c, From: c, Drop: DropTicks, Prey: -1})
}

// gone notes that hazard h has left the pyramid, to schedule the next of
// its kind.
func (g *Game) gone(h *Hazard) {
	switch h.Kind {
	case Chaser:
		g.NextChaser = g.Tick + ChaserGap
	case Revert:
		g.NextRevert = g.Tick + RevertGap + g.rng.IntN(RevertJitter)
	}
}

// hazard runs h for a tick, and says whether it's still about.
func (g *Game) hazard(h *Hazard) bool {
	switch {
	case h.Drop > 0:
		if h.Drop--; h.Drop == 0 {
			g.arrive(h)
		}
		return true
	case h.Fall > 0:
		if h.Fall++; h.Fall > FallOut {
			g.gone(h)
			return false
		}
		return true
	case h.Hop > 0:
		if h.Hop++; h.Hop >= HazardHop {
			h.Hop = 0
			g.arrive(h)
		}
		return true
	case h.Rest > 0:
		h.Rest--
		return true
	}
	d := g.aim(h)
	if d == None {
		h.Rest = 6
		return true
	}
	h.From, h.Cell, h.Hop = h.Cell, h.Cell.Step(d), 1
	return true
}

// arrive is hazard h coming down on its cell: over the edge it falls, and
// a reverter wipes the cube it lands on.
func (g *Game) arrive(h *Hazard) {
	h.Rest = rest(h.Kind)
	if !h.Cell.On() {
		h.Fall = 1
		return
	}
	if i := h.Cell.Index(); h.Kind == Revert && g.Cubes[i] >= 0 {
		g.recolor(i, -1)
	}
}

// aim is the way hazard h hops next.  Sparks and the reverter go down at
// random.  The chaser goes after the leader, or whichever player is in
// play if the leader isn't, choosing at random between equally good
// ways; lured, it makes for the disc's launch cube and goes off after
// it.
func (g *Game) aim(h *Hazard) Dir {
	if h.Kind != Chaser {
		return DownRight + Dir(g.rng.IntN(2))
	}
	var goal Cell
	switch {
	case h.lure > 0:
		d := h.lure - 1
		if h.Cell == Launch[d] {
			return Board[d]
		}
		goal = Launch[d]
	default:
		h.Prey = g.prey()
		if h.Prey < 0 {
			return None
		}
		goal = g.Players[h.Prey].Cell
		if !goal.On() {
			goal = g.Players[h.Prey].From
		}
	}
	best, n := None, 0
	dist := Dist(h.Cell, goal)
	for d := range Dir(4) {
		c := h.Cell.Step(d)
		if !c.On() {
			continue
		}
		if e := Dist(c, goal); e < dist {
			best, dist, n = d, e, 1
		} else if e == dist && best != None {
			if n++; g.rng.IntN(n) == 0 {
				best = d
			}
		}
	}
	return best
}

// prey is the player the chaser goes after: the leader if they're in
// play, else the other if they are, else -1.
func (g *Game) prey() int {
	l := g.Leader()
	if l < 0 {
		l = g.Tick % 2
	}
	for _, p := range []int{l, 1 - l} {
		if g.Players[p].Here() {
			return p
		}
	}
	return -1
}

// Dist is how many hops it takes to get from a to b on the pyramid.  In
// terms of how far a cell is along each of the pyramid's two down-going
// diagonals, every hop is one step along one of them, so it's the
// distance on a square grid.
func Dist(a, b Cell) int {
	du := b[1] - a[1]
	dv := (b[0] - b[1]) - (a[0] - a[1])
	return abs(du) + abs(dv)
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// touch settles each hazard meeting a player in play and unshielded: a
// spark stuns them and burns out, the chaser catches them and goes, and
// the reverter is swatted away.
func (g *Game) touch() {
	kept := g.Hazards[:0]
	for i := range g.Hazards {
		h := &g.Hazards[i]
		if g.meet(h) {
			kept = append(kept, *h)
		}
	}
	g.Hazards = kept
}

// meet settles h meeting whichever player is on its cube, and says
// whether it's still about.
func (g *Game) meet(h *Hazard) bool {
	if !h.Live() {
		return true
	}
	for p := range g.Players {
		r := &g.Players[p]
		if !r.Here() || r.Shield > 0 || r.At() != h.At() {
			continue
		}
		x, y := h.At().Pos()
		switch h.Kind {
		case Spark:
			r.Stun = StunTicks
			g.event(game.Hit, p, x, y)
		case Chaser:
			*r = Player{Cell: r.At(), From: r.At(), Down: RespawnTicks, queued: None}
			g.event(game.Destroyed, p, x, y)
			g.lose()
		case Revert:
			g.event(game.Cleared, p, x, y)
		}
		g.gone(h)
		return false
	}
	return true
}

// event notes that something happened to or by player p at (x, y).
func (g *Game) event(kind string, p int, x, y float64) {
	g.events = append(g.events, game.Event{Kind: kind, Player: p, X: x, Y: y})
}

func (g *Game) Events() []game.Event { return g.events }

func (g *Game) Result() game.Result { return g.result }

// setup is what the renderer draws by: the pyramid's geometry, where the
// discs float, and how long everything that counts takes.
type setup struct {
	Rows         int        `json:"rows"`
	OX           float64    `json:"ox"`
	OY           float64    `json:"oy"`
	A            float64    `json:"a"`
	B            float64    `json:"b"`
	Side         float64    `json:"side"`
	Discs        [2]Cell    `json:"discs"`
	Starts       [2]Cell    `json:"starts"`
	HopTicks     int        `json:"hopTicks"`
	HazardHop    int        `json:"hazardHop"`
	RideTicks    int        `json:"rideTicks"`
	DiscRecharge int        `json:"discRecharge"`
	DropTicks    int        `json:"dropTicks"`
	RespawnTicks int        `json:"respawnTicks"`
	ShieldTicks  int        `json:"shieldTicks"`
	StunTicks    int        `json:"stunTicks"`
	Fall         [3]float64 `json:"fall"` // pop, vx, gravity
	Duration     int        `json:"duration"`
	TakeHops     int        `json:"takeHops"`
	Lives        int        `json:"lives,omitempty"` // a solo player's, at the start
}

func (g *Game) Setup() any {
	s := setup{
		Rows: Rows, OX: OX, OY: OY, A: A, B: B, Side: Side,
		Discs: Discs, Starts: [2]Cell{Start(0), Start(1)},
		HopTicks: HopTicks, HazardHop: HazardHop, RideTicks: RideTicks,
		DiscRecharge: DiscRecharge, DropTicks: DropTicks,
		RespawnTicks: RespawnTicks, ShieldTicks: ShieldTicks, StunTicks: StunTicks,
		Fall:     [3]float64{FallPop, FallVX, FallG},
		Duration: Duration, TakeHops: TakeHops,
	}
	if g.solo {
		s.Lives = Lives
	}
	return s
}

type view struct {
	// Cubes is each cube's colour, row by row: '.' blank, or '0' or '1'.
	Cubes   string    `json:"cubes"`
	Players [2]Player `json:"players"`
	Hazards []Hazard  `json:"hazards"`
	Discs   [2]int    `json:"discs"`
	Count   [2]int    `json:"count"`
	Leader  int       `json:"leader"`
	Clock   [2]int    `json:"clock"`
	// Solo is set when player 0 paints alone, with Lives left.
	Solo  bool `json:"solo,omitempty"`
	Lives int  `json:"lives,omitempty"`
}

func (g *Game) View() any {
	cubes := make([]byte, N)
	for i, c := range g.Cubes {
		cubes[i] = ".01"[c+1]
	}
	return view{
		Cubes: string(cubes), Players: g.Players,
		Hazards: append([]Hazard{}, g.Hazards...),
		Discs:   g.Discs, Count: g.Count, Leader: g.Leader(),
		Clock: [2]int{g.Tick, Duration},
		Solo:  g.solo, Lives: g.Lives,
	}
}

// timeUp says whether a solo round's clock, limit ticks long, has run
// out.  A round with no clock never runs out.
func (g *Game) timeUp(limit int) bool {
	return !g.untimed && g.Tick >= limit
}
