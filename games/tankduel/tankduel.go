// Package tankduel is Tank Duel, a tank fight after Combat (Atari 2600, 1977).
//
// Two tanks prowl a walled arena with a few blocks for cover.  Each may
// have one shell in flight, and shells ricochet off walls and blocks.  A
// hit scores a point and sends the hit tank spinning.  First to three hits
// wins.  After thirty seconds, if someone leads, they win; if not, the next
// hit wins, and a round still level at the limit is a tie.
package tankduel

import (
	"math"
	"math/rand/v2"

	"cybermat/game"
)

// The arena is measured in the same units as the client's play area, so
// the renderer can draw it one to one.
const (
	W, H = 960.0, 580.0
	Wall = 16.0 // thickness of the border wall

	Headings   = 16
	TurnDelay  = 5 // ticks between heading steps while turning
	TankR      = 14.0
	DriveSpeed = 2.4 // per tick
	BackSpeed  = 1.0

	ShellR      = 3.0
	ShellSpeed  = 7.0 // per tick
	ShellLife   = 90
	MaxBounces  = 2
	substeps    = 2 // a shell moves in half-tick steps, so it can't skip a wall
	muzzleSteps = 5 // substeps a new shell takes at once, to clear the barrel

	SpinTicks = 60
	SpinEvery = 3 // ticks per heading step while spinning out
	// SpinExtra is the most extra heading steps a spin-out may take, so
	// the tanks in a trade of hits come out of it at different moments,
	// facing different ways.
	SpinExtra  = 7
	Nudge      = 4.0
	NudgeDecay = 0.9

	PointsToWin = 3
	LeadWins    = 30 * game.TickHz // after this, a lead is enough
	Limit       = 45 * game.TickHz
)

var Info = game.Info{
	Key:      "tankduel",
	Name:     "Tank Duel",
	Goal:     "Hit!",
	Controls: "←/→ turn, ↑ drive, ↓ back up, Z fire",
	Original: "Combat (Atari, 1977)",
	HowTo:    "Drive your tank around the walled arena and shell your rival. You can have one shell in flight at a time, and it ricochets off walls and blocks, so bank your shots around cover. Each hit scores and sends the tank spinning; first to three hits wins. After thirty seconds the leader wins, or if it's level, the next hit does.",
	About:    "Combat was one of the launch titles for the Atari Video Computer System, later the Atari 2600, in 1977, and came packed in with the console for years. Its two-player tank, biplane and jet battles grew out of Tank, an arcade game from Atari's Kee Games label, and some of its tank variants had shells that bounce off the walls.",
	Limit:    Limit,
	New:      func(seed uint64, _ game.Options) game.Game { return New(seed) },
	CPU: func(g game.Game, player, skill int, seed uint64) game.CPU {
		return &CPU{player: player, skill: skills[skill], rng: rand.New(rand.NewPCG(seed, 2))}
	},
}

type Rect struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// mirror is r turned half way around the arena's center.
func (r Rect) mirror() Rect { return Rect{W - r.X - r.W, H - r.Y - r.H, r.W, r.H} }

// Blocks is the cover inside the arena.  Every block has its twin turned
// half way around the center, so neither side's ground is better.
var Blocks = func() []Rect {
	half := []Rect{
		{180, 110, 24, 110}, // posts flanking each start
		{180, 360, 24, 110},
		{330, 120, 100, 24}, // bars toward the middle
		{330, 436, 100, 24},
	}
	bs := []Rect{{468, 220, 24, 140}} // the center block is its own twin
	for _, r := range half {
		bs = append(bs, r, r.mirror())
	}
	return bs
}()

// walls is everything solid: the border and the blocks.
var walls = append([]Rect{
	{0, 0, W, Wall}, {0, H - Wall, W, Wall},
	{0, 0, Wall, H}, {W - Wall, 0, Wall, H},
}, Blocks...)

// touches says whether a circle at (x, y) of radius r overlaps any wall.
func touches(x, y, r float64) bool {
	for _, w := range walls {
		dx := x - max(w.X, min(w.X+w.W, x))
		dy := y - max(w.Y, min(w.Y+w.H, y))
		if dx*dx+dy*dy < r*r {
			return true
		}
	}
	return false
}

// Angle is the direction of heading h in radians, clockwise on screen from
// facing right.
func Angle(h int) float64 { return float64(h) * 2 * math.Pi / Headings }

