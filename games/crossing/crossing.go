// Package crossing is Crossing, a race across a road and a river after
// Frogger (Konami/Sega, 1981).
//
// Both frogs cross one field side by side: a start strip, five lanes of
// traffic, a safe median, five lanes of river, and the far bank.  Each frog
// keeps to its own half of the field.  A frog struck by a vehicle, dropped
// in the water, or carried off its side of the field by a log is out for a
// moment, then starts again from the bottom.  The far bank is a hedge
// with three lily pads in it, and only a pad can be landed on: the first
// frog onto one wins, and a frog that hops into the hedge is out.
// At the limit, the frog that got furthest wins, or if they got equally
// far, the one that got there first.
//
// Alone, a player has three frogs, and must fill SoloPads of the pads on
// their half before the limit: a filled pad is taken, and a frog that
// hops onto it is out as if into the hedge.  Each frog home starts again
// from the bottom.  Losing the third frog, or running out of time, loses.
//
// Everything on the field moves sideways and repeats every half-width, so
// each frog's half is exactly the other's: the two players face the same
// traffic at the same moment.
package crossing

import (
	"math"
	"math/rand/v2"

	"cybermat/game"
)

// The field is measured in the same units as the client's play area.  Rows
// count up from the start strip at the bottom.
const (
	W, H = 960.0, 580.0
	Half = W / 2 // each frog's side, and the period of everything on it
	Rows = 13
	RowH = H / Rows

	Start  = 0
	Median = 6
	Goal   = 12

	FrogW = 26.0
	HitW  = 22.0 // how wide a frog is to a vehicle: a little forgiving
	Step  = 40.0 // a sideways hop

	HopCool  = 15 // ticks from one hop to the next
	OutTicks = 45 // how long a frog is out before it starts again

	PadW = 52.0 // a lily pad's width; a frog lands on it if its center is within

	TurtleW   = 34.0
	DiveCycle = 240 // a diving raft of turtles goes under once a cycle
	DiveWarn  = 45  // ticks it spends sinking, still afloat, before it's under
	DiveUnder = 75  // ticks it spends under

	Limit = 35 * game.TickHz

	SoloLives = 3
	SoloPads  = 2
)

// Pads are the centers of the lily pads on the far bank, measured on
// each frog's half.
var Pads = [...]float64{Half / 6, Half / 2, 5 * Half / 6}

var Info = game.Info{
	Key:      "crossing",
	Name:     "Crossing",
	Goal:     "Cross!",
	Controls: "↑/↓/←/→ hop · reach the far bank",
	Original: "Frogger (Konami, 1981)",
	HowTo:    "Hop your frog across five lanes of traffic, a safe median, and a river crossed on drifting logs. Only a lily pad in the far hedge can be landed on, and the first frog onto one wins. Get hit, fall in, or get carried off your side, and you start again from the bottom. Alone, you have three frogs to fill two pads with before the clock runs out.",
	About:    "Frogger was made by Konami and released in arcades in 1981, distributed by Sega in North America. You guide frogs one at a time across a busy road and a river of logs and turtles to five homes on the far bank. It was a major hit and was ported to nearly every home system of its day.",
	Limit:    Limit,
	Solo:     true,
	Halves:   true,
	New: func(seed uint64, opt game.Options) game.Game {
		g := New(seed)
		g.untimed = opt.Untimed
		if opt.Solo {
			g.solo, g.Lives = true, SoloLives
		}
		return g
	},
	CPU: func(g game.Game, player, skill int, seed uint64) game.CPU {
		return &CPU{player: player, skill: skills[skill], rng: rand.New(rand.NewPCG(seed, 2))}
	},
}

// A Thing is a vehicle, a log, or a raft of turtles.  Its left edge is At
// at tick zero, and repeats every Half along its lane.
type Thing struct {
	At   float64
	Len  float64
	Kind string // car, truck, log, or turtles
	// Dive is the raft's place in its dive cycle at tick zero, or -1 for
	// anything that never goes under.
	Dive int
}

