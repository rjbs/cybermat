// Package updraft is Updraft, an aerial duel after Joust (Williams, 1982).
//
// Two riders on flying mounts share an arena of floating ledges over a
// lake of lava.  Each tap of the flap button is a beat of the wings, an
// upward kick against gravity; holding it does nothing.  When the riders
// meet, the one whose lance is higher unhorses the other and scores a
// point; if they meet level, they glance off each other.  A rider who
// sinks into the lava gives the other the point.  An unhorsed rider comes
// back on its own ledge after a moment, untouchable for a little longer.
//
// First to three points wins.  After thirty seconds, if someone leads,
// they win; if not, the next point wins, and a round still level at the
// limit is a tie.
package updraft

import (
	"math"
	"math/rand/v2"

	"cybermat/game"
)

// The arena is measured in the same units as the client's play area, so
// the renderer can draw it one to one.  y grows downward, and velocities
// are per tick.
const (
	W, H = 960.0, 580.0

	Gravity  = 0.15 // per tick, per tick
	Flap     = 2.6  // the upward kick of one beat of the wings
	MaxRise  = 4.0
	MaxFall  = 5.0
	AirPush  = 0.08 // how fast steering changes speed, aloft and afoot
	FootPush = 0.15
	MaxSpeed = 4.0
	AirDrag  = 0.995 // speed kept each tick while not steering
	FootDrag = 0.85

	// A rider stands at its feet, (X, Y), and is RiderW across and RiderH
	// tall.  Its lance is held LanceH above its feet and reaches LanceLen
	// ahead of its middle.
	RiderW, RiderH = 34.0, 40.0
	LanceH         = 28.0
	LanceLen       = 30.0

	// Riders meet when they're within Reach across and RiderH up or down.
	// If their heights then differ by no more than Level, neither has the
	// better of it and they glance apart at BounceSpeed.
	Reach       = 34.0
	Level       = 5.0
	BounceSpeed = 3.0

	LavaY = 548.0 // a rider whose feet sink this far is lost
	Knock = 1.5   // how fast a rider who strikes the top of the arena drops away

	RespawnTicks = 75
	ShieldTicks  = 90
	PointsToWin  = 3
	LeadWins     = 30 * game.TickHz // after this, a lead is enough
	Limit        = 45 * game.TickHz
)

var Info = game.Info{
	Key:      "updraft",
	Name:     "Updraft",
	Goal:     "Unseat!",
	Controls: "Tap Z to flap · ←/→ steer · strike from above",
	Original: "Joust (Williams, 1982)",
	HowTo:    "Tap to beat your mount's wings and rise; holding the button does nothing. When you meet your rival, the higher lance unseats the lower and scores, and level lances glance off. Sinking into the lava gives your rival the point. First to three points wins; after thirty seconds the leader wins, or if it's level, the next point does.",
	About:    "Joust was a 1982 Williams arcade game designed by John Newcomer. Knights riding an ostrich and a stork flap over a lava pit, unseating enemy riders by meeting them from above. Two players can fight side by side or against each other, and its flapping, one press for one wingbeat, made it like nothing else in the arcade.",
	Limit:    Limit,
	New:      func(seed uint64, _ game.Options) game.Game { return New(seed) },
	CPU: func(g game.Game, player, skill int, seed uint64) game.CPU {
		return &CPU{player: player, skill: skills[skill], rng: rand.New(rand.NewPCG(seed, 2))}
	},
}

// Ledge is a floating platform: its top runs from X0 to X1 at height Y,
// and it's Thick deep.  A rider can stand on its top and bumps its head
// on its underside, but passes through its ends.
type Ledge struct {
	X0    float64 `json:"x0"`
	X1    float64 `json:"x1"`
	Y     float64 `json:"y"`
	Thick float64 `json:"thick"`
}

// mirror is l reflected across the arena's middle.
func (l Ledge) mirror() Ledge { return Ledge{W - l.X1, W - l.X0, l.Y, l.Thick} }

// Ledges is the arena.  Every ledge off the middle has its twin reflected
// across it, so neither side is better.  The pairs at the far edges meet
// across the wrap, and read as one ledge.  The ground is the widest, and
// runs down into the lava.
var Ledges = func() []Ledge {
	half := []Ledge{
		{0, 120, 140, 10},
		{150, 300, 300, 10}, // the starting ledges
		{0, 110, 420, 10},
	}
	ls := []Ledge{
		{380, 580, 180, 10},
		{300, 660, 500, H - 500},
	}
	for _, l := range half {
		ls = append(ls, l, l.mirror())
	}
	return ls
}()

