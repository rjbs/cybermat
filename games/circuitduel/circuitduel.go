// Package circuitduel is Circuit Duel, after the transfer game in Paradroid
// (Hewson, 1985), as a minigame.  The rules live in package engine; this
// adapts them to button input and the series' tick rate.
package circuitduel

import (
	"cybermat/game"
	"cybermat/games/circuitduel/engine"
)

// The engine ticks at engine.TickHz, a fraction of the series' rate; it
// steps once every `ratio` series ticks.
const ratio = game.TickHz / engine.TickHz

var Info = game.Info{
	Key:      "circuitduel",
	Name:     "Circuit Duel",
	Goal:     "Take over!",
	Controls: "←/→ pick a side · ↑/↓ move · Z fire a pulse",
	Original: "Paradroid (Hewson, 1985)",
	HowTo:    "Twelve cells run down the middle between two banks of wiring, and you have five pulses to fire into yours. A pulse that reaches a cell paints it your color, and when the clock runs out, more cells wins. Forks split a pulse, AND gates need both inputs, latches stay lit once powered, and an inverter hands the cell to your rival. Whoever is behind in the series picks a side.",
	About:    "Paradroid, by Andrew Braybrook, was published by Hewson for the Commodore 64 in 1985. You pilot an influence device through a fleet of ships overrun by robots, taking droids over by beating them at a transfer game: a timed tug-of-war of pulses fired through circuits to claim a central column. It's one of the best-remembered games on the C64.",
	Limit:    (engine.ChooseTicks + engine.RoundTicks + engine.TickHz) * ratio,
	New: func(seed uint64, opt game.Options) game.Game {
		// The player trailing in the series picks the side; if level,
		// either may, at random.
		chooser := opt.Behind
		if chooser < 0 {
			chooser = int(seed % 2)
		}
		return New(seed, chooser)
	},
	CPU: func(gg game.Game, player, skill int, seed uint64) game.CPU {
		names := []string{"easy", "normal", "hard"}
		return &CPU{player: player, cpu: engine.NewCPU(player, names[skill], seed)}
	},
}

type Game struct {
	E    *engine.Game
	tick int
	// target is where each player's cursor is headed: the row each tap of
	// up or down moves along from, and where a shot is aimed.
	target [2]int
	// hasLed is set once either color has held more of the column than
	// the other; until then the leader box stays dark.
	hasLed bool
	events []game.Event // what happened in the last Step
}

func New(seed uint64, chooser int) *Game {
	g := &Game{E: engine.New(engine.Options{
		Seed: seed, Shots: [2]int{5, 5}, Wiring: engine.DefaultWiring, Chooser: chooser,
	})}
	for p := range g.target {
		g.target[p] = g.E.Sides[g.E.SideOf[p]].Cursor
	}
	return g
}

func (g *Game) Step(in [2]game.Input) {
	e := g.E
	for p, i := range in {
		switch e.Phase {
		case engine.Choose:
			if i.Tapped(game.Left) {
				e.ChooseSide(p, 0)
			}
			if i.Tapped(game.Right) {
				e.ChooseSide(p, 1)
			}
			if i.Tapped(game.A) {
				e.Start(p)
			}
			g.target[p] = e.Sides[e.SideOf[p]].Cursor
		case engine.Play:
			step := 0
			if i.Tapped(game.Up) {
				step--
			}
			if i.Tapped(game.Down) {
				step++
			}
			if step != 0 {
				g.target[p] = (g.target[p] + step + engine.Rows) % engine.Rows
				e.MoveTo(p, g.target[p])
			}
			if i.Tapped(game.A) {
				e.Fire(p, g.target[p])
			}
		}
	}
	g.events = g.events[:0]
	if g.tick++; g.tick%ratio == 0 {
		left := g.shotsLeft()
		e.Step()
		// The engine fires when a cursor arrives at the row aimed at,
		// which may be a while after the tap, so a shot is told by the
		// count going down.
		for p, n := range g.shotsLeft() {
			if n < left[p] {
				g.events = append(g.events, game.Event{Kind: game.Fire, Player: p})
			}
		}
	}
	if c := engine.Counts(e.Cells); e.Phase == engine.Play && c[0] != c[1] {
		g.hasLed = true
	}
}

// shotsLeft is how many pulsers each player has left.
func (g *Game) shotsLeft() [2]int {
	e := g.E
	return [2]int{e.Sides[e.SideOf[0]].Shots, e.Sides[e.SideOf[1]].Shots}
}

func (g *Game) Events() []game.Event { return g.events }

func (g *Game) Result() game.Result {
	r := g.E.Result
	if r == nil {
		return game.Ongoing
	}
	return game.Result{Done: true, Winner: r.WinnerPlayer}
}

type sideView struct {
	Cursor int                                   `json:"cursor"`
	Shots  int                                   `json:"shots"`
	Power  [engine.Stages + 1][engine.Rows]uint8 `json:"power"`
}

// setup is what holds all round: the wiring on each side, and the board's
// size.
type setup struct {
	Layouts [2]engine.Layout `json:"layouts"`
	Rows    int              `json:"rows"`
	Stages  int              `json:"stages"`
}

func (g *Game) Setup() any {
	return setup{Layouts: g.E.Layouts, Rows: engine.Rows, Stages: engine.Stages}
}

type view struct {
	Phase     engine.Phase      `json:"phase"`
	Tick      int               `json:"tick"`
	Elapsed   int               `json:"elapsed"`
	Chooser   int               `json:"chooser"`
	Cells     [engine.Rows]int  `json:"cells"`
	Contested [engine.Rows]bool `json:"contested"`
	SideOf    [2]int            `json:"sideOf"`
	Shots     [2]int            `json:"shots"`
	Targets   [2]int            `json:"targets"`
	Sides     [2]sideView       `json:"sides"`
	HasLed    bool              `json:"hasLed"`
	// Clock is [elapsed, total] for the phase in progress, for the HUD.
	Clock [2]int `json:"clock"`
}

func (g *Game) View() any {
	e := g.E
	v := view{
		Phase: e.Phase, Tick: e.Tick, Elapsed: e.Elapsed(), Chooser: e.Chooser,
		Cells: e.Cells, Contested: e.Contested,
		SideOf: e.SideOf, Shots: e.Shots, Targets: g.target, HasLed: g.hasLed,
	}
	switch e.Phase {
	case engine.Choose:
		v.Clock = [2]int{e.Elapsed(), engine.ChooseTicks}
	case engine.Play:
		v.Clock = [2]int{e.Elapsed(), engine.RoundTicks}
	default:
		v.Clock = [2]int{1, 1}
	}
	for s, side := range e.Sides {
		v.Sides[s] = sideView{Cursor: side.Cursor, Shots: side.Shots, Power: side.Power}
	}
	return v
}

// CPU drives the engine's own CPU player, which acts on the engine
// directly rather than through buttons.  If it's the chooser, it takes the
// side it was given and starts at once.
type CPU struct {
	player int
	cpu    *engine.CPU
}

func (c *CPU) Think(gg game.Game) game.Input {
	g := gg.(*Game)
	e := g.E
	if e.Phase == engine.Choose && e.Chooser == c.player {
		return game.Input{Held: game.A, Pressed: game.A}
	}
	if g.tick%ratio == ratio-1 {
		c.cpu.Act(e)
	}
	return game.Input{}
}
