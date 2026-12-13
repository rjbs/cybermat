// Package game defines what a minigame is to the series that runs it.
//
// A minigame is a deterministic simulation stepped at TickHz with both
// players' button states.  The server owns it; clients only send buttons
// and draw the View it produces.  Every minigame is two-player and
// symmetric, and must decide a result within its Info.Limit.
package game

const TickHz = 60

// Buttons is a set of controller buttons: a direction pad and two action
// buttons.  On a keyboard, A is Z and B is X.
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

// Beaten is how a solo round ends in a loss: the game won.
var Beaten = Win(1)

type Game interface {
	// Step advances the game one tick with each player's input.
	Step(in [2]Input)
	// View is what clients are sent to draw the game: anything that
	// encodes to JSON.
	View() any
	Result() Result
}

// A game with a Setup has things that hold for a whole round: the map or
// layout, and the sizes and limits its renderer draws by.  Setup is sent
// to clients as each phase of a round begins, and View then need carry
// only what changes.  It's how a renderer learns the game's constants,
// rather than keeping copies of them.
type SetupGame interface {
	Setup() any
}

// A game with Events reports what happened in its last Step that clients
// should mark with a sound or an effect: something fired, a hit, a player
// destroyed.  Events are delivered to clients even when the states around
// them aren't.
type EventGame interface {
	Events() []Event
}

// Event is one happening in a game.  Kind is one of the kinds below where
// one fits, so that the client can give it a sound shared by every game,
// or a kind of the game's own.
type Event struct {
	Kind   string `json:"kind"`
	Player int    `json:"player"` // whom it happened to or was done by, or -1
	// X and Y place it in the play area, for an effect drawn there.
	X float64 `json:"x"`
	Y float64 `json:"y"`
	// Pitch, in Hz, and Ticks, how long it sounds, are for a note.
	Pitch float64 `json:"pitch,omitempty"`
	Ticks int     `json:"ticks,omitempty"`
	// Private is set on an event only Player may be told of, such as which
	// button they pressed when their opponent mustn't know it.
	Private bool `json:"-"`
}

// Sees says whether player p is to be told of ev.
func (ev Event) Sees(p int) bool { return !ev.Private || ev.Player == p }

const (
	Fire      = "fire"      // a player shot, threw or launched something
	Bounce    = "bounce"    // something rebounded off a paddle, wall or block
	Score     = "score"     // Player scored a point
	Hit       = "hit"       // Player was hit, but plays on
	Destroyed = "destroyed" // Player was destroyed; an explosion goes at X, Y
	Landed    = "landed"    // Player came safely to rest
	Cleared   = "cleared"   // Player cleared something away, such as lines
	Denied    = "denied"    // Player tried what can't be done, as firing an empty gun
	Note      = "note"      // a tone at Pitch for Ticks, as from a pad played
)

// SetupOf is g's setup, or nil if it has none.
func SetupOf(g Game) any {
	if s, ok := g.(SetupGame); ok {
		return s.Setup()
	}
	return nil
}

// EventsOf is what g reports happened in its last Step, if anything.
func EventsOf(g Game) []Event {
	if e, ok := g.(EventGame); ok {
		return e.Events()
	}
	return nil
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
	// Solo is set for a round with one player, in seat 0; seat 1 is empty.
	// The game should leave that seat out of play, and judge player 0
	// alone: Win(0) if they won, and Beaten if they lost.
	Solo bool
	// Untimed is set, with Solo, for a round with no clock: the game
	// mustn't end it at its limit, nor show a clock running down.
	Untimed bool
}

type Info struct {
	Key      string `json:"key"`      // stable identifier, also the client's renderer
	Name     string `json:"name"`     // shown to players
	Goal     string `json:"goal"`     // one word or so, shown as the round starts
	Controls string `json:"controls"` // a line of help
	Original string `json:"original"` // the game it's after, with maker and year: "Pong (Atari, 1972)"
	HowTo    string `json:"howTo"`    // a few sentences on how to play, for the gallery
	About    string `json:"about"`    // a few sentences about the original, for the gallery

	// Limit is the most ticks a round may last.  A game should decide on
	// its own before then; if it hasn't, the round is a tie.
	Limit int `json:"limit"`

	// Solo is whether the game has a solo round (see Options.Solo), and
	// Halves whether its play area is two halves, player 0's on the left,
	// so that a solo round can show that half alone, centred.
	Solo   bool `json:"solo,omitempty"`
	Halves bool `json:"halves,omitempty"`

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
