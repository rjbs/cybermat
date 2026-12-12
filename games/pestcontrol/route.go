package pestcontrol

import "math"

// A CPU finds its way around the arena by legs: walking off the end of a
// surface, to fall to the one below or step across the wrap to the one
// beside it, or climbing to a ledge above by jumping up through the gap
// beside it.  The surfaces are the ledges and the pulse block, by index.
const (
	walkOff = iota
	climb
)

// For a climb, a player runs at the gap's edge from Runup out, and jumps
// at Takeoff out: near enough the edge to sail over it, far enough out
// that its head doesn't strike the ledge on the way up.
const (
	Runup   = 64.0
	Takeoff = 30.0
	// ClimbReach is the highest a ledge can be above a player for it to
	// climb there in one jump.
	ClimbReach = 125.0
)

// leg is one step of a route, from surface `from` to surface `to`.  For a
// walk off, the player walks past at in the direction dir.  For a climb,
// it runs toward edge, the end of the ledge above, in the direction dir,
// starting from at.  land is about where it ends up.
type leg struct {
	kind     int
	from, to int
	at       float64
	dir      int
	edge     float64
	land     float64
	cost     float64 // in units walked, or what the leg is worth as much as
}

// The legs are fixed by the arena, so they're worked out once.
var legs = findLegs()

func surfaceAt(i int) Ledge {
	if i == BlockAt {
		return Block
	}
	return Ledges[i]
}

func findLegs() []leg {
	var out []leg
	n := BlockAt + 1
	for a := range n {
		la := surfaceAt(a)
		for _, end := range []struct {
			x   float64
			dir int
		}{{la.X0, -1}, {la.X1, 1}} {
			if (end.dir < 0 && la.X0 <= 0) || (end.dir > 0 && la.X1 >= W) {
				b := -1
				for i, l := range Ledges {
					if l.Y == la.Y && l.covers(wrap(end.x+float64(end.dir))) {
						b = i
					}
				}
				if b >= 0 && b != a {
					out = append(out, leg{kind: walkOff, from: a, to: b, at: end.x, dir: end.dir,
						land: wrap(end.x + float64(end.dir)), cost: 10})
				}
				continue
			}
			lx := end.x + float64(end.dir)*36
			if b := below(lx, la.Y); b >= 0 {
				out = append(out, leg{kind: walkOff, from: a, to: b, at: end.x, dir: end.dir, land: lx, cost: 40})
			}
		}
		for b, lb := range Ledges {
			if lb.Y >= la.Y || la.Y-lb.Y > ClimbReach {
				continue
			}
			for _, end := range []struct {
				x   float64
				gap int
			}{{lb.X0, -1}, {lb.X1, 1}} {
				if end.x <= 0 || end.x >= W {
					continue
				}
				start := end.x + float64(end.gap)*Runup
				off := end.x + float64(end.gap)*Takeoff
				if !la.covers(start) || !la.covers(off) || below(off, lb.Y-1) != a && a != BlockAt {
					continue
				}
				out = append(out, leg{kind: climb, from: a, to: b, at: start, dir: -end.gap, edge: end.x,
					land: end.x - float64(end.gap)*90, cost: 120})
			}
		}
	}
	return out
}

// below is the ledge something falling at x from y lands on first, or -1.
func below(x, y float64) int {
	best := -1
	for i, l := range Ledges {
		if l.Y > y && l.covers(x) && (best < 0 || l.Y < Ledges[best].Y) {
			best = i
		}
	}
	return best
}

// walk is how far it is along surface s from x to x2: across the wrap on
// the floor, which runs all the way round, and straight on anything else.
func walk(s int, x, x2 float64) float64 {
	if s == Floor {
		return math.Abs(Across(x, x2))
	}
	return math.Abs(x2 - x)
}

// route finds the cheapest way from x on surface s to x2 on surface s2,
// and returns its cost and its first leg; first is nil if s is s2 and the
// player need only walk.  ok is false if there's no way at all.
//
// It relaxes every leg until nothing improves, which a handful of
// surfaces makes cheap, taking where each surface is reached to be where
// the best way there lands.
func route(s int, x float64, s2 int, x2 float64) (cost float64, first *leg, ok bool) {
	n := BlockAt + 1
	dist := make([]float64, n)
	at := make([]float64, n)
	via := make([]*leg, n)
	for i := range dist {
		dist[i] = math.Inf(1)
	}
	dist[s], at[s] = 0, x
	for changed, rounds := true, 0; changed && rounds < 4*n; rounds++ {
		changed = false
		for i := range legs {
			l := &legs[i]
			if math.IsInf(dist[l.from], 1) {
				continue
			}
			d := dist[l.from] + walk(l.from, at[l.from], l.at) + l.cost
			if d < dist[l.to] {
				dist[l.to], at[l.to] = d, l.land
				via[l.to] = via[l.from]
				if l.from == s {
					via[l.to] = l
				}
				changed = true
			}
		}
	}
	if math.IsInf(dist[s2], 1) {
		return 0, nil, false
	}
	return dist[s2] + walk(s2, at[s2], x2), via[s2], true
}
