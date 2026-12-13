// Package volley is Volley, a paddle duel after Pong (Atari, 1972).
//
// Each player guards one end of the court.  First to three points wins.
// After thirty seconds, if someone leads, they win; if not, the next point
// wins, and a round still level at the limit is a tie.
package volley

import (
	"math"
	"math/rand/v2"

	"cybermat/game"
)

// The court is measured in the same units as the client's play area, so
// the renderer can draw it one to one.
const (
	W, H = 960.0, 580.0

	PaddleW, PaddleH = 12.0, 84.0
	PaddleInset      = 48.0 // from each end of the court to the paddle's face
	PaddleSpeed      = 9.0  // per tick
	BallSize         = 12.0

	ServeSpeed = 8.0
	SpeedUp    = 1.1
	MaxSpeed   = 22.0
	MaxBounce  = 55 * math.Pi / 180 // off a paddle's very edge

	ServeDelay  = 45
	PointsToWin = 3
	LeadWins    = 30 * game.TickHz // after this, a lead is enough
	Limit       = 45 * game.TickHz
)

var Info = game.Info{
	Key:      "volley",
	Name:     "Volley",
	Goal:     "Score!",
	Controls: "↑/↓ move your paddle",
	Original: "Pong (Atari, 1972)",
	HowTo:    "Move your paddle up and down to keep the ball from getting past your end of the court, and get it past your rival's. Where the ball meets your paddle sets the angle it leaves at. First to three points wins. After thirty seconds the player ahead wins; if it's level, the next point decides it.",
	About:    "Pong was Atari's first arcade game, built in 1972 by Allan Alcorn as a training exercise set by Nolan Bushnell. Its simple table tennis made it a hit in bars, and its success launched the arcade video game industry, followed by a home version and a flood of imitators.",
	Limit:    Limit,
	New:      func(seed uint64, _ game.Options) game.Game { return New(seed) },
	CPU: func(g game.Game, player, skill int, seed uint64) game.CPU {
		return &CPU{player: player, skill: skills[skill], rng: rand.New(rand.NewPCG(seed, 2))}
	},
}

type Ball struct {
	X  float64 `json:"x"` // center
	Y  float64 `json:"y"`
	VX float64 `json:"vx"`
	VY float64 `json:"vy"`
}

type Game struct {
	rng   *rand.Rand
	Tick  int
	Ball  Ball
	Pads  [2]float64 // each paddle's center y
	Score [2]int
	// Serve counts down to the next serve; while it's above zero the ball
	// waits at center.
	Serve   int
	serveTo int
	result  game.Result
	events  []game.Event // what happened in the last Step
}

func New(seed uint64) *Game {
	g := &Game{rng: rand.New(rand.NewPCG(seed, 1)), Pads: [2]float64{H / 2, H / 2}}
	g.reset(g.rng.IntN(2))
	return g
}

// reset parks the ball at center, to be served toward player `to`.
func (g *Game) reset(to int) {
	g.Ball = Ball{X: W / 2, Y: H / 2}
	g.Serve, g.serveTo = ServeDelay, to
}

func (g *Game) serve() {
	angle := (g.rng.Float64()*2 - 1) * math.Pi / 6
	dir := 1.0
	if g.serveTo == 0 {
		dir = -1
	}
	g.Ball.VX = dir * ServeSpeed * math.Cos(angle)
	g.Ball.VY = ServeSpeed * math.Sin(angle)
}

// PadX is the x of the face of player p's paddle, the side the ball hits.
func PadX(p int) float64 {
	if p == 0 {
		return PaddleInset
	}
	return W - PaddleInset
}

