// Package echo is Echo, a sequence-repeating duel after Simon (Milton
// Bradley, 1978) and the song games it inspired.
//
// Four pads, one on each arrow, each with its own tone.  Both players
// watch and hear the same sequence played on a shared display, then
// repeat it at once, each on their own pads.  Each player sees only how
// far the other has got, never which pads they pressed.  The sequence
// starts at four notes, gains one each time, and plays faster each time;
// every press has a time limit.
//
// A wrong press or a timeout puts a player out.  The round is decided
// once both are through the sequence in which someone went out: if only
// one did, the other wins; if both did, whoever got further into it wins,
// then whoever got that far sooner.  At the limit, someone still in beats
// someone out, then more sequences completed wins, then further into the
// current one, then sooner there.
package echo

import (
	"math/rand/v2"

	"cybermat/game"
)

const (
	Pads     = 4
	StartLen = 4

	// Pause is how long before the first playback, and between both
	// players finishing a sequence and the next playback.
	Pause = 40

	// PressNote is how long a player's own press sounds.
	PressNote = 14

	Limit = 45 * game.TickHz
)

// The pads are numbered clockwise from the top, as their buttons are here.
var padButtons = [Pads]game.Buttons{game.Up, game.Right, game.Down, game.Left}

// Pitches is each pad's tone, in Hz: a C major chord, the octave on top.
var Pitches = [Pads]float64{523.25, 392.00, 261.63, 329.63}

// NoteOn is how long each note of the playback of sequence round (0 for
// the first) sounds, and NoteOff the silence after it.  Both shrink as
// rounds go by.
func NoteOn(round int) int  { return max(10, 24-2*round) }
func NoteOff(round int) int { return max(5, 10-round) }

// PressTicks is how long a player may take over each press in round.
func PressTicks(round int) int { return max(60, 90-5*round) }

// playLen is how long the playback of n notes in round takes: the silence
// after the last note is left out, since input may begin then.
func playLen(round, n int) int { return n*(NoteOn(round)+NoteOff(round)) - NoteOff(round) }

// The layout of the play area, in its units.  The shared display is a
// diamond of four pads in the middle, and each player has a smaller one on
// their side.  Each pad is drawn about its center, PadSize across from
// its center to a corner.
const (
	W, H = 960.0, 580.0

	MidY = 265.0

	ShowSpread = 92.0 // from the display's center to each pad's
	ShowSize   = 46.0

	SideX      = 165.0 // from the edge to the middle of a player's pads
	SideSpread = 60.0
	SideSize   = 30.0
)

type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

var padDir = [Pads]Point{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}

// sideCenter is the middle of player p's pads.
func sideCenter(p int) Point {
	if p == 0 {
		return Point{SideX, MidY}
	}
	return Point{W - SideX, MidY}
}

func padAt(c Point, spread float64, pad int) Point {
	return Point{c.X + padDir[pad].X*spread, c.Y + padDir[pad].Y*spread}
}

// showPad is where pad i of the shared display is, and sidePad where pad
// i of player p's is.
func showPad(i int) Point    { return padAt(Point{W / 2, MidY}, ShowSpread, i) }
func sidePad(p, i int) Point { return padAt(sideCenter(p), SideSpread, i) }

var Info = game.Info{
	Key:      "echo",
	Name:     "Echo",
	Goal:     "Repeat!",
	Controls: "arrows play the pads",
	Original: "Simon (Milton Bradley, 1978)",
	HowTo:    "Watch and listen as the four pads play a sequence, then play it back on your own pads, both of you at once. You see how far your rival has got, never which pads they pressed. A wrong press or a slow one puts you out. The sequence starts at four notes and grows by one, and gets faster, each time; outlast your rival to win.",
	About:    "Simon was an electronic game released by Milton Bradley in 1978, invented by Ralph Baer and Howard Morrison. Its four colored buttons each sound a tone, and the player must repeat an ever-longer sequence of them. It was a big hit and a lasting one. Baer had earlier designed the Magnavox Odyssey, the first home video game console.",
	Limit:    Limit,
	New:      func(seed uint64, _ game.Options) game.Game { return New(seed) },
	CPU: func(g game.Game, player, skill int, seed uint64) game.CPU {
		return &CPU{player: player, skill: skills[skill], rng: rand.New(rand.NewPCG(seed, 2))}
	},
}

// The phases of each sequence.
const (
	Waiting = iota // before the first playback, or resting after one is done
	Playing
	Repeating
)

