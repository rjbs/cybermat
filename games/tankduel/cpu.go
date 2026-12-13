package tankduel

import (
	"math"
	"math/rand/v2"

	"cybermat/game"
)

type skill struct {
	react int // ticks between fresh plans
	// trace is whether the CPU plays out each heading's shot before
	// firing.  One that doesn't just points at the other tank, off by
	// about slop radians, and fires if nothing is in the way.
	trace   bool
	slop    float64
	bounces int // ricochets a tracing CPU will try for
	// dodge is how many substeps ahead the CPU plays out the other tank's
	// shell, to get out of its way; none, it never dodges.
	dodge int
	// dodgeOdds is the chance it tries to dodge any one shell at all.
	dodgeOdds float64
}

var skills = []skill{
	game.Easy:   {react: 20, slop: 0.3},
	game.Normal: {react: 8, trace: true, bounces: 0, dodge: 40, dodgeOdds: 0.5},
	game.Hard:   {react: 3, trace: true, bounces: 1, dodge: 130, dodgeOdds: 1},
}

type CPU struct {
	player int
	skill  skill
	rng    *rand.Rand
	wait   int
	want   int  // the heading it's turning to
	shoot  bool // whether want is a shot, or just a way to go
	// stuck counts ticks spent driving without getting anywhere; backup
	// counts down a spell of reversing out of whatever caught it.
	stuck, backup int
	turn          game.Buttons
	// seen is the last of the other tank's shells the CPU has noticed,
	// and dodging whether it means to dodge that one.
	seen         *Shell
	dodging      bool
	lastX, lastY float64
}

// Think plans every few ticks.  If some heading near its own would put a
// shell on the other tank, it turns to that heading, holding still, and
// fires once it gets there.  Otherwise it drives toward the other tank
// along the shortest way around the blocks.
func (c *CPU) Think(gg game.Game) game.Input {
	g := gg.(*Game)
	me, them := g.Tanks[c.player], g.Tanks[1-c.player]
	var in game.Input
	if me.Spin > 0 {
		c.wait, c.stuck, c.backup = 0, 0, 0
		return in
	}

	if c.backup > 0 {
		c.backup--
		in.Held = game.Down | c.turn
		return in
	}

	if in, ok := c.dodge(g, me); ok {
		return in
	}

	if c.wait--; c.wait <= 0 {
		c.wait = c.skill.react/2 + c.rng.IntN(c.skill.react)
		c.plan(me, them)
	}

	diff := (c.want - me.Heading + Headings) % Headings
	switch {
	case diff == 0:
	case diff <= Headings/2:
		in.Held |= game.Right
	default:
		in.Held |= game.Left
	}

	if c.shoot {
		if diff == 0 && g.Shells[c.player] == nil && them.Spin == 0 {
			in.Held |= game.A
			in.Pressed |= game.A
		}
		c.stuck = 0
	} else if diff <= 1 || diff >= Headings-1 {
		in.Held |= game.Up
		if math.Hypot(me.X-c.lastX, me.Y-c.lastY) < DriveSpeed/4 {
			c.stuck++
		} else {
			c.stuck = 0
		}
		if c.stuck > 20 {
			c.stuck, c.backup = 0, 25
			c.turn = game.Left
			if c.rng.IntN(2) == 0 {
				c.turn = game.Right
			}
		}
	}
	c.lastX, c.lastY = me.X, me.Y
	return in
}

// plan picks the heading to turn to, and whether it's for a shot.
func (c *CPU) plan(me, them Tank) {
	c.shoot = false
	if c.skill.trace {
		// Nearest headings first, so the quickest shot wins.
		for d := range Headings/2 + 1 {
			for _, h := range []int{me.Heading + d, me.Heading - d} {
				h = (h + Headings) % Headings
				if hits(me, h, them, c.skill.bounces) {
					c.want, c.shoot = h, true
					return
				}
			}
		}
	} else if clear(me.X, me.Y, them.X, them.Y) {
		a := math.Atan2(them.Y-me.Y, them.X-me.X) + c.rng.NormFloat64()*c.skill.slop
		c.want, c.shoot = nearest(a), true
		return
	}
	x, y := route(me.X, me.Y, them.X, them.Y)
	c.want = nearest(math.Atan2(y-me.Y, x-me.X))
}

