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

// checkPhases runs a series of one stub game, which ends after `ticks`,
// with a person picking who lets the clock run out, and checks the phase
// after each of the given numbers of steps.
func checkPhases(t *testing.T, name string, ticks int, steps []int, want []Phase) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		s := testSeries([]game.Info{stub("a", ticks, 0, 1000)})
		s.start(host, game.Normal, nil)
		s.picker = 0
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
	pick := pickTicks
	checkPhases(t, "pick, intro, play, result, next pick", 30,
		[]int{0, pick - 1, pick, pick + introTicks, pick + introTicks + 30, pick + introTicks + 30 + resultTicks},
		[]Phase{Pick, Pick, Intro, Play, Result, Pick})
}

// afterStarts sends a series in the lobby a start from each of the given
// players in turn, each asking for the games `keys`, and checks the games
// the series settled on (none for all), whether it's running, and that
// every machine on the wall runs one of them.
func afterStarts(t *testing.T, name string, from []int, keys, wantSet []string, wantPhase Phase) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		s := newSeries(games.All, rand.New(rand.NewPCG(1, 2)), true)
		for _, p := range from {
			s.start(p, game.Normal, keys)
		}
		set := []string{}
		for _, g := range s.set {
			set = append(set, g.Key)
		}
		if !slices.Equal(set, wantSet) || s.phase != wantPhase {
			t.Errorf("set %q, phase %s; want %q, %s", set, s.phase, wantSet, wantPhase)
		}
		for i, m := range s.wall {
			if len(wantSet) > 0 && !slices.Contains(wantSet, m.Key) {
				t.Errorf("machine %d runs %q, not one of %q", i, m.Key, wantSet)
			}
		}
	})
}

func TestStart(t *testing.T) {
	all := []string{}
	afterStarts(t, "host picks one game", []int{host}, []string{"volley"}, []string{"volley"}, Pick)
	afterStarts(t, "host picks two", []int{host}, []string{"volley", "recall"}, []string{"volley", "recall"}, Pick)
	afterStarts(t, "no choice means all", []int{host}, nil, all, Pick)
	afterStarts(t, "guest can start, but not choose", []int{1}, []string{"volley"}, all, Pick)
	afterStarts(t, "unknown games are dropped", []int{host}, []string{"nope", "volley"}, []string{"volley"}, Pick)
	afterStarts(t, "only unknown games means all", []int{host}, []string{"nope"}, all, Pick)
	afterStarts(t, "a game named twice counts once", []int{host}, []string{"volley", "volley"}, []string{"volley"}, Pick)
	afterStarts(t, "a running series ignores starts", []int{host, host}, []string{"volley"}, []string{"volley"}, Pick)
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

// TestDraw plays three cycles through the games and checks that each
// cycle has every game once and that no game ever follows itself.
func TestDraw(t *testing.T) {
	s := testSeries(games.All)
	n := len(games.All)
	prev := ""
	for cycle := 0; cycle < 3; cycle++ {
		seen := map[string]bool{}
		for i := 0; i < n; i++ {
			info := s.draw()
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
		s.start(host, game.Normal, nil)
		s.choose(0)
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

// checkLobby puts a series in the lobby, a demo ("demo"), a series
// being played ("play") or one decided ("over"), as `from` says, then
// asks it back to the lobby, and checks whether that worked and where the
// series stands after.
func checkLobby(t *testing.T, name, from string, wantOK bool, wantPhase Phase) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		s := testSeries([]game.Info{stub("a", 10, 0, 1000)})
		switch from {
		case "demo":
			s.attract()
		case "play", "over":
			s.start(host, game.Normal, nil)
		}
		for range introTicks + 5 {
			s.step()
		}
		if from == "over" {
			s.setPhase(Over)
		}
		if ok := s.lobby(); ok != wantOK || s.phase != wantPhase || s.demo {
			t.Errorf("lobby %v, phase %s, demo %v; want %v, %s, false", ok, s.phase, s.demo, wantOK, wantPhase)
		}
	})
}

func TestLobby(t *testing.T) {
	checkLobby(t, "ends a demo", "demo", true, Lobby)
	checkLobby(t, "nothing to end", "lobby", false, Lobby)
	checkLobby(t, "leaves a decided series", "over", true, Lobby)
	checkLobby(t, "not one being played", "play", false, Pick)
}

// checkDrawn makes a series of the games keyed in play, with demos keyed
// in demo, and checks the set of games it draws: for a demo, if isDemo,
// those its first `rounds` rounds play, and otherwise those on its wall.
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
		}
		seen := map[string]bool{}
		if !isDemo && s.start(host, game.Normal, nil) {
			for _, m := range s.wall {
				seen[m.Key] = true
			}
		}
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

