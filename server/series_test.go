package server

import (
	"maps"
	"math/rand/v2"
	"slices"
	"testing"

	"cybermat/game"
	"cybermat/games"
)

// fixed is a stub game that ends after a set number of ticks with a set
// result, or never, if ticks is zero.
type fixed struct {
	ticks, tick int
	winner      int
}

func (f *fixed) Step([2]game.Input) { f.tick++ }
func (f *fixed) View() any          { return f.tick }
func (f *fixed) Result() game.Result {
	if f.ticks > 0 && f.tick >= f.ticks {
		return game.Result{Done: true, Winner: f.winner}
	}
	return game.Ongoing
}

type idle struct{}

func (idle) Think(game.Game) game.Input { return game.Input{} }

// stub makes a game.Info for a fixed game.
func stub(key string, ticks, winner, limit int) game.Info {
	return game.Info{
		Key: key, Name: key, Limit: limit,
		New: func(uint64, game.Options) game.Game { return &fixed{ticks: ticks, winner: winner} },
		CPU: func(game.Game, int, int, uint64) game.CPU { return idle{} },
	}
}

func testSeries(list []game.Info) *series {
	return newSeries(list, rand.New(rand.NewPCG(1, 2)), true)
}

// afterSeries starts a series over the given games and runs it until it's
// over (or a generous number of ticks pass), then checks the rounds
// played and the final score.
func afterSeries(t *testing.T, name string, list []game.Info, wantRounds int, wantWins [2]int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		s := testSeries(list)
		s.start(host, game.Normal, "")
		for i := 0; i < 100000 && s.phase != Over; i++ {
			s.step()
		}
		if s.phase != Over || s.round != wantRounds || s.wins != wantWins {
			t.Errorf("phase %s after %d rounds, wins %v; want over after %d, %v",
				s.phase, s.round, s.wins, wantRounds, wantWins)
		}
	})
}

func TestSeriesRuns(t *testing.T) {
	afterSeries(t, "a sweep", []game.Info{stub("a", 10, 0, 100)}, 3, [2]int{3, 0})
	afterSeries(t, "ties score for no one", []game.Info{stub("a", 10, -1, 100), stub("b", 10, 1, 100)}, 5, [2]int{0, 3})
	afterSeries(t, "the limit ends a round as a tie", []game.Info{stub("a", 0, 0, 50), stub("b", 10, 0, 100)}, 5, [2]int{3, 0})
}

// checkPhases runs a series of one stub game, which ends after `ticks`,
// and checks the phase after each of the given numbers of steps.
func checkPhases(t *testing.T, name string, ticks int, steps []int, want []Phase) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		s := testSeries([]game.Info{stub("a", ticks, 0, 1000)})
		s.start(host, game.Normal, "")
		done := 0
		for i, n := range steps {
			for ; done < n; done++ {
				s.step()
			}
			if s.phase != want[i] {
				t.Errorf("after %d steps: %s, want %s", n, s.phase, want[i])
			}
		}
	})
}

func TestPhases(t *testing.T) {
	checkPhases(t, "intro, play, result, next intro", 30,
		[]int{0, introTicks - 1, introTicks, introTicks + 29, introTicks + 30, introTicks + 30 + resultTicks},
		[]Phase{Intro, Intro, Play, Play, Result, Intro})
}

// afterStarts sends a series in the lobby a start from each of the given
// players in turn, each asking to play only `only`, and checks which game
// the series settled on and whether it's running.
func afterStarts(t *testing.T, name string, from []int, only string, wantOnly string, wantPhase Phase) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		s := newSeries(games.All, rand.New(rand.NewPCG(1, 2)), true)
		for _, p := range from {
			s.start(p, game.Normal, only)
		}
		if s.only != wantOnly || s.phase != wantPhase {
			t.Errorf("only %q, phase %s; want %q, %s", s.only, s.phase, wantOnly, wantPhase)
		}
	})
}

