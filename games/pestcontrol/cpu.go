package pestcontrol

import (
	"math"
	"math/rand/v2"

	"cybermat/game"
)

type skill struct {
	react int     // ticks between fresh choices of what to go after
	miss  float64 // standard deviation of where it stands to bump a pest
	lead  float64 // how many ticks ahead it reckons a pest's walk, to meet it
	// danger is how near an upright pest may come along its level before
	// it runs from it.
	danger float64
	// pulse is how many pests must be standing in the arena before it goes
	// for the pulse block.
	pulse  int
	timing bool    // whether it waits for a hopper to be down before bumping
	vault  bool    // whether it jumps pests coming at it that are in its way
	foe    bool    // whether it bumps the other player when it's overhead
	idle   float64 // the chance, at each choice, that it dawdles instead
}

var skills = []skill{
	game.Easy:   {react: 30, miss: 16, lead: 0, danger: 60, pulse: 7, idle: 0.35},
	game.Normal: {react: 12, miss: 6, lead: 6, danger: 100, pulse: 5, timing: true, vault: true, idle: 0.08},
	game.Hard:   {react: 5, miss: 2, lead: 8, danger: 120, pulse: 4, timing: true, vault: true, foe: true},
}

// What a CPU can be after.
const (
	home   = iota // nothing better to do: back to its start
	kick          // a flipped pest, to kick it
	strike        // an upright pest on the ledge above, to bump it
	pulse         // the pulse block
)

type goal struct {
	kind int
	id   int // the pest, for a kick or a strike
}

type CPU struct {
	player int
	skill  skill
	rng    *rand.Rand
	wait   int
	goal   goal
	err    float64 // how far off it stands to bump, this time
	air    int     // which way it steers while in the air
}

// Think goes after the best thing on offer, chosen afresh every few
// ticks: a flipped pest it can reach before it rights itself, or else an
// upright pest on a ledge it can get under, or the pulse block when the
// arena is crowded.  On the way it runs from upright pests coming at it.
// A jump is planned on the ground, and it holds the way it jumped until
// it comes down.
func (c *CPU) Think(gg game.Game) game.Input {
	g := gg.(*Game)
	me := g.Players[c.player]
	var in game.Input
	if me.Down > 0 || me.Stun > 0 {
		c.wait = 0
		return in
	}
	if me.On < 0 {
		hold(&in, c.air)
		return in
	}
	c.air = 0
	if c.wait--; c.wait <= 0 || !c.valid(g) {
		c.wait = c.skill.react
		c.choose(g, me)
	}
	steer, jump, air := c.pursue(g, me)
	if s, j, a, ok := c.dodge(g, me, steer); ok {
		steer, jump, air = s, j, a
	}
	if !jump && c.skill.foe && c.overhead(g, me) {
		steer, jump, air = 0, true, 0
	}
	hold(&in, steer)
	if jump {
		in.Held |= game.A
		in.Pressed |= game.A
		c.air = air
	}
	return in
}

func hold(in *game.Input, steer int) {
	switch {
	case steer < 0:
		in.Held |= game.Left
	case steer > 0:
		in.Held |= game.Right
	}
}

func find(g *Game, id int) (Pest, bool) {
	for _, pe := range g.Pests {
		if pe.ID == id && !pe.Kicked {
			return pe, true
		}
	}
	return Pest{}, false
}

// valid says whether what the CPU is after is still there to be had.
func (c *CPU) valid(g *Game) bool {
	switch c.goal.kind {
	case kick:
		pe, ok := find(g, c.goal.id)
		return ok && pe.Flip > 0
	case strike:
		pe, ok := find(g, c.goal.id)
		return ok && pe.Flip == 0
	case pulse:
		return g.Uses > 0
	}
	return true
}

// resting is the ledge a pest stands on, or will come down on.
func resting(pe Pest) int {
	if pe.On >= 0 {
		return pe.On
	}
	return below(pe.X, pe.Y-1)
}

// beneath is the ledge a player would stand on to bump a pest on ledge s
// at x, or -1 if there's none near enough below.
func beneath(s int, x float64) int {
	if s < 0 || s == Floor {
		return -1
	}
	u := below(x, Ledges[s].Y)
	if u < 0 || Ledges[u].Y-Ledges[s].Y > ClimbReach {
		return -1
	}
	return u
}

