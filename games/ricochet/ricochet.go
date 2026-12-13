// Package ricochet is Ricochet, a brick-breaking duel after Arkanoid
// (Taito, 1986), and Breakout (Atari, 1976) before it.
//
// Each player has their own half of the screen and the same wall of
// bricks, a paddle at the bottom and a ball resting on it, to be launched.
// Where the ball meets the paddle sets the angle it leaves at, and it
// speeds up as the round goes on.  Some bricks take two hits, and amber
// ones can't be broken at all and needn't be.  A broken brick sometimes
// lets fall a capsule, the same ones on both sides: catch it for a wider
// paddle, a ball split in three, or a laser.  Every few bricks a player
// breaks puts a junk brick into the other wall, to be cleared too.
//
// A lost ball costs only time: a new one comes back to the paddle.  The
// first to clear their wall wins; at the limit, fewer bricks left wins,
// then whoever got down to that many first.
package ricochet

import (
	"math"
	"math/rand/v2"
	"strings"

	"cybermat/game"
)

// Each half is measured in the client's play-area units, from its own top
// left; player 1's half is drawn Half to the right of player 0's.
const (
	W, H = 960.0, 580.0
	Half = W / 2

	FieldL, FieldR = 32.0, Half - 32.0 // the side walls' inner faces
	FieldTop       = 40.0              // the top wall's

	Cols, Rows = 13, 9
	BrickW     = (FieldR - FieldL) / Cols
	BrickH     = 18.0
	BrickTop   = 76.0 // the top of the wall's first row

	PadY     = 520.0 // the paddle's top
	PadH     = 8.0
	PadW     = 64.0
	WideW    = 100.0
	BallR    = 5.0
	LostLine = 566.0 // a ball whose top passes this is lost

	// The paddle moves PadMin a tick when a direction is first held,
	// rising to PadMax over PadRamp ticks while it's held.
	PadMin  = 2.0
	PadMax  = 9.5
	PadRamp = 18

	// The ball moves BallStart a tick at first, rising to BallMax over
	// SpeedRamp ticks.
	BallStart = 6.0
	BallMax   = 9.0
	SpeedRamp = 40 * game.TickHz

	// The ball leaves the paddle up to MaxAngle from straight up at its
	// very edge, and never closer to straight up than MinAngle.
	MaxAngle    = 62 * math.Pi / 180
	MinAngle    = 7 * math.Pi / 180
	LaunchAngle = 22 * math.Pi / 180

	// A lost ball comes back to the paddle after LostDelay ticks.  A ball
	// left resting there launches itself after AutoLaunch ticks.
	LostDelay  = 50
	AutoLaunch = 3 * game.TickHz

	// Capsules fall at CapFall a tick, CapW by CapH.  A wide paddle
	// lasts WideTicks, and a laser LaserTicks, firing no oftener than
	// every LaserGap ticks, its shots rising at ShotSpeed.
	CapFall    = 2.2
	CapW, CapH = 26.0, 12.0
	WideTicks  = 14 * game.TickHz
	LaserTicks = 9 * game.TickHz
	LaserGap   = 14
	ShotSpeed  = 11.0
	SplitAngle = 24 * math.Pi / 180
	MaxBalls   = 6

	// Every JunkEvery bricks of their own wall a player breaks puts a
	// junk brick in the other's.
	JunkEvery = 8

	SoloLives = 3
	Limit     = 45 * game.TickHz
)

// What a cell of a wall holds.
const (
	Empty   = iota
	One     // takes one hit
	Two     // takes two
	Cracked // a Two hit once
	Solid   // can't be broken, and doesn't count
	Junk    // sent by the opponent; one hit
)

// cellChars writes each kind of cell, by kind, in layouts and views.
const cellChars = ".oOx#j"

// Capsule kinds.
const (
	Wide = iota
	Multi
	Laser
	Kinds
)

