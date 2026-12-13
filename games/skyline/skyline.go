// Package skyline is Skyline, an artillery duel after Gorillas (QBasic,
// 1991).
//
// Two throwers stand on rooftops at either end of a city skyline and lob
// glowing charges at each other, both at once rather than in turns.  A
// charge that comes within HitRadius of the opponent wins the round; one
// that strikes a building blasts a crater out of it.  If nobody has been
// hit when the clock runs out, the player whose nearest miss came closest
// wins.
//
// The skyline is mirror-symmetric about the center, and so are the
// throwers' rooftops and the wind, so neither side has the better ground.
package skyline

import (
	"math"
	"math/rand/v2"

	"cybermat/game"
)

// The city is measured in the same units as the client's play area, so the
// renderer can draw it one to one.  Speeds are per tick, accelerations per
// tick per tick.
const (
	W, H = 960.0, 580.0

	MinBuildingW, MaxBuildingW = 56, 92
	MinBuildingH, MaxBuildingH = 120, 330

	Gravity = 0.15
	// MaxWind is the strongest the wind may blow, as a sideways
	// acceleration.
	MaxWind = 0.03

	MinAngle, MaxAngle = 5.0, 85.0 // degrees above level, toward the opponent
	AngleRate          = 0.75      // degrees per tick held
	MinPower, MaxPower = 4.0, 16.0 // launch speed
	PowerRate          = 0.06      // per tick held

	// Reload is how many ticks after a throw a player may throw again, if
	// the first charge is gone by then.
	Reload    = 40
	HitRadius = 20.0 // from a thrower's middle, for a charge to win
	Crater    = 16.0 // radius of the hole a charge blasts in a building

	// A thrower's middle is this far above their feet, and their hand,
	// where charges are thrown from, this far.
	BodyMid  = 12.0
	HandRise = 20.0

	substeps = 4 // per tick, so a fast charge can't skip past a wall

	RoundTicks = 35 * game.TickHz // when the nearest miss decides it
	Limit      = 36 * game.TickHz
)

var Info = game.Info{
	Key:      "skyline",
	Name:     "Skyline",
	Goal:     "Lob!",
	Controls: "←/→ aim, ↑/↓ power, Z throw",
	Original: "Gorillas (QBasic, 1991)",
	HowTo:    "You and your rival stand on rooftops at opposite ends of a city and lob charges at each other, both at once rather than taking turns. Set the angle and the power, and allow for the wind. A charge that lands close enough to your rival wins; one that hits a building blasts a hole in it. If time runs out, whoever's nearest miss came closest wins.",
	About:    "Gorillas was a sample program that came with QBasic in MS-DOS 5.0, in 1991. Two gorillas atop a city skyline take turns throwing exploding bananas, each player typing in an angle and a velocity and allowing for the wind. Because it shipped with DOS, it was played on countless school and office PCs, and its source code invited tinkering.",
	Limit:    Limit,
	New:      func(seed uint64, _ game.Options) game.Game { return New(seed) },
	CPU: func(g game.Game, player, skill int, seed uint64) game.CPU {
		return newCPU(g.(*Game), player, skills[skill], rand.New(rand.NewPCG(seed, 2)))
	},
}

type Building struct {
	X   float64 `json:"x"` // left edge
	W   float64 `json:"w"`
	Top float64 `json:"top"` // y of the roof
}

type Hole struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	R float64 `json:"r"`
}

type Thrower struct {
	X     float64 `json:"x"` // feet
	Y     float64 `json:"y"`
	Angle float64 `json:"angle"` // degrees above level, toward the opponent
	Power float64 `json:"power"`
}

// Shot is a charge in flight.
type Shot struct {
	X, Y, VX, VY float64
	// Near is the closest the charge has come to the opponent's middle.
	Near float64
	// Trail is where the charge has been, every few ticks.
	Trail [][2]int
	age   int
}

type Game struct {
	Tick      int
	Buildings []Building
	Holes     []Hole
	// Wind is the sideways push on a charge in the city's right half; the
	// left half gets the mirror image.  Above zero, it blows outward from
	// the center toward both edges.
	Wind     float64
	Throwers [2]Thrower
	Shots    [2]*Shot
	// Trails are the paths of each player's latest charge, in flight or
	// not.
	Trails [2][][2]int
	// Reload counts down after each throw.
	Reload [2]int
	// Thrown counts each player's throws, and Landed each that has ended.
	Thrown, Landed [2]int
	// Best is each player's nearest miss so far, or -1 before any.
	Best [2]float64
	// Hit says who has been hit.
	Hit    [2]bool
	result game.Result
	events []game.Event // what happened in the last Step
}