func (g *Game) Step(in [2]game.Input) {
	g.events = g.events[:0]
	if g.result.Done {
		return
	}
	g.Tick++
	for p := range g.Pads {
		if in[p].Holding(game.Up) {
			g.Pads[p] -= PaddleSpeed
		}
		if in[p].Holding(game.Down) {
			g.Pads[p] += PaddleSpeed
		}
		g.Pads[p] = max(PaddleH/2, min(H-PaddleH/2, g.Pads[p]))
	}

	if g.Serve > 0 {
		if g.Serve--; g.Serve == 0 {
			g.serve()
		}
		return
	}

	b := &g.Ball
	b.X += b.VX
	b.Y += b.VY
	if b.Y < BallSize/2 {
		b.Y, b.VY = BallSize-b.Y, -b.VY
		g.event(game.Bounce, -1)
	}
	if b.Y > H-BallSize/2 {
		b.Y, b.VY = 2*(H-BallSize/2)-b.Y, -b.VY
		g.event(game.Bounce, -1)
	}

	// A paddle returns the ball if the ball crossed its face this tick
	// while moving toward it and overlapping it.  Where it hits sets the
	// angle it leaves at.
	for p := range g.Pads {
		toward := (p == 0 && b.VX < 0) || (p == 1 && b.VX > 0)
		face := PadX(p)
		edge := b.X - BallSize/2
		prev := edge - b.VX
		if p == 1 {
			edge, prev = b.X+BallSize/2, b.X+BallSize/2-b.VX
		}
		crossed := (p == 0 && prev >= face && edge < face) || (p == 1 && prev <= face && edge > face)
		off := (b.Y - g.Pads[p]) / ((PaddleH + BallSize) / 2)
		if !toward || !crossed || math.Abs(off) > 1 {
			continue
		}
		speed := min(MaxSpeed, math.Hypot(b.VX, b.VY)*SpeedUp)
		angle := off * MaxBounce
		dir := 1.0
		if p == 1 {
			dir = -1
		}
		b.VX, b.VY = dir*speed*math.Cos(angle), speed*math.Sin(angle)
		b.X = face + dir*BallSize/2
		g.event(game.Bounce, p)
	}

	switch {
	case b.X < -BallSize:
		g.point(1)
	case b.X > W+BallSize:
		g.point(0)
	}
	if g.Tick >= LeadWins && g.Score[0] != g.Score[1] && g.Serve > 0 {
		g.result = game.Win(lead(g.Score))
	}
}

func (g *Game) point(scorer int) {
	g.event(game.Score, scorer)
	g.Score[scorer]++
	if g.Score[scorer] >= PointsToWin {
		g.result = game.Win(scorer)
		return
	}
	g.reset(1 - scorer)
}

// event notes that something happened to or by player p, where the ball
// is.
func (g *Game) event(kind string, p int) {
	g.events = append(g.events, game.Event{Kind: kind, Player: p, X: g.Ball.X, Y: g.Ball.Y})
}

func (g *Game) Events() []game.Event { return g.events }

func lead(score [2]int) int {
	if score[0] > score[1] {
		return 0
	}
	return 1
}

func (g *Game) Result() game.Result { return g.result }

// setup is what the renderer draws by, all round.
type setup struct {
	W        float64 `json:"w"`
	H        float64 `json:"h"`
	PaddleW  float64 `json:"paddleW"`
	PaddleH  float64 `json:"paddleH"`
	Inset    float64 `json:"inset"`
	BallSize float64 `json:"ballSize"`
}

func (g *Game) Setup() any {
	return setup{W: W, H: H, PaddleW: PaddleW, PaddleH: PaddleH, Inset: PaddleInset, BallSize: BallSize}
}

type view struct {
	Ball    Ball       `json:"ball"`
	Pads    [2]float64 `json:"pads"`
	Score   [2]int     `json:"score"`
	Serving bool       `json:"serving"`
	// SuddenDeath is set once a lead would win: the next point decides.
	SuddenDeath bool `json:"suddenDeath"`
}

func (g *Game) View() any {
	return view{
		Ball: g.Ball, Pads: g.Pads, Score: g.Score,
		Serving:     g.Serve > 0,
		SuddenDeath: g.Tick >= LeadWins,
	}
}
