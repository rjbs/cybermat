package server

import (
	"math"
	"math/rand/v2"
	"slices"

	"cybermat/game"
)

// Phase is where a series stands.
type Phase string

const (
	Lobby  Phase = "lobby"  // no series yet; waiting for a start
	Pick   Phase = "pick"   // a player is choosing the next machine
	Intro  Phase = "intro"  // a round's game is shown, not yet running
	Play   Phase = "play"   // the round is running
	Result Phase = "result" // the round is over and its winner shown
	Over   Phase = "over"   // the series is decided; waiting for a rematch
)

const (
	host        = 0                // the player whose settings are used
	machines    = 9                // the wall is 3×3
	pickTicks   = game.TickHz * 30 // how long a pick may take before it's made for you
	introTicks  = game.TickHz * 5 / 2
	resultTicks = game.TickHz * 4  // the first 1.6 s show the game ending, before the card
	demoTicks   = game.TickHz * 20 // the longest a demo round may run
	lives       = 3                // a spin cycle's machines

	// The solo cycles.  A spin cycle gives the player three machines and
	// every round its clock; each game lost breaks a machine, and when
	// the last breaks it's over.  A delicate cycle has no clock and no
	// machines, and goes on until the player quits.
	spin     = "spin"
	delicate = "delicate"
)

// lines are the wall's rows, columns and diagonals, by machine index,
// counting across from the top left.
var lines = [8][3]int{
	{0, 1, 2}, {3, 4, 5}, {6, 7, 8},
	{0, 3, 6}, {1, 4, 7}, {2, 5, 8},
	{0, 4, 8}, {2, 4, 6},
}

// machine is one machine of the wall: the game it runs, and who has
// claimed it, if anyone (-1).
type machine struct {
	Key   string `json:"key"`
	Owner int    `json:"owner"`
}

// series runs a match of the machine wall between two players.  The wall
// is nine machines, each running a game.  A player picks an open machine,
// both play its game, and the winner claims the machine; the loser picks
// next, and after a tie the same player picks again.  Three claimed in a
// line wins the series, or, if the wall fills without one, the most
// machines.
//
// It also runs attract-mode demos, which skip the wall: round after round
// of random games, CPU against CPU.  And it runs the solo cycles, spin
// and delicate: one player, playing solo games one after another.
//
// It knows nothing of connections; a match feeds it buttons and ticks,
// and sends out what it reports.
type series struct {
	games []game.Info // what machines are filled from
	demos []game.Info // what demo rounds are drawn from
	rng   *rand.Rand
	vsCPU bool // whether player 1 is the CPU
	// demo is set while the series is an attract-mode demo: the CPU plays
	// both seats, round after round, for no score, until asked to stop.
	demo bool
	// cycle is spin or delicate during a solo cycle, and empty otherwise.
	// Lives is how many of the player's machines still work, in a spin
	// cycle; cleared is how many games they've won, and played how many
	// rounds they've finished.
	cycle                  string
	lives, cleared, played int
	// paused is set while a solo cycle is paused: nothing moves, and
	// the game isn't shown, so a pause can't be used to study it.
	paused bool
	// cpuName is what the CPU goes by against a person, and demoNames what
	// the two CPUs of the current demo go by.
	cpuName   string
	demoNames []string

	skill int
	// set is the games the host chose for the wall, of those in games; nil
	// means all of them.
	set []game.Info

	phase  Phase
	tick   int // ticks since the phase began
	round  int
	wins   [2]int // machines claimed
	winner int    // the last round's winner, -1 for a tie; the series winner once over
	bag    []game.Info

	wall   [machines]machine
	picker int // who picks the next machine
	// cpuGoal is the machine the CPU means to pick, and cpuAt the tick its
	// cursor reached it, while it's the CPU's pick.
	cpuGoal, cpuAt int
	cursor         int // the machine the picker is pointing at
	chosen         int // the machine being played, or -1
	line           []int

	info *game.Info
	g    game.Game
	cpus [2]game.CPU // nil for a seat a person plays
	// events gathers what the game reports happening, until it's taken.
	events []game.Event

	held, pressed [2]game.Buttons
}