// afterWall starts a series over the given games and runs it until it's
// over (or a generous number of ticks pass), with no one pressing
// anything, so that a person's picks are made for them when time runs
// out.  It checks the winner, and that it won by a line, if wantLine, or
// else by filling the wall.
func afterWall(t *testing.T, name string, list []game.Info, wantWinner int, wantLine bool) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		s := testSeries(list)
		s.start(host, game.Normal, nil)
		for i := 0; i < 1000000 && s.phase != Over; i++ {
			s.step()
		}
		if s.phase != Over || s.winner != wantWinner || (s.line != nil) != wantLine {
			t.Fatalf("phase %s, winner %d, line %v; want over, %d, line %v", s.phase, s.winner, s.line, wantWinner, wantLine)
		}
		for _, i := range s.line {
			if s.wall[i].Owner != s.winner {
				t.Errorf("line %v isn't all the winner's: %v", s.line, s.wall)
			}
		}
	})
}

func TestWallRuns(t *testing.T) {
	afterWall(t, "a sweep", []game.Info{stub("a", 10, 0, 100)}, 0, true)
	afterWall(t, "ties claim nothing", []game.Info{alternate(stub("a", 10, -1, 100), stub("a", 10, 1, 100))}, 1, true)
	afterWall(t, "the limit ends a round as a tie", []game.Info{alternate(stub("a", 0, 0, 50), stub("a", 10, 0, 100))}, 0, true)
}

// owners makes a wall from a string of nine owners: 0 or 1, or . for an
// open machine.
func owners(s string) [machines]machine {
	var w [machines]machine
	for i, c := range s {
		w[i] = machine{Key: "a", Owner: map[rune]int{'0': 0, '1': 1, '.': -1}[c]}
	}
	return w
}

// checkAfterRound sets a series in the result phase of a round on wall
// (as owners gives it, the round's machine already claimed), won by
// winner, with picker having picked, and checks where it goes next: the
// phase, the winner if it's over, or else who picks.
func checkAfterRound(t *testing.T, name, wall string, winner, picker int, wantPhase Phase, wantWho int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		s := testSeries([]game.Info{stub("a", 10, 0, 100)})
		s.start(host, game.Normal, nil)
		s.wall, s.winner, s.picker = owners(wall), winner, picker
		for _, m := range s.wall {
			if m.Owner >= 0 {
				s.wins[m.Owner]++
			}
		}
		s.afterRound()
		who := s.picker
		if s.phase == Over {
			who = s.winner
		}
		if s.phase != wantPhase || who != wantWho {
			t.Errorf("phase %s, who %d; want %s, %d", s.phase, who, wantPhase, wantWho)
		}
	})
}

func TestAfterRound(t *testing.T) {
	checkAfterRound(t, "the loser picks", "0........", 0, 1, Pick, 1)
	checkAfterRound(t, "after a tie, the same picker", "0........", -1, 0, Pick, 0)
	checkAfterRound(t, "a row wins", "00011....", 0, 1, Over, 0)
	checkAfterRound(t, "a column wins", "1.01.01..", 1, 0, Over, 1)
	checkAfterRound(t, "a diagonal wins", "1.0.10..1", 1, 0, Over, 1)
	checkAfterRound(t, "a full wall goes to the most", "011100001", 1, 0, Over, 0)
}

// checkPicking sets a person picking on wall (as owners gives it), from
// the centre, presses each of the given buttons on its own tick, and
// checks where the cursor ends and which machine was chosen (-1 for none).
func checkPicking(t *testing.T, name, wall string, presses []game.Buttons, wantCursor, wantChosen int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		s := testSeries([]game.Info{stub("a", 10, 0, 100)})
		s.start(host, game.Normal, nil)
		s.wall, s.picker, s.cursor = owners(wall), 0, 4
		for _, b := range presses {
			s.buttons(0, b)
			s.step()
			s.buttons(0, 0)
		}
		if s.cursor != wantCursor || s.chosen != wantChosen {
			t.Errorf("cursor %d, chosen %d; want %d, %d", s.cursor, s.chosen, wantCursor, wantChosen)
		}
	})
}

