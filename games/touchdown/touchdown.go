// Package touchdown is Touchdown, a landing race after Lunar Lander (Atari,
// 1979).
//
// The play area is split down the middle, one lander to each half, over
// mirror-image terrain with one flat pad apiece.  Both landers drop in
// already moving, with the same limited fuel.  The first to set down on
// its pad, upright and slow, wins at once; a crash loses at once.  If both
// land on the same tick, the softer landing wins; if both crash, it's a
// tie.  There's too little fuel to hover until the limit, so a round
// always ends well before it.
//
// Both landers fly over the same ground in the same frame, the left
// half's.  Player 1 is mirrored into the right half only at the edges: its
// left and right buttons swap on the way in, and its view is reflected on
// the way out.  So the halves aren't just alike, but run bit for bit the
// same physics.
package touchdown

import (
	"math"
	"math/rand/v2"

	"cybermat/game"
)

// Everything is measured in play-area units, per tick, with y growing
// downward, so the renderer can draw it one to one.
const (
	W, H  = 960.0, 580.0
	HalfW = W / 2

	Gravity = 0.005  // per tick, per tick
	Thrust  = 0.0125 // the main engine's push: two and a half times gravity
	Turn    = 2.5 * math.Pi / 180
	MaxTilt = math.Pi / 2 // the lander can't turn further than onto its side

	// FuelMax is ticks of burn.  Burning only enough to hold altitude, a
	// full tank lasts FuelMax*Thrust/Gravity ticks (22.5 s), and a fall
	// from the very top takes under 8 s more, so nobody can stay up until
	// the limit.
	FuelMax = 540

	// A landing is safe only below these speeds and within this tilt.
	SafeVX   = 0.6
	SafeVY   = 0.8
	SafeTilt = 15 * math.Pi / 180

	PadW   = 72.0
	StartY = 60.0
	Limit  = 40 * game.TickHz
)

var Info = game.Info{
	Key:      "touchdown",
	Name:     "Touchdown",
	Goal:     "Land!",
	Controls: "←/→ rotate · ↑ or Z thrust",
	Original: "Lunar Lander (Atari, 1979)",
	HowTo:    "Your lander drops in already moving, with little fuel to spare. Turn it and fire its thruster to set down on your flat pad, upright and slow: the first to land safely wins, and a crash loses at once. If you both land on the same tick, the softer landing wins. Alone, you just have to land before the clock runs out.",
	About:    "Lunar Lander was a 1979 Atari arcade game, and the company's first to use vector graphics. You rotate a lunar module and work a thrust lever to set it down gently on the moon, with limited fuel, on landing spots worth more the harder they are to reach. It drew on the text-based lunar landing games written for computers in the late 1960s.",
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
		return newCPU(g.(*Game), player, skills[skill], seed)
	},
}

// Hull is the lander's outline in its own frame, centered on the body,
// clockwise from the left foot.  The feet are its first and last points.
// Angle 0 is upright; positive angles lean the top to the right.
var Hull = [][2]float64{
	{-12, 12}, {-8, 4}, {-6, -10}, {6, -10}, {8, 4}, {12, 12},
}

// FootDrop is how far the feet sit below the lander's center.
const FootDrop = 12.0

// Lander is one player's lander, in the left half's frame.
type Lander struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	VX     float64 `json:"vx"`
	VY     float64 `json:"vy"`
	Angle  float64 `json:"angle"`
	Fuel   int     `json:"fuel"`
	Firing bool    `json:"firing"`
	// Landed and Crashed are set when the lander touches something.
	Landed  bool `json:"landed"`
	Crashed bool `json:"crashed"`
	// Impact is how fast it was moving when it landed.
	Impact float64 `json:"impact"`
}

// Pad is a flat landing pad from X0 to X1 at height Y.
type Pad struct {
	X0 float64 `json:"x0"`
	X1 float64 `json:"x1"`
	Y  float64 `json:"y"`
}

type Game struct {
	Tick    int
	Landers [2]Lander
	// Terrain is the ground, a polyline left to right across the half,
	// with the pad among its points.
	Terrain [][2]float64
	Pad     Pad
	result  game.Result
	events  []game.Event // what happened in the last Step
	solo    bool         // whether only player 0 flies: land and you've won
	untimed bool         // set for a solo round with no clock (Options.Untimed)
}

