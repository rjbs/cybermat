// Package pestcontrol is Pest Control, a platform duel after Mario Bros.
// (Nintendo, 1983).
//
// Two exterminators share an arena of ledges that pests crawl down
// through, out of ducts at the top and into ducts at the bottom, which
// send them round to the top again.  A pest can't be touched while it's
// upright: it downs whoever it meets.  Jumping into a ledge from below
// bumps it, and a bump flips a pest standing on it there; a flipped pest
// is helpless for a few seconds, and touching it then kicks it away for a
// point.  Left alone, it rights itself and comes back faster.  A bump
// under the other player knocks them silly for a moment, and the pulse
// block in the middle, struck from below, bumps every ledge at once.
//
// First to five points wins.  After thirty seconds, if someone leads,
// they win; if not, the next point wins, and a round still level at the
// limit is a tie.
//
// Alone, an exterminator has three lives and the clock to kick three
// pests.  Losing the last life, or running out of time, loses.
package pestcontrol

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

	Gravity   = 0.4
	JumpSpeed = 11.0 // enough to rise about 150, well over the next ledge up
	MaxFall   = 9.0
	RunAccel  = 0.3
	AirAccel  = 0.1
	Friction  = 0.3
	RunMax    = 3.2

	// Players and pests stand at their feet, (X, Y), and are so wide and
	// tall.  Bodies touch once they overlap by more than Slack.
	PlayerW, PlayerH = 22.0, 36.0
	PestW, PestH     = 28.0, 20.0
	Slack            = 4.0

	// A bump moves what's on the ledge within BumpReach of where it was
	// struck, throwing it up at Pop, and the ledge bulges for BulgeTicks.
	BumpReach  = 32.0
	BulgeTicks = 14
	Pop        = 3.5

	FlipTicks  = 300 // how long a flipped pest lies helpless
	MaxLevel   = 2   // how many times a pest can right itself and speed up
	LevelUp    = 0.4 // the speed it gains each time, as a share of its first
	AngryBoost = 1.6 // how much faster an armoured pest goes once bumped
	HopRest    = 22  // ticks a hopper sits between hops
	HopKick    = 5.5 // how hard it hops
	KickSpeed  = 4.5 // how fast a kicked pest leaves, across and up
	KickLift   = 6.0

	FirstSpawn = 30
	SpawnGap   = 75 // ticks between pests coming out of the ducts
	MaxPests   = 6

	Uses       = 3  // strikes of the pulse block a round
	PulseTicks = 30 // how long the arena shakes after one

	RespawnTicks = 75
	ShieldTicks  = 90
	StunTicks    = 60

	PointsToWin = 5
	SoloKicks   = 3 // what a solo round asks for: five was too many
	SoloLives   = 3
	LeadWins    = 30 * game.TickHz // after this, a lead is enough
	Limit       = 45 * game.TickHz
)