func TestPicking(t *testing.T) {
	U, D, L, R, A := game.Up, game.Down, game.Left, game.Right, game.A
	checkPicking(t, "move and pick", ".........", []game.Buttons{U, L, A}, 0, 0)
	checkPicking(t, "moves wrap", ".........", []game.Buttons{R, R, D, D}, 0, -1)
	checkPicking(t, "a claimed machine can't be picked", "....0....", []game.Buttons{A}, 4, -1)
}

// checkCPUPick sets the CPU, at Normal, picking on wall (as owners gives
// it), and checks the machine it picks.
func checkCPUPick(t *testing.T, name, wall string, want int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		s := testSeries([]game.Info{stub("a", 10, 0, 100)})
		s.start(host, game.Normal, nil)
		s.wall = owners(wall)
		if got := s.cpuPick(); got != want {
			t.Errorf("picked %d, want %d", got, want)
		}
	})
}

func TestCPUPick(t *testing.T) {
	checkCPUPick(t, "the centre first", ".........", 4)
	checkCPUPick(t, "a machine for its line", "11.0.0...", 2)
	checkCPUPick(t, "not one for its rival's", "00.......", 4)
	checkCPUPick(t, "its rival's if nothing else", "0.0110101", 1)
}

// alternate is a game that plays as first and second by turns, so that a
// machine that ties doesn't tie for ever.
func alternate(first, second game.Info) game.Info {
	n := 0
	info := first
	info.New = func(seed uint64, o game.Options) game.Game {
		n++
		if n%2 == 1 {
			return first.New(seed, o)
		}
		return second.New(seed, o)
	}
	return info
}

// checkFirstPick starts a series, against the CPU or between two people,
// with each of several seeds, and checks who picks first: always the
// person against the CPU, and either player between two people.
func checkFirstPick(t *testing.T, name string, vsCPU bool, want []int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		seen := map[int]bool{}
		for seed := range uint64(20) {
			s := newSeries([]game.Info{stub("a", 10, 0, 100)}, rand.New(rand.NewPCG(seed, 2)), vsCPU)
			s.start(host, game.Normal, nil)
			seen[s.picker] = true
		}
		if got := slices.Sorted(maps.Keys(seen)); !slices.Equal(got, want) {
			t.Errorf("first pickers %v, want %v", got, want)
		}
	})
}

func TestFirstPick(t *testing.T) {
	checkFirstPick(t, "the person, against the CPU", true, []int{0})
	checkFirstPick(t, "either, between people", false, []int{0, 1})
}

// checkCPUPace sets the CPU picking on wall (as owners gives it), from
// machine `from`, and checks which machine it picks and that it takes
// between minTicks and maxTicks to do it.
func checkCPUPace(t *testing.T, name, wall string, from, want, minTicks, maxTicks int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		s := testSeries([]game.Info{stub("a", 10, 0, 100)})
		s.start(host, game.Normal, nil)
		s.wall, s.picker, s.cursor = owners(wall), 1, from
		n := 0
		for s.phase == Pick && n < pickTicks {
			s.step()
			n++
		}
		if s.chosen != want || n < minTicks || n > maxTicks {
			t.Errorf("picked %d after %d ticks; want %d after %d to %d", s.chosen, n, want, minTicks, maxTicks)
		}
	})
}

func TestCPUPace(t *testing.T) {
	sec := game.TickHz
	checkCPUPace(t, "already there", ".........", 4, 4, 3*sec/2, 2*sec)
	checkCPUPace(t, "walks corner to corner", "11.0.0...", 6, 2, 3*sec, 7*sec/2)
}

// checkStartPress has a person hold the given buttons (as the key that
// starts a series is held) and then start a series, and checks that after
// a tick the wall is still being picked from: the start press isn't a
// pick.
func checkStartPress(t *testing.T, name string, held game.Buttons) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		s := testSeries([]game.Info{stub("a", 10, 0, 100)})
		s.buttons(0, held)
		s.start(host, game.Normal, nil)
		s.step()
		if s.phase != Pick || s.chosen != -1 {
			t.Errorf("phase %s, chosen %d; want pick, none", s.phase, s.chosen)
		}
	})
}

func TestStartPress(t *testing.T) {
	checkStartPress(t, "space to start", game.A)
	checkStartPress(t, "nothing held", 0)
}