var phaseNames = [...]string{Waiting: "wait", Playing: "play", Repeating: "repeat"}

type Player struct {
	Progress  int  // notes of this sequence entered correctly
	Done      bool // the whole sequence entered
	Out       bool
	Completed int // sequences completed
	Idle      int // ticks since the last press, or since repeating began
	// ReachedAt is the tick of the last correct press, so of reaching
	// Progress, or of completing the last sequence while Progress is 0.
	ReachedAt int
}

type Game struct {
	rng *rand.Rand
	// seq is the sequence as far as it has been played.  It grows a note
	// at a time as each playback begins, so a note not yet played exists
	// nowhere to be sent.
	seq    []int
	Tick   int
	Round  int // which sequence this is, from 0; it moves on as the pause before it begins
	Len    int // notes in this sequence
	Phase  int
	T      int // ticks into the phase
	P      [2]Player
	result game.Result
	events []game.Event // what happened in the last Step
}

func New(seed uint64) *Game {
	return &Game{rng: rand.New(rand.NewPCG(seed, 1)), Len: StartLen, Phase: Waiting}
}

func (g *Game) Step(in [2]game.Input) {
	g.events = g.events[:0]
	if g.result.Done {
		return
	}
	g.Tick++
	g.T++
	switch g.Phase {
	case Waiting:
		if g.T >= Pause {
			g.play()
		}
	case Playing:
		g.playback()
	case Repeating:
		for p := range g.P {
			g.repeat(p, in[p])
		}
		g.result = g.decide()
		if !g.result.Done && g.P[0].Done && g.P[1].Done {
			g.Phase, g.T = Waiting, 0
			g.Round++
			g.Len++
		}
	}
	if !g.result.Done && g.Tick >= Limit {
		g.result = g.atLimit()
	}
}

// play begins the playback of the sequence, first adding the note it has
// grown by, if it has.
func (g *Game) play() {
	for len(g.seq) < g.Len {
		g.seq = append(g.seq, g.rng.IntN(Pads))
	}
	g.Phase, g.T = Playing, 0
	g.playback()
}

// playback sounds each note of the sequence as its time comes, and hands
// over to the players once the last has sounded.
func (g *Game) playback() {
	if g.T >= playLen(g.Round, g.Len) {
		g.Phase, g.T = Repeating, 0
		for p := range g.P {
			pl := &g.P[p]
			pl.Progress, pl.Done, pl.Idle = 0, false, 0
		}
		return
	}
	step := NoteOn(g.Round) + NoteOff(g.Round)
	if g.T%step != 0 {
		return
	}
	pad := g.seq[g.T/step]
	at := showPad(pad)
	g.events = append(g.events, game.Event{
		Kind: game.Note, Player: -1, X: at.X, Y: at.Y, Pitch: Pitches[pad], Ticks: NoteOn(g.Round),
	})
}

// lit is the pad lit on the shared display, or -1 for none.
func (g *Game) lit() int {
	if g.Phase != Playing {
		return -1
	}
	step := NoteOn(g.Round) + NoteOff(g.Round)
	if g.T%step >= NoteOn(g.Round) {
		return -1
	}
	return g.seq[g.T/step]
}

// repeat takes player p's press, if they're still entering the sequence,
// or puts them out if they've waited too long.  Of arrows tapped together
// only the first, clockwise from Up, counts.
func (g *Game) repeat(p int, in game.Input) {
	pl := &g.P[p]
	if pl.Done || pl.Out {
		return
	}
	pad := -1
	for i, b := range padButtons {
		if in.Tapped(b) {
			pad = i
			break
		}
	}
	if pad < 0 {
		if pl.Idle++; pl.Idle >= PressTicks(g.Round) {
			g.out(p)
		}
		return
	}
	at := sidePad(p, pad)
	g.events = append(g.events, game.Event{
		Kind: game.Note, Player: p, X: at.X, Y: at.Y, Pitch: Pitches[pad], Ticks: PressNote, Private: true,
	})
	if pad != g.seq[pl.Progress] {
		g.out(p)
		return
	}
	pl.Progress++
	pl.Idle = 0
	pl.ReachedAt = g.Tick
	if pl.Progress == g.Len {
		pl.Done = true
		pl.Completed++
		c := sideCenter(p)
		g.events = append(g.events, game.Event{Kind: game.Score, Player: p, X: c.X, Y: c.Y})
	}
}

func (g *Game) out(p int) {
	g.P[p].Out = true
	c := sideCenter(p)
	g.events = append(g.events, game.Event{Kind: game.Destroyed, Player: p, X: c.X, Y: c.Y})
}