// dodge says how to get out of the way of the other tank's shell, if
// it's coming within reach in the next few substeps: across its path, to
// the side the tank is already on, forward or back if the tank faces
// across it, or else turning first to face across it.
func (c *CPU) dodge(g *Game, me Tank) (game.Input, bool) {
	var in game.Input
	s := g.Shells[1-c.player]
	if s == nil {
		return in, false
	}
	if s != c.seen {
		c.seen, c.dodging = s, c.rng.Float64() < c.skill.dodgeOdds
	}
	if !c.dodging {
		return in, false
	}
	sh := *s
	for range c.skill.dodge {
		if !sh.step(MaxBounces) {
			return in, false
		}
		if math.Hypot(sh.X-me.X, sh.Y-me.Y) >= TankR+ShellR+6 {
			continue
		}
		px, py := -sh.VY, sh.VX
		if (me.X-sh.X)*px+(me.Y-sh.Y)*py < 0 {
			px, py = -px, -py
		}
		a := Angle(me.Heading)
		switch dot := (math.Cos(a)*px + math.Sin(a)*py) / ShellSpeed; {
		case dot > 0.5:
			in.Held = game.Up
		case dot < -0.5:
			in.Held = game.Down
		default:
			// Turn toward whichever way across is nearer: forward along
			// it, or backing along it.
			d := (nearest(math.Atan2(py, px)) - me.Heading + Headings) % Headings
			if d > Headings/4 && d < 3*Headings/4 {
				d = (d + Headings/2) % Headings
			}
			in.Held = game.Right
			if d > Headings/2 {
				in.Held = game.Left
			}
		}
		return in, true
	}
	return in, false
}

// nearest is the heading closest to angle a.
func nearest(a float64) int {
	h := int(math.Round(a / (2 * math.Pi / Headings)))
	return (h%Headings + Headings) % Headings
}

// hits says whether a shell fired now from tank `from` on heading h would
// strike a tank standing where `at` is, ricocheting at most bounces times.
// It aims for a little inside the tank, to allow for a target on the move.
func hits(from Tank, h int, at Tank, bounces int) bool {
	s := newShell(from.X, from.Y, h)
	for range ShellLife * substeps {
		if !s.step(bounces) {
			return false
		}
		if math.Hypot(s.X-at.X, s.Y-at.Y) < TankR+ShellR-4 {
			return true
		}
	}
	return false
}

// clear says whether a shell could pass straight from (x0, y0) to (x1, y1).
func clear(x0, y0, x1, y1 float64) bool {
	d := math.Hypot(x1-x0, y1-y0)
	for i := 0.0; i < d; i += 4 {
		if touches(x0+(x1-x0)*i/d, y0+(y1-y0)*i/d, ShellR) {
			return false
		}
	}
	return true
}

// The arena is laid out as a grid for route finding.  A cell is open if a
// tank could sit at its center with a little room to spare.
const (
	cell       = 20.0
	cols, rows = int(W / cell), int(H / cell)
)

var open = func() (o [cols * rows]bool) {
	for i := range o {
		x, y := center(i)
		o[i] = !touches(x, y, TankR+2)
	}
	return o
}()

func center(i int) (float64, float64) {
	return (float64(i%cols) + 0.5) * cell, (float64(i/cols) + 0.5) * cell
}

func cellAt(x, y float64) int {
	cx := max(0, min(cols-1, int(x/cell)))
	cy := max(0, min(rows-1, int(y/cell)))
	return cy*cols + cx
}

// route is a point to steer for on the way from (x0, y0) to (x1, y1).  It
// floods outward from the goal over open cells, then walks downhill from
// the start for a few cells and aims at where it ends up, which keeps the
// steering steady despite the tank's coarse headings.
func route(x0, y0, x1, y1 float64) (float64, float64) {
	var dist [cols * rows]int
	for i := range dist {
		dist[i] = -1
	}
	goal := cellAt(x1, y1)
	dist[goal] = 0
	queue := []int{goal}
	for len(queue) > 0 {
		i := queue[0]
		queue = queue[1:]
		for _, j := range neighbors(i) {
			if open[j] && dist[j] < 0 {
				dist[j] = dist[i] + 1
				queue = append(queue, j)
			}
		}
	}

	// The tank may stand in a cell that isn't open, hard against a wall,
	// so the walk starts from whichever neighbor is best.
	at := cellAt(x0, y0)
	for range 4 {
		best := at
		for _, j := range neighbors(at) {
			if dist[j] >= 0 && (dist[best] < 0 || dist[j] < dist[best]) {
				best = j
			}
		}
		if best == at {
			break
		}
		at = best
	}
	if dist[at] <= 0 {
		return x1, y1
	}
	return center(at)
}

// neighbors are the cells around cell i, diagonals included.  A diagonal
// counts only if both cells beside it are open, so routes don't cut
// corners.
func neighbors(i int) []int {
	cx, cy := i%cols, i/cols
	ok := func(x, y int) bool { return x >= 0 && x < cols && y >= 0 && y < rows }
	var ns []int
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			x, y := cx+dx, cy+dy
			if (dx == 0 && dy == 0) || !ok(x, y) {
				continue
			}
			if dx != 0 && dy != 0 && !(open[cy*cols+x] && open[y*cols+cx]) {
				continue
			}
			ns = append(ns, y*cols+x)
		}
	}
	return ns
}