func newSeries(games []game.Info, rng *rand.Rand, vsCPU bool) *series {
	s := &series{games: games, demos: games, rng: rng, vsCPU: vsCPU, skill: game.Normal, phase: Lobby, chosen: -1}
	if vsCPU {
		s.cpuName = pickNames(rng, 1)[0]
	}
	return s
}

// buttons records what player p is holding now.  Anything newly down
// counts as pressed until the next tick, even if it's let go first.
func (s *series) buttons(p int, held game.Buttons) {
	s.pressed[p] |= held &^ s.held[p]
	s.held[p] = held
}

// start begins a series, if none is running, and says whether it did.
// Only the host's settings count; either player may start.  The wall is
// filled, and who picks first is drawn at random.
func (s *series) start(p, skill int, keys []string) bool {
	if s.phase != Lobby && s.phase != Over {
		return false
	}
	if p == host {
		s.skill = max(game.Easy, min(game.Hard, skill))
		s.set = nil
		for _, k := range keys {
			dup := slices.ContainsFunc(s.set, func(g game.Info) bool { return g.Key == k })
			if info, ok := s.byKey(k); ok && !dup {
				s.set = append(s.set, info)
			}
		}
	}
	s.reset()
	for i := range s.wall {
		s.wall[i] = machine{Key: s.draw().Key, Owner: -1}
	}
	// Against the CPU, the person picks first; between two people, it's
	// drawn.
	s.picker = 0
	if !s.vsCPU {
		s.picker = s.rng.IntN(2)
	}
	s.cursor = machines / 2
	s.setPhase(Pick)
	return true
}

func (s *series) reset() {
	s.wins, s.round, s.bag, s.line, s.chosen = [2]int{}, 0, nil, nil, -1
	s.cycle, s.lives, s.cleared, s.played, s.paused = "", 0, 0, 0, false
	s.wall = [machines]machine{}
}

// attract begins an attract-mode demo, if the series is waiting for a start
// and the other seat is the CPU's, and says whether it did.  A series
// between two people never shows one: neither may have asked for it.
func (s *series) attract() bool {
	if !s.vsCPU || len(s.demos) == 0 || (s.phase != Lobby && s.phase != Over) {
		return false
	}
	s.demo = true
	s.demoNames = pickNames(s.rng, 2)
	s.reset()
	s.nextRound(s.draw())
	return true
}

// startCycle begins a solo cycle, spin or delicate, of the games with the
// given keys that have a solo round (or of every such game, given none), if
// the series is waiting for a start and the other seat is the CPU's, and
// says whether it did.  Games come up at random, one after another.
func (s *series) startCycle(mode string, keys []string) bool {
	if mode != spin && mode != delicate || !s.vsCPU || (s.phase != Lobby && s.phase != Over) {
		return false
	}
	var set []game.Info
	for _, k := range keys {
		if info, ok := s.byKey(k); ok && info.Solo {
			set = append(set, info)
		}
	}
	if len(keys) == 0 {
		set = s.solos()
	}
	if len(set) == 0 {
		return false
	}
	s.reset()
	s.set, s.cycle = set, mode
	if mode == spin {
		s.lives = lives
	}
	s.nextRound(s.draw())
	return true
}

// solos is the games that have a solo round.
func (s *series) solos() []game.Info {
	var out []game.Info
	for _, g := range s.games {
		if g.Solo {
			out = append(out, g)
		}
	}
	return out
}

// pause pauses a solo cycle, or resumes it, and says whether it did.
// Only a cycle being played can be paused; anything pressed while paused is
// forgotten on resuming.
func (s *series) pause(on bool) bool {
	if s.cycle == "" || s.phase == Lobby || s.phase == Over || s.paused == on {
		return false
	}
	s.paused = on
	s.pressed = [2]game.Buttons{}
	return true
}

// quit quits a paused solo cycle, and says whether it did.  A delicate
// cycle ends, with its tally shown as for any series that's over; a spin
// cycle is abandoned, back to waiting for a start.
func (s *series) quit() bool {
	if !s.paused {
		return false
	}
	if s.cycle != delicate {
		return s.lobby()
	}
	s.paused = false
	s.setPhase(Over)
	return true
}

