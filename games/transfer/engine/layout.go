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
	Fork   Kind = "fork"   // middle input of three rows, outer two outputs
	And    Kind = "and"    // outer two inputs of three rows, both needed; middle output
)

// Forks and AND gates span three rows and leave the middle one dead on
// the far side: a fork's middle output and an AND gate's middle input
// connect to nothing.  Stubs lists the rows whose incoming wires run into
// the gate and end there.
type Element struct {
	Kind  Kind  `json:"kind"`
	From  []int `json:"from"`
	To    []int `json:"to"`
	Stubs []int `json:"stubs,omitempty"`
}

func WireAt(r int) Element   { return Element{Kind: Wire, From: []int{r}, To: []int{r}} }
func InvertAt(r int) Element { return Element{Kind: Invert, From: []int{r}, To: []int{r}} }
func LatchAt(r int) Element  { return Element{Kind: Latch, From: []int{r}, To: []int{r}} }
func DeadAt(r int) Element   { return Element{Kind: Dead, From: []int{r}, To: []int{}} }
func ForkAt(mid int, stubs ...int) Element {
	return Element{Fork, []int{mid}, []int{mid - 1, mid + 1}, stubs}
}
func AndAt(mid int, stubs ...int) Element {
	return Element{And, []int{mid - 1, mid + 1}, []int{mid}, stubs}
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

			// stubs lists those of the given rows that carry a wire, which
			// will end at a gate.
			stubs := func(rows ...int) []int {
				var s []int
				for _, r := range rows {
					if live[r] {
						s = append(s, r)
					}
				}
				return s
			}

			for r := 0; r < Rows; {
				// A gate spans rows r through r+2, with r+1 in the middle.
				gate := r+2 < Rows
				mid := r + 1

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

				// A fork ends any wires on its outer rows, so it is only
				// placed where at least one of them is empty: otherwise it
				// would trade two live rows for two.
				if chance(0.22, gate && live[mid] && !(live[r] && live[r+2])) {
					put(ForkAt(mid, stubs(r, r+2)...), tainted[mid])
					r += 3
					continue
				}
				if !live[r] {
					r++
					continue
				}

				switch {
				case chance(0.12, gate && live[r+2] && !tainted[r] && !tainted[r+2]):
					put(AndAt(mid, stubs(mid)...), false)
					r += 3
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
