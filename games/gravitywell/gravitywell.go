// Package gravitywell is Gravity Well, a dogfight after Spacewar! (PDP-1,
// 1962).
//
// Two ships fall around a star whose gravity pulls on everything,
// torpedoes included.  Each ship can turn, burn its little fuel, and fire
// its few torpedoes; one torpedo destroys a ship, and so does touching
// the star.  The play area wraps at its edges.  The ships start mirrored
// across the star, both coasting upward, so their orbits bring them
// together over its top within a few seconds.
//
// After thirty seconds the well collapses: its pull deepens and the star
// swells, dragging both ships inward, so someone soon falls in or comes
// into range.  A round still undecided at the limit goes against the ship
// nearer the star.
package gravitywell

import (
	"math"
	"math/rand/v2"

	"cybermat/game"
)

// Everything is measured in play-area units and ticks, with y growing
// downward, so the renderer can draw it one to one.
const (
	W, H         = 960.0, 580.0
	StarX, StarY = W / 2, H / 2
	StarR        = 12.0
	// GM is the star's pull: at distance r it accelerates anything by
	// GM/r² per tick per tick.  A circular orbit at the starting distance
	// takes about ten seconds.
	GM = 900.0

	ShipR  = 9.0
	Turn   = 0.06 // radians per tick; a full turn takes under two seconds
	Thrust = 0.05 // per tick, per tick: at the start, five times the pull
	// FuelMax is ticks of burn, which adds up to six units per tick of
	// speed: enough to dodge the star a few times, not to fly anywhere.
	FuelMax = 120

	TorpR     = 2.0
	TorpSpeed = 4.5 // per tick, on top of the ship's own speed
	TorpLife  = 120
	TorpsMax  = 8
	Reload    = 18 // ticks between shots

	StartR     = 210.0 // from the star to each ship
	StartSpeed = 1.8   // a little short of orbital, so each falls inward

	CollapseAt = 30 * game.TickHz
	Deepen     = 0.6 // the pull's growth, per second of collapse, as a share of GM
	Swell      = 2.0 // the star's growth, per second of collapse
	Limit      = 45 * game.TickHz

	// substeps is how many slices a tick's motion is cut into, so that
	// orbits stay true and nothing fast skips over what it should hit.
	substeps = 4
)

var Info = game.Info{
	Key:      "gravitywell",
	Name:     "Gravity Well",
	Goal:     "Destroy!",
	Controls: "←/→ rotate · ↑ thrust · Z fire",
	Original: "Spacewar! (MIT, 1962)",
	HowTo:    "Two ships orbit a star whose gravity pulls on everything, torpedoes included. Turn, burn your little fuel, and fire your few torpedoes: one hit destroys a ship, and so does touching the star. The edges wrap around. After thirty seconds the well collapses and pulls harder; if no one has been destroyed at the limit, the ship nearer the star loses.",
	About:    "Spacewar! was written in 1962 on a DEC PDP-1 at MIT by Steve Russell and a circle of fellow students and hackers. Two players' ships duel around a star whose gravity pulls on both, with limited fuel and torpedoes. Among the very first video games, it was copied to computers across the country and inspired the first coin-operated video games.",
	Limit:    Limit,
	New:      func(seed uint64, _ game.Options) game.Game { return New(seed) },
	CPU: func(g game.Game, player, skill int, seed uint64) game.CPU {
		return &CPU{player: player, skill: skills[skill], rng: rand.New(rand.NewPCG(seed, 2))}
	},
}

// collapse is how many seconds the well has been collapsing at tick.
func collapse(tick int) float64 {
	return float64(max(0, tick-CollapseAt)) / game.TickHz
}

// Pull is the star's GM at tick.
func Pull(tick int) float64 { return GM * (1 + Deepen*collapse(tick)) }

// Reach is the star's radius at tick: touch it and you're destroyed.
func Reach(tick int) float64 { return StarR + Swell*collapse(tick) }

// Body is anything that falls: a ship or a torpedo.
type Body struct {
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
	VX float64 `json:"vx"`
	VY float64 `json:"vy"`
}

// drift moves b one substep under the star's pull gm, plus any push of
// its own, and wraps it at the edges.  The velocity changes before the
// position (semi-implicit Euler), which keeps an orbit from spiraling
// slowly outward as plain Euler would.
func (b *Body) drift(gm, ax, ay float64) {
	gx, gy := gravity(b.X, b.Y, gm)
	b.VX += (gx + ax) / substeps
	b.VY += (gy + ay) / substeps
	b.X = wrap(b.X+b.VX/substeps, W)
	b.Y = wrap(b.Y+b.VY/substeps, H)
}