var Info = game.Info{
	Key:      "pestcontrol",
	Name:     "Pest Control",
	Goal:     "Kick!",
	Controls: "←/→ run · Z jump · bump pests from below, then kick them",
	Original: "Mario Bros. (Nintendo, 1983)",
	HowTo:    "Pests crawl down through the ledges, and touching one upright downs you. Jump into a ledge from below to flip the pest on it, then touch it while it's helpless to kick it away for a point. Bump under your rival to knock them silly, or strike the pulse block to bump every ledge at once. First to five points wins. Alone, kick three pests before you lose three lives or run out of time.",
	About:    "Mario Bros. was a 1983 Nintendo arcade game by Shigeru Miyamoto and Gunpei Yokoi, and the first to star Mario and his brother Luigi together. As plumbers in the sewers, they flip turtles, crabs and flies onto their backs by bumping the floor beneath them, then kick them away. Two players share the screen, helping or hindering each other, and a POW block shakes every floor at once.",
	Limit:    Limit,
	Solo:     true,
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

// Ledge is a platform: its top runs from X0 to X1 at height Y, and it's
// Thick deep.  Bodies stand on its top and strike its underside, but pass
// through its ends.
type Ledge struct {
	X0    float64 `json:"x0"`
	X1    float64 `json:"x1"`
	Y     float64 `json:"y"`
	Thick float64 `json:"thick"`
}

func (l Ledge) covers(x float64) bool { return x >= l.X0 && x <= l.X1 }

// Ledges is the arena: the floor, then three tiers above it, each
// mirrored across the middle.  Ledges that meet at the arena's sides
// join across the wrap.  Floor is the floor's index, and each tier's
// ledges are listed left to right.
var Ledges = []Ledge{
	{0, W, 540, H - 540},
	{0, 330, 420, 10}, {630, W, 420, 10},
	{0, 140, 300, 10}, {260, 700, 300, 10}, {820, W, 300, 10},
	{0, 400, 180, 10}, {560, W, 180, 10},
}

const Floor = 0

// Block is the pulse block, in the gap of the lowest tier.  Bodies stand
// on it and strike it like a ledge while it lasts; BlockAt is the index
// it goes by when they do.
var (
	Block   = Ledge{456, 504, 404, 32}
	BlockAt = len(Ledges)
)

// Duct is a pipe that pests come out of or go into, a box from (X0, Y0)
// to (X1, Y1) whose open end faces Mouth: 1 for right, -1 for left.
type Duct struct {
	X0    float64 `json:"x0"`
	X1    float64 `json:"x1"`
	Y0    float64 `json:"y0"`
	Y1    float64 `json:"y1"`
	Mouth int     `json:"mouth"`
}

// Ducts are the top ducts that pests come out of, left and right, and
// the bottom ducts that take them in.  A pest walking into a bottom duct
// comes out of the top one on its side.
var (
	TopDucts    = [2]Duct{{0, 60, 140, 180, 1}, {W - 60, W, 140, 180, -1}}
	BottomDucts = [2]Duct{{0, 60, 500, 540, 1}, {W - 60, W, 500, 540, -1}}
)

// Intake is how far into a bottom duct a pest has to walk to be taken in.
const Intake = 30.0

type Kind string

const (
	Crawler Kind = "crawler" // one bump flips it
	Plated  Kind = "plated"  // the first bump only angers it
	Hopper  Kind = "hopper"  // a bump flips it only while it's down
)

var speeds = map[Kind]float64{Crawler: 1.6, Plated: 1.2, Hopper: 2.2}

type Pest struct {
	ID   int     `json:"id"`
	Kind Kind    `json:"kind"`
	X    float64 `json:"x"` // the middle of its feet
	Y    float64 `json:"y"`
	VX   float64 `json:"vx"`
	VY   float64 `json:"vy"`
	Face int     `json:"face"` // 1 heading right, -1 left
	// On is the ledge it stands on, or -1 while it's in the air.
	On int `json:"on"`
	// Flip counts down while it lies on its back.
	Flip  int  `json:"flip"`
	Angry bool `json:"angry"`
	// Level is how many times it's righted itself.
	Level int `json:"level"`
	// Rest counts down a hopper's wait before its next hop.
	Rest   int  `json:"rest"`
	Kicked bool `json:"kicked"` // on its way off the screen, out of play
}

// Speed is how fast p walks, or hops across, when it's upright.
func (p Pest) Speed() float64 {
	s := speeds[p.Kind] * (1 + LevelUp*float64(p.Level))
	if p.Angry {
		s *= AngryBoost
	}
	return s
}

// Enter is a pest of the given kind coming out of the top duct on side
// (0 for left, 1 for right), heading inward.
func Enter(side int, kind Kind) Pest {
	d := TopDucts[side]
	p := Pest{Kind: kind, Y: d.Y1, Face: d.Mouth, X: d.X0 + 24}
	if side == 1 {
		p.X = d.X1 - 24
	}
	p.On = below(p.X, p.Y-1)
	if kind == Hopper {
		p.Rest = HopRest
	}
	return p
}

type Player struct {
	X  float64 `json:"x"` // the middle of its feet
	Y  float64 `json:"y"`
	VX float64 `json:"vx"`
	VY float64 `json:"vy"`
	// Face is 1 facing right and -1 facing left: the way it last steered.
	Face int `json:"face"`
	// On is the ledge it stands on, BlockAt on the pulse block, or -1 in
	// the air.
	On int `json:"on"`
	// Down counts down while it's out of the arena, after a pest got it;
	// it comes back at its start when it reaches zero.  Shield then
	// counts down while pests can't touch it.  Stun counts down while it
	// has no control, after a bump from below.
	Down   int `json:"down"`
	Shield int `json:"shield"`
	Stun   int `json:"stun"`
}

// Spawn is where player p starts, and comes back after being downed:
// on the floor, toward its own side, facing the middle.
func Spawn(p int) Player {
	if p == 0 {
		return Player{X: 180, Y: Ledges[Floor].Y, Face: 1, On: Floor}
	}
	return Player{X: W - 180, Y: Ledges[Floor].Y, Face: -1, On: Floor}
}

// Bulge is a ledge rising where it was bumped from below, at X; T counts
// down through it.  Ledge may be BlockAt.
type Bulge struct {
	Ledge int     `json:"ledge"`
	X     float64 `json:"x"`
	T     int     `json:"t"`
}

type Game struct {
	rng     *rand.Rand
	Tick    int
	Players [2]Player
	Pests   []Pest
	Bulges  []Bulge
	Score   [2]int
	Uses    int // strikes left in the pulse block
	Pulse   int // counts down after the pulse block is struck
	// Next counts down to the next pest's coming out; Spawned is how many
	// have, and kind is the kind of the pair coming out now.
	Next    int
	Spawned int
	kind    Kind
	result  game.Result
	events  []game.Event // what happened in the last Step
	// solo is set when only player 0 plays: it has Lives, and wins by
	// kicking SoloKicks pests before they run out or the clock does.
	solo    bool
	untimed bool // set for a solo round with no clock (Options.Untimed)
	Lives   int
}

func New(seed uint64) *Game {
	return &Game{
		rng:     rand.New(rand.NewPCG(seed, 1)),
		Players: [2]Player{Spawn(0), Spawn(1)},
		Uses:    Uses,
		Next:    FirstSpawn,
	}
}

// surface is ledge i, or the pulse block, or nothing (and false) if i
// names the block and it's spent.
func (g *Game) surface(i int) (Ledge, bool) {
	if i == BlockAt {
		return Block, g.Uses > 0
	}
	return Ledges[i], true
}

func (g *Game) surfaces() int {
	if g.Uses > 0 {
		return BlockAt + 1
	}
	return BlockAt
}

func (g *Game) Step(in [2]game.Input) {
	g.events = g.events[:0]
	if g.result.Done {
		return
	}
	g.Tick++

	live := g.Bulges[:0]
	for _, b := range g.Bulges {
		if b.T--; b.T > 0 {
			live = append(live, b)
		}
	}
	g.Bulges = live
	if g.Pulse > 0 {
		g.Pulse--
	}

	var bumps []bump
	for p := range g.playing() {
		if b, ok := g.run(p, in[p]); ok {
			bumps = append(bumps, b)
		}
	}
	for _, b := range bumps {
		g.bump(b)
	}

	g.spawn()
	kept := g.Pests[:0]
	for i := range g.Pests {
		if g.crawl(&g.Pests[i]) {
			kept = append(kept, g.Pests[i])
		}
	}
	g.Pests = kept
	g.touch()

	if g.solo {
		switch {
		case g.Score[0] >= SoloKicks:
			g.result = game.Win(0)
		case g.Lives == 0 || g.timeUp(Limit):
			g.result = game.Beaten
		}
		return
	}
	lead := lead(g.Score)
	switch {
	case lead >= 0 && (g.Score[lead] >= PointsToWin || g.Tick >= LeadWins):
		g.result = game.Win(lead)
	case g.Tick >= Limit:
		g.result = game.Tie
	}
}

// playing is how many seats are in play: both, or only player 0's when
// it's alone.
func (g *Game) playing() int {
	if g.solo {
		return 1
	}
	return len(g.Players)
}

// bump is a ledge struck from below by player p, at x.
type bump struct {
	p     int
	ledge int
	x     float64
}

// run moves player p one tick as its controls ask, or counts it down to
// its return if it's been downed, and reports any ledge it struck its
// head on.
func (g *Game) run(p int, in game.Input) (bump, bool) {
	r := &g.Players[p]
	if r.Down > 0 {
		if r.Down--; r.Down == 0 {
			*r = Spawn(p)
			r.Shield = ShieldTicks
		}
		return bump{}, false
	}
	if r.Shield > 0 {
		r.Shield--
	}

	steer := 0.0
	if r.Stun > 0 {
		r.Stun--
	} else {
		if in.Holding(game.Left) {
			steer--
		}
		if in.Holding(game.Right) {
			steer++
		}
	}
	grounded := r.On >= 0
	switch {
	case steer != 0 && grounded:
		r.VX += steer * RunAccel
	case steer != 0:
		r.VX += steer * AirAccel
	case grounded && math.Abs(r.VX) <= Friction:
		r.VX = 0
	case grounded:
		r.VX -= math.Copysign(Friction, r.VX)
	}
	r.VX = max(-RunMax, min(RunMax, r.VX))
	if steer != 0 {
		r.Face = int(steer)
	}
	if grounded && r.Stun == 0 && in.Tapped(game.A) {
		r.VY, r.On = -JumpSpeed, -1
	}
	if r.On < 0 {
		r.VY = min(MaxFall, r.VY+Gravity)
	}

	r.X = wrap(r.X + r.VX)
	wasY := r.Y
	r.Y += r.VY
	// The top of the arena is a lid, so no one jumps out of sight.
	if r.Y-PlayerH < 0 {
		r.Y, r.VY = PlayerH, 0
	}

	if r.On >= 0 {
		r.On = g.standing(r.X, r.Y, true)
		return bump{}, false
	}
	if i := g.landing(r.X, wasY, r.Y, true); i >= 0 {
		l, _ := g.surface(i)
		r.Y, r.VY, r.On = l.Y, 0, i
		return bump{}, false
	}
	if r.VY < 0 {
		for i := range g.surfaces() {
			l, _ := g.surface(i)
			under := l.Y + l.Thick
			if l.covers(r.X) && wasY-PlayerH >= under && r.Y-PlayerH < under {
				r.Y, r.VY = under+PlayerH, 0
				return bump{p, i, r.X}, true
			}
		}
	}
	return bump{}, false
}

// standing is the surface under something at (x, y) that was standing on
// one, which may have changed across the wrap, or -1 if it's walked off.
func (g *Game) standing(x, y float64, block bool) int {
	n := BlockAt
	if block {
		n = g.surfaces()
	}
	for i := range n {
		l, _ := g.surface(i)
		if l.Y == y && l.covers(x) {
			return i
		}
	}
	return -1
}

// landing is the surface something falling at x from wasY to y comes down
// on, or -1.
func (g *Game) landing(x, wasY, y float64, block bool) int {
	n := BlockAt
	if block {
		n = g.surfaces()
	}
	for i := range n {
		l, _ := g.surface(i)
		if l.covers(x) && wasY <= l.Y && y >= l.Y {
			return i
		}
	}
	return -1
}

// bump settles a strike from below: the ledge bulges, and what stands on
// it near the strike is jolted.  The pulse block jolts every ledge.
func (g *Game) bump(b bump) {
	if b.ledge == BlockAt {
		if g.Uses == 0 {
			return
		}
		g.Uses--
		g.Pulse = PulseTicks
		g.Bulges = append(g.Bulges, Bulge{b.ledge, b.x, BulgeTicks})
		g.event(game.Cleared, b.p, (Block.X0+Block.X1)/2, Block.Y+Block.Thick/2)
		for i := range g.Pests {
			if pe := &g.Pests[i]; !pe.Kicked && pe.On >= 0 {
				jolt(pe)
			}
		}
		if them := &g.Players[1-b.p]; them.On >= 0 && !g.solo {
			g.stun(1 - b.p)
		}
		// Whoever's standing on the block when it gives out falls.
		for p := range g.playing() {
			if r := &g.Players[p]; r.On == BlockAt && g.Uses == 0 {
				r.On = -1
			}
		}
		return
	}
	l := Ledges[b.ledge]
	g.Bulges = append(g.Bulges, Bulge{b.ledge, b.x, BulgeTicks})
	g.event(game.Bounce, b.p, b.x, l.Y+l.Thick)
	for i := range g.Pests {
		pe := &g.Pests[i]
		if !pe.Kicked && pe.On == b.ledge && math.Abs(Across(b.x, pe.X)) <= BumpReach {
			jolt(pe)
		}
	}
	if them := g.Players[1-b.p]; !g.solo && them.On == b.ledge && math.Abs(Across(b.x, them.X)) <= BumpReach {
		g.stun(1 - b.p)
	}
}

// jolt is what a bump from below does to a pest standing over it: it
// rights a flipped pest, angers a calm armoured one, and flips the rest.
// Each is thrown up a little.
func jolt(pe *Pest) {
	switch {
	case pe.Flip > 0:
		pe.Flip = 0
	case pe.Kind == Plated && !pe.Angry:
		pe.Angry = true
	default:
		pe.Flip = FlipTicks
	}
	pe.VX, pe.VY, pe.On = 0, -Pop, -1
}

// stun knocks player p off its feet for a moment, unless it's shielded
// or already reeling.
func (g *Game) stun(p int) {
	r := &g.Players[p]
	if r.Down > 0 || r.Shield > 0 || r.Stun > 0 {
		return
	}
	r.Stun, r.VX, r.VY, r.On = StunTicks, 0, -Pop, -1
	g.event(game.Hit, p, r.X, r.Y-PlayerH/2)
}

// spawn brings pests out of the top ducts.  They come in pairs of a kind,
// one from each side, and which side goes first alternates, so neither
// side has pests come to it sooner.  While the arena holds as many as it
// can, the next waits.
func (g *Game) spawn() {
	if g.Next--; g.Next > 0 {
		return
	}
	live := 0
	for _, pe := range g.Pests {
		if !pe.Kicked {
			live++
		}
	}
	if live >= MaxPests {
		g.Next = 1
		return
	}
	n := g.Spawned
	if n%2 == 0 {
		g.kind = g.pick(n)
	}
	side := 0
	if n%4 == 1 || n%4 == 2 {
		side = 1
	}
	pe := Enter(side, g.kind)
	pe.ID = n
	g.Pests = append(g.Pests, pe)
	g.Spawned++
	g.Next = SpawnGap
}

// pick is the kind of the pair coming out with the n'th pest: crawlers to
// start, then half again crawlers and the rest split between the others.
func (g *Game) pick(n int) Kind {
	if n == 0 {
		return Crawler
	}
	switch k := g.rng.IntN(4); k {
	case 0:
		return Plated
	case 1:
		return Hopper
	}
	return Crawler
}

// crawl moves a pest one tick, and says whether it's still in the arena.
func (g *Game) crawl(pe *Pest) bool {
	if pe.Kicked {
		pe.VY = min(MaxFall, pe.VY+Gravity)
		pe.X = wrap(pe.X + pe.VX)
		pe.Y += pe.VY
		return pe.Y < H+PestH*2
	}
	switch {
	case pe.Flip > 0:
		if pe.Flip--; pe.Flip == 0 {
			pe.Level = min(MaxLevel, pe.Level+1)
			pe.Angry = false
		}
	case pe.On < 0:
	case pe.Kind != Hopper:
		pe.VX = float64(pe.Face) * pe.Speed()
	case pe.Rest > 0:
		pe.VX = 0
		pe.Rest--
	default:
		pe.VX, pe.VY, pe.On = float64(pe.Face)*pe.Speed(), -HopKick, -1
		pe.Rest = HopRest
	}
	if pe.On < 0 {
		pe.VY = min(MaxFall, pe.VY+Gravity)
	}

	pe.X = wrap(pe.X + pe.VX)
	wasY := pe.Y
	pe.Y += pe.VY
	if pe.On >= 0 {
		pe.On = g.standing(pe.X, pe.Y, false)
	} else if i := g.landing(pe.X, wasY, pe.Y, false); i >= 0 {
		pe.Y, pe.VY, pe.On = Ledges[i].Y, 0, i
		if pe.Kind == Hopper {
			pe.VX = 0
		}
	}

	if pe.On == Floor && pe.Flip == 0 {
		side := -1
		switch {
		case pe.Face < 0 && pe.X < Intake:
			side = 0
		case pe.Face > 0 && pe.X > W-Intake:
			side = 1
		}
		if side >= 0 {
			e := Enter(side, pe.Kind)
			pe.X, pe.Y, pe.VX, pe.VY, pe.Face, pe.On = e.X, e.Y, 0, 0, e.Face, e.On
		}
	}
	return true
}

// touch settles each pest meeting a player: an upright one downs them, a
// flipped one is kicked away.  If both players reach a flipped pest at
// once, the nearer gets it.
func (g *Game) touch() {
	for i := range g.Pests {
		pe := &g.Pests[i]
		if pe.Kicked {
			continue
		}
		who, best := -1, 0.0
		for p := range g.playing() {
			r := &g.Players[p]
			if r.Down > 0 || !touching(*r, *pe) {
				continue
			}
			if pe.Flip == 0 {
				if r.Shield == 0 {
					g.down(p)
				}
				continue
			}
			dx := math.Abs(Across(r.X, pe.X))
			if who < 0 || dx < best || dx == best && g.Tick%2 == p {
				who, best = p, dx
			}
		}
		if who >= 0 {
			g.kick(who, pe)
		}
	}
}

func touching(r Player, pe Pest) bool {
	return math.Abs(Across(r.X, pe.X)) < (PlayerW+PestW)/2-Slack &&
		pe.Y-PestH < r.Y-Slack && r.Y-PlayerH < pe.Y-Slack
}

// kick sends a flipped pest flying away from player p, for a point.
func (g *Game) kick(p int, pe *Pest) {
	r := g.Players[p]
	dir := float64(r.Face)
	if dx := Across(r.X, pe.X); dx != 0 {
		dir = math.Copysign(1, dx)
	}
	pe.Kicked, pe.Flip, pe.On = true, 0, -1
	pe.VX, pe.VY = dir*KickSpeed, -KickLift
	g.Score[p]++
	g.event(game.Score, p, pe.X, pe.Y-PestH/2)
}

// down takes player p out of the arena for a while, and alone, costs it
// a life.
func (g *Game) down(p int) {
	r := &g.Players[p]
	g.event(game.Hit, p, r.X, r.Y-PlayerH/2)
	if g.solo {
		g.Lives--
	}
	r.Down, r.Stun, r.VX, r.VY, r.On = RespawnTicks, 0, 0, 0, -1
}

// Across is the shortest way across the arena from x to x2, which may be
// over the wrap: negative to the left, positive to the right.
func Across(x, x2 float64) float64 {
	return math.Remainder(x2-x, W)
}

func wrap(x float64) float64 {
	return math.Mod(math.Mod(x, W)+W, W)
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

// setup is what the renderer draws by, all round: the ledges, the pulse
// block and the ducts, where players come back, the sizes of players and
// pests, and how long the things that count down last.
type setup struct {
	W            float64       `json:"w"`
	H            float64       `json:"h"`
	Ledges       []Ledge       `json:"ledges"`
	Block        Ledge         `json:"block"`
	BlockAt      int           `json:"blockAt"`
	Uses         int           `json:"uses"`
	TopDucts     [2]Duct       `json:"topDucts"`
	BottomDucts  [2]Duct       `json:"bottomDucts"`
	Spawns       [2][2]float64 `json:"spawns"`
	PlayerW      float64       `json:"playerW"`
	PlayerH      float64       `json:"playerH"`
	PestW        float64       `json:"pestW"`
	PestH        float64       `json:"pestH"`
	BumpReach    float64       `json:"bumpReach"`
	BulgeTicks   int           `json:"bulgeTicks"`
	PulseTicks   int           `json:"pulseTicks"`
	FlipTicks    int           `json:"flipTicks"`
	MaxLevel     int           `json:"maxLevel"`
	RespawnTicks int           `json:"respawnTicks"`
	ShieldTicks  int           `json:"shieldTicks"`
	StunTicks    int           `json:"stunTicks"`
	PointsToWin  int           `json:"pointsToWin"`
	// Solo is set for a round with player 0 alone, and Lives is how
	// many it starts with.
	Solo  bool `json:"solo,omitempty"`
	Lives int  `json:"lives,omitempty"`
}

func (g *Game) Setup() any {
	var spawns [2][2]float64
	for p := range spawns {
		s := Spawn(p)
		spawns[p] = [2]float64{s.X, s.Y}
	}
	target, lives := PointsToWin, 0
	if g.solo {
		target, lives = SoloKicks, SoloLives
	}
	return setup{
		W: W, H: H, Ledges: Ledges, Block: Block, BlockAt: BlockAt, Uses: Uses,
		TopDucts: TopDucts, BottomDucts: BottomDucts, Spawns: spawns,
		PlayerW: PlayerW, PlayerH: PlayerH, PestW: PestW, PestH: PestH,
		BumpReach: BumpReach, BulgeTicks: BulgeTicks, PulseTicks: PulseTicks,
		FlipTicks: FlipTicks, MaxLevel: MaxLevel,
		RespawnTicks: RespawnTicks, ShieldTicks: ShieldTicks, StunTicks: StunTicks,
		PointsToWin: target, Solo: g.solo, Lives: lives,
	}
}

type view struct {
	Players [2]Player `json:"players"`
	Pests   []Pest    `json:"pests"`
	Bulges  []Bulge   `json:"bulges"`
	Uses    int       `json:"uses"`
	Pulse   int       `json:"pulse"`
	Score   [2]int    `json:"score"`
	// SuddenDeath is set once a lead would win: the next point decides.
	SuddenDeath bool `json:"suddenDeath"`
	// Lives is how many player 0 has left, alone.
	Lives int `json:"lives,omitempty"`
}

func (g *Game) View() any {
	return view{
		Players: g.Players,
		Pests:   append([]Pest{}, g.Pests...),
		Bulges:  append([]Bulge{}, g.Bulges...),
		Uses:    g.Uses, Pulse: g.Pulse, Score: g.Score,
		SuddenDeath: g.Tick >= LeadWins && !g.solo,
		Lives:       g.Lives,
	}
}

// timeUp says whether a solo round's clock, limit ticks long, has run
// out.  A round with no clock never runs out.
func (g *Game) timeUp(limit int) bool {
	return !g.untimed && g.Tick >= limit
}