// lobby ends a demo, leaves a decided series, or quits a paused solo
// cycle, going back to waiting for a start, and says whether it did.  A
// series still being played stays where it is.
func (s *series) lobby() bool {
	if !s.demo && s.phase != Over && !s.paused {
		return false
	}
	s.demo = false
	s.reset()
	s.info = nil
	s.setPhase(Lobby)
	return true
}

// limit is how long the round in play may run: its game's limit, or less
// in a demo.
func (s *series) limit() int {
	if s.demo {
		return min(s.info.Limit, demoTicks)
	}
	if s.cycle == delicate {
		return math.MaxInt
	}
	return s.info.Limit
}

func (s *series) byKey(key string) (game.Info, bool) {
	for _, info := range s.games {
		if info.Key == key {
			return info, true
		}
	}
	return game.Info{}, false
}

// pool is what games are drawn from now: the demo games, in a demo, and
// otherwise the host's choice, if they made one.
func (s *series) pool() []game.Info {
	if s.demo {
		return s.demos
	}
	if len(s.set) > 0 {
		return s.set
	}
	return s.games
}

// draw chooses a game, for a machine or a demo round.  Each game comes up
// once, in random order, before any comes up again, and no game follows
// itself.
func (s *series) draw() game.Info {
	if len(s.bag) == 0 {
		s.bag = slices.Clone(s.pool())
		s.rng.Shuffle(len(s.bag), func(i, j int) { s.bag[i], s.bag[j] = s.bag[j], s.bag[i] })
		if s.info != nil && len(s.bag) > 1 && s.bag[0].Key == s.info.Key {
			s.bag[0], s.bag[1] = s.bag[1], s.bag[0]
		}
	}
	info := s.bag[0]
	s.bag = s.bag[1:]
	return info
}

func (s *series) behind() int {
	switch {
	case s.wins[0] < s.wins[1]:
		return 0
	case s.wins[1] < s.wins[0]:
		return 1
	}
	return -1
}

func (s *series) nextRound(info game.Info) {
	seed := s.rng.Uint64()
	s.info = &info
	s.g = info.New(seed, game.Options{Behind: s.behind(), Solo: s.cycle != "", Untimed: s.cycle == delicate})
	s.cpus = [2]game.CPU{}
	switch {
	case s.demo:
		for p := range s.cpus {
			s.cpus[p] = info.CPU(s.g, p, game.Normal, seed^uint64(p+1)*0x5851f42d4c957f2d)
		}
	case s.vsCPU && s.cycle == "":
		s.cpus[1] = info.CPU(s.g, 1, s.skill, seed^0x5851f42d4c957f2d)
	}
	s.round++
	s.setPhase(Intro)
}

// setPhase moves the series to phase p.  Presses made before it don't
// carry over: the press that started a series, or one made during a
// result card, mustn't count as the first move of what follows.
func (s *series) setPhase(p Phase) {
	s.phase, s.tick = p, 0
	s.pressed = [2]game.Buttons{}
}

// step advances the series one tick: the picker picks, the intro and
// result run out on their timers, and a round in play steps its game,
// ending at its result or its limit.
func (s *series) step() {
	if s.paused {
		return
	}
	s.tick++
	switch s.phase {
	case Pick:
		s.picking()
	case Intro:
		if s.tick >= introTicks {
			s.setPhase(Play)
		}
	case Play:
		s.play()
	case Result:
		if s.tick >= resultTicks {
			s.afterRound()
		}
	}
}