// fall moves b a whole tick, coasting.
func (b *Body) fall(gm float64) {
	for range substeps {
		b.drift(gm, 0, 0)
	}
}

// gravity is the star's pull gm on something at (x, y).  The pull is
// measured to the star itself, not to its nearest copy across a wrapped
// edge, so it always points to the middle of the play area.  It stops
// growing inside the star's own radius, where nothing survives anyway.
func gravity(x, y, gm float64) (float64, float64) {
	dx, dy := StarX-x, StarY-y
	d := math.Hypot(dx, dy)
	if d == 0 {
		return 0, 0
	}
	a := gm / max(d*d, StarR*StarR)
	return a * dx / d, a * dy / d
}

// wrap brings v back into [0, span), for something that has crossed an
// edge by less than a span.
func wrap(v, span float64) float64 {
	switch {
	case v < 0:
		return v + span
	case v >= span:
		return v - span
	}
	return v
}

// gap is the shorter way from a to b along a wrapping axis of span.
func gap(a, b, span float64) float64 {
	d := b - a
	return d - span*math.Round(d/span)
}

// apart is how far apart (x0, y0) and (x1, y1) are, the shortest way,
// across the edges if need be.
func apart(x0, y0, x1, y1 float64) float64 {
	return math.Hypot(gap(x0, x1, W), gap(y0, y1, H))
}

// fromStar is how far (x, y) is from the star's center.
func fromStar(x, y float64) float64 { return math.Hypot(x-StarX, y-StarY) }

type Ship struct {
	Body
	// Angle is where the nose points, in radians clockwise on screen from
	// facing right.
	Angle   float64 `json:"angle"`
	Fuel    int     `json:"fuel"`
	Torps   int     `json:"torps"`
	Burning bool    `json:"burning"`
	Dead    bool    `json:"dead"`
	cool    int     // ticks until the next torpedo is ready
}

// nose is where the ship's nose is, and so where its torpedoes leave.
func (s *Ship) nose() (float64, float64) {
	return s.X + math.Cos(s.Angle)*(ShipR+2), s.Y + math.Sin(s.Angle)*(ShipR+2)
}

// launch is a torpedo fired from s with its nose at angle a.
func launch(s Ship, a float64) Body {
	s.Angle = a
	x, y := s.nose()
	return Body{X: x, Y: y, VX: s.VX + TorpSpeed*math.Cos(a), VY: s.VY + TorpSpeed*math.Sin(a)}
}

type Torp struct {
	Body
	Owner int `json:"p"`
	Life  int `json:"-"`
}

// Star is one point of the starfield behind the play: the Expensive
// Planetarium, in the original.  B is its brightness, 1 to 3.
type Star struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	B int     `json:"b"`
}

type Game struct {
	Tick   int
	Ships  [2]Ship
	Torps  []Torp
	sky    []Star
	result game.Result
	events []game.Event // what happened in the last Step
}

// Start is where player p's ship begins: across the star from the
// other's, nose forward, both orbiting clockwise.  Player 1 starts as
// player 0 turned half way around the star, so neither has the better
// of it.
func Start(p int) Ship {
	if p == 1 {
		return Ship{
			Body:  Body{X: StarX + StartR, Y: StarY, VY: StartSpeed},
			Angle: math.Pi / 2, Fuel: FuelMax, Torps: TorpsMax,
		}
	}
	return Ship{
		Body:  Body{X: StarX - StartR, Y: StarY, VY: -StartSpeed},
		Angle: -math.Pi / 2, Fuel: FuelMax, Torps: TorpsMax,
	}
}

// New starts a round.  The seed only scatters the starfield.
func New(seed uint64) *Game {
	rng := rand.New(rand.NewPCG(seed, 1))
	sky := make([]Star, 140)
	for i := range sky {
		b := 1
		switch r := rng.IntN(10); {
		case r == 0:
			b = 3
		case r < 4:
			b = 2
		}
		sky[i] = Star{X: rng.Float64() * W, Y: rng.Float64() * H, B: b}
	}
	return &Game{Ships: [2]Ship{Start(0), Start(1)}, sky: sky}
}

