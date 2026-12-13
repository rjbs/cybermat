// Package bastion is Bastion, a city-defense duel after Missile Command
// (Atari, 1980).
//
// Each player guards their own half of the screen: four cities and two
// bases with a few shots each.  Both halves are sent the same attack, a
// wave of missiles falling toward the ground.  A shot flies to where the
// crosshair was when it was fired and bursts; any missile the burst
// touches is destroyed.  Every other missile a player destroys is sent
// across to fall on the opponent's half.
//
// The round ends when every missile, sent or not, has fallen or been
// destroyed, or when a player has no cities left.  More cities left wins;
// then more shots left; then whoever lost their last city later; then more
// missiles destroyed.
package bastion

import (
	"math"
	"math/rand/v2"
	"slices"

	"cybermat/game"
)

// Each half is measured in the client's play-area units, from its own top
// left; player 1's half is drawn Half to the right of player 0's.
const (
	W, H = 960.0, 580.0
	Half = W / 2

	Ground = 548.0 // y of the ground line

	CityW    = 34.0 // a missile landing within half this of a city's x razes it
	BaseW    = 44.0
	BaseH    = 22.0 // a base's dome rises this far above the ground
	BaseAmmo = 15

	// The crosshair moves CrossMin a tick when a direction is first held,
	// rising to CrossMax over CrossRamp ticks while any is.  It's kept
	// CrossTop below the top and CrossFloor above the ground.
	CrossMin   = 1.2
	CrossMax   = 8.5
	CrossRamp  = 22
	CrossTop   = 16.0
	CrossFloor = 60.0

	ShotSpeed = 11.0

	// A blast swells to BlastR over BlastGrow ticks, holds BlastHold, and
	// shrinks over BlastShrink.  It destroys any missile inside it.
	BlastR      = 38.0
	BlastGrow   = 18
	BlastHold   = 12
	BlastShrink = 24

	// The wave is WaveSize missiles launched over the first WaveSpan
	// ticks, quickening from SlowFall to FastFall units a tick.
	WaveSize = 24
	WaveSpan = 20 * game.TickHz
	SlowFall = 1.15
	FastFall = 1.75

	// Every SendEvery'th wave missile a player destroys appears atop the
	// opponent's half SendDelay ticks later, falling at SendFall.  Missiles
	// that were sent can't be sent again.
	SendEvery = 1
	SendDelay = 40
	SendFall  = 1.6

	Limit = 36 * game.TickHz
)

// The ground's sites, left to right in each half: a base, four cities,
// a base.  Missiles are aimed at one of them.
var (
	CityX = [4]float64{120, 190, 290, 360}
	BaseX = [2]float64{40, 440}
	sites = [6]float64{BaseX[0], CityX[0], CityX[1], CityX[2], CityX[3], BaseX[1]}
)

var Info = game.Info{
	Key:      "bastion",
	Name:     "Bastion",
	Goal:     "Defend!",
	Controls: "arrows aim, Z fires from the left base, X from the right",
	Original: "Missile Command (Atari, 1980)",
	HowTo:    "Missiles fall on your four cities. Aim the crosshair and fire from either of your two bases, each with only a few shots; a shot bursts where the crosshair was, destroying any missile it touches. Every other missile you destroy falls on your rival instead. When all have fallen, more cities standing wins. Alone, face a heavier wave and keep at least one city standing.",
	About:    "Missile Command was a 1980 Atari arcade game designed by Dave Theurer. With a trackball and three missile bases, you defend six cities from waves of incoming nuclear missiles, knowing that in the end every city will fall. Released at a tense point in the Cold War, it's remembered for its bleakness, down to its closing words: THE END.",
	Limit:    Limit,
	Solo:     true,
	Halves:   true,
	New: func(seed uint64, opt game.Options) game.Game {
		g := New(seed)
		g.untimed = opt.Untimed
		if opt.Solo {
			g.goSolo(seed)
		}
		return g
	},
	CPU: func(g game.Game, player, skill int, seed uint64) game.CPU {
		return &CPU{player: player, skill: skills[skill], rng: rand.New(rand.NewPCG(seed, 2))}
	},
}