// checkNames makes a series, against the CPU or not, optionally starts a
// demo, and checks how many CPU names it has: one for the opponent, if
// it's the CPU, and two different ones in a demo, all from cpuNames.
func checkNames(t *testing.T, name string, vsCPU, demo bool, wantOpponent bool, wantDemo int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		s := newSeries([]game.Info{stub("a", 10, 0, 100)}, rand.New(rand.NewPCG(1, 2)), vsCPU)
		if demo {
			s.attract()
		}
		names := s.state().Names
		if (s.cpuName != "") != wantOpponent || len(names) != wantDemo {
			t.Fatalf("opponent %q, demo names %v; want opponent %v, %d demo names", s.cpuName, names, wantOpponent, wantDemo)
		}
		for _, n := range append(names, s.cpuName) {
			if n != "" && !slices.Contains(cpuNames, n) {
				t.Errorf("%q isn't a CPU name", n)
			}
		}
		if len(names) == 2 && names[0] == names[1] {
			t.Errorf("both demo CPUs are %s", names[0])
		}
	})
}

func TestNames(t *testing.T) {
	checkNames(t, "against the CPU", true, false, true, 0)
	checkNames(t, "a demo", true, true, true, 2)
	checkNames(t, "between people", false, false, false, 0)
}

// solo makes a stub game with a solo round, which ends after ticks ticks
// with winner, or never, if ticks is zero.
func solo(key string, ticks, winner, limit int) game.Info {
	info := stub(key, ticks, winner, limit)
	info.Solo = true
	return info
}

// afterSpin starts a spin cycle of the given games, against the CPU
// or not, and plays it for rounds rounds of roundTicks ticks each, then
// checks whether it started, the phase, the machines left and the games
// cleared, and that every round played was of a game with a solo round.
func afterSpin(t *testing.T, name string, list []game.Info, vsCPU bool, rounds, roundTicks int, wantOK bool, wantPhase Phase, wantLives, wantCleared int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		s := newSeries(list, rand.New(rand.NewPCG(1, 2)), vsCPU)
		if ok := s.startCycle(spin, nil); ok != wantOK {
			t.Fatalf("started %v, want %v", ok, wantOK)
		}
		for range rounds * (introTicks + roundTicks + resultTicks) {
			s.step()
			if s.info != nil && !s.info.Solo {
				t.Fatalf("round %d is %s, which has no solo round", s.round, s.info.Key)
			}
		}
		if s.phase != wantPhase || s.lives != wantLives || s.cleared != wantCleared {
			t.Errorf("phase %s, lives %d, cleared %d; want %s, %d, %d",
				s.phase, s.lives, s.cleared, wantPhase, wantLives, wantCleared)
		}
	})
}

func TestSpin(t *testing.T) {
	won, lost := solo("won", 10, 0, 1000), solo("lost", 10, 1, 1000)
	duel := stub("duel", 10, 0, 1000)
	afterSpin(t, "wins keep it going", []game.Info{won}, true, 5, 10, true, Intro, 3, 5)
	afterSpin(t, "a loss breaks a machine", []game.Info{lost}, true, 2, 10, true, Intro, 1, 0)
	afterSpin(t, "the third loss ends it", []game.Info{lost}, true, 3, 10, true, Over, 0, 0)
	afterSpin(t, "running out the clock loses", []game.Info{solo("slow", 0, 0, 30)}, true, 1, 30, true, Intro, 2, 0)
	afterSpin(t, "only games with a solo round", []game.Info{duel, won}, true, 4, 10, true, Intro, 3, 4)
	afterSpin(t, "none without them", []game.Info{duel}, true, 0, 0, false, Lobby, 0, 0)
	afterSpin(t, "not between two people", []game.Info{won}, false, 0, 0, false, Lobby, 0, 0)
}

// afterPause starts a spin cycle of a game that never ends, plays it
// for ticks ticks, then sends each of the given messages in turn ("pause",
// "resume" or "quit"), stepping between them, and checks which were
// taken, whether it's paused, whether its view is shown, how far play's
// clock got and the phase.
func afterPause(t *testing.T, name string, ticks int, msgs []string, wantOK []bool, wantPaused, wantView bool, wantTick int, wantPhase Phase) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		s := newSeries([]game.Info{solo("endless", 0, 0, 100000)}, rand.New(rand.NewPCG(1, 2)), true)
		s.startCycle(spin, nil)
		for range introTicks + ticks {
			s.step()
		}
		var ok []bool
		for _, m := range msgs {
			switch m {
			case "quit":
				ok = append(ok, s.lobby())
			default:
				ok = append(ok, s.pause(m == "pause"))
			}
			for range 30 {
				s.step()
			}
		}
		st := s.state()
		if !slices.Equal(ok, wantOK) || s.paused != wantPaused || (st.View != nil) != wantView || s.phase != wantPhase || (s.phase == Play && s.tick != wantTick) {
			t.Errorf("took %v, paused %v, view %v, tick %d, phase %s; want %v, %v, %v, %d, %s",
				ok, s.paused, st.View != nil, s.tick, s.phase, wantOK, wantPaused, wantView, wantTick, wantPhase)
		}
	})
}

