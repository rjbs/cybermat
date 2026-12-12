package gravitywell

import (
	"math"
	"math/rand/v2"
	"slices"

	"cybermat/game"
)

type skill struct {
	react int // ticks between fresh plans
	// lead is whether the CPU plays out each heading's torpedo, gravity
	// and all, against where the other ship is going.  One that doesn't
	// just points at the other ship and fires once it's near.
	lead bool
	// dodge is whether it watches the other ship's torpedoes, as well as
	// the star, for what it must steer clear of.
	dodge bool
	slop  float64 // standard deviation of its aim, in radians
	look  int     // ticks ahead it watches its own course for danger
	// chase is whether it burns toward a ship far off, so long as it has
	// more than reserve fuel left; what's below is kept for escapes.
	chase   bool
	reserve int
}

var skills = []skill{
	game.Easy:   {react: 16, slop: 0.12, look: 60},
	game.Normal: {react: 10, lead: true, dodge: true, slop: 0.06, look: 90, chase: true, reserve: 70},
	game.Hard:   {react: 4, lead: true, dodge: true, slop: 0, look: 120, chase: true, reserve: 50},
}

// What a CPU means to do once it's turned to the heading it wants.
const (
	idle = iota
	shoot
	burn
)

const (
	margin     = 10.0  // the least room a CPU likes between itself and danger
	maxWait    = 40    // the most ticks a CPU will spend turning for a shot
	headings   = 32    // the headings a CPU considers for shots and escapes
	chaseAt    = 300.0 // how far off the other ship must be for a CPU to chase it
	nearShot   = 280.0 // how near a CPU that doesn't lead waits for
	escapeFuel = 45    // the most fuel a CPU spends on one escape
)

type CPU struct {
	player int
	skill  skill
	rng    *rand.Rand
	wait   int
	want   float64 // the heading it's turning to
	act    int     // what it means to do there
}

// Think plans every few ticks.  If the ship's course takes it into the
// star or into a torpedo it has seen coming, it turns and burns whichever
// way gets it clearest.  Otherwise, if some heading will put a torpedo on
// the other ship, it turns to that heading and fires.  Otherwise it faces
// the other ship, and burns toward it if it's far off and fuel allows.
func (c *CPU) Think(gg game.Game) game.Input {
	g := gg.(*Game)
	me := g.Ships[c.player]
	var in game.Input
	if me.Dead || g.Ships[1-c.player].Dead {
		return in
	}
	if c.wait--; c.wait <= 0 {
		c.wait = c.skill.react/2 + c.rng.IntN(c.skill.react)
		c.plan(g)
	}

	diff := math.Remainder(c.want-me.Angle, 2*math.Pi)
	switch {
	case diff > Turn/2:
		in.Held |= game.Right
	case diff < -Turn/2:
		in.Held |= game.Left
	}
	switch c.act {
	case burn:
		if math.Abs(diff) < 0.35 {
			in.Held |= game.Up
		}
	case shoot:
		if math.Abs(diff) <= Turn/2 && me.cool == 0 && me.Torps > 0 {
			in.Held |= game.A
			in.Pressed |= game.A
			c.act, c.wait = idle, 1
		}
	}
	return in
}

// plan picks the heading to turn to, and what to do there.
func (c *CPU) plan(g *Game) {
	me, them := g.Ships[c.player], g.Ships[1-c.player]
	c.act = idle

	var threats []Torp
	if c.skill.dodge {
		for _, t := range g.Torps {
			if t.Owner != c.player {
				threats = append(threats, t)
			}
		}
	}
	if me.Fuel > 0 {
		if room := clearance(me, threats, g.Tick, c.skill.look, idle, 0); room < margin {
			if h, better := escape(me, threats, g.Tick, c.skill.look); better > room {
				c.want, c.act = h, burn
				return
			}
		}
	}

	dx, dy := gap(me.X, them.X, W), gap(me.Y, them.Y, H)
	toward := math.Atan2(dy, dx)
	if me.Torps > 0 {
		var h float64
		ok := false
		if c.skill.lead {
			h, ok = aim(me, them, g.Tick)
		} else if math.Hypot(dx, dy) < nearShot {
			h, ok = toward, true
		}
		if ok {
			c.want, c.act = h+c.rng.NormFloat64()*c.skill.slop, shoot
			return
		}
	}

	c.want = toward
	if c.skill.chase && me.Fuel > c.skill.reserve && math.Hypot(dx, dy) > chaseAt {
		// Burn only if not already closing on them.
		closing := -((them.VX-me.VX)*dx + (them.VY-me.VY)*dy) / math.Hypot(dx, dy)
		if closing < 0.5 {
			c.act = burn
		}
	}
}

