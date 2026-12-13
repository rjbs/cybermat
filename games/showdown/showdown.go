// Package showdown is Showdown, a duel after Gun Fight (Midway, 1975).
//
// Two gunfighters face off across the arena, each confined to their own
// third of it.  The middle third holds cover that stops bullets and loses
// a block to every hit.  Bullets glance off the top and bottom walls,
// which is how to shoot around cover.  Each gun holds six shots, one in
// flight at a time, and then must be reloaded.
//
// The first hit wins; hits on the same tick tie.  After twenty seconds the
// showdown closes in: the cover crumbles away on its own, bullets fly
// faster, and each gunfighter may advance toward the center.  A round
// still undecided at the limit is a tie.
package showdown

import (
	"math"
	"math/rand/v2"

	"cybermat/game"
)

// The arena is measured in the same units as the client's play area, so
// the renderer can draw it one to one.
const (
	W, H  = 960.0, 580.0
	Third = W / 3

	// A gunfighter is hit anywhere in a BodyW by BodyH box around their
	// position.  Their barrel reaches Barrel from that center.
	BodyW, BodyH = 24.0, 40.0
	Barrel       = 22.0
	Speed        = 3.5 // per tick

	// The nearest and farthest a gunfighter's center may be from their own
	// end of the arena.  The far bound keeps the muzzle out of the cover,
	// until the cover crumbles: then it moves Advance toward the center
	// over AdvanceTicks.
	NearX        = 24.0
	FarX         = Third - BodyW/2 - Barrel
	Advance      = 140.0
	AdvanceTicks = 10 * game.TickHz
	EdgeY        = BodyH/2 + 4

	BulletSpeed = 7.0  // per tick
	LateSpeed   = 10.0 // for shots fired once the cover crumbles
	BulletR     = 3.0
	Substeps    = 2 // bullets move in steps short enough not to skip a block
	Slant       = 30 * math.Pi / 180

	Magazine = 6
	Reload   = 90

	// Cover is a grid of Cell-sized blocks filling the middle third.
	Cell       = 20.0
	Cols, Rows = 16, 29

	CrumbleAt    = 20 * game.TickHz
	CrumbleEvery = 12
	Limit        = 35 * game.TickHz
)

// The three ways a gun can point.
const (
	AimUp = iota
	AimLevel
	AimDown
)

var Info = game.Info{
	Key:      "showdown",
	Name:     "Showdown",
	Goal:     "Draw!",
	Controls: "↑/↓/←/→ move, X aims up/level/down, Z fires",
	Original: "Gun Fight (Midway, 1975)",
	HowTo:    "Each gunfighter keeps to their own third of the arena, with cover between that loses a block to every hit. Bullets glance off the top and bottom walls, so aim up or down to shoot around it. You have six shots, one in flight at a time, then a pause to reload. The first hit wins. After twenty seconds the cover crumbles, bullets speed up, and you may advance.",
	About:    "Gun Fight was Midway's 1975 adaptation of Taito's Western Gun, and is often cited as the first arcade game run by a microprocessor. Two cowboys face off across the screen with cacti and wagons between them, each with a limited supply of bullets, and shots can ricochet off the top and bottom edges.",
	Limit:    Limit,
	New:      func(seed uint64, _ game.Options) game.Game { return New(seed) },
	CPU: func(g game.Game, player, skill int, seed uint64) game.CPU {
		return newCPU(g.(*Game), player, skills[skill], rand.New(rand.NewPCG(seed, 2)))
	},
}

type Gunman struct {
	X      float64 `json:"x"` // center
	Y      float64 `json:"y"`
	Aim    int     `json:"aim"`    // AimUp, AimLevel or AimDown
	Shots  int     `json:"shots"`  // left in the gun
	Reload int     `json:"reload"` // ticks until the gun is full again, if reloading
}

type Bullet struct {
	X   float64 `json:"x"`
	Y   float64 `json:"y"`
	VX  float64 `json:"vx"`
	VY  float64 `json:"vy"`
	Age int     `json:"-"` // ticks in flight
}

// Cover is the middle third as a grid of blocks, one word to a row: bit c
// of row r is set while the block in column c stands.  The layout is
// point-symmetric about the arena's center, so neither side is favored.
type Cover [Rows]uint16

type Game struct {
	rng     *rand.Rand
	Tick    int
	Men     [2]Gunman
	Bullets [2]*Bullet // nil when that player has no bullet in flight
	Cover   Cover
	Down    [2]bool // who has been hit
	fired   [2]int  // shots fired by each player so far
	result  game.Result
	events  []game.Event // what happened in the last Step
}

func New(seed uint64) *Game {
	g := &Game{rng: rand.New(rand.NewPCG(seed, 1))}
	for p := range g.Men {
		g.Men[p] = Gunman{X: Ahead(p, (NearX+FarX)/2), Y: H / 2, Aim: AimLevel, Shots: Magazine}
	}
	g.Cover = layout(g.rng)
	return g
}

// Ahead is the arena x that lies d into player p's end of it.
func Ahead(p int, d float64) float64 {
	if p == 0 {
		return d
	}
	return W - d
}

