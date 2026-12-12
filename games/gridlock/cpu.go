package gridlock

import (
	"math"
	"math/rand/v2"

	"cybermat/game"
)

type skill struct {
	every   int // ticks between one rethink and the next
	horizon int // how many ticks ahead it plays a plan out
	turns   int // how many junctions ahead it plans moves for
	gas     bool
	miss    float64 // the chance a rethink settles on a plan at random
	// read is whether it takes the rival to make the move it has queued,
	// rather than to keep to its lane.
	read bool
	// model is whether it takes the rival to steer as it would itself,
	// for the lane with the most dots past each junction.
	model bool
	// spite is how much a dot the rival takes counts against a plan, as a
	// share of one the CPU takes.
	spite float64
}

var skills = []skill{
	game.Easy:   {every: 24, horizon: 90, turns: 1, gas: true, miss: 0.2},
	game.Normal: {every: 10, horizon: 150, turns: 2, gas: true, miss: 0.04, spite: 0.3},
	game.Hard:   {every: 5, horizon: 210, turns: 2, gas: true, read: true, model: true, miss: 0.02, spite: 0.5},
}

const (
	// rate is about how many dots a tick of driving is worth, to price
	// the time a crash costs.
	rate = Cruise / DotSpacing
	// stick is how much better another plan must look to drop the one it
	// has, so it doesn't dither between two about as good.
	stick = 0.05
)

// plan is a way to drive: the moves to make at the next junctions, and
// the gas to hold until the first of them.
type plan struct {
	want [2]int
	gas  int
}

type CPU struct {
	player int
	skill  skill
	rng    *rand.Rand
	wait   int
	plan   plan
	// at is the lane and quarter of the track the car was on when it
	// last planned, to see when it's been through a junction since.
	at [2]int
}

// newCPU is a CPU for seat player at the given skill.  It starts its
// round of rethinking at a random tick, so that two of a kind don't think
// in lockstep.
func newCPU(player, sk int, seed uint64) *CPU {
	c := &CPU{player: player, skill: skills[sk], rng: rand.New(rand.NewPCG(seed, 2))}
	c.wait = 1 + c.rng.IntN(c.skill.every)
	return c
}

// Think follows its plan, and every so often rethinks it.  Through a
// junction, the plan's next move is the one to queue.
func (c *CPU) Think(gg game.Game) game.Input {
	g := gg.(*Game)
	me := g.Cars[c.player]
	if me.Stall > 0 {
		return game.Input{}
	}
	if at := where(me); at != c.at {
		c.at = at
		c.plan.want = [2]int{c.plan.want[1], 0}
	}
	if c.wait--; c.wait <= 0 {
		c.wait = c.skill.every
		c.plan = c.choose(&g.World)
	}
	var in game.Input
	switch c.plan.gas {
	case 1:
		in.Held = game.A
	case -1:
		in.Held = game.B
	}
	switch {
	case c.plan.want[0] > me.Want:
		in.Pressed = game.Up
	case c.plan.want[0] < me.Want:
		in.Pressed = game.Down
	}
	in.Held |= in.Pressed
	return in
}

// where is the lane c is on and the quarter of it, between junctions.
func where(c Car) [2]int {
	return [2]int{c.Lane, min(int(c.S/Track[c.Lane].Quarter()), 3)}
}

// choose is the plan that plays out best from w.  It tries each way of
// taking the next junctions with its usual gas, which is full on if it
// uses the gas at all; and if any of them ends in a crash, so that it
// may come down to timing, it tries them again easing off and braking.
func (c *CPU) choose(w *World) plan {
	me := w.Cars[c.player]
	if c.rng.Float64() < c.skill.miss {
		var pl plan
		for k := range c.skill.turns {
			lane := me.Lane + pl.want[0]
			pl.want[k] = max(-1, min(1, c.rng.IntN(3)-1, Lanes-1-lane), -lane)
		}
		return pl
	}
	gases := []int{0}
	if c.skill.gas {
		gases = []int{1, 0, -1}
	}
	best, bestV := plan{}, math.Inf(-1)
	for _, gas := range gases {
		v, pl, crash := c.explore(*w, 0, plan{gas: gas}, 0)
		if v > bestV {
			best, bestV = pl, v
		}
		if !crash {
			break
		}
	}
	return best
}