type Tank struct {
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Heading int     `json:"h"`
	// Spin counts down while the tank spins out after a hit.  Until it's
	// zero the tank can't be steered or hit again.
	Spin     int `json:"spin"`
	turnWait int
	pushX    float64
	pushY    float64
}

type Shell struct {
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	VX      float64 `json:"-"`
	VY      float64 `json:"-"`
	Life    int     `json:"-"`
	Bounces int     `json:"-"`
}

// newShell is a shell leaving the center of a tank at (x, y) on heading h.
func newShell(x, y float64, h int) Shell {
	a := Angle(h)
	return Shell{X: x, Y: y, VX: ShellSpeed * math.Cos(a), VY: ShellSpeed * math.Sin(a), Life: ShellLife}
}

// step moves s one substep, bouncing off whatever it meets, and says
// whether it's still flying: it isn't once it has hit a wall more than
// bounces times.  Each axis moves separately, so a shell that strikes a
// face reverses only across that face, and one that strikes a corner
// reverses both ways.
func (s *Shell) step(bounces int) bool {
	s.X += s.VX / substeps
	if touches(s.X, s.Y, ShellR) {
		s.X -= s.VX / substeps
		s.VX = -s.VX
		s.Bounces++
	}
	s.Y += s.VY / substeps
	if touches(s.X, s.Y, ShellR) {
		s.Y -= s.VY / substeps
		s.VY = -s.VY
		s.Bounces++
	}
	return s.Bounces <= bounces
}

type Game struct {
	Tick   int
	Tanks  [2]Tank
	Shells [2]*Shell // each player's shell in flight, if any
	Score  [2]int
	result game.Result
	events []game.Event // what happened in the last Step
	rng    *rand.Rand
	// struck marks the tanks hit this tick, whose own shells are lost once
	// every shell has flown.
	struck [2]bool
}

// Start is where player p's tank begins: at its own end, facing the other.
func Start(p int) Tank {
	if p == 0 {
		return Tank{X: 70, Y: H / 2, Heading: 0}
	}
	return Tank{X: W - 70, Y: H / 2, Heading: Headings / 2}
}

// New starts a round.  Nothing in Tank Duel is left to chance, so the seed
// goes unused.
func New(seed uint64) *Game {
	return &Game{Tanks: [2]Tank{Start(0), Start(1)}, rng: rand.New(rand.NewPCG(seed, 1))}
}

func (g *Game) Step(in [2]game.Input) {
	g.events = g.events[:0]
	if g.result.Done {
		return
	}
	g.Tick++

	var to [2][2]float64
	for p := range g.Tanks {
		to[p] = g.steer(p, in[p])
	}
	g.move(to)

	for p, s := range g.Shells {
		if s == nil {
			continue
		}
		g.fly(p, substeps)
		if s := g.Shells[p]; s != nil {
			if s.Life--; s.Life <= 0 {
				g.Shells[p] = nil
			}
		}
	}

	for p, t := range g.Tanks {
		if t.Spin == 0 && g.Shells[p] == nil && in[p].Tapped(game.A) {
			s := newShell(t.X, t.Y, t.Heading)
			g.Shells[p] = &s
			g.event(game.Fire, p, t.X, t.Y)
			g.fly(p, muzzleSteps)
		}
	}

	// A tank that's hit loses its own shell, so a trade of shots goes to
	// whoever fired first.  Hits in the same tick both count.
	for p, hit := range g.struck {
		if hit {
			g.Shells[p] = nil
		}
	}
	g.struck = [2]bool{}

	lead := lead(g.Score)
	switch {
	case lead >= 0 && (g.Score[lead] >= PointsToWin || g.Tick >= LeadWins):
		g.result = game.Win(lead)
	case g.Tick >= Limit:
		g.result = game.Tie
	}

	// The hit that won the round destroyed its target, rather than only
	// sending it spinning.
	if g.result.Done && g.result.Winner >= 0 {
		for i, ev := range g.events {
			if ev.Kind == game.Hit && ev.Player != g.result.Winner {
				g.events[i].Kind = game.Destroyed
			}
		}
	}
}