func TestStart(t *testing.T) {
	afterStarts(t, "host picks the game", []int{host}, "pong", "pong", Intro)
	afterStarts(t, "guest can start, but not pick", []int{1}, "pong", "", Intro)
	afterStarts(t, "unknown game means all", []int{host}, "nope", "", Intro)
	afterStarts(t, "a running series ignores starts", []int{host, host}, "pong", "pong", Intro)
}

// checkPressed sends button states in turn, with no tick between, and
// checks what the next tick will see as pressed.
func checkPressed(t *testing.T, name string, helds []game.Buttons, want game.Buttons) {
	t.Helper()
	s := testSeries(games.All)
	for _, h := range helds {
		s.buttons(0, h)
	}
	if s.pressed[0] != want {
		t.Errorf("%s: pressed %b, want %b", name, s.pressed[0], want)
	}
}

func TestPressed(t *testing.T) {
	checkPressed(t, "tap within a tick", []game.Buttons{game.A, 0}, game.A)
	checkPressed(t, "held from before", []game.Buttons{game.Up, game.Up}, game.Up)
	checkPressed(t, "second button", []game.Buttons{game.Up, game.Up | game.A}, game.Up|game.A)
	checkPressed(t, "release only", []game.Buttons{0}, 0)
}

// TestPick plays three cycles through the games and checks that each
// cycle has every game once and that no game ever follows itself.
func TestPick(t *testing.T) {
	s := testSeries(games.All)
	n := len(games.All)
	prev := ""
	for cycle := 0; cycle < 3; cycle++ {
		seen := map[string]bool{}
		for i := 0; i < n; i++ {
			info := s.pick()
			if info.Key == prev && n > 1 {
				t.Fatalf("cycle %d: %s followed itself", cycle, info.Key)
			}
			seen[info.Key] = true
			s.info, prev = &info, info.Key
		}
		if len(seen) != n {
			t.Errorf("cycle %d saw %d of %d games", cycle, len(seen), n)
		}
	}
}

// eventful is a fixed game with a setup that reports a score event on
// every step.
type eventful struct{ fixed }

func (e *eventful) Setup() any { return "board" }
func (e *eventful) Events() []game.Event {
	return []game.Event{{Kind: game.Score, Player: e.tick % 2}}
}

// checkCarried starts a series of one eventful game, runs it `steps`
// ticks, and checks whether the state then carries the setup and how many
// events have been gathered.
func checkCarried(t *testing.T, name string, steps int, wantSetup bool, wantEvents int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		info := stub("e", 0, 0, 1000)
		info.New = func(uint64, game.Options) game.Game { return &eventful{} }
		s := testSeries([]game.Info{info})
		s.start(host, game.Normal, "")
		for range steps {
			s.step()
		}
		if got := s.state().Setup != nil; got != wantSetup {
			t.Errorf("setup sent: %v, want %v", got, wantSetup)
		}
		if got := len(s.takeEvents()); got != wantEvents {
			t.Errorf("%d events, want %d", got, wantEvents)
		}
	})
}

func TestCarried(t *testing.T) {
	checkCarried(t, "intro begins", 0, true, 0)
	checkCarried(t, "intro goes on", 1, false, 0)
	checkCarried(t, "play begins", introTicks, true, 0)
	checkCarried(t, "play goes on", introTicks+5, false, 5)
}

// checkSees says whether player p is told of an event by player `by`,
// private or not.
func checkSees(t *testing.T, name string, by int, private bool, p int, want bool) {
	t.Helper()
	ev := game.Event{Kind: game.Note, Player: by, Private: private}
	if got := ev.Sees(p); got != want {
		t.Errorf("%s: sees %v, want %v", name, got, want)
	}
}

func TestSees(t *testing.T) {
	checkSees(t, "public, to the other", 0, false, 1, true)
	checkSees(t, "private, to its player", 0, true, 0, true)
	checkSees(t, "private, to the other", 0, true, 1, false)
	checkSees(t, "private, to no one in particular", -1, true, 0, false)
}

// heard is a fixed game that remembers the last inputs it was stepped
// with.
type heard struct {
	fixed
	last [2]game.Input
}

func (h *heard) Step(in [2]game.Input) { h.fixed.Step(in); h.last = in }