// Spawn is where player p's rider starts, and comes back after being
// unhorsed: standing on its own ledge, facing the middle.
func Spawn(p int) Rider {
	if p == 0 {
		return Rider{X: 225, Y: 300, Face: 1, Ground: true}
	}
	return Rider{X: W - 225, Y: 300, Face: -1, Ground: true}
}

type Rider struct {
	X  float64 `json:"x"` // the middle of its feet
	Y  float64 `json:"y"`
	VX float64 `json:"vx"`
	VY float64 `json:"-"`
	// Face is 1 facing right and -1 facing left: the way it last moved.
	Face   int  `json:"face"`
	Ground bool `json:"ground"` // whether it's standing on a ledge
	// Beat is ticks since its last flap, up to a second.
	Beat int `json:"beat"`
	// Down counts down while the rider is unhorsed and gone; it returns
	// when it reaches zero.  Shield then counts down while it can't meet
	// the other rider, for good or ill.
	Down   int `json:"down"`
	Shield int `json:"shield"`
}

type Game struct {
	Tick   int
	Riders [2]Rider
	Score  [2]int
	result game.Result
	events []game.Event // what happened in the last Step
}

// New starts a round.  Nothing in Updraft is left to chance, so the seed
// goes unused.
func New(seed uint64) *Game {
	return &Game{Riders: [2]Rider{Spawn(0), Spawn(1)}}
}

func (g *Game) Step(in [2]game.Input) {
	g.events = g.events[:0]
	if g.result.Done {
		return
	}
	g.Tick++

	for p := range g.Riders {
		g.fly(p, in[p])
	}
	g.joust()

	lead := lead(g.Score)
	switch {
	case lead >= 0 && (g.Score[lead] >= PointsToWin || g.Tick >= LeadWins):
		g.result = game.Win(lead)
	case g.Tick >= Limit:
		g.result = game.Tie
	}
}

// fly moves player p's rider one tick as its controls ask, or counts it
// down to its return if it's been unhorsed.
func (g *Game) fly(p int, in game.Input) {
	r := &g.Riders[p]
	if r.Down > 0 {
		if r.Down--; r.Down == 0 {
			*r = Spawn(p)
			r.Shield = ShieldTicks
		}
		return
	}
	if r.Shield > 0 {
		r.Shield--
	}

	steer := 0.0
	if in.Holding(game.Left) {
		steer--
	}
	if in.Holding(game.Right) {
		steer++
	}
	switch {
	case steer != 0 && r.Ground:
		r.VX += steer * FootPush
	case steer != 0:
		r.VX += steer * AirPush
	case r.Ground:
		r.VX *= FootDrag
	default:
		r.VX *= AirDrag
	}
	r.VX = max(-MaxSpeed, min(MaxSpeed, r.VX))
	if r.VX > 0.25 {
		r.Face = 1
	} else if r.VX < -0.25 {
		r.Face = -1
	}

	r.Beat = min(r.Beat+1, game.TickHz)
	if in.Tapped(game.A) {
		r.VY = max(-MaxRise, r.VY-Flap)
		r.Ground = false
		r.Beat = 0
	}
	if !r.Ground {
		r.VY = min(MaxFall, r.VY+Gravity)
	}

	r.X = math.Mod(r.X+r.VX+W, W)
	wasY := r.Y
	r.Y += r.VY

	if r.Ground && ledgeAt(r.X, r.Y) == nil {
		r.Ground = false
	}
	if !r.Ground {
		for _, l := range Ledges {
			if r.X < l.X0 || r.X > l.X1 {
				continue
			}
			if r.VY >= 0 && wasY <= l.Y && r.Y >= l.Y {
				r.Y, r.VY, r.Ground = l.Y, 0, true
				break
			}
			under := l.Y + l.Thick + RiderH
			if r.VY < 0 && wasY >= under && r.Y < under {
				r.Y, r.VY = under, 0
				break
			}
		}
	}
	// The sky is a hard lid: a rider who strikes it is knocked back down,
	// so no one can sit at the very top out of reach.
	if r.Y < RiderH {
		r.Y, r.VY = RiderH, Knock
	}

	if r.Y >= LavaY {
		r.Y = LavaY
		g.event(game.Destroyed, p, r.X, LavaY)
		g.unhorse(p)
	}
}

// ledgeAt is the ledge whose top a rider standing at (x, y) is on, if any.
func ledgeAt(x, y float64) *Ledge {
	for i, l := range Ledges {
		if y == l.Y && x >= l.X0 && x <= l.X1 {
			return &Ledges[i]
		}
	}
	return nil
}