// steer turns player p's tank as asked, or spins it if it's been hit, and
// returns where it means to go this tick.
func (g *Game) steer(p int, in game.Input) [2]float64 {
	t := &g.Tanks[p]
	if t.Spin > 0 {
		if t.Spin--; t.Spin%SpinEvery == 0 {
			t.Heading = (t.Heading + 1) % Headings
		}
		x, y := t.X+t.pushX, t.Y+t.pushY
		t.pushX *= NudgeDecay
		t.pushY *= NudgeDecay
		return [2]float64{x, y}
	}

	if t.turnWait > 0 {
		t.turnWait--
	}
	turn := 0
	if in.Holding(game.Left) || in.Tapped(game.Left) {
		turn--
	}
	if in.Holding(game.Right) || in.Tapped(game.Right) {
		turn++
	}
	if turn != 0 && t.turnWait == 0 {
		t.Heading = (t.Heading + turn + Headings) % Headings
		t.turnWait = TurnDelay
	}

	speed := 0.0
	switch {
	case in.Holding(game.Up):
		speed = DriveSpeed
	case in.Holding(game.Down):
		speed = -BackSpeed
	}
	a := Angle(t.Heading)
	return [2]float64{t.X + speed*math.Cos(a), t.Y + speed*math.Sin(a)}
}

// move takes both tanks toward where they mean to go, stopping short of
// walls and of each other.  Each axis is tried separately, so a tank
// meeting a wall at a slant slides along it.  The tanks are moved as if at
// once: a tank that would close on where the other stood stays put, and if
// they'd still overlap, neither moves.
func (g *Game) move(to [2][2]float64) {
	var from, next [2][2]float64
	for p := range g.Tanks {
		t := g.Tanks[p]
		from[p] = [2]float64{t.X, t.Y}
		x, y := t.X, t.Y
		if !touches(to[p][0], y, TankR) {
			x = to[p][0]
		}
		if !touches(x, to[p][1], TankR) {
			y = to[p][1]
		}
		next[p] = [2]float64{x, y}
	}
	near := func(a, b [2]float64) float64 { return math.Hypot(a[0]-b[0], a[1]-b[1]) }
	var blocked [2]bool
	for p := range next {
		d := near(next[p], from[1-p])
		blocked[p] = d < 2*TankR && d < near(from[p], from[1-p])
	}
	for p := range next {
		if blocked[p] {
			next[p] = from[p]
		}
	}
	if near(next[0], next[1]) < 2*TankR && near(next[0], next[1]) < near(from[0], from[1]) {
		next = from
	}
	for p := range g.Tanks {
		g.Tanks[p].X, g.Tanks[p].Y = next[p][0], next[p][1]
	}
}

// fly moves player p's shell n substeps, ending it if it hits the other
// tank or spends its last bounce.  A shell passes over its own tank and
// over a tank spinning out.
func (g *Game) fly(p, n int) {
	s := g.Shells[p]
	for range n {
		bounces := s.Bounces
		if !s.step(MaxBounces) {
			g.Shells[p] = nil
			return
		}
		if s.Bounces > bounces {
			g.event(game.Bounce, p, s.X, s.Y)
		}
		t := &g.Tanks[1-p]
		if t.Spin == 0 && math.Hypot(s.X-t.X, s.Y-t.Y) < TankR+ShellR {
			g.hit(p, s)
			return
		}
	}
}

// hit scores a point for player p, whose shell s has struck the other
// tank, which spins out for a while, is shoved along the shell's path, and
// loses its own shell in flight at the end of the tick.
func (g *Game) hit(p int, s *Shell) {
	g.Score[p]++
	g.Shells[p] = nil
	g.struck[1-p] = true
	t := &g.Tanks[1-p]
	t.Spin = SpinTicks + SpinEvery*g.rng.IntN(SpinExtra+1)
	t.pushX, t.pushY = s.VX/ShellSpeed*Nudge, s.VY/ShellSpeed*Nudge
	g.event(game.Hit, 1-p, t.X, t.Y)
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

// setup is what the renderer draws by, all round: the arena and its cover,
// and the sizes of things in it.
type setup struct {
	W        float64 `json:"w"`
	H        float64 `json:"h"`
	Wall     float64 `json:"wall"`
	Blocks   []Rect  `json:"blocks"`
	Headings int     `json:"headings"`
	ShellR   float64 `json:"shellR"`
}

func (g *Game) Setup() any {
	return setup{W: W, H: H, Wall: Wall, Blocks: Blocks, Headings: Headings, ShellR: ShellR}
}

type view struct {
	Tanks  [2]Tank   `json:"tanks"`
	Shells [2]*Shell `json:"shells"`
	Score  [2]int    `json:"score"`
	// SuddenDeath is set once a lead would win: the next hit decides.
	SuddenDeath bool `json:"suddenDeath"`
}

func (g *Game) View() any {
	return view{
		Tanks: g.Tanks, Shells: g.Shells, Score: g.Score,
		SuddenDeath: g.Tick >= LeadWins,
	}
}