// afterDemo makes a series against the CPU (or between two people, if
// people), asks it for a demo, has player 0 hold A throughout, and runs
// it `steps` ticks.  It checks whether the demo began, then the phase,
// the rounds played, the score, and whether the game ever heard player
// 0's button.
func afterDemo(t *testing.T, name string, people bool, info game.Info, steps int, wantBegan bool, wantPhase Phase, wantRounds int, wantWins [2]int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		var games []*heard
		inner := info.New
		info.New = func(seed uint64, o game.Options) game.Game {
			h := &heard{fixed: *inner(seed, o).(*fixed)}
			games = append(games, h)
			return h
		}
		s := newSeries([]game.Info{info}, rand.New(rand.NewPCG(1, 2)), !people)
		if began := s.attract(); began != wantBegan {
			t.Fatalf("attract began: %v, want %v", began, wantBegan)
		}
		for range steps {
			s.buttons(0, game.A)
			s.step()
		}
		if s.phase != wantPhase || s.round != wantRounds || s.wins != wantWins {
			t.Errorf("phase %s, %d rounds, wins %v; want %s, %d, %v",
				s.phase, s.round, s.wins, wantPhase, wantRounds, wantWins)
		}
		for _, h := range games {
			if h.last[0].Held != 0 {
				t.Errorf("the game heard player 0 holding %b", h.last[0].Held)
			}
		}
	})
}

func TestDemo(t *testing.T) {
	round := introTicks + 10 + resultTicks
	afterDemo(t, "plays on, scoring nothing", false, stub("a", 10, 0, 1000), 5*round+1, true, Intro, 6, [2]int{})
	afterDemo(t, "a round cut short goes on to the next", false, stub("a", 0, 0, 100*game.TickHz), introTicks+demoTicks, true, Intro, 2, [2]int{})
	afterDemo(t, "not between two people", true, stub("a", 10, 0, 1000), 10, false, Lobby, 0, [2]int{})
}

// checkLobby asks a series for a demo, if demo, runs it a little, then
// asks it back to the lobby, and checks whether that worked and where the
// series stands after.
func checkLobby(t *testing.T, name string, demo bool, wantOK bool, wantPhase Phase) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		s := testSeries([]game.Info{stub("a", 10, 0, 1000)})
		if demo {
			s.attract()
		}
		for range introTicks + 5 {
			s.step()
		}
		if ok := s.lobby(); ok != wantOK || s.phase != wantPhase || s.demo {
			t.Errorf("lobby %v, phase %s, demo %v; want %v, %s, false", ok, s.phase, s.demo, wantOK, wantPhase)
		}
	})
}

func TestLobby(t *testing.T) {
	checkLobby(t, "ends a demo", true, true, Lobby)
	checkLobby(t, "nothing to end", false, false, Lobby)
}

// checkDrawn runs a series of the games keyed in play, with demos keyed
// in demo, for a demo if demo is set or else a series, through `rounds`
// rounds, and checks the set of games it drew.
func checkDrawn(t *testing.T, name string, play, demo []string, isDemo bool, rounds int, want []string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		list := func(keys []string) []game.Info {
			var out []game.Info
			for _, k := range keys {
				out = append(out, stub(k, 10, 0, 1000))
			}
			return out
		}
		s := testSeries(list(play))
		s.demos = list(demo)
		if isDemo {
			s.attract()
		} else {
			s.start(host, game.Normal, "")
		}
		seen := map[string]bool{}
		for s.info != nil && s.round <= rounds && s.phase != Over {
			seen[s.info.Key] = true
			s.step()
		}
		got := slices.Sorted(maps.Keys(seen))
		if !slices.Equal(got, want) {
			t.Errorf("drew %v, want %v", got, want)
		}
	})
}

func TestDrawn(t *testing.T) {
	ab, abc := []string{"a", "b"}, []string{"a", "b", "c"}
	checkDrawn(t, "a series keeps to the play list", ab, abc, false, 4, ab)
	checkDrawn(t, "a demo draws from the demo list", ab, abc, true, 6, abc)
	checkDrawn(t, "a demo with no games", ab, nil, true, 0, []string{})
}