// joust settles a meeting of the riders, if they've met: the higher lance
// unhorses the other rider, and level lances push them apart.  Riders meet
// across the wrap, as they see each other.
func (g *Game) joust() {
	a, b := &g.Riders[0], &g.Riders[1]
	if a.Down > 0 || b.Down > 0 || a.Shield > 0 || b.Shield > 0 {
		return
	}
	dx := Across(a.X, b.X)
	dy := a.Y - b.Y
	if math.Abs(dx) >= Reach || math.Abs(dy) >= RiderH {
		return
	}
	switch {
	case dy < -Level:
		g.unseat(0)
	case dy > Level:
		g.unseat(1)
	default:
		// Each is pushed back from the other, as far as it takes to be
		// clear.  dir is the way from a to b; riders exactly together
		// part the ways they came from.
		dir := 1.0
		if dx < 0 || dx == 0 && a.VX < b.VX {
			dir = -1
		}
		part := (Reach - math.Abs(dx)) / 2
		a.X = math.Mod(a.X-dir*part+W, W)
		b.X = math.Mod(b.X+dir*part+W, W)
		a.VX, b.VX = -dir*BounceSpeed, dir*BounceSpeed
		a.Face, b.Face = int(-dir), int(dir)
		g.event(game.Bounce, -1, math.Mod(a.X+dir*Reach/2+W, W), (a.Y+b.Y)/2-LanceH)
	}
}

// Across is the shortest way across the arena from x to x2, which may be
// over the wrap: negative to the left, positive to the right.
func Across(x, x2 float64) float64 {
	return math.Remainder(x2-x, W)
}

// unseat scores a clash for player p, whose lance came in over the other
// rider's.
func (g *Game) unseat(p int) {
	r := g.Riders[1-p]
	g.event(game.Destroyed, 1-p, r.X, r.Y-RiderH/2)
	g.unhorse(1 - p)
}

// unhorse takes player p's rider out of the arena for a while, and scores
// a point for the other.
func (g *Game) unhorse(p int) {
	r := &g.Riders[p]
	r.Down, r.Shield, r.VX, r.VY, r.Ground = RespawnTicks, 0, 0, 0, false
	w := g.Riders[1-p]
	g.Score[1-p]++
	g.event(game.Score, 1-p, w.X, w.Y-RiderH/2)
}

// event notes that something happened to or by player p at (x, y).
func (g *Game) event(kind string, p int, x, y float64) {
	g.events = append(g.events, game.Event{Kind: kind, Player: p, X: x, Y: y})
}

func (g *Game) Events() []game.Event { return g.events }

// lead is the player ahead, or -1 if the score is level.
func lead(score [2]int) int {
	switch {
	case score[0] > score[1]:
		return 0
	case score[1] > score[0]:
		return 1
	}
	return -1
}

func (g *Game) Result() game.Result { return g.result }

// setup is what the renderer draws by, all round: the ledges and the lava,
// where riders come back, and the sizes of a rider and its gear.
type setup struct {
	W            float64       `json:"w"`
	H            float64       `json:"h"`
	Ledges       []Ledge       `json:"ledges"`
	LavaY        float64       `json:"lavaY"`
	Spawns       [2][2]float64 `json:"spawns"`
	RiderW       float64       `json:"riderW"`
	RiderH       float64       `json:"riderH"`
	LanceH       float64       `json:"lanceH"`
	LanceLen     float64       `json:"lanceLen"`
	RespawnTicks int           `json:"respawnTicks"`
	ShieldTicks  int           `json:"shieldTicks"`
}

func (g *Game) Setup() any {
	var spawns [2][2]float64
	for p := range spawns {
		s := Spawn(p)
		spawns[p] = [2]float64{s.X, s.Y}
	}
	return setup{
		W: W, H: H, Ledges: Ledges, LavaY: LavaY, Spawns: spawns,
		RiderW: RiderW, RiderH: RiderH, LanceH: LanceH, LanceLen: LanceLen,
		RespawnTicks: RespawnTicks, ShieldTicks: ShieldTicks,
	}
}

type view struct {
	Riders [2]Rider `json:"riders"`
	Score  [2]int   `json:"score"`
	// SuddenDeath is set once a lead would win: the next point decides.
	SuddenDeath bool `json:"suddenDeath"`
}

func (g *Game) View() any {
	return view{Riders: g.Riders, Score: g.Score, SuddenDeath: g.Tick >= LeadWins}
}
