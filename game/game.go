// Package game defines what a minigame is to the series that runs it.
//
// A minigame is a deterministic simulation stepped at TickHz with both
// players' button states.  The server owns it; clients only send buttons
// and draw the View it produces.  Every minigame is two-player and
// symmetric, and must decide a result within its Info.Limit.
package game

const TickHz = 60

// Buttons is a set of controller buttons: a direction pad and two action
// buttons.  On a keyboard, A is Space and B is Shift or X.
type Buttons uint8

const (
	Up Buttons = 1 << iota
	Down
	Left
	Right
	A
	B
)

// Input is one player's controls for one tick.  Held is what is down right
// now.  Pressed is what went down at any point since the previous tick, so
// a tap shorter than a tick is never lost.
type Input struct {
	Held    Buttons `json:"held"`
	Pressed Buttons `json:"pressed"`
}

func (in Input) Holding(b Buttons) bool { return in.Held&b != 0 }
func (in Input) Tapped(b Buttons) bool  { return in.Pressed&b != 0 }

// Result says whether a round is over and, if so, who won it: player 0 or
// 1, or -1 for a tie.
type Result struct {
	Done   bool `json:"done"`
	Winner int  `json:"winner"`
}

var Ongoing = Result{}

func Win(player int) Result { return Result{Done: true, Winner: player} }

var Tie = Result{Done: true, Winner: -1}

type Game interface {
	// Step advances the game one tick with each player's input.
	Step(in [2]Input)
	// View is what clients are sent to draw the game: anything that
	// encodes to JSON.
	View() any
	Result() Result
}

// A CPU plays one seat.  It's asked for its input before every Step, and
// is given the game it was made for.
type CPU interface {
	Think(g Game) Input
}

// Options carries what a minigame may want to know about the series
// around it.
type Options struct {
	// Behind is the player trailing in the series, or -1 if level.  A game
	// with an asymmetric start can hand that player the advantage.
	Behind int
}

type Info struct {
	Key      string `json:"key"`      // stable identifier, also the client's renderer
	Name     string `json:"name"`     // shown to players
	Goal     string `json:"goal"`     // one word or so, shown as the round starts
	Controls string `json:"controls"` // a line of help

	// Limit is the most ticks a round may last.  A game should decide on
	// its own before then; if it hasn't, the round is a tie.
	Limit int `json:"limit"`

	New func(seed uint64, opt Options) Game `json:"-"`
	// CPU makes a player for the given seat; skill runs from 0 (easy) to
	// 2 (hard).
	CPU func(g Game, player, skill int, seed uint64) CPU `json:"-"`
}

const (
	Easy = iota
	Normal
	Hard
)