func (c *CPU) choose(g *Game, me Player) {
	c.goal = goal{kind: home}
	c.err = c.rng.NormFloat64() * c.skill.miss
	if c.rng.Float64() < c.skill.idle {
		return
	}
	best := math.Inf(1)
	for _, pe := range g.Pests {
		s := resting(pe)
		if pe.Kicked || pe.Flip == 0 || s < 0 {
			continue
		}
		cost, _, ok := route(me.On, me.X, s, pe.X)
		if ok && cost/RunMax < float64(pe.Flip) && cost < best {
			best, c.goal = cost, goal{kick, pe.ID}
		}
	}
	if c.goal.kind == kick {
		return
	}
	standing := 0
	for _, pe := range g.Pests {
		if pe.Kicked || pe.Flip > 0 {
			continue
		}
		if pe.On >= 0 {
			standing++
		}
		u := beneath(resting(pe), pe.X)
		if u < 0 {
			continue
		}
		cost, _, ok := route(me.On, me.X, u, pe.X)
		if ok && cost < best {
			best, c.goal = cost, goal{strike, pe.ID}
		}
	}
	if g.Uses > 0 && standing >= c.skill.pulse {
		mid := (Block.X0 + Block.X1) / 2
		if cost, _, ok := route(me.On, me.X, Floor, mid); ok && cost < best+200 {
			c.goal = goal{kind: pulse}
		}
	}
}

// pursue is how the CPU makes for its goal: by route to the surface it
// has to be on, then along it to the spot, and a jump when it's there and
// the moment is right.
func (c *CPU) pursue(g *Game, me Player) (steer int, jump bool, air int) {
	var s int
	var x float64
	var pe Pest
	switch c.goal.kind {
	case home:
		s, x = Floor, Spawn(c.player).X
	case pulse:
		s, x = Floor, (Block.X0+Block.X1)/2
	case kick:
		pe, _ = find(g, c.goal.id)
		s, x = resting(pe), pe.X
	case strike:
		pe, _ = find(g, c.goal.id)
		s = beneath(resting(pe), pe.X)
		x = pe.X + pe.VX*c.skill.lead + c.err
	}
	if s < 0 {
		c.wait = 0
		return 0, false, 0
	}
	if me.On != s {
		_, l, ok := route(me.On, me.X, s, x)
		if !ok || l == nil {
			c.wait = 0
			return 0, false, 0
		}
		return follow(g, me, l)
	}

	dx := x - me.X
	if s == Floor {
		dx = Across(me.X, x)
	}
	switch c.goal.kind {
	case home:
		if math.Abs(dx) > 24 {
			steer = sign(dx)
		}
	case kick:
		steer = sign(dx)
	case strike, pulse:
		if math.Abs(dx) > 6 {
			return sign(dx), false, 0
		}
		ready := math.Abs(me.VX) < 1.6
		if c.goal.kind == strike {
			ready = ready && pe.On >= 0
			if pe.Kind == Hopper && c.skill.timing {
				ready = ready && pe.Rest >= 8
			}
		}
		return 0, ready, 0
	}
	return steer, false, 0
}

// follow is how to take leg l from where the player stands.  To climb,
// it goes out into the gap to the run-up, turns, and runs at the edge,
// jumping at the takeoff point if it's up to speed and there's no
// upright pest where it would come down; anywhere else short of the
// run-up, it heads back out.
func follow(g *Game, me Player, l *leg) (steer int, jump bool, air int) {
	if l.kind == walkOff {
		return sign(l.at + float64(l.dir)*30 - me.X), false, 0
	}
	out := float64(-l.dir) * (me.X - l.edge)
	switch {
	case out >= Runup-6:
		return l.dir, false, 0
	case out >= Takeoff-4 && float64(l.dir)*me.VX > 2:
		if out <= Takeoff+6 && clear(g, l) {
			return l.dir, true, l.dir
		}
		return l.dir, false, 0
	}
	return -l.dir, false, 0
}