var Info = game.Info{
	Key:      "ricochet",
	Name:     "Ricochet",
	Goal:     "Clear!",
	Controls: "←/→ move · Z launch, and fire the laser",
	Original: "Arkanoid (Taito, 1986)",
	HowTo:    "Launch the ball from your paddle and break your wall of bricks; where the ball meets the paddle sets its angle. Some bricks take two hits, and amber ones can't be broken and needn't be. Catch falling capsules for a wider paddle, three balls, or a laser. Every few bricks you break adds a junk brick to your rival's wall. First to clear the wall wins. Alone, clear it with three balls.",
	About:    "Arkanoid was Taito's 1986 arcade take on Atari's Breakout of 1976. You steer the Vaus, a spacecraft serving as a paddle, to knock out walls of bricks, catching the capsules that fall from them for powers such as a wider paddle, a laser, or a ball split in three. It revived the brick-breaking game and set the pattern most later ones followed.",
	Limit:    Limit,
	Solo:     true,
	Halves:   true,
	New: func(seed uint64, opt game.Options) game.Game {
		g := New(seed)
		g.untimed = opt.Untimed
		if opt.Solo {
			g.solo, g.P[0].Lives = true, SoloLives
		}
		return g
	},
	CPU: func(g game.Game, player, skill int, seed uint64) game.CPU {
		return &CPU{player: player, skill: skills[skill], rng: rand.New(rand.NewPCG(seed, 2))}
	},
}

// Wall is a player's bricks, indexed [row][column], row 0 at the top.
type Wall [Rows][Cols]uint8

// breakable says whether a cell counts toward clearing the wall.
func breakable(c uint8) bool { return c != Empty && c != Solid }

// left is how many bricks are still to break.
func (w *Wall) left() int {
	n := 0
	for _, row := range w {
		for _, c := range row {
			if breakable(c) {
				n++
			}
		}
	}
	return n
}

// cellAt is the cell (column, row) holding the point x, y, and whether
// there is one.
func cellAt(x, y float64) (int, int, bool) {
	cx := int(math.Floor((x - FieldL) / BrickW))
	cy := int(math.Floor((y - BrickTop) / BrickH))
	return cx, cy, cx >= 0 && cx < Cols && cy >= 0 && cy < Rows
}

// brickCenter is the middle of cell (cx, cy).
func brickCenter(cx, cy int) (float64, float64) {
	return FieldL + (float64(cx)+0.5)*BrickW, BrickTop + (float64(cy)+0.5)*BrickH
}

type Ball struct {
	X, Y   float64
	VX, VY float64
}

type Capsule struct {
	X, Y float64
	Kind int
}

type Shot struct{ X, Y float64 }

type Player struct {
	Wall  Wall
	PadX  float64 // the paddle's centre
	Held  int     // ticks the current direction has been held
	dir   int     // the direction held last tick, -1, 0 or 1
	Last  int     // the way the paddle last moved, for a launch: -1 or 1
	Balls []Ball
	// Resting is set while the ball sits on the paddle waiting to be
	// launched, for Rest ticks so far.  Wait counts down to a lost ball's
	// return, while there are no Balls.
	Resting bool
	Rest    int
	Wait    int

	Capsules []Capsule
	Shots    []Shot
	WideFor  int // ticks of wide paddle left
	LaserFor int // ticks of laser left
	cool     int // ticks before the laser fires again

	Left    int // bricks left to break
	Reached int // the tick Left last went down
	Broken  int // bricks of the player's own wall broken, for drops and junk
	Sent    int // junk bricks sent
	Lost    int // balls lost
	Lives   int // in a solo round, balls left, counting the one in play
}

// Width is how wide the paddle is now.
func (pl *Player) Width() float64 {
	if pl.WideFor > 0 {
		return WideW
	}
	return PadW
}

type Game struct {
	Tick int
	P    [2]Player
	// drops says, for each brick broken counting from the first, what
	// capsule it lets fall, or -1 for none.  Both players are dealt it.
	drops []int8
	// Each wall has its own stream for where junk lands, seeded alike.
	junk    [2]*rand.Rand
	layout  int
	result  game.Result
	events  []game.Event
	sending [2]int // junk sent this tick, delivered after both have moved
	// solo is set when only player 0 plays: they clear the wall with
	// SoloLives balls, before the limit, with no junk coming in.
	solo    bool
	untimed bool // set for a solo round with no clock (Options.Untimed)
}

// Drops is how many breaks the capsule sequence covers; past it, nothing
// drops.
const Drops = 160

// dropChance is the chance, in percent, that a broken brick lets fall a
// capsule.
const dropChance = 30