func New(seed uint64) *Game {
	rng := rand.New(rand.NewPCG(seed, 1))
	g := &Game{Best: [2]float64{-1, -1}}
	g.Wind = (rng.Float64()*2 - 1) * MaxWind

	// Build the left half, then mirror it.  Buildings rise a little toward
	// the center, so the middle of the city is worth lobbing over.
	var left []Building
	for x := 0.0; x < W/2; {
		w := float64(MinBuildingW + rng.IntN(MaxBuildingW-MinBuildingW+1))
		if W/2-(x+w) < MinBuildingW/2 {
			w = W/2 - x
		}
		lift := 80 * x / (W / 2)
		h := MinBuildingH + lift + rng.Float64()*(MaxBuildingH-MinBuildingH-lift/2)
		left = append(left, Building{X: x, W: w, Top: math.Round(H - h)})
		x += w
	}
	g.Buildings = append(g.Buildings, left...)
	for i := len(left) - 1; i >= 0; i-- {
		b := left[i]
		g.Buildings = append(g.Buildings, Building{X: W - b.X - b.W, W: b.W, Top: b.Top})
	}

	home := left[1+rng.IntN(2)]
	start := Thrower{X: home.X + home.W/2, Y: home.Top, Angle: 45, Power: 10}
	g.Throwers[0] = start
	start.X = W - start.X
	g.Throwers[1] = start
	return g
}

// Dir is the way player p throws: +1 to the right, -1 to the left.
func Dir(p int) float64 {
	if p == 0 {
		return 1
	}
	return -1
}

// WindAt is the sideways acceleration on a charge at x.
func (g *Game) WindAt(x float64) float64 {
	if x < W/2 {
		return -g.Wind
	}
	return g.Wind
}

// Solid says whether (x, y) is inside a building and not blasted away.
func (g *Game) Solid(x, y float64) bool {
	in := false
	for _, b := range g.Buildings {
		if x >= b.X && x < b.X+b.W && y >= b.Top {
			in = true
			break
		}
	}
	if !in {
		return false
	}
	for _, h := range g.Holes {
		if math.Hypot(x-h.X, y-h.Y) < h.R {
			return false
		}
	}
	return true
}

// Middle is the point on player p a charge must come near to win.
func (g *Game) Middle(p int) (float64, float64) {
	t := g.Throwers[p]
	return t.X, t.Y - BodyMid
}

// Hand is where player p's charges leave from.
func (g *Game) Hand(p int) (float64, float64) {
	t := g.Throwers[p]
	return t.X + Dir(p)*6, t.Y - HandRise
}

// Raise is the button that tips player p's aim up, toward straight up:
// the one pointing away from the opponent, so the barrel turns the way the
// arrow points.  Lower, the other, tips it down toward the opponent.
func Raise(p int) game.Buttons {
	if p == 0 {
		return game.Left
	}
	return game.Right
}

func Lower(p int) game.Buttons { return Raise(1 - p) }

// Ready says whether player p may throw now.
func (g *Game) Ready(p int) bool { return g.Shots[p] == nil && g.Reload[p] == 0 }

func (g *Game) Step(in [2]game.Input) {
	g.events = g.events[:0]
	if g.result.Done {
		return
	}
	g.Tick++
	for p := range g.Throwers {
		t := &g.Throwers[p]
		if in[p].Holding(Raise(p)) {
			t.Angle += AngleRate
		}
		if in[p].Holding(Lower(p)) {
			t.Angle -= AngleRate
		}
		if in[p].Holding(game.Up) {
			t.Power += PowerRate
		}
		if in[p].Holding(game.Down) {
			t.Power -= PowerRate
		}
		t.Angle = max(MinAngle, min(MaxAngle, t.Angle))
		t.Power = max(MinPower, min(MaxPower, t.Power))
		if g.Reload[p] > 0 {
			g.Reload[p]--
		}
		if in[p].Tapped(game.A) && g.Ready(p) {
			g.throw(p)
		}
	}

	var hit [2]bool
	for p := range g.Shots {
		hit[p] = g.fly(p)
	}
	switch {
	case hit[0] && hit[1]:
		g.result = game.Tie
	case hit[0]:
		g.result = game.Win(0)
	case hit[1]:
		g.result = game.Win(1)
	case g.Tick >= RoundTicks:
		g.result = g.nearest()
	}
}

func (g *Game) throw(p int) {
	t := g.Throwers[p]
	x, y := g.Hand(p)
	a := t.Angle * math.Pi / 180
	s := &Shot{X: x, Y: y, VX: Dir(p) * t.Power * math.Cos(a), VY: -t.Power * math.Sin(a), Near: math.Inf(1)}
	s.Trail = [][2]int{point(x, y)}
	g.Shots[p] = s
	g.Trails[p] = s.Trail
	g.Reload[p] = Reload
	g.Thrown[p]++
	g.event(game.Fire, p, x, y)
}

func point(x, y float64) [2]int { return [2]int{int(math.Round(x)), int(math.Round(y))} }