func TestPause(t *testing.T) {
	afterPause(t, "pausing stops the clock and hides the game", 10, []string{"pause"}, []bool{true}, true, false, 10, Play)
	afterPause(t, "resuming starts it again", 10, []string{"pause", "resume"}, []bool{true, true}, false, true, 40, Play)
	afterPause(t, "pausing twice is once", 10, []string{"pause", "pause"}, []bool{true, false}, true, false, 10, Play)
	afterPause(t, "quitting from a pause", 10, []string{"pause", "quit"}, []bool{true, true}, false, false, 0, Lobby)
	afterPause(t, "no quitting without a pause", 10, []string{"quit"}, []bool{false}, false, true, 40, Play)
}

// afterDelicate starts a delicate cycle of the given games, with the given
// keys chosen, and plays it for rounds rounds of roundTicks ticks each,
// then checks whether it started, the phase, the rounds played and games
// cleared, and the game last played.
func afterDelicate(t *testing.T, name string, list []game.Info, keys []string, rounds, roundTicks int, wantOK bool, wantPhase Phase, wantPlayed, wantCleared int, wantGame string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		s := testSeries(list)
		if ok := s.startCycle(delicate, keys); ok != wantOK {
			t.Fatalf("started %v, want %v", ok, wantOK)
		}
		for range rounds * (introTicks + roundTicks + resultTicks) {
			s.step()
		}
		game := ""
		if s.info != nil {
			game = s.info.Key
		}
		if s.phase != wantPhase || s.played != wantPlayed || s.cleared != wantCleared || s.lives != 0 || game != wantGame {
			t.Errorf("phase %s, played %d, cleared %d, lives %d, game %q; want %s, %d, %d, 0, %q",
				s.phase, s.played, s.cleared, s.lives, game, wantPhase, wantPlayed, wantCleared, wantGame)
		}
	})
}

func TestDelicate(t *testing.T) {
	won, lost := solo("won", 10, 0, 1000), solo("lost", 10, 1, 1000)
	afterDelicate(t, "losses don't end it", []game.Info{lost}, nil, 5, 10, true, Intro, 5, 0, "lost")
	afterDelicate(t, "wins are cleared", []game.Info{won}, nil, 4, 10, true, Intro, 4, 4, "won")
	afterDelicate(t, "no clock", []game.Info{solo("slow", 0, 0, 30)}, nil, 1, 3000, true, Play, 0, 0, "slow")
	afterDelicate(t, "one game, chosen", []game.Info{won, lost}, []string{"lost"}, 3, 10, true, Intro, 3, 0, "lost")
	afterDelicate(t, "chosen games need a solo round", []game.Info{stub("duel", 10, 0, 1000), won}, []string{"duel"}, 0, 0, false, Lobby, 0, 0, "")
}

// afterQuit starts a cycle of a game that never ends, plays a little,
// pauses if told to, and quits, then checks whether the quit was taken
// and the phase.
func afterQuit(t *testing.T, name, mode string, pause, wantOK bool, wantPhase Phase) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		s := testSeries([]game.Info{solo("endless", 0, 0, 100000)})
		s.startCycle(mode, nil)
		for range introTicks + 10 {
			s.step()
		}
		if pause {
			s.pause(true)
		}
		if ok := s.quit(); ok != wantOK || s.phase != wantPhase || s.paused {
			t.Errorf("quit %v, phase %s, paused %v; want %v, %s, false", ok, s.phase, s.paused, wantOK, wantPhase)
		}
	})
}

func TestQuit(t *testing.T) {
	afterQuit(t, "a delicate cycle ends with its tally", delicate, true, true, Over)
	afterQuit(t, "a spin cycle is abandoned", spin, true, true, Lobby)
	afterQuit(t, "not without a pause", delicate, false, false, Play)
}