func New(seed uint64) *Game {
	g := &Game{}
	rng := rand.New(rand.NewPCG(seed, 1))
	g.layout = rng.IntN(len(layouts))
	wall := parseWall(layouts[g.layout])
	g.drops = make([]int8, Drops)
	for i := range g.drops {
		g.drops[i] = -1
		// The first few breaks drop nothing, so the round opens on the
		// wall itself.
		if i >= 3 && rng.IntN(100) < dropChance {
			g.drops[i] = int8(rng.IntN(Kinds))
		}
	}
	for p := range g.P {
		g.junk[p] = rand.New(rand.NewPCG(seed, 3))
		pl := &g.P[p]
		pl.Wall = wall
		pl.Left = wall.left()
		pl.PadX = Half / 2
		pl.Last = 1
		pl.Resting = true
	}
	return g
}

// parseWall reads a layout, a row a string, written with cellChars.
func parseWall(rows []string) Wall {
	var w Wall
	for y, row := range rows {
		for x := range Cols {
			w[y][x] = uint8(strings.IndexByte(cellChars, row[x]))
		}
	}
	return w
}

// speed is how fast balls move at the current tick.
func (g *Game) speed() float64 {
	return BallStart + (BallMax-BallStart)*min(1, float64(g.Tick)/SpeedRamp)
}

func (g *Game) Step(in [2]game.Input) {
	g.events = g.events[:0]
	if g.result.Done {
		return
	}
	g.Tick++
	g.sending = [2]int{}
	for p := range g.P {
		if g.solo && p == 1 {
			continue
		}
		g.move(p, in[p])
		g.advance(p, in[p])
	}
	// Junk is delivered only after both players have moved, so neither
	// sees the other's break first.
	for p, n := range g.sending {
		if g.solo {
			break
		}
		for range n {
			g.deliver(1 - p)
		}
	}
	g.decide()
}

// move slides player p's paddle by the direction held, faster the longer
// it's held.
func (g *Game) move(p int, in game.Input) {
	pl := &g.P[p]
	dir := 0
	if in.Holding(game.Left) {
		dir--
	}
	if in.Holding(game.Right) {
		dir++
	}
	if dir == 0 || dir != pl.dir {
		pl.Held = 0
	}
	pl.dir = dir
	if dir == 0 {
		return
	}
	v := PadMin + (PadMax-PadMin)*min(1, float64(pl.Held)/PadRamp)
	pl.Held++
	pl.Last = dir
	pl.PadX += float64(dir) * v
	pl.clampPad()
}

func (pl *Player) clampPad() {
	w := pl.Width() / 2
	pl.PadX = max(FieldL+w, min(FieldR-w, pl.PadX))
}

// advance plays a tick of player p's half: a ball launched or brought
// back, the laser, the balls, shots and capsules.
func (g *Game) advance(p int, in game.Input) {
	pl := &g.P[p]
	if pl.WideFor > 0 {
		if pl.WideFor--; pl.WideFor == 0 {
			pl.clampPad()
		}
	}
	if pl.LaserFor > 0 {
		pl.LaserFor--
	}
	if pl.cool > 0 {
		pl.cool--
	}

	switch {
	case pl.Wait > 0:
		if pl.Wait--; pl.Wait == 0 {
			pl.Resting, pl.Rest = true, 0
		}
	case pl.Resting:
		pl.Rest++
		if in.Tapped(game.A) || pl.Rest >= AutoLaunch {
			g.launch(p)
		}
	case in.Tapped(game.A) && pl.LaserFor > 0 && pl.cool == 0:
		w := pl.Width()/2 - 4
		pl.Shots = append(pl.Shots, Shot{pl.PadX - w, PadY}, Shot{pl.PadX + w, PadY})
		pl.cool = LaserGap
		g.event(game.Fire, p, pl.PadX, PadY)
	}

	g.shoot(p)
	g.roll(p)
	g.fall(p)
}

// launch sends player p's resting ball up, leaning the way the paddle
// last moved.
func (g *Game) launch(p int) {
	pl := &g.P[p]
	pl.Resting = false
	s := g.speed()
	pl.Balls = append(pl.Balls[:0], Ball{
		X: pl.PadX, Y: PadY - BallR,
		VX: float64(pl.Last) * s * math.Sin(LaunchAngle), VY: -s * math.Cos(LaunchAngle),
	})
	g.event(game.Fire, p, pl.PadX, PadY)
}

