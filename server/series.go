package server

import (
	"math/rand/v2"
	"slices"

	"cybermat/game"
)

// Phase is where a series stands.
type Phase string

const (
	Lobby  Phase = "lobby"  // no series yet; waiting for a start
	Intro  Phase = "intro"  // a round's game is shown, not yet running
	Play   Phase = "play"   // the round is running
	Result Phase = "result" // the round is over and its winner shown
	Over   Phase = "over"   // the series is decided; waiting for a rematch
)

const (
	host        = 0 // the player whose settings are used
	winsNeeded  = 3
	introTicks  = game.TickHz * 5 / 2
	resultTicks = game.TickHz * 4  // the first 1.6 s show the game ending, before the card
	demoTicks   = game.TickHz * 20 // the longest a demo round may run
)

// series runs best-of-five series between two players: which game each
// round plays, its intro, play and result, and the score.  It knows
// nothing of connections; a match feeds it buttons and ticks, and sends
// out what it reports.
type series struct {
	games []game.Info // what rounds are drawn from
	demos []game.Info // what demo rounds are drawn from
	rng   *rand.Rand
	vsCPU bool // whether player 1 is the CPU
	// demo is set while the series is an attract-mode demo: the CPU plays
	// both seats, round after round, for no score, until asked to stop.
	demo bool

	skill int
	only  string // the one game every round plays, if set

	phase  Phase
	tick   int // ticks since the phase began
	round  int
	wins   [2]int
	winner int         // the last round's winner, -1 for a tie
	bag    []game.Info // games still to come before any repeats

	info *game.Info
	g    game.Game
	cpus [2]game.CPU // nil for a seat a person plays
	// events gathers what the game reports happening, until it's taken.
	events []game.Event

	held, pressed [2]game.Buttons
}

func newSeries(games []game.Info, rng *rand.Rand, vsCPU bool) *series {
	return &series{games: games, demos: games, rng: rng, vsCPU: vsCPU, skill: game.Normal, phase: Lobby}
}

// buttons records what player p is holding now.  Anything newly down
// counts as pressed until the next tick, even if it's let go first.
func (s *series) buttons(p int, held game.Buttons) {
	s.pressed[p] |= held &^ s.held[p]
	s.held[p] = held
}

// start begins a series, if none is running, and says whether it did.
// Only the host's settings count; either player may start.
func (s *series) start(p, skill int, only string) bool {
	if s.phase != Lobby && s.phase != Over {
		return false
	}
	if p == host {
		s.skill = max(game.Easy, min(game.Hard, skill))
		s.only = ""
		if _, ok := s.byKey(only); ok {
			s.only = only
		}
	}
	s.wins, s.round, s.bag = [2]int{}, 0, nil
	s.nextRound()
	return true
}

// attract begins an attract-mode demo, if the series is waiting for a start
// and the other seat is the CPU's, and says whether it did.  A series
// between two people never shows one: neither may have asked for it.
func (s *series) attract() bool {
	if !s.vsCPU || len(s.demos) == 0 || (s.phase != Lobby && s.phase != Over) {
		return false
	}
	s.demo = true
	s.wins, s.round, s.bag = [2]int{}, 0, nil
	s.nextRound()
	return true
}

// lobby ends a demo, going back to waiting for a start, and says whether
// there was one to end.
func (s *series) lobby() bool {
	if !s.demo {
		return false
	}
	s.demo = false
	s.wins, s.round, s.info = [2]int{}, 0, nil
	s.setPhase(Lobby)
	return true
}

// limit is how long the round in play may run: its game's limit, or less
// in a demo.
func (s *series) limit() int {
	if s.demo {
		return min(s.info.Limit, demoTicks)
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

// pool is what rounds are drawn from now: the demo games, in a demo.
func (s *series) pool() []game.Info {
	if s.demo {
		return s.demos
	}
	return s.games
}

// pick chooses the next round's game.  Each game comes up once, in random
// order, before any comes up again, and no game follows itself.
func (s *series) pick() game.Info {
	if info, ok := s.byKey(s.only); ok && !s.demo {
		return info
	}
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

func (s *series) nextRound() {
	info := s.pick()
	seed := s.rng.Uint64()
	s.info = &info
	s.g = info.New(seed, game.Options{Behind: s.behind()})
	s.cpus = [2]game.CPU{}
	switch {
	case s.demo:
		for p := range s.cpus {
			s.cpus[p] = info.CPU(s.g, p, game.Normal, seed^uint64(p+1)*0x5851f42d4c957f2d)
		}
	case s.vsCPU:
		s.cpus[1] = info.CPU(s.g, 1, s.skill, seed^0x5851f42d4c957f2d)
	}
	s.round++
	s.setPhase(Intro)
}

func (s *series) setPhase(p Phase) { s.phase, s.tick = p, 0 }

// step advances the series one tick: the intro and result run out on
// their timers, and a round in play steps its game, ending at its result
// or its limit.
func (s *series) step() {
	s.tick++
	switch s.phase {
	case Intro:
		if s.tick >= introTicks {
			s.pressed = [2]game.Buttons{}
			s.setPhase(Play)
		}
	case Play:
		s.play()
	case Result:
		if s.tick >= resultTicks {
			if w := s.winner; !s.demo && w >= 0 && s.wins[w] >= winsNeeded {
				s.setPhase(Over)
			} else {
				s.nextRound()
			}
		}
	}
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
			s.nextRound()
			return
		}
		r = game.Tie
	}
	if !r.Done {
		return
	}
	s.winner = r.Winner
	if r.Winner >= 0 && !s.demo {
		s.wins[r.Winner]++
	}
	s.setPhase(Result)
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
	if s.info != nil && s.phase != Lobby {
		st.Game, st.Limit, st.View = s.info.Key, s.limit(), s.g.View()
		if s.fresh() {
			st.Setup = game.SetupOf(s.g)
		}
	}
	return st
}
