package engine

import "math/rand/v2"

// Kind names a circuit element.  Every element lives in one stage of a
// side's wiring and connects rows on that stage's input boundary (From) to
// rows on its output boundary (To).
type Kind string

const (
	Wire   Kind = "wire"
	Invert Kind = "invert" // delivers the opponent's color
	Latch  Kind = "latch"  // once powered, stays powered for the round
	Dead   Kind = "dead"   // swallows its input
	Fork   Kind = "fork"   // one input, two outputs
	And    Kind = "and"    // two inputs, both needed, one output
)

type Element struct {
	Kind Kind  `json:"kind"`
	From []int `json:"from"`
	To   []int `json:"to"`
}

func WireAt(r int) Element   { return Element{Wire, []int{r}, []int{r}} }
func InvertAt(r int) Element { return Element{Invert, []int{r}, []int{r}} }
func LatchAt(r int) Element  { return Element{Latch, []int{r}, []int{r}} }
func DeadAt(r int) Element   { return Element{Dead, []int{r}, []int{}} }
func ForkAt(r, from int) Element {
	return Element{Fork, []int{from}, []int{r, r + 1}}
}
func AndAt(r, to int) Element {
	return Element{And, []int{r, r + 1}, []int{to}}
}

// Layout is one side's wiring: Stages[b] holds the elements between
// boundary b and boundary b+1.  Boundary 0 is the side's edge, where pulses
// are fired; boundary len(Stages) is the center column.
type Layout struct {
	Stages [][]Element `json:"stages"`
}

// Power is a bitmask carried along a wire: Own for the wiring side's color,
// Theirs for the opponent's (after an inverter).
type Power = uint8

const (
	Own    Power = 1
	Theirs Power = 2
)

func swap(m Power) Power { return (m&Own)<<1 | (m&Theirs)>>1 }

// transfer carries power across one stage.  latched holds the stage's latch
// state, which is updated in place.
func transfer(stage []Element, in [Rows]Power, latched *[Rows]Power) (out [Rows]Power) {
	for _, el := range stage {
		switch el.Kind {
		case Wire:
			out[el.To[0]] |= in[el.From[0]]
		case Invert:
			out[el.To[0]] |= swap(in[el.From[0]])
		case Latch:
			r := el.From[0]
			latched[r] |= in[r]
			out[el.To[0]] |= latched[r]
		case Fork:
			for _, to := range el.To {
				out[to] |= in[el.From[0]]
			}
		case And:
			out[el.To[0]] |= in[el.From[0]] & in[el.From[1]]
		}
	}
	return out
}

// Propagate carries power from the edge to the center with no travel time,
// as if every source were held on forever.  It's for analysis (layout
// quality, CPU planning), not for play.  It starts from the given latch
// state and also returns the latch state that results.
func (l Layout) Propagate(sources [Rows]Power, latched [Stages][Rows]Power) ([Stages + 1][Rows]Power, [Stages][Rows]Power) {
	var bounds [Stages + 1][Rows]Power
	bounds[0] = sources
	for b, stage := range l.Stages {
		bounds[b+1] = transfer(stage, bounds[b], &latched[b])
	}
	return bounds, latched
}

// Wirings maps each named wiring density to a scale on how often anything
// but a plain wire is placed.  At 1, roughly two rows in five get a feature
// at each stage; at "simple", most rows get at most one across the board.
var Wirings = map[string]float64{
	"simple": 0.3,
	"normal": 0.6,
	"busy":   1.0,
}

const DefaultWiring = "simple"

// generateLayout builds random wiring, stage by stage.  It tracks which rows
// carry a wire at each boundary (so nothing starts from nowhere) and which
// rows have passed an inverter (so that no AND gate ever receives an
// inverted input, which would leave its output color ambiguous).
func generateLayout(rng *rand.Rand, density float64) Layout {
	for {
		l := Layout{}
		var live, tainted [Rows]bool
		for r := range live {
			live[r] = true
		}

		for b := 0; b < Stages; b++ {
			var stage []Element
			var nextLive, nextTainted [Rows]bool
			put := func(el Element, taint bool) {
				stage = append(stage, el)
				for _, to := range el.To {
					nextLive[to] = true
					nextTainted[to] = taint
				}
			}

			for r := 0; r < Rows; {
				pair := r+1 < Rows

				// Each applicable element claims its share of the roll in
				// turn; whatever's left over is a plain wire.
				roll, acc := rng.Float64(), 0.0
				chance := func(p float64, applies bool) bool {
					if !applies {
						return false
					}
					acc += p * density
					return roll < acc
				}

				if !live[r] {
					if chance(0.25, pair && live[r+1]) {
						put(ForkAt(r, r+1), tainted[r+1])
						r += 2
					} else {
						r++
					}
					continue
				}

				switch {
				case chance(0.20, pair && !live[r+1]):
					put(ForkAt(r, r), tainted[r])
					r += 2
				case chance(0.12, pair && live[r+1] && !tainted[r] && !tainted[r+1]):
					put(AndAt(r, r+rng.IntN(2)), false)
					r += 2
				case chance(0.07, b > 0):
					put(DeadAt(r), false)
					r++
				case chance(0.05, true):
					put(LatchAt(r), tainted[r])
					r++
				case chance(0.07, true):
					put(InvertAt(r), true)
					r++
				default:
					put(WireAt(r), tainted[r])
					r++
				}
			}
			l.Stages = append(l.Stages, stage)
			live, tainted = nextLive, nextTainted
		}

		if l.usefulCells() >= 7 {
			return l
		}
	}
}

// usefulCells counts the center cells this side could ever paint its own
// color.  A side with too few makes for a dull round.
func (l Layout) usefulCells() int {
	var all [Rows]Power
	for r := range all {
		all[r] = Own
	}
	bounds, _ := l.Propagate(all, [Stages][Rows]Power{})
	center := bounds[Stages]
	n := 0
	for _, m := range center {
		if m&Own != 0 {
			n++
		}
	}
	return n
}