// shoot moves player p's laser shots up; each breaks or stops at the
// first brick it meets.
func (g *Game) shoot(p int) {
	pl := &g.P[p]
	shots := pl.Shots[:0]
	for _, s := range pl.Shots {
		s.Y -= ShotSpeed
		if s.Y < FieldTop {
			continue
		}
		if cx, cy, ok := cellAt(s.X, s.Y); ok && pl.Wall[cy][cx] != Empty {
			g.hit(p, cx, cy)
			continue
		}
		shots = append(shots, s)
	}
	pl.Shots = shots
}

// roll moves player p's balls a tick, in steps short enough that none
// passes through a brick.  A ball bounces off the walls, off bricks,
// hitting them, and off the paddle; one that falls past it is lost.
func (g *Game) roll(p int) {
	pl := &g.P[p]
	s := g.speed()
	balls := pl.Balls[:0]
	for _, b := range pl.Balls {
		// Keep the ball at the round's speed, whichever way it's going.
		k := s / math.Hypot(b.VX, b.VY)
		b.VX, b.VY = b.VX*k, b.VY*k
		n := int(math.Ceil(s / 3))
		for range n {
			g.stepBall(p, &b, 1/float64(n))
		}
		if b.Y-BallR > LostLine {
			continue
		}
		balls = append(balls, b)
	}
	pl.Balls = balls
	if len(pl.Balls) == 0 && !pl.Resting && pl.Wait == 0 {
		g.lose(p)
	}
}

// stepBall moves b frac of a tick, across and then down, bouncing off
// whatever it meets on each.
func (g *Game) stepBall(p int, b *Ball, frac float64) {
	pl := &g.P[p]
	x0 := b.X
	b.X += b.VX * frac
	switch {
	case b.X-BallR < FieldL:
		b.X, b.VX = 2*(FieldL+BallR)-b.X, math.Abs(b.VX)
		g.event(game.Bounce, p, FieldL, b.Y)
	case b.X+BallR > FieldR:
		b.X, b.VX = 2*(FieldR-BallR)-b.X, -math.Abs(b.VX)
		g.event(game.Bounce, p, FieldR, b.Y)
	}
	if g.strike(p, b) {
		b.X, b.VX = x0, -b.VX
	}

	y0 := b.Y
	b.Y += b.VY * frac
	if b.Y-BallR < FieldTop {
		b.Y, b.VY = 2*(FieldTop+BallR)-b.Y, math.Abs(b.VY)
		g.event(game.Bounce, p, b.X, FieldTop)
	}
	if g.strike(p, b) {
		b.Y, b.VY = y0, -b.VY
	}

	w := pl.Width()/2 + BallR
	if b.VY > 0 && y0+BallR <= PadY && b.Y+BallR > PadY && math.Abs(b.X-pl.PadX) <= w {
		b.Y = PadY - BallR
		b.VX, b.VY = paddleBounce((b.X-pl.PadX)/w, math.Hypot(b.VX, b.VY))
		g.event(game.Bounce, p, b.X, PadY)
	}
}

// paddleBounce is the velocity a ball at speed s leaves the paddle with,
// having met it off of the way from its centre to its edge, -1 to 1.
func paddleBounce(off, s float64) (vx, vy float64) {
	off = max(-1, min(1, off))
	a := off * MaxAngle
	if math.Abs(a) < MinAngle {
		a = math.Copysign(MinAngle, off)
	}
	return s * math.Sin(a), -s * math.Cos(a)
}

// strike hits every brick of player p's that b overlaps, and reports
// whether there were any.
func (g *Game) strike(p int, b *Ball) bool {
	pl := &g.P[p]
	x0, y0, _ := cellAt(b.X-BallR, b.Y-BallR)
	x1, y1, _ := cellAt(b.X+BallR, b.Y+BallR)
	struck := false
	for cy := max(0, y0); cy <= min(Rows-1, y1); cy++ {
		for cx := max(0, x0); cx <= min(Cols-1, x1); cx++ {
			if pl.Wall[cy][cx] != Empty {
				g.hit(p, cx, cy)
				struck = true
			}
		}
	}
	return struck
}

// pitches are the notes a brick breaking sounds, by row, high at the top.
var pitches = [Rows]float64{1047, 880, 784, 659, 587, 523, 440, 392, 330}