// New lays out the ground at random and drops both landers in at the same
// spot, already moving.
func New(seed uint64) *Game {
	rng := rand.New(rand.NewPCG(seed, 1))
	g := &Game{}

	pad := 70 + rng.Float64()*(HalfW-140)
	startX := pad
	for math.Abs(startX-pad) < 110 {
		startX = 110 + rng.Float64()*(HalfW-220)
	}
	g.Pad = Pad{X0: pad - PadW/2, X1: pad + PadW/2, Y: 440 + rng.Float64()*70}
	g.Terrain = ground(rng, g.Pad)

	vx := 0.4 + rng.Float64()*0.5
	if rng.IntN(2) == 0 {
		vx = -vx
	}
	l := Lander{X: startX, Y: StartY, VX: vx, VY: 0.3 + rng.Float64()*0.3, Fuel: FuelMax}
	g.Landers = [2]Lander{l, l}
	return g
}

// ground makes jagged terrain across the half, flat across pad.
func ground(rng *rand.Rand, pad Pad) [][2]float64 {
	height := func() float64 { return 350 + rng.Float64()*195 }
	pts := [][2]float64{{0, height()}}
	for x := 24 + rng.Float64()*24; x < pad.X0-16; x += 24 + rng.Float64()*24 {
		pts = append(pts, [2]float64{x, height()})
	}
	pts = append(pts, [2]float64{pad.X0, pad.Y}, [2]float64{pad.X1, pad.Y})
	for x := pad.X1 + 24 + rng.Float64()*24; x < HalfW-16; x += 24 + rng.Float64()*24 {
		pts = append(pts, [2]float64{x, height()})
	}
	return append(pts, [2]float64{HalfW, height()})
}

func (g *Game) Step(in [2]game.Input) {
	g.events = g.events[:0]
	if g.result.Done {
		return
	}
	g.Tick++
	var score [2]int
	for p := range g.Landers {
		if g.solo && p == 1 {
			continue
		}
		g.fly(p, in[p])
		l := g.Landers[p]
		switch {
		case l.Landed:
			score[p] = 1
			g.event(game.Landed, p)
		case l.Crashed:
			score[p] = -1
			g.event(game.Destroyed, p)
		}
	}
	if g.solo {
		switch {
		case score[0] == 1:
			g.result = game.Win(0)
		case score[0] == -1 || g.timeUp(Limit):
			g.result = game.Beaten
		}
		return
	}
	switch {
	case score[0] > score[1]:
		g.result = game.Win(0)
	case score[1] > score[0]:
		g.result = game.Win(1)
	case score[0] == 1:
		g.result = g.softer()
	case score[0] == -1:
		g.result = game.Tie
	case g.Tick >= Limit:
		g.result = game.Tie
	}
}

// event notes that something happened to player p, where its lander is
// in the play area.
func (g *Game) event(kind string, p int) {
	x, y := g.Landers[p].X, g.Landers[p].Y
	if p == 1 {
		x = W - x
	}
	g.events = append(g.events, game.Event{Kind: kind, Player: p, X: x, Y: y})
}

func (g *Game) Events() []game.Event { return g.events }

// softer decides between two landings on the same tick: the gentler wins.
func (g *Game) softer() game.Result {
	a, b := g.Landers[0].Impact, g.Landers[1].Impact
	switch {
	case a < b:
		return game.Win(0)
	case b < a:
		return game.Win(1)
	}
	return game.Tie
}

// fly moves player p's lander one tick under its input and gravity, then
// sees whether it has touched anything.
func (g *Game) fly(p int, in game.Input) {
	l := &g.Landers[p]
	ccw, cw := in.Holding(game.Left), in.Holding(game.Right)
	if p == 1 {
		ccw, cw = cw, ccw
	}
	if ccw {
		l.Angle -= Turn
	}
	if cw {
		l.Angle += Turn
	}
	l.Angle = max(-MaxTilt, min(MaxTilt, l.Angle))

	l.Firing = in.Holding(game.Up|game.A) && l.Fuel > 0
	if l.Firing {
		l.Fuel--
		l.VX += Thrust * math.Sin(l.Angle)
		l.VY -= Thrust * math.Cos(l.Angle)
	}
	l.VY += Gravity
	l.X += l.VX
	l.Y += l.VY

	hull := l.hull()
	for _, pt := range hull {
		if pt[0] < 0 || pt[0] > HalfW || pt[1] < 0 {
			l.Crashed = true
			return
		}
	}
	if !g.touching(hull) {
		return
	}
	pad := g.Pad
	onPad := true
	for _, f := range [][2]float64{hull[0], hull[len(hull)-1]} {
		onPad = onPad && f[0] >= pad.X0 && f[0] <= pad.X1
	}
	if onPad && math.Abs(l.Angle) <= SafeTilt && math.Abs(l.VX) <= SafeVX && l.VY <= SafeVY {
		l.Landed = true
		l.Impact = math.Hypot(l.VX, l.VY)
		l.Y = pad.Y - FootDrop*math.Cos(l.Angle)
		l.VX, l.VY = 0, 0
		return
	}
	l.Crashed = true
}