// picking moves the picker's cursor around the wall and, on A, picks the
// machine under it, if it's open.  The CPU picks for itself, after a
// moment to look.  If time runs out, the machine under the cursor is
// picked, or the nearest open one.
func (s *series) picking() {
	p := s.picker
	if s.vsCPU && p == 1 {
		s.cpuPicking()
		return
	}
	pr := s.pressed[p]
	s.pressed = [2]game.Buttons{}
	r, c := s.cursor/3, s.cursor%3
	switch {
	case pr&game.Up != 0:
		r = (r + 2) % 3
	case pr&game.Down != 0:
		r = (r + 1) % 3
	case pr&game.Left != 0:
		c = (c + 2) % 3
	case pr&game.Right != 0:
		c = (c + 1) % 3
	}
	s.cursor = r*3 + c
	switch {
	case pr&game.A != 0 && s.wall[s.cursor].Owner < 0:
		s.choose(s.cursor)
	case s.tick >= pickTicks:
		s.choose(s.nearestOpen(s.cursor))
	}
}

// The CPU picks at a pace a person can follow: it looks at the wall for
// cpuLookTicks, walks its cursor to the machine it wants one step every
// cpuStepTicks, and then waits cpuDwellTicks before picking it.
const (
	cpuLookTicks  = game.TickHz
	cpuStepTicks  = game.TickHz / 3
	cpuDwellTicks = game.TickHz * 3 / 4
)

func (s *series) cpuPicking() {
	switch t := s.tick; {
	case t < cpuLookTicks:
	case t == cpuLookTicks:
		s.cpuGoal, s.cpuAt = s.cpuPick(), -1
	case s.cursor != s.cpuGoal:
		if (t-cpuLookTicks)%cpuStepTicks == 0 {
			r, c, gr, gc := s.cursor/3, s.cursor%3, s.cpuGoal/3, s.cpuGoal%3
			switch {
			case r < gr:
				r++
			case r > gr:
				r--
			case c < gc:
				c++
			default:
				c--
			}
			s.cursor = r*3 + c
		}
	case s.cpuAt < 0:
		s.cpuAt = t
	case t-s.cpuAt >= cpuDwellTicks:
		s.choose(s.cursor)
	}
}

func (s *series) choose(i int) {
	s.chosen, s.cursor = i, i
	s.nextRound(s.infoFor(s.wall[i].Key))
}

func (s *series) infoFor(key string) game.Info {
	for _, list := range [][]game.Info{s.games, s.demos} {
		for _, info := range list {
			if info.Key == key {
				return info
			}
		}
	}
	panic("no game " + key)
}

// nearestOpen is the open machine closest to i, counting along the wall
// from it; there is always one while the series is on.
func (s *series) nearestOpen(i int) int {
	for d := range machines {
		if j := (i + d) % machines; s.wall[j].Owner < 0 {
			return j
		}
	}
	panic("no open machine")
}

// cpuPick is the machine the CPU (player 1) picks.  Picking a machine
// doesn't claim it: whoever wins its round does.  So there's no blocking a
// line, only not offering one: the CPU takes a machine that would give it
// a line, and otherwise one that wouldn't give its opponent one, if it
// can, preferring those on the most lines still open to it.  An easy CPU
// sometimes just picks any.
func (s *series) cpuPick() int {
	open := []int{}
	for i, m := range s.wall {
		if m.Owner < 0 {
			open = append(open, i)
		}
	}
	if s.skill == game.Easy && s.rng.IntN(3) == 0 {
		return open[s.rng.IntN(len(open))]
	}
	for _, i := range open {
		if s.completes(i, 1) {
			return i
		}
	}
	safe := slices.DeleteFunc(slices.Clone(open), func(i int) bool { return s.completes(i, 0) })
	if len(safe) == 0 {
		safe = open
	}
	best, bestN := safe[0], -1
	for _, i := range safe {
		n := 0
		for _, l := range lines {
			if slices.Contains(l[:], i) && !slices.ContainsFunc(l[:], func(j int) bool { return s.wall[j].Owner == 0 }) {
				n++
			}
		}
		if n > bestN {
			best, bestN = i, n
		}
	}
	return best
}

// completes says whether claiming machine i would give player p a line.
func (s *series) completes(i, p int) bool {
	for _, l := range lines {
		if !slices.Contains(l[:], i) {
			continue
		}
		n := 0
		for _, j := range l {
			if j == i || s.wall[j].Owner == p {
				n++
			}
		}
		if n == 3 {
			return true
		}
	}
	return false
}

