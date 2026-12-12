// Package engine holds the rules of the circuit duel.  It is deterministic:
// a game built from the same seed and given the same commands at the same
// ticks will always end up in the same state.
//
// Board sides: side 0 is on the left and plays color 0; side 1 is on the right
// and plays color 1.  Players choose sides, so "player" and "side" differ.
package engine

import "math/rand/v2"

const (
	Rows   = 12
	Stages = 4
	TickHz = 30

	StageDelay  = 4   // ticks for a pulse to cross one stage
	PulseTicks  = 75  // how long a pulse powers any given point
	MoveTicks   = 3   // a cursor moves at most one row this often
	ChooseTicks = 150 // time to pick a side
	RoundTicks  = 360
	MaxQueued   = 3 // fire commands waiting for the cursor to arrive
)

type Phase string

const (
	Choose Phase = "choose"
	Play   Phase = "play"
	Done   Phase = "done"
)

type Pulse struct {
	Row  int `json:"row"`
	Tick int `json:"tick"`
}

type Side struct {
	Cursor int
	Shots  int
	Pulses []Pulse

	target    int
	moveWait  int
	fireQueue []int

	// Power at each boundary right now, plus the last StageDelay ticks of
	// it, since each boundary is fed by its upstream neighbor as it was
	// StageDelay ticks ago.
	Power   [Stages + 1][Rows]Power
	history [StageDelay][Stages + 1][Rows]Power
	Latched [Stages][Rows]Power
}

// Pending reports whether a fire command is waiting on the cursor.
func (s *Side) Pending() bool { return len(s.fireQueue) > 0 }

type Result struct {
	Counts       [2]int `json:"counts"`
	WinnerSide   int    `json:"winnerSide"`   // -1 for a tie
	WinnerPlayer int    `json:"winnerPlayer"` // -1 for a tie
}

type Game struct {
	Seed       uint64
	Tick       int
	Phase      Phase
	PhaseStart int
	Chooser    int
	Layouts    [2]Layout
	Cells      [Rows]int
	Contested  [Rows]bool
	Shots      [2]int // by player
	SideOf     [2]int // by player
	Sides      [2]*Side
	Result     *Result
}

type Options struct {
	Seed    uint64
	Shots   [2]int
	Wiring  string // a key of Wirings; DefaultWiring if empty or unknown
	Chooser int    // the player who picks a side
}

func New(opt Options) *Game {
	rng := rand.New(rand.NewPCG(opt.Seed, opt.Seed^0x9e3779b97f4a7c15))
	density, ok := Wirings[opt.Wiring]
	if !ok {
		density = Wirings[DefaultWiring]
	}
	g := &Game{
		Seed:    opt.Seed,
		Chooser: opt.Chooser,
		Phase:   Choose,
		Layouts: [2]Layout{generateLayout(rng, density), generateLayout(rng, density)},
		Shots:   opt.Shots,
		SideOf:  [2]int{0, 1},
	}
	for r := range g.Cells {
		g.Cells[r] = r % 2
	}
	rng.Shuffle(Rows, func(i, j int) { g.Cells[i], g.Cells[j] = g.Cells[j], g.Cells[i] })
	for s := range g.Sides {
		g.Sides[s] = &Side{Cursor: Rows / 2, target: Rows / 2}
	}
	return g
}

func (g *Game) Elapsed() int { return g.Tick - g.PhaseStart }

func (g *Game) side(player int) *Side { return g.Sides[g.SideOf[player]] }

func clampRow(r int) int { return max(0, min(Rows-1, r)) }

// MoveTo asks for the player's cursor to head to a row.  It gets there at
// the speed limit, no faster, however often it's asked.
func (g *Game) MoveTo(player, row int) {
	if g.Phase == Done {
		return
	}
	g.side(player).target = clampRow(row)
}

// Fire asks for a pulse on a row: the cursor heads there and fires on
// arrival.  A shot that can't be taken on arrival (no shots left, or the
// port is still busy) is dropped.
func (g *Game) Fire(player, row int) {
	if g.Phase != Play {
		return
	}
	s := g.side(player)
	if len(s.fireQueue) >= MaxQueued {
		return
	}
	row = clampRow(row)
	s.target = row
	s.fireQueue = append(s.fireQueue, row)
}

func (g *Game) ChooseSide(player, side int) {
	if g.Phase != Choose || player != g.Chooser || side < 0 || side > 1 {
		return
	}
	g.SideOf[player] = side
	g.SideOf[1-player] = 1 - side
}

func (g *Game) Start(player int) {
	if g.Phase == Choose && player == g.Chooser {
		g.startPlay()
	}
}