// Missile is one falling at a player.  It was launched from (X0, Y0)
// toward (TX, Ground) and is now at (X, Y).
type Missile struct {
	ID     int
	X0, Y0 float64
	X, Y   float64
	TX     float64
	VX, VY float64
	Sent   bool // came from the opponent, and so won't go back
}

// Shot is one of a player's, flying from its base to (TX, TY).
type Shot struct {
	X, Y   float64
	TX, TY float64
	VX, VY float64
	Base   int // the base it was fired from
}

type Blast struct {
	X, Y float64
	Age  int
}

func (b Blast) Radius() float64 {
	switch {
	case b.Age < BlastGrow:
		return BlastR * float64(b.Age+1) / BlastGrow
	case b.Age < BlastGrow+BlastHold:
		return BlastR
	default:
		return BlastR * float64(BlastGrow+BlastHold+BlastShrink-b.Age) / BlastShrink
	}
}

func (b Blast) done() bool { return b.Age >= BlastGrow+BlastHold+BlastShrink }

// launch is a missile due to appear at tick At.
type launch struct {
	At    int
	X, TX float64
	Fall  float64
	Sent  bool
}

type Player struct {
	CX, CY   float64 // the crosshair
	Held     int     // ticks a direction has been held
	Cities   [4]bool // standing
	Bases    [2]bool
	Ammo     [2]int
	Missiles []Missile
	Shots    []Shot
	Blasts   []Blast
	Due      []launch // in order of At
	Downed   int      // missiles destroyed, sent ones too
	Killed   int      // wave missiles destroyed
	LastLoss int      // tick the last city fell, or 0
}

func (pl *Player) CitiesLeft() int {
	n := 0
	for _, c := range pl.Cities {
		if c {
			n++
		}
	}
	return n
}

func (pl *Player) AmmoLeft() int {
	n := 0
	for b, up := range pl.Bases {
		if up {
			n += pl.Ammo[b]
		}
	}
	return n
}

// quiet says whether nothing more can happen on this half.
func (pl *Player) quiet() bool {
	return len(pl.Missiles) == 0 && len(pl.Due) == 0 && len(pl.Shots) == 0 && len(pl.Blasts) == 0
}

type Game struct {
	Tick int
	P    [2]Player
	// Each half has its own stream for where sent missiles fall, seeded
	// alike, so both are sent the same ones in the same order.
	send   [2]*rand.Rand
	nextID int
	result game.Result
	events []game.Event
	// solo is set when only player 0 defends: they face the wave alone,
	// with nothing sent across, and win if a city stands at its end.
	solo    bool
	untimed bool // set for a solo round with no clock (Options.Untimed)
}

func New(seed uint64) *Game {
	g := &Game{}
	wave := makeWave(rand.New(rand.NewPCG(seed, 1)))
	for p := range g.P {
		g.P[p] = Player{
			CX: Half / 2, CY: H / 2,
			Cities: [4]bool{true, true, true, true},
			Bases:  [2]bool{true, true},
			Ammo:   [2]int{BaseAmmo, BaseAmmo},
			Due:    append([]launch(nil), wave...),
		}
		g.send[p] = rand.New(rand.NewPCG(seed, 3))
	}
	return g
}

// goSolo readies a solo round.  In a duel, about as many missiles again
// are sent across by the other player; alone, half a wave more comes in
// alongside the first in their place.
func (g *Game) goSolo(seed uint64) {
	g.solo = true
	pl := &g.P[0]
	for i, l := range makeWave(rand.New(rand.NewPCG(seed, 5))) {
		if i%2 == 0 {
			pl.Due = append(pl.Due, l)
		}
	}
	slices.SortStableFunc(pl.Due, func(a, b launch) int { return a.At - b.At })
}