// clear says whether there's no upright pest on the ledge a climb comes
// down on, between its edge and where it lands.
func clear(g *Game, l *leg) bool {
	lo, hi := min(l.edge, l.land)-PestW, max(l.edge, l.land)+PestW
	for _, pe := range g.Pests {
		if !pe.Kicked && pe.Flip == 0 && resting(pe) == l.to && pe.X > lo && pe.X < hi {
			return false
		}
	}
	return true
}

// dodge is how the CPU keeps clear of upright pests, given the way it
// means to go: it runs from one coming at it along its level, or dropping
// toward it from above.  If it means to go past one coming at it, and
// it's skilled enough, it runs at it and jumps over it instead, when it's
// near enough to clear it.  ok is false if nothing threatens.
func (c *CPU) dodge(g *Game, me Player, want int) (steer int, jump bool, air int, ok bool) {
	if me.Shield > 0 {
		return 0, false, 0, false
	}
	level, drop := math.Inf(1), math.Inf(1)
	var foe Pest
	var land float64
	for _, pe := range g.Pests {
		if pe.Kicked || pe.Flip > 0 {
			continue
		}
		dx := Across(me.X, pe.X)
		up := me.Y - pe.Y
		if up > -12 && up < 45 {
			coming := float64(pe.Face)*dx < 0
			if d := math.Abs(dx); d < c.skill.danger && (coming || d < PestW) && d < level {
				level, foe = d, pe
			}
			continue
		}
		if up < 45 || up > 2*ClimbReach {
			continue
		}
		x, ok := landing(pe, me.Y)
		if d := math.Abs(Across(me.X, x)); ok && d < 44 && d < drop {
			drop, land = d, x
		}
	}
	switch {
	case !math.IsInf(drop, 1) && drop <= level:
		return -sign(Across(me.X, land)), false, 0, true
	case math.IsInf(level, 1):
		return 0, false, 0, false
	}
	dx := Across(me.X, foe.X)
	toward := sign(dx)
	if toward == 0 {
		return -me.Face, false, 0, true
	}
	if c.skill.vault && want == toward {
		// Under a ledge, a jump is cut short and is in the air for
		// about 24 ticks, only clear of a pest from the second on; it
		// has to cover twice the reach between them in that time.
		speed := float64(toward) * me.VX
		closing := float64(toward) * (me.VX - foe.VX)
		lo, hi := 24+2*closing, 22*closing-21
		switch {
		case speed >= 2.4 && level >= lo && level <= hi:
			return toward, true, toward, true
		case level > 50 || speed >= 2.4 && level > hi:
			return toward, false, 0, true
		}
	}
	return -toward, false, 0, true
}

// landing is about where a pest above will come down at height y: where it
// will if it's falling now, or where it will once it walks off the end
// of its ledge, if it's near.  ok is false if it won't, soon.
func landing(pe Pest, y float64) (x float64, ok bool) {
	x, vx := pe.X, pe.VX
	if pe.On >= 0 {
		l := Ledges[pe.On]
		end := l.X0
		if pe.Face > 0 {
			end = l.X1
		}
		if end <= 0 || end >= W || math.Abs(end-pe.X) > 80 {
			return 0, false
		}
		x, vx = end, float64(pe.Face)*pe.Speed()
	}
	// The time t to fall the rest of the way, from y-pe.Y = vy t + g t²/2.
	h := y - pe.Y
	t := (-pe.VY + math.Sqrt(pe.VY*pe.VY+2*Gravity*max(0, h))) / Gravity
	return wrap(x + vx*t), true
}

// overhead says whether the other player is standing on the ledge just
// above, where a jump would bump them.
func (c *CPU) overhead(g *Game, me Player) bool {
	them := g.Players[1-c.player]
	if them.Down > 0 || them.Shield > 0 || them.Stun > 0 || them.On < 0 || them.On == BlockAt {
		return false
	}
	return beneath(them.On, them.X) == me.On && math.Abs(Across(me.X, them.X)) < BumpReach-10
}

func sign(x float64) int {
	switch {
	case x < 0:
		return -1
	case x > 0:
		return 1
	}
	return 0
}