func (g *Game) startPlay() {
	g.Phase = Play
	g.PhaseStart = g.Tick
	for player, s := range g.SideOf {
		g.Sides[s].Shots = g.Shots[player]
	}
}

// PortBusy reports whether a pulse is still being fed in at an edge row.
func (g *Game) PortBusy(side, row int) bool {
	for _, p := range g.Sides[side].Pulses {
		if p.Row == row && g.Tick < p.Tick+PulseTicks {
			return true
		}
	}
	return false
}

// RowDistance is how many moves the cursor needs to get from row a to row
// b.  Rows wrap around, so the cursor can go either way, and takes the
// shorter.
func RowDistance(a, b int) int {
	d := abs(a - b)
	return min(d, Rows-d)
}

// rowStep is the direction, +1 or -1, of the cursor's next move on the
// shorter way from row a to row b.  When both ways are the same length, it
// moves down.
func rowStep(a, b int) int {
	down := (b - a + Rows) % Rows
	if down <= Rows-down {
		return 1
	}
	return -1
}

func (g *Game) moveAndFire(si int) {
	s := g.Sides[si]
	if s.moveWait > 0 {
		s.moveWait--
	}
	// Queued shots come first: a client may fire at a row and move on
	// before the cursor here has caught up, and the shot should still be
	// taken where it was aimed.
	dest := s.target
	if len(s.fireQueue) > 0 {
		dest = s.fireQueue[0]
	}
	if s.Cursor != dest && s.moveWait == 0 {
		s.Cursor = (s.Cursor + rowStep(s.Cursor, dest) + Rows) % Rows
		s.moveWait = MoveTicks
	}

	if len(s.fireQueue) > 0 && s.fireQueue[0] == s.Cursor {
		s.fireQueue = s.fireQueue[1:]
		if s.Shots > 0 && !g.PortBusy(si, s.Cursor) {
			s.Shots--
			s.Pulses = append(s.Pulses, Pulse{Row: s.Cursor, Tick: g.Tick})
		}
	}
}

func (g *Game) propagate(si int) {
	s := g.Sides[si]
	slot := g.Tick % StageDelay
	delayed := s.history[slot]

	var now [Stages + 1][Rows]Power
	kept := s.Pulses[:0]
	for _, p := range s.Pulses {
		if g.Tick < p.Tick+PulseTicks {
			now[0][p.Row] |= Own
			kept = append(kept, p)
		}
	}
	s.Pulses = kept

	for b, stage := range g.Layouts[si].Stages {
		now[b+1] = transfer(stage, delayed[b], &s.Latched[b])
	}
	s.history[slot] = now
	s.Power = now
}

// claims gives, for each center row, which colors are arriving right now.
func (g *Game) claims() [Rows][2]bool {
	var c [Rows][2]bool
	for si, s := range g.Sides {
		for r, m := range s.Power[Stages] {
			if m&Own != 0 {
				c[r][si] = true
			}
			if m&Theirs != 0 {
				c[r][1-si] = true
			}
		}
	}
	return c
}

// resolveCell: a single color arriving takes the cell.  Both colors at once
// stalemate, leaving the cell as it was; so does neither.
func resolveCell(current int, claim [2]bool) (color int, contested bool) {
	switch {
	case claim[0] && claim[1]:
		return current, true
	case claim[0]:
		return 0, false
	case claim[1]:
		return 1, false
	}
	return current, false
}

func Counts(cells [Rows]int) (c [2]int) {
	for _, color := range cells {
		c[color]++
	}
	return c
}

func (g *Game) finish() {
	c := Counts(g.Cells)
	res := &Result{Counts: c, WinnerSide: -1, WinnerPlayer: -1}
	switch {
	case c[0] > c[1]:
		res.WinnerSide = 0
	case c[1] > c[0]:
		res.WinnerSide = 1
	}
	if res.WinnerSide >= 0 {
		for player, s := range g.SideOf {
			if s == res.WinnerSide {
				res.WinnerPlayer = player
			}
		}
	}
	g.Phase = Done
	g.Result = res
}

// Step advances the game one tick.  Commands given since the last Step take
// effect in this one.
func (g *Game) Step() {
	if g.Phase == Done {
		return
	}

	for si, s := range g.Sides {
		if g.Phase != Play {
			s.fireQueue = nil
		}
		g.moveAndFire(si)
		g.propagate(si)
	}

	switch g.Phase {
	case Choose:
		if g.Elapsed() >= ChooseTicks {
			g.startPlay()
		}
	case Play:
		claims := g.claims()
		for r := range g.Cells {
			g.Cells[r], g.Contested[r] = resolveCell(g.Cells[r], claims[r])
		}
		if g.Elapsed() >= RoundTicks {
			g.finish()
		}
	}

	g.Tick++
}