// makeWave is the attack both halves face: missiles from across the top,
// each aimed at a site, coming in faster as the wave goes on, sometimes
// two at once.
func makeWave(rng *rand.Rand) []launch {
	var w []launch
	at := 40
	for i := range WaveSize {
		frac := float64(i) / (WaveSize - 1)
		w = append(w, launch{
			At:   at,
			X:    10 + rng.Float64()*(Half-20),
			TX:   sites[rng.IntN(len(sites))] + (rng.Float64()*2-1)*8,
			Fall: SlowFall + (FastFall-SlowFall)*frac,
		})
		if rng.IntN(4) > 0 {
			at += (WaveSpan - 40) * 2 / WaveSize * (1 + rng.IntN(3)) / 3
		}
	}
	return w
}

func (g *Game) Step(in [2]game.Input) {
	g.events = g.events[:0]
	if g.result.Done {
		return
	}
	g.Tick++
	var sends [2]int
	for p := range g.P {
		if g.solo && p == 1 {
			continue
		}
		g.aim(p, in[p])
		g.fire(p, in[p])
		sends[1-p] = g.advance(p)
	}
	// Sends are queued only after both halves have moved, so neither
	// player's sends depend on who's stepped first.
	for p, n := range sends {
		if g.solo {
			break
		}
		for range n {
			g.queueSent(p)
		}
	}
	g.decide()
}

// aim moves player p's crosshair by the directions held.  Diagonals are
// no faster than straight lines.
func (g *Game) aim(p int, in game.Input) {
	pl := &g.P[p]
	var dx, dy float64
	if in.Holding(game.Left) {
		dx--
	}
	if in.Holding(game.Right) {
		dx++
	}
	if in.Holding(game.Up) {
		dy--
	}
	if in.Holding(game.Down) {
		dy++
	}
	if dx == 0 && dy == 0 {
		pl.Held = 0
		return
	}
	v := crossSpeed(pl.Held)
	pl.Held++
	if dx != 0 && dy != 0 {
		v /= math.Sqrt2
	}
	pl.CX = max(0, min(Half, pl.CX+dx*v))
	pl.CY = max(CrossTop, min(Ground-CrossFloor, pl.CY+dy*v))
}

// crossSpeed is how far the crosshair moves on a tick after a direction
// has been held for held ticks.
func crossSpeed(held int) float64 {
	return CrossMin + (CrossMax-CrossMin)*min(1, float64(held)/CrossRamp)
}

// fire launches a shot at the crosshair, A from the left base and B from
// the right, as Z and X sit on a keyboard.  A base razed or out of shots
// fires nothing, and only its player hears that it can't.
func (g *Game) fire(p int, in game.Input) {
	for asked, b := range []game.Buttons{game.A, game.B} {
		if !in.Tapped(b) {
			continue
		}
		pl := &g.P[p]
		base := asked
		if !pl.Bases[base] || pl.Ammo[base] == 0 {
			g.events = append(g.events, game.Event{Kind: game.Denied, Player: p, Private: true})
			continue
		}
		pl.Ammo[base]--
		x, y := BaseX[base], Ground-BaseH
		d := math.Hypot(pl.CX-x, pl.CY-y)
		pl.Shots = append(pl.Shots, Shot{
			X: x, Y: y, TX: pl.CX, TY: pl.CY,
			VX: (pl.CX - x) / d * ShotSpeed, VY: (pl.CY - y) / d * ShotSpeed, Base: base,
		})
		g.event(game.Fire, p, x, y)
	}
}

// pickBase is the base, of base first and the other, that should fire,
// or -1 if neither can.
func (pl *Player) pickBase(first int) int {
	for _, b := range [2]int{first, 1 - first} {
		if pl.Bases[b] && pl.Ammo[b] > 0 {
			return b
		}
	}
	return -1
}

// near is the base nearest the crosshair.
func (pl *Player) near() int {
	if math.Abs(pl.CX-BaseX[1]) < math.Abs(pl.CX-BaseX[0]) {
		return 1
	}
	return 0
}