// A Lane is one row of road or river.  The start strip, median and far
// bank are lanes with nothing in them.
type Lane struct {
	River  bool
	Vel    float64 // per tick, positive rightward
	Things []Thing
}

type Frog struct {
	Row int
	X   float64 // center, measured from the left of the frog's own half
	// Out counts down while the frog is out; it's zero while in play.
	Out    int
	Cool   int          // ticks until the frog may hop again
	queued game.Buttons // a hop tapped while cooling down, to make when ready
	Face   int          // quarter turns clockwise from facing up
	Best   int          // the highest row reached
	BestAt int          // the tick it was first reached
}

type Game struct {
	Tick   int
	Lanes  [Rows]Lane
	Frogs  [2]Frog
	result game.Result
	events []game.Event // what happened in the last Step
	// solo is set when only player 0 plays: they have Lives frogs left
	// to fill SoloPads of the pads with, and Filled says which are.
	solo    bool
	untimed bool // set for a solo round with no clock (Options.Untimed)
	Lives   int
	Filled  [len(Pads)]bool
}

func New(seed uint64) *Game {
	rng := rand.New(rand.NewPCG(seed, 1))
	g := &Game{}
	for p := range g.Frogs {
		g.Frogs[p] = Frog{Row: Start, X: Half / 2}
	}

	dir := float64(1 - 2*rng.IntN(2))
	for r := Start + 1; r < Median; r++ {
		g.Lanes[r] = road(rng, dir)
		dir = -dir
	}

	dir = float64(1 - 2*rng.IntN(2))
	turtles := rng.Perm(Goal - Median - 1)[:2]
	for r := Median + 1; r < Goal; r++ {
		i := r - Median - 1
		if i == turtles[0] || i == turtles[1] {
			g.Lanes[r] = rafts(rng, dir)
		} else {
			g.Lanes[r] = logs(rng, dir)
		}
		dir = -dir
	}
	return g
}

// road makes a lane of traffic: two cars or a truck, now and then one more,
// all at one speed, with room for a frog between each.
func road(rng *rand.Rand, dir float64) Lane {
	var lens []float64
	kind, gap := "car", 60.0
	if rng.IntN(10) < 3 {
		kind, gap = "truck", 90
		for range 1 + more(rng) {
			lens = append(lens, 90+rng.Float64()*30)
		}
	} else {
		for range 2 + more(rng) {
			lens = append(lens, 44+rng.Float64()*24)
		}
	}
	return Lane{Vel: dir * (1.0 + rng.Float64()*1.6), Things: spread(rng, kind, lens, gap)}
}

// more is one, a quarter of the time: an extra car or truck in a lane.
func more(rng *rand.Rand) int {
	if rng.IntN(4) == 0 {
		return 1
	}
	return 0
}

// logs makes a river lane of one long log or two shorter ones.
func logs(rng *rand.Rand, dir float64) Lane {
	var lens []float64
	if rng.IntN(2) == 0 {
		lens = append(lens, 110+rng.Float64()*60)
	} else {
		lens = append(lens, 70+rng.Float64()*40, 70+rng.Float64()*40)
	}
	return Lane{River: true, Vel: dir * (0.8 + rng.Float64()*1.2), Things: spread(rng, "log", lens, 70)}
}

// rafts makes a river lane of two rafts of turtles, one of which dives.
func rafts(rng *rand.Rand, dir float64) Lane {
	lens := []float64{float64(2+rng.IntN(3)) * TurtleW, float64(2+rng.IntN(3)) * TurtleW}
	things := spread(rng, "turtles", lens, 60)
	things[rng.IntN(2)].Dive = rng.IntN(DiveCycle)
	return Lane{River: true, Vel: dir * (0.8 + rng.Float64()*1.2), Things: things}
}

