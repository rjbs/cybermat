// Package gridlock is Gridlock, a dot-collecting race after Car Wars (Texas
// Instruments, 1981), itself of the family of Head On and Dodge 'Em.
//
// Two cars drive the lanes of a track of nested rounded rectangles, pink
// clockwise and cyan counterclockwise, so they come at each other head on.
// Every lane is lined with dots, shared, and driving over one takes it.
// Walls part the lanes except at the middle of each side, where a car may
// cross one lane in or out: ↑ or ↓ queues the move, and it's made at the
// next junction the car reaches.  Z is the gas and X the brake.
//
// If the cars meet, both crash and stall where they are, and then come
// back as ghosts for a moment, passing through each other.  The faster a
// car was going when it crashed, the longer it stalls: a boosting car is
// out for longer, and a braking one for less.  A crash costs time, never
// dots.
//
// Taking the last dot ends the round at once; otherwise it ends after
// thirty seconds.  More dots wins, and between equal counts, the car that
// reached its count first.
package gridlock

import (
	"math"

	"cybermat/game"
)

const (
	W, H = 960.0, 580.0

	// Speeds, in units a tick, for braking, cruising and the gas.
	Slow   = 1.6
	Cruise = 2.6
	Fast   = 4.0

	// ShiftTicks is how long a car takes to cross into the next lane.
	ShiftTicks = 10

	// Cars crash when they come within CrashDist of each other.  Each then
	// stalls for a time that depends on how fast it was going, and once
	// it's going again, it's a ghost for GhostTicks.
	CrashDist  = 24.0
	StallSlow  = 60
	StallTicks = 90
	StallFast  = 140
	GhostTicks = 60

	// StartGap is how far from the bottom junction each car starts, back
	// to back with the other.
	StartGap = 24.0

	Duration = 30 * game.TickHz
	Limit    = Duration
)

var Info = game.Info{
	Key:      "gridlock",
	Name:     "Gridlock",
	Goal:     "Collect!",
	Controls: "↑ lane in · ↓ lane out (at the gaps) · Z gas · X brake",
	Original: "Car Wars (Texas Instruments, 1981)",
	HowTo:    "You and your rival drive the same nested lanes in opposite directions, so you come at each other head on. Every dot you drive over is yours. You can change lanes only at the gaps in the middle of each side: queue the move and it's made at the next one. A crash stalls you both, the longer the faster you were going, so brake before a head-on. More dots after thirty seconds wins.",
	About:    "Car Wars was a 1981 cartridge from Texas Instruments for its TI-99/4A home computer. You drive around a set of concentric tracks, collecting dots and changing lanes at the gaps, while a computer car circles the other way trying to run into you. It belongs to the family of dot-collecting driving games begun by Sega's arcade Head On.",
	Limit:    Limit,
	New:      func(seed uint64, _ game.Options) game.Game { return New(seed) },
	CPU: func(g game.Game, player, skill int, seed uint64) game.CPU {
		return newCPU(player, skill, seed)
	},
}

// Car is one player's car.
type Car struct {
	Lane int     `json:"lane"`
	S    float64 `json:"s"`   // where it is along its lane
	Dir  int     `json:"dir"` // 1 clockwise, -1 counterclockwise
	Gas  int     `json:"gas"` // 1 on the gas, -1 braking, 0 cruising
	// Want is the move queued for the next junction: 1 a lane in, -1 a
	// lane out, or 0 to keep on.
	Want int `json:"want"`
	// Shift counts down as the car crosses into Lane from From.
	From  int `json:"from"`
	Shift int `json:"shift"`
	Stall int `json:"stall"` // counts down while it's stalled after a crash
	Ghost int `json:"ghost"` // counts down, once it's going again, while it's a ghost
}

// Speed is how far c goes in a tick, if it's going.
func (c Car) Speed() float64 {
	switch c.Gas {
	case 1:
		return Fast
	case -1:
		return Slow
	}
	return Cruise
}

// stall is how long c stalls for if it crashes now.
func (c Car) stall() int {
	switch c.Gas {
	case 1:
		return StallFast
	case -1:
		return StallSlow
	}
	return StallTicks
}