// hit strikes player p's brick at (cx, cy): a solid one only rings, a
// fresh two-hit brick cracks, and anything else breaks.
func (g *Game) hit(p, cx, cy int) {
	pl := &g.P[p]
	c := &pl.Wall[cy][cx]
	x, y := brickCenter(cx, cy)
	switch *c {
	case Solid, Two:
		if *c == Two {
			*c = Cracked
		}
		g.event(game.Bounce, p, x, y)
		return
	}
	own := *c != Junk
	*c = Empty
	pl.Left--
	pl.Reached = g.Tick
	g.events = append(g.events, game.Event{Kind: game.Note, Player: p, X: x + float64(p)*Half, Y: y,
		Pitch: pitches[cy], Ticks: 6})
	if !own {
		return
	}
	if pl.Broken < len(g.drops) && g.drops[pl.Broken] >= 0 {
		pl.Capsules = append(pl.Capsules, Capsule{X: x, Y: y, Kind: int(g.drops[pl.Broken])})
	}
	pl.Broken++
	if pl.Broken%JunkEvery == 0 {
		g.sending[p]++
	}
}

// fall drops player p's capsules a tick, and gives them any the paddle
// catches.
func (g *Game) fall(p int) {
	pl := &g.P[p]
	caps := pl.Capsules[:0]
	for _, c := range pl.Capsules {
		c.Y += CapFall
		if c.Y+CapH/2 >= PadY && c.Y-CapH/2 <= PadY+PadH && math.Abs(c.X-pl.PadX) <= (pl.Width()+CapW)/2 {
			g.power(p, c.Kind)
			g.event(game.Score, p, c.X, PadY)
			continue
		}
		if c.Y-CapH/2 < LostLine {
			caps = append(caps, c)
		}
	}
	pl.Capsules = caps
}

// power gives player p a capsule's effect.  A split ball is the first in
// play, or the one resting, launched.
func (g *Game) power(p, kind int) {
	pl := &g.P[p]
	switch kind {
	case Wide:
		pl.WideFor = WideTicks
	case Laser:
		pl.LaserFor = LaserTicks
	case Multi:
		if pl.Resting {
			g.launch(p)
		}
		if len(pl.Balls) == 0 {
			return
		}
		b := pl.Balls[0]
		for _, a := range [2]float64{-SplitAngle, SplitAngle} {
			if len(pl.Balls) >= MaxBalls {
				break
			}
			sin, cos := math.Sincos(a)
			nb := Ball{X: b.X, Y: b.Y, VX: b.VX*cos - b.VY*sin, VY: b.VX*sin + b.VY*cos}
			// A ball split low and going down gets sent up instead, or
			// it could hardly be saved.
			if nb.VY > 0 && b.Y > PadY-80 {
				nb.VY = -nb.VY
			}
			pl.Balls = append(pl.Balls, nb)
		}
	}
}

// lose ends player p's last ball: its effects go, and in a duel a new
// ball comes back after a delay; alone, it costs a life.
func (g *Game) lose(p int) {
	pl := &g.P[p]
	pl.Lost++
	pl.WideFor, pl.LaserFor = 0, 0
	pl.Shots = pl.Shots[:0]
	pl.clampPad()
	g.event(game.Destroyed, p, pl.PadX, PadY)
	if g.solo {
		if pl.Lives--; pl.Lives <= 0 {
			return
		}
	}
	pl.Wait = LostDelay
}

// deliver puts a junk brick in an empty cell of player p's wall clear of
// their balls, chosen by their junk stream.
func (g *Game) deliver(p int) {
	pl := &g.P[p]
	var free [][2]int
	for cy := range Rows {
		for cx := range Cols {
			if pl.Wall[cy][cx] == Empty && !pl.near(cx, cy) {
				free = append(free, [2]int{cx, cy})
			}
		}
	}
	if len(free) == 0 {
		return
	}
	c := free[g.junk[p].IntN(len(free))]
	pl.Wall[c[1]][c[0]] = Junk
	pl.Left++
	g.P[1-p].Sent++
	x, y := brickCenter(c[0], c[1])
	g.event(game.Hit, p, x, y)
}

// near says whether any of pl's balls is in or beside cell (cx, cy).
func (pl *Player) near(cx, cy int) bool {
	x, y := brickCenter(cx, cy)
	for _, b := range pl.Balls {
		if math.Abs(b.X-x) < BrickW/2+2*BallR && math.Abs(b.Y-y) < BrickH/2+2*BallR {
			return true
		}
	}
	return false
}