// clearance plays out ship s's course for ticks from tick, turning to
// heading h and burning once it's nearly there if act is burn, and
// returns the least room it has on the way between itself and the star
// or any of the torpedoes in threats, coasting as they are.  Below zero,
// the ship is lost.
func clearance(s Ship, threats []Torp, tick, ticks, act int, h float64) float64 {
	threats = slices.Clone(threats)
	least := math.Inf(1)
	for t := 1; t <= ticks; t++ {
		var ax, ay float64
		if act == burn {
			diff := math.Remainder(h-s.Angle, 2*math.Pi)
			s.Angle += max(-Turn, min(Turn, diff))
			if s.Fuel > 0 && math.Abs(diff) < 0.35 {
				s.Fuel--
				ax, ay = Thrust*math.Cos(s.Angle), Thrust*math.Sin(s.Angle)
			}
		}
		gm, reach := Pull(tick+t), Reach(tick+t)
		for range substeps {
			s.drift(gm, ax, ay)
			least = min(least, fromStar(s.X, s.Y)-reach-ShipR)
		}
		for i := range threats {
			tp := &threats[i]
			if tp.Life < t {
				continue
			}
			tp.fall(gm)
			least = min(least, apart(s.X, s.Y, tp.X, tp.Y)-ShipR-TorpR)
		}
		if least < 0 {
			break
		}
	}
	return least
}

// escape is the heading to burn toward to keep ship s furthest from the
// star and the threats over the next ticks, and the least room that
// leaves it.  It burns no more than escapeFuel, so as not to spend
// everything on one escape.
func escape(s Ship, threats []Torp, tick, ticks int) (float64, float64) {
	s.Fuel = min(s.Fuel, escapeFuel)
	best, room := 0.0, math.Inf(-1)
	for i := range headings {
		h := float64(i) * 2 * math.Pi / headings
		if r := clearance(s, threats, tick, ticks, burn, h); r > room {
			best, room = h, r
		}
	}
	return best, room
}

// aim finds a heading from which a torpedo fired from ship me will strike
// ship them, both coasting as they are, and says whether there's one.
// Of those, it takes the one it can turn to and fire from soonest.  It
// aims for a little inside the other ship, to allow for its moving.
func aim(me, them Ship, tick int) (float64, bool) {
	// Where each ship will be, tick by tick, if neither does anything.
	mine := make([]Ship, maxWait+1)
	theirs := make([]Body, maxWait+TorpLife+1)
	mine[0], theirs[0] = me, them.Body
	for t := 1; t < len(theirs); t++ {
		gm := Pull(tick + t)
		if t < len(mine) {
			mine[t] = mine[t-1]
			mine[t].fall(gm)
		}
		theirs[t] = theirs[t-1]
		theirs[t].fall(gm)
	}

	type option struct {
		h    float64
		wait int
	}
	var options []option
	for i := range headings {
		h := float64(i) * 2 * math.Pi / headings
		diff := math.Abs(math.Remainder(h-me.Angle, 2*math.Pi))
		wait := max(int(math.Ceil(diff/Turn)), me.cool)
		if wait <= maxWait {
			options = append(options, option{h, wait})
		}
	}
	slices.SortStableFunc(options, func(a, b option) int { return a.wait - b.wait })

	for _, o := range options {
		torp := launch(mine[o.wait], o.h)
		for t := o.wait + 1; t <= o.wait+TorpLife; t++ {
			torp.fall(Pull(tick + t))
			if fromStar(torp.X, torp.Y) < Reach(tick+t) {
				break
			}
			if apart(torp.X, torp.Y, theirs[t].X, theirs[t].Y) < ShipR+TorpR-3 {
				return o.h, true
			}
		}
	}
	return 0, false
}