// Pos is where c is in the play area and which way it faces.  Crossing
// between lanes, it's partway from the one to the other, nosed toward
// the lane it's going to.
func (c Car) Pos() (x, y, heading float64) {
	x, y, heading = Point(c.Lane, c.S)
	if c.Dir < 0 {
		heading += math.Pi
	}
	if c.Shift <= 0 {
		return x, y, heading
	}
	k := float64(c.Shift) / ShiftTicks
	fx, fy, _ := Point(c.From, c.S*Track[c.From].Len/Track[c.Lane].Len)
	vx, vy := x-fx, y-fy
	turn := 0.5 * math.Sin(math.Pi*k)
	if math.Cos(heading)*vy-math.Sin(heading)*vx < 0 {
		turn = -turn
	}
	return x + (fx-x)*k, y + (fy-y)*k, heading + turn
}

// Start is player p's car as a round begins: on the outer lane, just
// either side of the bottom junction, back to back, pink going clockwise
// and cyan the other way.
func Start(p int) Car {
	bottom := 2 * Track[0].Quarter()
	if p == 0 {
		return Car{S: bottom + StartGap, Dir: 1}
	}
	return Car{S: bottom - StartGap, Dir: -1}
}

// World is everything about a round that changes as it's played.  It's
// apart from the Game so that the CPU can play it forward.
type World struct {
	Tick  int
	Cars  [2]Car
	Dots  Dots
	Count [2]int
	Since [2]int // the tick each count last changed
}

// moved is what happened to one car in a tick.
type moved struct {
	got     int  // how many dots it drove over
	dot     int  // the last of them
	passed  bool // whether it went through a junction
	changed bool // whether it changed lanes there
}

// step is what happened in a tick of World.Step.
type step struct {
	cars  [2]moved
	crash bool
}

// Step runs the world a tick, with each car's gas and wanted move as
// they're set.  Both cars move before either takes a dot, so that a dot
// both reach together counts for both.
func (w *World) Step() step {
	w.Tick++
	var r step
	var got [2][4]int
	for p := range w.Cars {
		r.cars[p] = w.drive(p, &got[p])
	}
	for p := range w.Cars {
		for _, i := range got[p][:r.cars[p].got] {
			w.Dots.Take(i)
		}
		if n := r.cars[p].got; n > 0 {
			w.Count[p] += n
			w.Since[p] = w.Tick
		}
	}
	if w.meet() {
		r.crash = true
		for p := range w.Cars {
			c := &w.Cars[p]
			c.Stall, c.Ghost = c.stall(), GhostTicks
		}
	}
	return r
}

// drive moves car p a tick along its lane, crossing to the next if it
// comes to a junction wanting to, and notes in got which dots it drove
// over.
func (w *World) drive(p int, got *[4]int) moved {
	var m moved
	c := &w.Cars[p]
	if c.Stall > 0 {
		c.Stall--
		return m
	}
	if c.Ghost > 0 {
		c.Ghost--
	}
	if c.Shift > 0 {
		c.Shift--
	}
	l := Track[c.Lane]
	q := l.Quarter()
	s0, s1 := c.S, c.S+float64(c.Dir)*c.Speed()
	at, passed := c.junction()
	m.passed = passed
	if !m.passed || c.Want == 0 {
		w.sweep(c.Lane, s0, s1, got, &m)
		c.S = wrap(s1, l.Len)
		return m
	}
	w.sweep(c.Lane, s0, at, got, &m)
	to := c.Lane + c.Want
	nat := at / q * Track[to].Quarter()
	s2 := nat + (s1 - at)
	w.sweep(to, nat, s2, got, &m)
	c.From, c.Lane, c.Shift, c.Want = c.Lane, to, ShiftTicks, 0
	c.S = wrap(s2, Track[to].Len)
	m.changed = true
	return m
}