// fly moves player p's charge, if any, through one tick, in substeps so it
// can't pass through a wall or the opponent between frames.  It says
// whether the charge hit the opponent.
func (g *Game) fly(p int) bool {
	s := g.Shots[p]
	if s == nil {
		return false
	}
	ox, oy := g.Middle(1 - p)
	s.VY += Gravity
	s.VX += g.WindAt(s.X)
	for range substeps {
		s.X += s.VX / substeps
		s.Y += s.VY / substeps
		s.Near = min(s.Near, math.Hypot(s.X-ox, s.Y-oy))
		switch {
		case s.Near <= HitRadius:
			g.Hit[1-p] = true
			g.event(game.Destroyed, 1-p, ox, oy)
			g.land(p)
			return true
		case s.Y >= H || s.X < -Crater || s.X > W+Crater:
			g.land(p)
			return false
		case g.Solid(s.X, s.Y):
			g.Holes = append(g.Holes, Hole{X: s.X, Y: s.Y, R: Crater})
			g.event(game.Hit, -1, s.X, s.Y)
			g.land(p)
			return false
		}
	}
	if s.age++; s.age%3 == 0 {
		s.Trail = append(s.Trail, point(s.X, s.Y))
		g.Trails[p] = s.Trail
	}
	return false
}

// land ends player p's charge where it is now.
func (g *Game) land(p int) {
	s := g.Shots[p]
	s.Trail = append(s.Trail, point(s.X, s.Y))
	g.Trails[p] = s.Trail
	g.Landed[p]++
	if g.Best[p] < 0 || s.Near < g.Best[p] {
		g.Best[p] = s.Near
	}
	g.Shots[p] = nil
}

// nearest decides a round nobody won outright: the nearer miss wins,
// counting charges still in flight as they are now.
func (g *Game) nearest() game.Result {
	best := g.Best
	for p, s := range g.Shots {
		if s != nil && (best[p] < 0 || s.Near < best[p]) {
			best[p] = s.Near
		}
	}
	switch {
	case best[0] == best[1]:
		return game.Tie
	case best[1] < 0 || (best[0] >= 0 && best[0] < best[1]):
		return game.Win(0)
	default:
		return game.Win(1)
	}
}

// event notes that something happened to or by player p at (x, y).
func (g *Game) event(kind string, p int, x, y float64) {
	g.events = append(g.events, game.Event{Kind: kind, Player: p, X: x, Y: y})
}

func (g *Game) Events() []game.Event { return g.events }

func (g *Game) Result() game.Result { return g.result }

type spot struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// setup is what the renderer draws by, all round.
type setup struct {
	W         float64    `json:"w"`
	H         float64    `json:"h"`
	Buildings []Building `json:"buildings"`
	Feet      [2]spot    `json:"feet"`  // where each thrower stands
	Hands     [2]spot    `json:"hands"` // where each throws from
	Wind      float64    `json:"wind"`  // outward, as a share of MaxWind
	MaxPower  float64    `json:"maxPower"`
}

func (g *Game) Setup() any {
	s := setup{
		W: W, H: H, Buildings: g.Buildings, MaxPower: MaxPower,
		Wind: math.Round(g.Wind/MaxWind*100) / 100,
	}
	for p, t := range g.Throwers {
		s.Feet[p] = spot{X: t.X, Y: t.Y}
		hx, hy := g.Hand(p)
		s.Hands[p] = spot{X: hx, Y: hy}
	}
	return s
}

type aimView struct {
	Angle float64 `json:"angle"` // degrees above level, toward the opponent
	Power float64 `json:"power"`
}

type shotView struct {
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Owner int     `json:"owner"`
}

type view struct {
	Holes  []Hole      `json:"holes"`
	Aims   [2]aimView  `json:"aims"`
	Ready  [2]bool     `json:"ready"`
	Shots  []shotView  `json:"shots"`
	Trails [2][][2]int `json:"trails"`
	Best   [2]float64  `json:"best"` // nearest miss, or -1
	Clock  [2]int      `json:"clock"`
	Done   bool        `json:"done"`
	Hit    [2]bool     `json:"hit"` // who has been hit
}

func (g *Game) View() any {
	v := view{
		Holes: g.Holes, Trails: g.Trails, Best: g.Best, Hit: g.Hit,
		Clock: [2]int{g.Tick, RoundTicks},
		Done:  g.result.Done,
		Shots: []shotView{},
	}
	if v.Holes == nil {
		v.Holes = []Hole{}
	}
	for p, t := range g.Throwers {
		v.Aims[p] = aimView{Angle: t.Angle, Power: t.Power}
		v.Ready[p] = g.Ready(p)
		if s := g.Shots[p]; s != nil {
			v.Shots = append(v.Shots, shotView{X: s.X, Y: s.Y, Owner: p})
		}
	}
	for p := range v.Best {
		v.Best[p] = math.Round(v.Best[p])
	}
	return v
}