// spread lays things of the given lengths around a lane, at least gap
// apart, with the rest of the lane's room shared out at random.  The
// lengths and gaps must fit in Half.
func spread(rng *rand.Rand, kind string, lens []float64, gap float64) []Thing {
	free := Half
	for _, l := range lens {
		free -= l + gap
	}
	shares := make([]float64, len(lens))
	total := 0.0
	for i := range shares {
		shares[i] = 0.2 + rng.Float64()
		total += shares[i]
	}
	things := make([]Thing, len(lens))
	x := rng.Float64() * Half
	for i, l := range lens {
		things[i] = Thing{At: wrap(x), Len: l, Kind: kind, Dive: -1}
		x += l + gap + free*shares[i]/total
	}
	return things
}

func wrap(x float64) float64 {
	x = math.Mod(x, Half)
	if x < 0 {
		x += Half
	}
	return x
}

// left is where a thing's left edge is at tick t, in [0, Half).
func (l *Lane) left(th Thing, t int) float64 {
	return wrap(th.At + l.Vel*float64(t))
}

// sub is how far under a thing is at tick t: 0 afloat, 1 sinking (still
// afloat, but not for long), 2 under.
func sub(th Thing, t int) int {
	if th.Dive < 0 {
		return 0
	}
	switch ph := (t + th.Dive) % DiveCycle; {
	case ph >= DiveCycle-DiveUnder:
		return 2
	case ph >= DiveCycle-DiveUnder-DiveWarn:
		return 1
	}
	return 0
}

// spans says whether a thing whose left edge is at x, or any of its
// copies a half-width apart, overlaps [lo, hi].
func spans(x, length, lo, hi float64) bool {
	for k := -1.0; k <= 1; k++ {
		a := x + k*Half
		if a <= hi && a+length >= lo {
			return true
		}
	}
	return false
}

// out says whether a frog centered at x on row r is out at tick t: struck
// on the road, in the river with nothing afloat under it, past the edge of
// its side, or in the hedge of the far bank.
func (g *Game) out(r int, x float64, t int) bool {
	if r >= Goal {
		i := padAt(x)
		return i < 0 || g.Filled[i]
	}
	if r <= Start || r == Median {
		return false
	}
	l := &g.Lanes[r]
	if !l.River {
		for _, th := range l.Things {
			if spans(l.left(th, t), th.Len, x-HitW/2, x+HitW/2) {
				return true
			}
		}
		return false
	}
	if x < 0 || x > Half {
		return true
	}
	for _, th := range l.Things {
		if sub(th, t) < 2 && spans(l.left(th, t), th.Len, x, x) {
			return false
		}
	}
	return true
}

// padAt is which pad a frog centered at x on the far bank is on, or -1 if
// it's in the hedge.
func padAt(x float64) int {
	for i, c := range Pads {
		if math.Abs(x-c) <= PadW/2 {
			return i
		}
	}
	return -1
}

// drift is how far a frog on row r is carried each tick.
func (g *Game) drift(r int) float64 {
	if r <= Start || r >= Goal || !g.Lanes[r].River {
		return 0
	}
	return g.Lanes[r].Vel
}

// hopTo is where a frog at row r and x lands if it hops in direction b,
// and whether it can hop that way at all.
func hopTo(r int, x float64, b game.Buttons) (int, float64, bool) {
	switch b {
	case game.Up:
		return r + 1, x, r < Goal
	case game.Down:
		return r - 1, x, r > Start
	case game.Left:
		return r, x - Step, x-Step >= FrogW/2
	case game.Right:
		return r, x + Step, x+Step <= Half-FrogW/2
	}
	return r, x, false
}

var faces = map[game.Buttons]int{game.Up: 0, game.Right: 1, game.Down: 2, game.Left: 3}

// tapped is the one direction a player tapped this tick, if any, taking
// up before sideways before down.
func tapped(in game.Input) game.Buttons {
	for _, b := range []game.Buttons{game.Up, game.Left, game.Right, game.Down} {
		if in.Tapped(b) {
			return b
		}
	}
	return 0
}