// Facing is +1 for the player who shoots rightward, -1 for the other.
func Facing(p int) float64 {
	if p == 0 {
		return 1
	}
	return -1
}

// layout builds a random point-symmetric field of cover: a wagon at the
// center and two pairs of pylons, one of each pair mirrored into the other
// half.
func layout(rng *rand.Rand) Cover {
	var c Cover
	hw, hh := 2+rng.IntN(2), 1+rng.IntN(2)
	c.fill(Rows/2-hh, Rows/2+hh, Cols/2-hw, Cols/2+hw-1)
	for range 2 {
		tall := 3 + rng.IntN(3)
		row := 1 + rng.IntN(Rows/2-tall-1)
		col := rng.IntN(Cols - 1)
		c.fill(row, row+tall-1, col, col+1)
	}
	return c
}

// fill raises the blocks in rows r0..r1 and columns c0..c1, and their
// mirror images through the center.
func (c *Cover) fill(r0, r1, c0, c1 int) {
	for r := r0; r <= r1; r++ {
		for col := c0; col <= c1; col++ {
			c[r] |= 1 << col
			mr, mc := mirror(r, col)
			c[mr] |= 1 << mc
		}
	}
}

func mirror(r, c int) (int, int) { return Rows - 1 - r, Cols - 1 - c }

// Block finds the block of cover at (x, y), and says whether it stands.
func (c *Cover) Block(x, y float64) (r, col int, ok bool) {
	if x < Third || x >= 2*Third || y < 0 || y >= H {
		return 0, 0, false
	}
	r, col = int(y/Cell), int((x-Third)/Cell)
	return r, col, c[r]&(1<<col) != 0
}

// Overlaps says whether a gunfighter standing at (x, y) would overlap any
// standing block.
func (c *Cover) Overlaps(x, y float64) bool {
	x0, x1 := max(Third, x-BodyW/2), min(2*Third-1, x+BodyW/2)
	if x0 > x1 {
		return false
	}
	for r := int(max(0, y-BodyH/2) / Cell); r <= int(min(H-1, y+BodyH/2)/Cell); r++ {
		for col := int((x0 - Third) / Cell); col <= int((x1-Third)/Cell); col++ {
			if c[r]&(1<<col) != 0 {
				return true
			}
		}
	}
	return false
}

func (c *Cover) remove(r, col int) { c[r] &^= 1 << col }

// Reach is how far into the arena from their own end a gunfighter may go
// now.
func (g *Game) Reach() float64 {
	f := float64(g.Tick-CrumbleAt) / AdvanceTicks
	return FarX + Advance*max(0, min(1, f))
}

// Muzzle is the bullet that m, as player p, would fire now.
func Muzzle(m Gunman, p int) Bullet {
	dx, dy := Facing(p), 0.0
	if m.Aim != AimLevel {
		dx *= math.Cos(Slant)
		dy = float64(m.Aim-AimLevel) * math.Sin(Slant)
	}
	return Bullet{
		X: m.X + Barrel*dx, Y: m.Y + Barrel*dy,
		VX: BulletSpeed * dx, VY: BulletSpeed * dy,
	}
}

// move advances b one substep, glancing off the top and bottom walls, and
// says whether it glanced.
func (b *Bullet) move() (glanced bool) {
	b.X += b.VX / Substeps
	b.Y += b.VY / Substeps
	if b.Y < BulletR {
		b.Y, b.VY = 2*BulletR-b.Y, -b.VY
		glanced = true
	}
	if b.Y > H-BulletR {
		b.Y, b.VY = 2*(H-BulletR)-b.Y, -b.VY
		glanced = true
	}
	return glanced
}

func (b *Bullet) gone() bool { return b.X < -BulletR || b.X > W+BulletR }

// Hits says whether b strikes a gunfighter standing at m.
func (b *Bullet) Hits(m Gunman) bool {
	return math.Abs(b.X-m.X) <= BodyW/2+BulletR && math.Abs(b.Y-m.Y) <= BodyH/2+BulletR
}

func (g *Game) Step(in [2]game.Input) {
	g.events = g.events[:0]
	if g.result.Done {
		return
	}
	g.Tick++
	for p := range g.Men {
		g.act(p, in[p])
	}
	g.fly()
	if g.Tick >= CrumbleAt && (g.Tick-CrumbleAt)%CrumbleEvery == 0 {
		g.crumble()
	}
}