func (s *series) play() {
	var in [2]game.Input
	for p := range in {
		in[p] = game.Input{Held: s.held[p], Pressed: s.pressed[p]}
	}
	for p, c := range s.cpus {
		if c != nil {
			in[p] = c.Think(s.g)
		}
	}
	s.pressed = [2]game.Buttons{}
	s.g.Step(in)
	s.events = append(s.events, game.EventsOf(s.g)...)

	r := s.g.Result()
	if !r.Done && s.tick >= s.limit() {
		// A demo round cut short has no result to show: the game only
		// judges who leads at its own limit, and calling it a draw would
		// be wrong as often as not.  The demo just moves on.
		if s.demo {
			s.nextRound(s.draw())
			return
		}
		r = game.Tie
	}
	if !r.Done {
		return
	}
	s.winner = r.Winner
	switch {
	case s.cycle != "":
		s.played++
		if r.Winner == 0 {
			s.cleared++
		} else if s.cycle == spin {
			s.lives--
		}
	case r.Winner >= 0 && !s.demo:
		s.wins[r.Winner]++
		s.wall[s.chosen].Owner = r.Winner
	}
	s.setPhase(Result)
}

// afterRound follows a round's result: the series is over if its winner
// has a line or the wall is full, and otherwise the loser picks next, or
// after a tie the same player picks again.
func (s *series) afterRound() {
	if s.demo {
		s.nextRound(s.draw())
		return
	}
	if s.cycle != "" {
		if s.cycle == spin && s.lives == 0 {
			s.setPhase(Over)
			return
		}
		s.nextRound(s.draw())
		return
	}
	w := s.winner
	if w >= 0 {
		for _, l := range lines {
			if s.wall[l[0]].Owner == w && s.wall[l[1]].Owner == w && s.wall[l[2]].Owner == w {
				s.line = l[:]
				break
			}
		}
	}
	if s.line == nil && s.wins[0]+s.wins[1] == machines {
		// A full wall without a line: nine machines can't be split
		// evenly, so the most machines decides it.
		w = 0
		if s.wins[1] > s.wins[0] {
			w = 1
		}
	}
	if s.line != nil || s.wins[0]+s.wins[1] == machines {
		s.winner, s.chosen = w, -1
		s.setPhase(Over)
		return
	}
	if w >= 0 {
		s.picker = 1 - w
	}
	s.cursor, s.chosen = s.nearestOpen(s.cursor), -1
	s.setPhase(Pick)
}

// fresh says whether the phase began this tick, so that what's sent now
// is the first word of it.
func (s *series) fresh() bool { return s.tick == 0 }

// takeEvents hands over the events gathered since it was last called.
func (s *series) takeEvents() []game.Event {
	ev := s.events
	s.events = nil
	return ev
}

// state is the series as clients see it.  The game's setup goes with the
// first state of each phase, which is always delivered.
func (s *series) state() stateMsg {
	st := stateMsg{
		Type: "state", Phase: s.phase, Tick: s.tick, Round: s.round,
		Wins: s.wins, Winner: s.winner, Demo: s.demo,
	}
	if s.demo {
		st.Names = s.demoNames
	}
	if s.cycle != "" {
		st.Cycle = &cycleState{Mode: s.cycle, Lives: s.lives, Cleared: s.cleared, Played: s.played, Paused: s.paused}
	}
	if !s.demo && s.cycle == "" && s.phase != Lobby {
		st.Wall = slices.Clone(s.wall[:])
		st.Picker, st.Cursor, st.Chosen, st.Line = s.picker, s.cursor, s.chosen, s.line
		if s.phase == Pick {
			st.Limit = pickTicks
		}
	}
	if s.info != nil && s.phase != Lobby && s.phase != Pick {
		st.Game, st.Limit, st.View = s.info.Key, s.limit(), s.g.View()
		if s.cycle == delicate {
			st.Limit = 0
		}
		if s.paused {
			st.View = nil
		}
		if s.fresh() {
			st.Setup = game.SetupOf(s.g)
		}
	}
	return st
}