func (g *Game) Step(in [2]game.Input) {
	g.events = g.events[:0]
	if g.result.Done {
		return
	}
	g.Tick++
	var home [2]bool
	for p := range g.Frogs {
		if g.solo && p == 1 {
			continue
		}
		f := &g.Frogs[p]
		if f.Out > 0 {
			if f.Out--; f.Out == 0 {
				*f = Frog{Row: Start, X: Half / 2, Best: f.Best, BestAt: f.BestAt}
			}
			continue
		}
		g.move(f, tapped(in[p]))
		f.X += g.drift(f.Row)
		if g.out(f.Row, f.X, g.Tick) {
			f.Out = OutTicks
			g.event(game.Hit, p)
			if g.solo {
				g.Lives--
			}
			continue
		}
		if f.Row > f.Best {
			f.Best, f.BestAt = f.Row, g.Tick
		}
		home[p] = f.Row == Goal
		if home[p] {
			g.event(game.Score, p)
		}
	}

	if g.solo {
		g.decideSolo(home[0])
		return
	}
	switch {
	case home[0] && home[1]:
		g.result = game.Tie
	case home[0]:
		g.result = game.Win(0)
	case home[1]:
		g.result = game.Win(1)
	case g.Tick >= Limit:
		g.result = g.furthest()
	}
}

// decideSolo judges a solo round after a step: a frog home fills its pad,
// and either wins or starts again from the bottom; the last frog lost, or
// the limit, loses.
func (g *Game) decideSolo(home bool) {
	if home {
		f := &g.Frogs[0]
		g.Filled[padAt(f.X)] = true
		filled := 0
		for _, ok := range g.Filled {
			if ok {
				filled++
			}
		}
		if filled >= SoloPads {
			g.result = game.Win(0)
			return
		}
		*f = Frog{Row: Start, X: Half / 2}
	}
	if g.Lives <= 0 || g.timeUp(Limit) {
		g.result = game.Beaten
	}
}

// move hops a frog the way it was just tapped, or the way it was tapped
// while it was still cooling down from its last hop.
func (g *Game) move(f *Frog, b game.Buttons) {
	if f.Cool > 0 {
		f.Cool--
	}
	if f.Cool > 0 {
		if b != 0 {
			f.queued = b
		}
		return
	}
	if b == 0 {
		b = f.queued
	}
	f.queued = 0
	if r, x, ok := hopTo(f.Row, f.X, b); ok {
		f.Row, f.X, f.Cool, f.Face = r, x, HopCool, faces[b]
	}
}

// furthest decides a round at the limit: the higher best row wins, then
// whoever reached it first.
func (g *Game) furthest() game.Result {
	a, b := g.Frogs[0], g.Frogs[1]
	switch {
	case a.Best > b.Best:
		return game.Win(0)
	case b.Best > a.Best:
		return game.Win(1)
	case a.BestAt < b.BestAt:
		return game.Win(0)
	case b.BestAt < a.BestAt:
		return game.Win(1)
	}
	return game.Tie
}

// event notes that something happened to player p, where p's frog is.
func (g *Game) event(kind string, p int) {
	f := g.Frogs[p]
	g.events = append(g.events, game.Event{Kind: kind, Player: p, X: f.X + float64(p)*Half, Y: rowY(f.Row)})
}

// rowY is the height of the middle of row r in the play area, measured
// down from the top.
func rowY(r int) float64 { return H - (float64(r)+0.5)*RowH }

func (g *Game) Events() []game.Event { return g.events }

func (g *Game) Result() game.Result { return g.result }