func (g *Game) Step(in [2]game.Input) {
	g.events = g.events[:0]
	if g.result.Done {
		return
	}
	g.Tick++
	gm, reach := Pull(g.Tick), Reach(g.Tick)

	var push [2][2]float64
	for p := range g.Ships {
		push[p] = g.pilot(p, in[p])
	}

	for range substeps {
		for p := range g.Ships {
			s := &g.Ships[p]
			if s.Dead {
				continue
			}
			s.drift(gm, push[p][0], push[p][1])
			if fromStar(s.X, s.Y) < reach+ShipR {
				g.destroy(p)
			}
		}
		torps := g.Torps[:0]
		for _, t := range g.Torps {
			t.drift(gm, 0, 0)
			if fromStar(t.X, t.Y) < reach {
				continue
			}
			if s := &g.Ships[1-t.Owner]; !s.Dead && apart(t.X, t.Y, s.X, s.Y) < ShipR+TorpR {
				g.destroy(1 - t.Owner)
				continue
			}
			torps = append(torps, t)
		}
		g.Torps = torps
	}

	torps := g.Torps[:0]
	for _, t := range g.Torps {
		if t.Life--; t.Life > 0 {
			torps = append(torps, t)
		}
	}
	g.Torps = torps

	g.decide()
}

// pilot turns player p's ship and fires as asked, and returns the push of
// its engine this tick.
func (g *Game) pilot(p int, in game.Input) [2]float64 {
	s := &g.Ships[p]
	s.Burning = false
	if s.Dead {
		return [2]float64{}
	}
	if in.Holding(game.Left) {
		s.Angle -= Turn
	}
	if in.Holding(game.Right) {
		s.Angle += Turn
	}
	s.Angle = math.Remainder(s.Angle, 2*math.Pi)

	if s.cool > 0 {
		s.cool--
	}
	if in.Tapped(game.A) && s.cool == 0 && s.Torps > 0 {
		s.Torps--
		s.cool = Reload
		g.Torps = append(g.Torps, Torp{Body: launch(*s, s.Angle), Owner: p, Life: TorpLife})
		x, y := s.nose()
		g.event(game.Fire, p, x, y)
	}

	if in.Holding(game.Up) && s.Fuel > 0 {
		s.Fuel--
		s.Burning = true
		return [2]float64{Thrust * math.Cos(s.Angle), Thrust * math.Sin(s.Angle)}
	}
	return [2]float64{}
}

func (g *Game) destroy(p int) {
	s := &g.Ships[p]
	s.Dead, s.Burning = true, false
	g.event(game.Destroyed, p, s.X, s.Y)
}

// decide ends the round once a ship is gone, or at the limit, where the
// well takes whichever ship is nearer the star.
func (g *Game) decide() {
	dead := [2]bool{g.Ships[0].Dead, g.Ships[1].Dead}
	switch {
	case dead[0] && dead[1]:
		g.result = game.Tie
	case dead[0]:
		g.result = game.Win(1)
	case dead[1]:
		g.result = game.Win(0)
	case g.Tick >= Limit:
		d0 := fromStar(g.Ships[0].X, g.Ships[0].Y)
		d1 := fromStar(g.Ships[1].X, g.Ships[1].Y)
		switch {
		case d0 < d1:
			g.destroy(0)
			g.result = game.Win(1)
		case d1 < d0:
			g.destroy(1)
			g.result = game.Win(0)
		default:
			g.result = game.Tie
		}
	}
}

// event notes that something happened to or by player p at (x, y).
func (g *Game) event(kind string, p int, x, y float64) {
	g.events = append(g.events, game.Event{Kind: kind, Player: p, X: x, Y: y})
}

func (g *Game) Events() []game.Event { return g.events }

func (g *Game) Result() game.Result { return g.result }

// setup is what the renderer draws by, all round: the star, the sizes of
// things, what fuel and torpedoes a ship starts with, and the starfield.
type setup struct {
	W        float64 `json:"w"`
	H        float64 `json:"h"`
	StarX    float64 `json:"starX"`
	StarY    float64 `json:"starY"`
	StarR    float64 `json:"starR"`
	ShipR    float64 `json:"shipR"`
	TorpR    float64 `json:"torpR"`
	FuelMax  int     `json:"fuelMax"`
	TorpsMax int     `json:"torpsMax"`
	Sky      []Star  `json:"sky"`
}

func (g *Game) Setup() any {
	return setup{
		W: W, H: H, StarX: StarX, StarY: StarY, StarR: StarR,
		ShipR: ShipR, TorpR: TorpR, FuelMax: FuelMax, TorpsMax: TorpsMax,
		Sky: g.sky,
	}
}

type view struct {
	Ships [2]Ship `json:"ships"`
	Torps []Torp  `json:"torps"`
	// Reach is the star's radius now, which grows once the well
	// collapses; Collapsing says that it has begun.
	Reach      float64 `json:"reach"`
	Collapsing bool    `json:"collapsing"`
}

func (g *Game) View() any {
	return view{
		Ships: g.Ships, Torps: append([]Torp{}, g.Torps...),
		Reach: Reach(g.Tick), Collapsing: g.Tick >= CollapseAt,
	}
}