// advance moves everything on player p's half a tick: shots fly and
// burst, blasts swell and fade, missiles fall and are destroyed or land.
// It returns how many missiles p sends across.
func (g *Game) advance(p int) int {
	pl := &g.P[p]

	for len(pl.Due) > 0 && pl.Due[0].At <= g.Tick {
		l := pl.Due[0]
		pl.Due = pl.Due[1:]
		g.nextID++
		d := math.Hypot(l.TX-l.X, Ground)
		pl.Missiles = append(pl.Missiles, Missile{
			ID: g.nextID, X0: l.X, Y0: 0, X: l.X, Y: 0, TX: l.TX,
			VX: (l.TX - l.X) / d * l.Fall, VY: Ground / d * l.Fall,
			Sent: l.Sent,
		})
	}

	shots := pl.Shots[:0]
	for _, s := range pl.Shots {
		if math.Hypot(s.TX-s.X, s.TY-s.Y) <= ShotSpeed {
			pl.Blasts = append(pl.Blasts, Blast{X: s.TX, Y: s.TY})
			continue
		}
		s.X += s.VX
		s.Y += s.VY
		shots = append(shots, s)
	}
	pl.Shots = shots

	blasts := pl.Blasts[:0]
	for _, b := range pl.Blasts {
		if b.Age++; !b.done() {
			blasts = append(blasts, b)
		}
	}
	pl.Blasts = blasts

	sent := 0
	missiles := pl.Missiles[:0]
	for _, m := range pl.Missiles {
		m.X += m.VX
		m.Y += m.VY
		if pl.blasted(m.X, m.Y) {
			g.event(game.Score, p, m.X, m.Y)
			pl.Downed++
			if !m.Sent {
				if pl.Killed++; pl.Killed%SendEvery == 0 {
					sent++
				}
			}
			continue
		}
		if m.Y >= Ground {
			g.land(p, m.TX)
			continue
		}
		missiles = append(missiles, m)
	}
	pl.Missiles = missiles
	return sent
}

func (pl *Player) blasted(x, y float64) bool {
	for _, b := range pl.Blasts {
		if math.Hypot(x-b.X, y-b.Y) <= b.Radius() {
			return true
		}
	}
	return false
}

// land razes whatever of player p's stands where a missile struck at x.
func (g *Game) land(p int, x float64) {
	pl := &g.P[p]
	for c, cx := range CityX {
		if pl.Cities[c] && math.Abs(x-cx) <= CityW/2 {
			pl.Cities[c] = false
			pl.LastLoss = g.Tick
			g.event(game.Destroyed, p, cx, Ground-10)
			return
		}
	}
	for b, bx := range BaseX {
		if pl.Bases[b] && math.Abs(x-bx) <= BaseW/2 {
			pl.Bases[b] = false
			g.event(game.Hit, p, bx, Ground-10)
			return
		}
	}
	g.event("impact", p, x, Ground)
}

// queueSent sets a missile to fall on player p's half, sent by the other.
func (g *Game) queueSent(p int) {
	rng := g.send[p]
	l := launch{
		At:   g.Tick + SendDelay,
		X:    10 + rng.Float64()*(Half-20),
		TX:   sites[rng.IntN(len(sites))] + (rng.Float64()*2-1)*8,
		Fall: SendFall,
		Sent: true,
	}
	pl := &g.P[p]
	i := len(pl.Due)
	for i > 0 && pl.Due[i-1].At > l.At {
		i--
	}
	pl.Due = append(pl.Due[:i], append([]launch{l}, pl.Due[i:]...)...)
	g.event("sent", p, Half/2, 0)
}

func (g *Game) decide() {
	a, b := &g.P[0], &g.P[1]
	if g.solo {
		switch {
		case a.CitiesLeft() == 0:
			g.result = game.Beaten
		case a.quiet() || g.timeUp(Limit):
			g.result = game.Win(0)
		}
		return
	}
	razed := a.CitiesLeft() == 0 || b.CitiesLeft() == 0
	if razed || (a.quiet() && b.quiet()) || g.Tick >= Limit {
		g.result = rank(a, b)
	}
}