// decide ends the round once someone is out and both are through the
// sequence.  A player who completed it beats one who didn't; between two
// who went out, the further in wins, then the sooner there.
func (g *Game) decide() game.Result {
	a, b := &g.P[0], &g.P[1]
	if !a.Out && !b.Out || !(a.Done || a.Out) || !(b.Done || b.Out) {
		return game.Ongoing
	}
	switch {
	case !a.Out:
		return game.Win(0)
	case !b.Out:
		return game.Win(1)
	}
	return ahead(a, b)
}

// atLimit is the result when time runs out: someone still in beats
// someone out, then more sequences completed wins, then further into
// this one, then sooner there.
func (g *Game) atLimit() game.Result {
	a, b := &g.P[0], &g.P[1]
	switch {
	case a.Out != b.Out && !a.Out:
		return game.Win(0)
	case a.Out != b.Out:
		return game.Win(1)
	case a.Completed != b.Completed:
		return winner(a.Completed > b.Completed)
	}
	return ahead(a, b)
}

// ahead is the result between two players otherwise level: the one
// further into the sequence wins, then the one who got there sooner.
func ahead(a, b *Player) game.Result {
	switch {
	case a.Progress != b.Progress:
		return winner(a.Progress > b.Progress)
	case a.ReachedAt != b.ReachedAt:
		return winner(a.ReachedAt < b.ReachedAt)
	}
	return game.Tie
}

func winner(first bool) game.Result {
	if first {
		return game.Win(0)
	}
	return game.Win(1)
}

func (g *Game) Result() game.Result { return g.result }

func (g *Game) Events() []game.Event { return g.events }

// setup is what the renderer draws by, all round: where every pad is, its
// tone, and the timings it needs.  It holds nothing of the sequence.
type setup struct {
	W         float64        `json:"w"`
	H         float64        `json:"h"`
	Show      [Pads]Point    `json:"show"`
	ShowSize  float64        `json:"showSize"`
	Sides     [2]Point       `json:"sides"`
	SidePads  [2][Pads]Point `json:"sidePads"`
	SideSize  float64        `json:"sideSize"`
	Pitches   [Pads]float64  `json:"pitches"`
	PressNote int            `json:"pressNote"`
	StartLen  int            `json:"startLen"`
}

func (g *Game) Setup() any {
	s := setup{
		W: W, H: H, ShowSize: ShowSize, SideSize: SideSize,
		Pitches: Pitches, PressNote: PressNote, StartLen: StartLen,
	}
	for i := range Pads {
		s.Show[i] = showPad(i)
		for p := range 2 {
			s.SidePads[p][i] = sidePad(p, i)
		}
	}
	for p := range 2 {
		s.Sides[p] = sideCenter(p)
	}
	return s
}

// playerView is a player as both may see them: how far along, never
// which pads.
type playerView struct {
	Progress int  `json:"progress"`
	Done     bool `json:"done"`
	Out      bool `json:"out"`
	// Left is the ticks left for the next press, while repeating.
	Left int `json:"left"`
}

// view is shared by both players.  While the sequence plays, it shows
// only the pad lit now; the sequence itself is never in it.
type view struct {
	Phase string `json:"phase"`
	T     int    `json:"t"`
	Round int    `json:"round"`
	Len   int    `json:"len"`
	// Note is which note of the sequence is playing, or -1, and Lit the
	// pad lit for it, or -1 between notes.
	Note    int           `json:"note"`
	Lit     int           `json:"lit"`
	On      int           `json:"on"`    // ticks each note sounds in this playback
	Step    int           `json:"step"`  // ticks from one note to the next
	Press   int           `json:"press"` // ticks allowed each press
	Players [2]playerView `json:"players"`
}

func (g *Game) View() any {
	step := NoteOn(g.Round) + NoteOff(g.Round)
	v := view{
		Phase: phaseNames[g.Phase], T: g.T, Round: g.Round, Len: g.Len,
		Note: -1, Lit: g.lit(), On: NoteOn(g.Round), Step: step, Press: PressTicks(g.Round),
	}
	if g.Phase == Playing {
		v.Note = g.T / step
	}
	for p, pl := range g.P {
		w := playerView{Progress: pl.Progress, Done: pl.Done, Out: pl.Out}
		if g.Phase == Repeating && !pl.Done && !pl.Out {
			w.Left = PressTicks(g.Round) - pl.Idle
		}
		v.Players[p] = w
	}
	return v
}