// junction says whether c, going, comes to a junction in its next tick,
// and if so, where, as an arc length that may be off either end of the
// lane.
func (c Car) junction() (at float64, ok bool) {
	q := Track[c.Lane].Quarter()
	s1 := c.S + float64(c.Dir)*c.Speed()
	if c.Dir > 0 {
		at = math.Floor(s1/q) * q
		return at, at > c.S
	}
	at = math.Ceil(s1/q) * q
	return at, at < c.S
}

// sweep notes in got the dots still there on lane l between arc lengths
// a and b, either way round.
func (w *World) sweep(l int, a, b float64, got *[4]int, m *moved) {
	ln := Track[l]
	if a > b {
		a, b = b, a
	}
	step := ln.Len / float64(ln.Dots)
	for k := int(math.Ceil(a/step - 0.5)); float64(k)+0.5 <= b/step; k++ {
		i := ln.First + (k%ln.Dots+ln.Dots)%ln.Dots
		if w.Dots.Has(i) && m.got < len(got) && (m.got == 0 || got[m.got-1] != i) {
			got[m.got] = i
			m.got++
			m.dot = i
		}
	}
}

// meet says whether the cars have met: both going, neither a ghost, and
// close enough to touch.  Cars more than a lane apart can't be, nor cars
// far apart in how far round their lanes they are, and those are passed
// over without working out where they are.
func (w *World) meet() bool {
	a, b := w.Cars[0], w.Cars[1]
	if a.Stall > 0 || b.Stall > 0 || a.Ghost > 0 || b.Ghost > 0 {
		return false
	}
	u := math.Abs(a.S/Track[a.Lane].Len - b.S/Track[b.Lane].Len)
	if min(u, 1-u) > 0.1 || lanesApart(a, b) > 1 {
		return false
	}
	ax, ay, _ := a.Pos()
	bx, by, _ := b.Pos()
	return math.Hypot(ax-bx, ay-by) < CrashDist
}

// lanesApart is how many lanes lie between a and b at the nearest,
// counting the lane each is leaving as well as the one it's on.
func lanesApart(a, b Car) int {
	d := Lanes
	for _, i := range a.lanes() {
		for _, j := range b.lanes() {
			d = min(d, abs(i-j))
		}
	}
	return d
}