// rank says who wins as things stand: more cities, then more shots,
// then whoever lost their last city later, then more missiles destroyed.
func rank(a, b *Player) game.Result {
	cmp := func(x, y int) int {
		switch {
		case x > y:
			return 0
		case y > x:
			return 1
		}
		return -1
	}
	// A player who never lost a city lost it "never", latest of all.
	lost := func(pl *Player) int {
		if pl.LastLoss == 0 {
			return math.MaxInt
		}
		return pl.LastLoss
	}
	for _, w := range []int{
		cmp(a.CitiesLeft(), b.CitiesLeft()),
		cmp(a.AmmoLeft(), b.AmmoLeft()),
		cmp(lost(a), lost(b)),
		cmp(a.Downed, b.Downed),
	} {
		if w >= 0 {
			return game.Win(w)
		}
	}
	return game.Tie
}

// event notes that something happened to or by player p at (x, y) on
// their half.
func (g *Game) event(kind string, p int, x, y float64) {
	x += float64(p) * Half
	g.events = append(g.events, game.Event{Kind: kind, Player: p, X: x, Y: y})
}

func (g *Game) Events() []game.Event { return g.events }

func (g *Game) Result() game.Result { return g.result }

// setup is what the renderer draws by, all round.
type setup struct {
	W        float64    `json:"w"`
	H        float64    `json:"h"`
	Half     float64    `json:"half"`
	Ground   float64    `json:"ground"`
	Cities   [4]float64 `json:"cities"`
	Bases    [2]float64 `json:"bases"`
	CityW    float64    `json:"cityW"`
	BaseW    float64    `json:"baseW"`
	BaseH    float64    `json:"baseH"`
	BaseAmmo int        `json:"baseAmmo"`
	BlastR   float64    `json:"blastR"`
}

func (g *Game) Setup() any {
	return setup{
		W: W, H: H, Half: Half, Ground: Ground, Cities: CityX, Bases: BaseX,
		CityW: CityW, BaseW: BaseW, BaseH: BaseH, BaseAmmo: BaseAmmo, BlastR: BlastR,
	}
}

// half is one player's side, in its own coordinates.  Missiles are
// [x0, y0, x, y, sent], shots [x, y, tx, ty, base], blasts [x, y, r].
type half struct {
	Cross    [2]float64   `json:"cross"`
	Cities   [4]bool      `json:"cities"`
	Bases    [2]bool      `json:"bases"`
	Ammo     [2]int       `json:"ammo"`
	Missiles [][5]float64 `json:"missiles"`
	Shots    [][5]float64 `json:"shots"`
	Blasts   [][3]float64 `json:"blasts"`
	Coming   int          `json:"coming"` // missiles still to appear
}

type view struct {
	Halves [2]half `json:"halves"`
}

// tenth rounds a place on the field to a tenth of a unit, which is all
// the renderer needs and keeps the view small.
func tenth(x float64) float64 { return math.Round(x*10) / 10 }

func (g *Game) View() any {
	var v view
	for p := range g.P {
		pl := &g.P[p]
		h := half{
			Cross:    [2]float64{tenth(pl.CX), tenth(pl.CY)},
			Cities:   pl.Cities,
			Bases:    pl.Bases,
			Ammo:     pl.Ammo,
			Missiles: [][5]float64{},
			Shots:    [][5]float64{},
			Blasts:   [][3]float64{},
			Coming:   len(pl.Due),
		}
		for _, m := range pl.Missiles {
			sent := 0.0
			if m.Sent {
				sent = 1
			}
			h.Missiles = append(h.Missiles, [5]float64{tenth(m.X0), tenth(m.Y0), tenth(m.X), tenth(m.Y), sent})
		}
		for _, s := range pl.Shots {
			h.Shots = append(h.Shots, [5]float64{tenth(s.X), tenth(s.Y), tenth(s.TX), tenth(s.TY), float64(s.Base)})
		}
		for _, b := range pl.Blasts {
			h.Blasts = append(h.Blasts, [3]float64{tenth(b.X), tenth(b.Y), tenth(b.Radius())})
		}
		v.Halves[p] = h
	}
	return v
}

// timeUp says whether a solo round's clock, limit ticks long, has run
// out.  A round with no clock never runs out.
func (g *Game) timeUp(limit int) bool {
	return !g.untimed && g.Tick >= limit
}