// explore plays w forward from tick t of the CPU's horizon, driving by pl
// and choosing its moves from the k'th junction on, and says what the best
// of those choices is worth, what they are, and whether any of the
// choices it tried crashes.
//
// What a plan is worth is the dots it takes, less a share of those the
// rival takes, sooner counting for more; less the time lost if it
// crashes; and a little for dots left ahead at the end.  It holds its gas
// to the first junction and then cruises.  The rival is taken to keep its
// gas, and its lane after any move it has queued, if the CPU reads that,
// or the move it would make itself, if the CPU models that.
//
// Every choice of moves plays out alike up to the junction where they
// part, so it's played once to there, and then once for each way on.
func (c *CPU) explore(w World, t int, pl plan, k int) (float64, plan, bool) {
	p, q := c.player, 1-c.player
	me := &w.Cars[p]
	if k == 0 {
		me.Gas, me.Want = pl.gas, 0
		if !c.skill.read {
			w.Cars[q].Want = 0
		} else if c.skill.model && w.Cars[q].Want == 0 {
			w.Cars[q].Want = guess(&w, w.Cars[q])
		}
	}
	h := float64(c.skill.horizon)
	v := 0.0
	// Having just chosen a move, it's to make it before choosing another.
	from := t
	if k > 0 {
		from++
	}
	for ; t < c.skill.horizon; t++ {
		if _, ok := me.junction(); ok && t >= from && me.Stall == 0 && k < c.skill.turns {
			bestV, best, crashed := math.Inf(-1), pl, false
			for d := -1; d <= 1; d++ {
				if l := me.Lane + d; l < 0 || l >= Lanes {
					continue
				}
				next, npl := w, pl
				next.Cars[p].Want, npl.want[k] = d, d
				sub, spl, crash := c.explore(next, t, npl, k+1)
				if sub > bestV {
					bestV, best = sub, spl
				}
				crashed = crashed || crash
			}
			return v + bestV, best, crashed
		}
		r := w.Step()
		fade := 1 - 0.5*float64(t)/h
		v += fade * (float64(r.cars[p].got) - c.skill.spite*float64(r.cars[q].got))
		if r.crash {
			lost := float64(w.Cars[p].Stall) - c.skill.spite*float64(w.Cars[q].Stall)
			return v - fade*rate*lost + c.leaf(pl), pl, true
		}
		if c.skill.model && r.cars[q].passed {
			w.Cars[q].Want = guess(&w, w.Cars[q])
		}
		if r.cars[p].passed {
			me.Gas = 0
		}
	}
	return v + 0.5*ahead(&w, *me) + c.leaf(pl), pl, false
}

// leaf is a little for pl being the plan it had, so that it doesn't
// dither between two about as good, and less for breaking ties.
func (c *CPU) leaf(pl plan) float64 {
	v := c.rng.Float64() * 0.01
	if pl == c.plan {
		v += stick
	}
	return v
}

// ahead is how many dots are left on c's lane in the quarter of the way
// round before it.
func ahead(w *World, c Car) float64 {
	return float64(dotsAhead(w, c.Lane, c.S, c.Dir))
}

// dotsAhead is how many dots are left on lane l in the quarter of the way
// round from s, going in direction dir.
func dotsAhead(w *World, l int, s float64, dir int) int {
	ln := Track[l]
	step := ln.Len / float64(ln.Dots)
	k := int(math.Ceil(s/step - 0.5))
	if dir < 0 {
		k = int(math.Floor(s/step - 0.5))
	}
	n := 0
	for i := range ln.Dots / 4 {
		j := k + dir*i
		if w.Dots.Has(ln.First + (j%ln.Dots+ln.Dots)%ln.Dots) {
			n++
		}
	}
	return n
}

// guess is the move c would make at its next junction going for the most
// dots in the quarter past it, staying put if none is better.
func guess(w *World, c Car) int {
	q := Track[c.Lane].Quarter()
	m := math.Floor(c.S/q) + 1
	if c.Dir < 0 {
		m = math.Ceil(c.S/q) - 1
	}
	best, most := 0, -1
	for _, d := range []int{0, 1, -1} {
		l := c.Lane + d
		if l < 0 || l >= Lanes {
			continue
		}
		if n := dotsAhead(w, l, m*Track[l].Quarter(), c.Dir); n > most {
			best, most = d, n
		}
	}
	return best
}