// lanes is the lane c is on and the one it's leaving, if it's crossing.
func (c Car) lanes() [2]int {
	if c.Shift > 0 {
		return [2]int{c.Lane, c.From}
	}
	return [2]int{c.Lane, c.Lane}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// Leader is the player who would win if the round ended now: more dots,
// or of equal counts, the one that reached its count first.  It's -1 if
// they're level in both.
func (w *World) Leader() int {
	switch {
	case w.Count[0] != w.Count[1]:
		if w.Count[0] > w.Count[1] {
			return 0
		}
		return 1
	case w.Since[0] != w.Since[1]:
		if w.Since[0] < w.Since[1] {
			return 0
		}
		return 1
	}
	return -1
}

// Steer sets car p's gas and wanted move from the buttons.  A fresh ↑
// moves the wanted move a lane further in, and ↓ a lane further out, so
// that a press the other way calls one off; neither goes past a lane
// that's there.
func (w *World) Steer(p int, in game.Input) {
	c := &w.Cars[p]
	switch {
	case in.Holding(game.A) && !in.Holding(game.B):
		c.Gas = 1
	case in.Holding(game.B) && !in.Holding(game.A):
		c.Gas = -1
	default:
		c.Gas = 0
	}
	want := c.Want
	switch {
	case in.Tapped(game.Up) && !in.Tapped(game.Down):
		want++
	case in.Tapped(game.Down) && !in.Tapped(game.Up):
		want--
	}
	if want >= -1 && want <= 1 && c.Lane+want >= 0 && c.Lane+want < Lanes {
		c.Want = want
	}
}

type Game struct {
	World
	result game.Result
	events []game.Event
}

func New(seed uint64) *Game {
	return &Game{World: World{Cars: [2]Car{Start(0), Start(1)}, Dots: full()}}
}

func (g *Game) Step(in [2]game.Input) {
	g.events = g.events[:0]
	if g.result.Done {
		return
	}
	for p := range g.Cars {
		g.Steer(p, in[p])
	}
	r := g.World.Step()
	for p, m := range r.cars {
		x, y, _ := g.Cars[p].Pos()
		if m.changed {
			g.event(game.Bounce, p, x, y)
		}
		if m.got > 0 {
			l := g.Cars[p].Lane
			g.events = append(g.events, game.Event{Kind: game.Note, Player: p, X: x, Y: y, Pitch: notes[l], Ticks: 4})
		}
	}
	if r.crash {
		ax, ay, _ := g.Cars[0].Pos()
		bx, by, _ := g.Cars[1].Pos()
		g.event(game.Destroyed, -1, (ax+bx)/2, (ay+by)/2)
	}

	cleared := g.Dots.Left() == 0
	if cleared {
		g.event(game.Cleared, g.Leader(), CX, CY)
	}
	if cleared || g.Tick >= Duration {
		if l := g.Leader(); l >= 0 {
			g.result = game.Win(l)
		} else {
			g.result = game.Tie
		}
	}
}

// notes are the pitches a dot sounds when it's taken, by lane: soft and
// low on the outside, higher toward the middle.
var notes = [Lanes]float64{392, 440, 523, 587, 659}

// event notes that something happened to or by player p at (x, y).
func (g *Game) event(kind string, p int, x, y float64) {
	g.events = append(g.events, game.Event{Kind: kind, Player: p, X: x, Y: y})
}

func (g *Game) Events() []game.Event { return g.events }

func (g *Game) Result() game.Result { return g.result }

// setup is what the renderer draws by: the track, where every dot is, and
// the speeds and times it shows.
type setup struct {
	CX         float64      `json:"cx"`
	CY         float64      `json:"cy"`
	Lanes      [Lanes]Lane  `json:"lanes"`
	Gap        float64      `json:"gap"`
	Round      float64      `json:"round"`
	JunctionW  float64      `json:"junctionW"`
	Dots       [][2]float64 `json:"dots"`
	Speeds     [3]float64   `json:"speeds"` // braking, cruising, on the gas
	ShiftTicks int          `json:"shiftTicks"`
	GhostTicks int          `json:"ghostTicks"`
	Stalls     [3]int       `json:"stalls"` // braking, cruising, on the gas
	Duration   int          `json:"duration"`
}

func (g *Game) Setup() any {
	dots := make([][2]float64, 0, N)
	for l, ln := range Track {
		for i := range ln.Dots {
			x, y, _ := Point(l, ln.DotAt(i))
			dots = append(dots, [2]float64{round1(x), round1(y)})
		}
	}
	return setup{
		CX: CX, CY: CY, Lanes: Track, Gap: Gap, Round: Round, JunctionW: JunctionW,
		Dots:       dots,
		Speeds:     [3]float64{Slow, Cruise, Fast},
		ShiftTicks: ShiftTicks, GhostTicks: GhostTicks,
		Stalls:   [3]int{StallSlow, StallTicks, StallFast},
		Duration: Duration,
	}
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// carView is a car as the renderer draws it: where it is and which way it
// faces, worked out here, and what it's doing.
type carView struct {
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Heading float64 `json:"a"`
	Lane    int     `json:"lane"`
	Gas     int     `json:"gas"`
	Want    int     `json:"want"`
	Stall   int     `json:"stall"`
	Ghost   int     `json:"ghost"`
}

type view struct {
	Cars [2]carView `json:"cars"`
	// Dots is which dots are left, as Dots.Hex gives it.
	Dots   string `json:"dots"`
	Count  [2]int `json:"count"`
	Leader int    `json:"leader"`
	Clock  [2]int `json:"clock"`
}

func (g *Game) View() any {
	v := view{Dots: g.Dots.Hex(), Count: g.Count, Leader: g.Leader(), Clock: [2]int{g.Tick, Duration}}
	for p, c := range g.Cars {
		x, y, a := c.Pos()
		v.Cars[p] = carView{
			X: round1(x), Y: round1(y), Heading: math.Round(a*100) / 100,
			Lane: c.Lane, Gas: c.Gas, Want: c.Want, Stall: c.Stall, Ghost: c.Ghost,
		}
	}
	return v
}