// hull is the lander's outline where it is now.
func (l Lander) hull() [][2]float64 {
	sin, cos := math.Sincos(l.Angle)
	out := make([][2]float64, len(Hull))
	for i, pt := range Hull {
		out[i] = [2]float64{l.X + pt[0]*cos - pt[1]*sin, l.Y + pt[0]*sin + pt[1]*cos}
	}
	return out
}

// touching says whether a lander outlined by hull meets the ground:
// either a point of the hull is at or below it, or a peak of the ground
// pokes up inside the hull between its points.
func (g *Game) touching(hull [][2]float64) bool {
	for _, pt := range hull {
		if pt[1] >= g.GroundY(pt[0]) {
			return true
		}
	}
	for _, v := range g.Terrain {
		if inside(hull, v) {
			return true
		}
	}
	return false
}

// inside says whether pt is within the convex polygon poly, whose points
// run clockwise on screen.  With y downward, that means every edge has pt
// on its right, which is a non-negative cross product.
func inside(poly [][2]float64, pt [2]float64) bool {
	for i, a := range poly {
		b := poly[(i+1)%len(poly)]
		if (b[0]-a[0])*(pt[1]-a[1])-(b[1]-a[1])*(pt[0]-a[0]) < 0 {
			return false
		}
	}
	return true
}

// GroundY is the height of the ground at x, or the bottom of the play
// area outside the half.
func (g *Game) GroundY(x float64) float64 {
	t := g.Terrain
	for i := 1; i < len(t); i++ {
		a, b := t[i-1], t[i]
		if x >= a[0] && x <= b[0] {
			if b[0] == a[0] {
				return min(a[1], b[1])
			}
			return a[1] + (b[1]-a[1])*(x-a[0])/(b[0]-a[0])
		}
	}
	return H
}

func (g *Game) Result() game.Result { return g.result }

type limits struct {
	VX   float64 `json:"vx"`
	VY   float64 `json:"vy"`
	Tilt float64 `json:"tilt"`
}

// setup is what holds all round: each half's ground and pad, player 1's
// reflected across the divider, and the limits the instruments show.
type setup struct {
	Terrain  [2][][2]float64 `json:"terrain"`
	Pads     [2]Pad          `json:"pads"`
	FuelMax  int             `json:"fuelMax"`
	Safe     limits          `json:"safe"`
	FootDrop float64         `json:"footDrop"`
}

func (g *Game) Setup() any {
	s := setup{
		Terrain:  [2][][2]float64{g.Terrain, make([][2]float64, len(g.Terrain))},
		Pads:     [2]Pad{g.Pad, {X0: W - g.Pad.X1, X1: W - g.Pad.X0, Y: g.Pad.Y}},
		FuelMax:  FuelMax,
		Safe:     limits{VX: SafeVX, VY: SafeVY, Tilt: SafeTilt},
		FootDrop: FootDrop,
	}
	for i, pt := range g.Terrain {
		s.Terrain[1][len(g.Terrain)-1-i] = [2]float64{W - pt[0], pt[1]}
	}
	return s
}

type view struct {
	Landers [2]Lander `json:"landers"`
}

// View places each player's lander in its own half, player 1's reflected
// across the divider.
func (g *Game) View() any {
	v := view{Landers: g.Landers}
	l := &v.Landers[1]
	l.X, l.VX, l.Angle = W-l.X, -l.VX, -l.Angle
	return v
}

// timeUp says whether a solo round's clock, limit ticks long, has run
// out.  A round with no clock never runs out.
func (g *Game) timeUp(limit int) bool {
	return !g.untimed && g.Tick >= limit
}