// setup is what the renderer draws by, all round: the field's measure and
// the lanes, with what's in each.  Things are listed in the order the
// view gives their places.
type setup struct {
	W       float64     `json:"w"`
	H       float64     `json:"h"`
	Half    float64     `json:"half"`
	Rows    int         `json:"rows"`
	RowH    float64     `json:"rowH"`
	Median  int         `json:"median"`
	Goal    int         `json:"goal"`
	TurtleW float64     `json:"turtleW"`
	Pads    []float64   `json:"pads"`
	PadW    float64     `json:"padW"`
	Lanes   []laneSetup `json:"lanes"`
}

type laneSetup struct {
	Row    int          `json:"row"`
	River  bool         `json:"river"`
	Dir    int          `json:"dir"`
	Things []thingSetup `json:"things"`
}

type thingSetup struct {
	W    float64 `json:"w"`
	Kind string  `json:"kind"`
}

func (g *Game) Setup() any {
	s := setup{W: W, H: H, Half: Half, Rows: Rows, RowH: RowH, Median: Median, Goal: Goal, TurtleW: TurtleW, Pads: Pads[:], PadW: PadW, Lanes: []laneSetup{}}
	for r := range g.Lanes {
		l := &g.Lanes[r]
		if len(l.Things) == 0 {
			continue
		}
		ls := laneSetup{Row: r, River: l.River, Dir: 1}
		if l.Vel < 0 {
			ls.Dir = -1
		}
		for _, th := range l.Things {
			ls.Things = append(ls.Things, thingSetup{W: th.Len, Kind: th.Kind})
		}
		s.Lanes = append(s.Lanes, ls)
	}
	return s
}

// A thingView is where a thing is now.  The renderer draws it again a
// half-width to either side, for the other frog's half and for the part
// of it that has wrapped around.
type thingView struct {
	X   float64 `json:"x"` // left edge, within [0, Half]
	Sub int     `json:"sub,omitempty"`
}

type frogView struct {
	X    float64 `json:"x"` // center, across the whole field
	Row  int     `json:"row"`
	Out  bool    `json:"out,omitempty"`
	Hop  bool    `json:"hop,omitempty"` // in the air, just after a hop
	Face int     `json:"face"`          // quarter turns clockwise from up
	Best int     `json:"best"`
}

// view is what moves: the things in each lane of the setup, in its order,
// and the frogs.  In a solo round, it also gives player 0's frogs left
// and which pads they've filled, of the Need they must; player 1's frog
// isn't in play.
type view struct {
	Lanes  [][]thingView `json:"lanes"`
	Frogs  [2]frogView   `json:"frogs"`
	Solo   bool          `json:"solo,omitempty"`
	Lives  int           `json:"lives,omitempty"`
	Filled []bool        `json:"filled,omitempty"`
	Need   int           `json:"need,omitempty"`
}

// tenth rounds a place on the field to a tenth of a unit, which is all
// the renderer needs and keeps the view small.
func tenth(x float64) float64 { return math.Round(x*10) / 10 }

func (g *Game) View() any {
	v := view{Lanes: [][]thingView{}}
	for r := range g.Lanes {
		l := &g.Lanes[r]
		if len(l.Things) == 0 {
			continue
		}
		var lv []thingView
		for _, th := range l.Things {
			lv = append(lv, thingView{X: tenth(l.left(th, g.Tick)), Sub: sub(th, g.Tick)})
		}
		v.Lanes = append(v.Lanes, lv)
	}
	for p, f := range g.Frogs {
		v.Frogs[p] = frogView{
			X: tenth(f.X + float64(p)*Half), Row: f.Row, Out: f.Out > 0,
			Hop: f.Cool > HopCool/2, Face: f.Face, Best: f.Best,
		}
	}
	if g.solo {
		v.Solo, v.Lives, v.Filled, v.Need = true, g.Lives, append([]bool(nil), g.Filled[:]...), SoloPads
	}
	return v
}

// timeUp says whether a solo round's clock, limit ticks long, has run
// out.  A round with no clock never runs out.
func (g *Game) timeUp(limit int) bool {
	return !g.untimed && g.Tick >= limit
}