// act moves player p, swings their aim and pulls their trigger, as their
// input says.
func (g *Game) act(p int, in game.Input) {
	m := &g.Men[p]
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
	if dx != 0 && dy != 0 {
		dx, dy = dx/math.Sqrt2, dy/math.Sqrt2
	}
	lo, hi := Ahead(p, NearX), Ahead(p, g.Reach())
	if lo > hi {
		lo, hi = hi, lo
	}
	if x := max(lo, min(hi, m.X+dx*Speed)); !g.Cover.Overlaps(x, m.Y) {
		m.X = x
	}
	if y := max(EdgeY, min(H-EdgeY, m.Y+dy*Speed)); !g.Cover.Overlaps(m.X, y) {
		m.Y = y
	}

	if in.Tapped(game.B) {
		m.Aim = (m.Aim + 1) % 3
	}
	if m.Reload > 0 {
		if m.Reload--; m.Reload == 0 {
			m.Shots = Magazine
		}
	}
	if in.Tapped(game.A) && g.Bullets[p] == nil && m.Shots > 0 {
		b := Muzzle(*m, p)
		if g.Tick >= CrumbleAt {
			b.VX, b.VY = b.VX*LateSpeed/BulletSpeed, b.VY*LateSpeed/BulletSpeed
		}
		g.Bullets[p] = &b
		g.fired[p]++
		g.event(game.Fire, p, b.X, b.Y)
		if m.Shots--; m.Shots == 0 {
			m.Reload = Reload
		}
	}
}

// fly moves the bullets.  Both move through each substep before either's
// damage to the cover is applied, so neither player's bullet goes first.
func (g *Game) fly() {
	for _, b := range g.Bullets {
		if b != nil {
			b.Age++
		}
	}
	for range Substeps {
		var chips [][2]int
		for p, b := range g.Bullets {
			if b == nil {
				continue
			}
			if b.move() {
				g.event(game.Bounce, p, b.X, b.Y)
			}
			if r, c, ok := g.Cover.Block(b.X, b.Y); ok {
				chips = append(chips, [2]int{r, c})
				g.event(game.Hit, -1, Third+(float64(c)+0.5)*Cell, (float64(r)+0.5)*Cell)
				g.Bullets[p] = nil
				continue
			}
			if b.Hits(g.Men[1-p]) {
				g.Down[1-p] = true
				g.event(game.Destroyed, 1-p, g.Men[1-p].X, g.Men[1-p].Y)
				g.Bullets[p] = nil
				continue
			}
			if b.gone() {
				g.Bullets[p] = nil
			}
		}
		for _, chip := range chips {
			g.Cover.remove(chip[0], chip[1])
		}
	}
	switch {
	case g.Down[0] && g.Down[1]:
		g.result = game.Tie
	case g.Down[0]:
		g.result = game.Win(1)
	case g.Down[1]:
		g.result = game.Win(0)
	}
}

// crumble knocks a random block out of the cover, and its mirror image
// with it.  Blocks are drawn from the half of the grid that comes first in
// reading order, which holds exactly one of each mirrored pair.
func (g *Game) crumble() {
	var standing [][2]int
	for i := range Rows * Cols / 2 {
		r, c := i/Cols, i%Cols
		mr, mc := mirror(r, c)
		if g.Cover[r]&(1<<c) != 0 || g.Cover[mr]&(1<<mc) != 0 {
			standing = append(standing, [2]int{r, c})
		}
	}
	if len(standing) == 0 {
		return
	}
	pick := standing[g.rng.IntN(len(standing))]
	g.Cover.remove(pick[0], pick[1])
	g.Cover.remove(mirror(pick[0], pick[1]))
}

// event notes that something happened to or by player p at (x, y).  A
// bullet chipping the cover is a hit on nobody.
func (g *Game) event(kind string, p int, x, y float64) {
	g.events = append(g.events, game.Event{Kind: kind, Player: p, X: x, Y: y})
}

func (g *Game) Events() []game.Event { return g.events }

func (g *Game) Result() game.Result { return g.result }

// setup is what the renderer draws by, all round.  The cover isn't here,
// though it's laid out once: it's chipped and crumbles, so goes in the
// view.
type setup struct {
	W        float64 `json:"w"`
	H        float64 `json:"h"`
	Third    float64 `json:"third"`
	Cell     float64 `json:"cell"`
	BodyW    float64 `json:"bodyW"`
	Barrel   float64 `json:"barrel"`
	Slant    float64 `json:"slant"` // radians off level of an upward or downward aim
	Magazine int     `json:"magazine"`
	Reload   int     `json:"reload"` // ticks
}

func (g *Game) Setup() any {
	return setup{
		W: W, H: H, Third: Third, Cell: Cell,
		BodyW: BodyW, Barrel: Barrel, Slant: Slant,
		Magazine: Magazine, Reload: Reload,
	}
}

type view struct {
	Men     [2]Gunman  `json:"men"`
	Bullets [2]*Bullet `json:"bullets"`
	// Cover is one string per row of blocks, '#' for a standing block and
	// '.' for an empty space.
	Cover     []string `json:"cover"`
	Crumbling bool     `json:"crumbling"`
	Reach     float64  `json:"reach"` // as Game.Reach
	Down      [2]bool  `json:"down"`
}

func (g *Game) View() any {
	v := view{
		Men: g.Men, Bullets: g.Bullets, Down: g.Down,
		Crumbling: g.Tick >= CrumbleAt,
		Reach:     g.Reach(),
		Cover:     make([]string, Rows),
	}
	for r, bits := range g.Cover {
		row := make([]byte, Cols)
		for c := range row {
			row[c] = '.'
			if bits&(1<<c) != 0 {
				row[c] = '#'
			}
		}
		v.Cover[r] = string(row)
	}
	return v
}