func (g *Game) decide() {
	a, b := &g.P[0], &g.P[1]
	if g.solo {
		switch {
		case a.Left == 0:
			g.result = game.Win(0)
			g.event(game.Cleared, 0, Half/2, BrickTop)
		case a.Lives <= 0 || g.timeUp(Limit):
			g.result = game.Beaten
		}
		return
	}
	switch {
	case a.Left == 0 && b.Left == 0:
		g.result = game.Tie
	case a.Left == 0:
		g.result = game.Win(0)
	case b.Left == 0:
		g.result = game.Win(1)
	case g.Tick >= Limit:
		g.result = g.ahead()
	}
	for p := range g.P {
		if g.P[p].Left == 0 {
			g.event(game.Cleared, p, Half/2, BrickTop)
		}
	}
}

// ahead decides a round that reaches the limit: fewer bricks left wins,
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
	W        float64 `json:"w"`
	H        float64 `json:"h"`
	Half     float64 `json:"half"`
	FieldL   float64 `json:"fieldL"`
	FieldR   float64 `json:"fieldR"`
	FieldTop float64 `json:"fieldTop"`
	Cols     int     `json:"cols"`
	Rows     int     `json:"rows"`
	BrickW   float64 `json:"brickW"`
	BrickH   float64 `json:"brickH"`
	BrickTop float64 `json:"brickTop"`
	PadY     float64 `json:"padY"`
	PadH     float64 `json:"padH"`
	BallR    float64 `json:"ballR"`
	CapW     float64 `json:"capW"`
	CapH     float64 `json:"capH"`
	Lives    int     `json:"lives"`
}

func (g *Game) Setup() any {
	return setup{
		W: W, H: H, Half: Half, FieldL: FieldL, FieldR: FieldR, FieldTop: FieldTop,
		Cols: Cols, Rows: Rows, BrickW: BrickW, BrickH: BrickH, BrickTop: BrickTop,
		PadY: PadY, PadH: PadH, BallR: BallR, CapW: CapW, CapH: CapH, Lives: SoloLives,
	}
}

// half is one player's side, in its own coordinates.  Rows are the wall
// top to bottom, written with cellChars; balls are [x, y], capsules [x,
// y, kind] and shots [x, y].
type half struct {
	Rows     []string     `json:"rows"`
	Pad      [2]float64   `json:"pad"` // centre and width
	Balls    [][2]float64 `json:"balls"`
	Resting  bool         `json:"resting,omitempty"`
	Wait     int          `json:"wait,omitempty"`
	Capsules [][3]float64 `json:"capsules"`
	Shots    [][2]float64 `json:"shots"`
	Wide     int          `json:"wide,omitempty"`
	Laser    int          `json:"laser,omitempty"`
	Left     int          `json:"left"`
	Lives    int          `json:"lives,omitempty"`
}

type view struct {
	Halves [2]half `json:"halves"`
	Solo   bool    `json:"solo,omitempty"`
}

// tenth rounds a place on the field to a tenth of a unit, which is all
// the renderer needs and keeps the view small.
func tenth(x float64) float64 { return math.Round(x*10) / 10 }

func (g *Game) View() any {
	v := view{Solo: g.solo}
	for p := range g.P {
		pl := &g.P[p]
		h := half{
			Pad:      [2]float64{tenth(pl.PadX), pl.Width()},
			Balls:    [][2]float64{},
			Resting:  pl.Resting,
			Wait:     pl.Wait,
			Capsules: [][3]float64{},
			Shots:    [][2]float64{},
			Wide:     pl.WideFor,
			Laser:    pl.LaserFor,
			Left:     pl.Left,
			Lives:    pl.Lives,
		}
		for _, row := range pl.Wall {
			var sb strings.Builder
			for _, c := range row {
				sb.WriteByte(cellChars[c])
			}
			h.Rows = append(h.Rows, sb.String())
		}
		if pl.Resting {
			h.Balls = append(h.Balls, [2]float64{tenth(pl.PadX), PadY - BallR})
		}
		for _, b := range pl.Balls {
			h.Balls = append(h.Balls, [2]float64{tenth(b.X), tenth(b.Y)})
		}
		for _, c := range pl.Capsules {
			h.Capsules = append(h.Capsules, [3]float64{tenth(c.X), tenth(c.Y), float64(c.Kind)})
		}
		for _, s := range pl.Shots {
			h.Shots = append(h.Shots, [2]float64{tenth(s.X), tenth(s.Y)})
		}
		v.Halves[p] = h
	}
	return v
}
