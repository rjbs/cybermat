package simon

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"cybermat/game"
	"cybermat/game/gametest"
)

// padLetters writes each pad as a letter: up, right, down, left.
const padLetters = "urdl"

// tune is the sequence most tests are played with, long enough for any of
// them.
const tune = "urdl ldru uudd rrll"

// withTune makes a game whose sequence will be notes, written in
// padLetters with spaces ignored.
func withTune(notes string) *Game {
	g := New(1)
	for _, ch := range strings.ReplaceAll(notes, " ", "") {
		g.seq = append(g.seq, strings.IndexRune(padLetters, ch))
	}
	return g
}

func letters(pads []int) string {
	var sb strings.Builder
	for _, p := range pads {
		sb.WriteByte(padLetters[p])
	}
	return sb.String()
}

// player plays a script: for each sequence in turn, separated by spaces,
// a character per press, '+' for the right pad and 'x' for a wrong one,
// each press gap ticks after the last or after repeating begins.  A
// script that runs out before its sequence does leaves the player to
// time out.
type player struct {
	parts []string
	gap   int
	round int
	n     int // presses made this sequence
	idle  int
}

func newPlayer(script string, gap int) *player {
	return &player{parts: strings.Fields(script), gap: gap, round: -1}
}

func (s *player) input(g *Game, p int) game.Input {
	pl := &g.P[p]
	if g.Phase != Repeating || pl.Done || pl.Out {
		return game.Input{}
	}
	if s.round != g.Round {
		s.round, s.n, s.idle = g.Round, 0, 0
	}
	if s.idle++; s.idle < s.gap || g.Round >= len(s.parts) || s.n >= len(s.parts[g.Round]) {
		return game.Input{}
	}
	pad := g.seq[pl.Progress]
	if s.parts[g.Round][s.n] == 'x' {
		pad = (pad + 2) % Pads
	}
	s.n++
	s.idle = 0
	return game.Input{Held: padButtons[pad], Pressed: padButtons[pad]}
}

// run plays g with scripts at gaps until the round ends, the limit, or
// ticks steps, calling each after every step.
func run(g *Game, scripts [2]string, gaps [2]int, ticks int, each func()) {
	ps := [2]*player{newPlayer(scripts[0], gaps[0]), newPlayer(scripts[1], gaps[1])}
	for range ticks {
		if g.result.Done {
			return
		}
		g.Step([2]game.Input{ps[0].input(g, 0), ps[1].input(g, 1)})
		if each != nil {
			each()
		}
	}
}

// played starts g at sequence round, and checks when the notes of its
// playback sound, how long each is lit on the display, and when
// repeating begins, all in ticks from the playback's start.
func played(t *testing.T, name string, round, wantOn, wantStep, wantRepeat int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := withTune(tune)
		g.Round, g.Len = round, StartLen+round
		var start, repeat int
		var at, lit []int
		var notes []int
		run(g, [2]string{}, [2]int{1, 1}, 1000, func() {
			if g.Phase == Playing && g.T == 0 {
				start = g.Tick
			}
			if g.Phase == Repeating && repeat == 0 {
				repeat = g.Tick - start
			}
			if repeat == 0 && start > 0 {
				lit = append(lit, g.View().(view).Lit)
			}
			for _, ev := range g.Events() {
				if ev.Kind == game.Note && ev.Player < 0 {
					at = append(at, g.Tick-start)
					notes = append(notes, slices.Index(Pitches[:], ev.Pitch))
				}
			}
		})
		var wantAt, wantLit []int
		for i := range StartLen + round {
			wantAt = append(wantAt, i*wantStep)
			for k := range wantStep {
				if k < wantOn {
					wantLit = append(wantLit, g.seq[i])
				} else {
					wantLit = append(wantLit, -1)
				}
			}
		}
		wantLit = wantLit[:wantRepeat]
		if !slices.Equal(at, wantAt) {
			t.Errorf("notes at %v, want %v", at, wantAt)
		}
		if got, want := letters(notes), letters(g.seq[:StartLen+round]); got != want {
			t.Errorf("played %s, want %s", got, want)
		}
		if !slices.Equal(lit, wantLit) {
			t.Errorf("lit %v,\nwant %v", lit, wantLit)
		}
		if repeat != wantRepeat {
			t.Errorf("repeating from %d, want %d", repeat, wantRepeat)
		}
	})
}

func TestPlayback(t *testing.T) {
	played(t, "the first", 0, 24, 34, 126)
	played(t, "the second", 1, 22, 31, 146)
	played(t, "the sixth", 5, 14, 19, 166)
	played(t, "as fast as it gets", 9, 10, 15, 190)
}

// sequences plays tune with scripts at gaps, and checks each sequence
// played, in padLetters.
func sequences(t *testing.T, name string, scripts [2]string, gaps [2]int, want []string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := withTune(tune)
		var got []string
		run(g, scripts, gaps, Limit, func() {
			for _, ev := range g.Events() {
				if ev.Kind != game.Note || ev.Player >= 0 {
					continue
				}
				if g.T == 0 {
					got = append(got, "")
				}
				got[len(got)-1] += string(padLetters[slices.Index(Pitches[:], ev.Pitch)])
			}
		})
		if !slices.Equal(got, want) {
			t.Errorf("played %v, want %v", got, want)
		}
	})
}

func TestGrowth(t *testing.T) {
	sequences(t, "one", [2]string{"+++x", "++++"}, [2]int{10, 10}, []string{"urdl"})
	sequences(t, "three", [2]string{"++++ +++++ ++++x", "++++ +++++ ++++++"}, [2]int{10, 20},
		[]string{"urdl", "urdll", "urdlld"})
}

// newSeq checks that seed's sequence grows a note at a time, only as each
// is played, and is the same when played again.
func newSeq(t *testing.T, seed uint64) {
	t.Helper()
	play := func() []int {
		g := New(seed)
		run(g, [2]string{"++++ +++++ ++++++", "++++ +++++ ++++++"}, [2]int{5, 5}, Limit, func() {
			if g.Phase == Playing && len(g.seq) != g.Len {
				t.Fatalf("seed %d: %d notes made playing %d", seed, len(g.seq), g.Len)
			}
		})
		return g.seq
	}
	if a, b := play(), play(); len(a) != StartLen+3 || !slices.Equal(a, b) {
		t.Errorf("seed %d: played %v, then %v", seed, a, b)
	}
}

func TestSequences(t *testing.T) {
	for seed := uint64(1); seed <= 20; seed++ {
		newSeq(t, seed)
	}
}

// entered plays tune with scripts at gaps for ticks, and checks each
// player's progress through the sequence, whether done, and whether out.
func entered(t *testing.T, name string, scripts [2]string, gaps [2]int, ticks int, want [2]string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := withTune(tune)
		run(g, scripts, gaps, ticks, nil)
		for p, pl := range g.P {
			got := fmt.Sprintf("round %d progress %d", g.Round, pl.Progress)
			if pl.Done {
				got += " done"
			}
			if pl.Out {
				got += " out"
			}
			if got != want[p] {
				t.Errorf("player %d: %s, want %s", p, got, want[p])
			}
		}
	})
}

// repeat is when repeating begins in the first sequence, and press the
// ticks allowed each press in it.
const (
	repeat = Pause + 126
	press  = 90
)

func TestEntry(t *testing.T) {
	both := func(s string) [2]string { return [2]string{s, s} }
	entered(t, "nothing yet", both("++++"), [2]int{10, 10}, repeat+9, both("round 0 progress 0"))
	entered(t, "a press", both("++++"), [2]int{10, 10}, repeat+10, both("round 0 progress 1"))
	entered(t, "at different paces", both("++++"), [2]int{10, 20}, repeat+40,
		[2]string{"round 0 progress 4 done", "round 0 progress 2"})
	entered(t, "both through, resting", both("++++"), [2]int{10, 20}, repeat+80, both("round 1 progress 4 done"))
	entered(t, "the next sequence", both("++++ +"), [2]int{10, 20}, repeat+80+Pause+146+20,
		both("round 1 progress 1"))
	entered(t, "a wrong press", [2]string{"++x+", "++++"}, [2]int{10, 30}, repeat+30,
		[2]string{"round 0 progress 2 out", "round 0 progress 1"})
	entered(t, "pressed at the last moment", [2]string{"+", "++++"}, [2]int{press, 10}, repeat+press,
		[2]string{"round 0 progress 1", "round 0 progress 4 done"})
	entered(t, "too late", [2]string{"+", "++++"}, [2]int{press + 1, 10}, repeat+press+1,
		[2]string{"round 0 progress 0 out", "round 0 progress 4 done"})
	entered(t, "timed out after a press", [2]string{"+", "++++"}, [2]int{10, 10}, repeat+10+press,
		[2]string{"round 0 progress 1 out", "round 0 progress 4 done"})
	entered(t, "not out a tick sooner", [2]string{"+", "++++"}, [2]int{10, 10}, repeat+10+press-1,
		[2]string{"round 0 progress 1", "round 0 progress 4 done"})
}

// pressTime checks the ticks allowed each press in sequence round.
func pressTime(t *testing.T, round, want int) {
	t.Helper()
	if got := PressTicks(round); got != want {
		t.Errorf("round %d: %d ticks a press, want %d", round, got, want)
	}
}

func TestPressTime(t *testing.T) {
	pressTime(t, 0, 90)
	pressTime(t, 1, 85)
	pressTime(t, 4, 70)
	pressTime(t, 6, 60)
	pressTime(t, 12, 60)
}

// outcome plays tune with scripts at gaps and checks how the round ends.
func outcome(t *testing.T, name string, scripts [2]string, gaps [2]int, want game.Result) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := withTune(tune)
		run(g, scripts, gaps, Limit, nil)
		if g.result != want {
			t.Errorf("result %+v, want %+v", g.result, want)
		}
	})
}

func TestOutcome(t *testing.T) {
	even := [2]int{10, 10}
	outcome(t, "one slips, the other completes", [2]string{"++++ +++++", "++++ ++x"}, even, game.Win(0))
	outcome(t, "one times out", [2]string{"++++ ++", "++++ +++++"}, even, game.Win(1))
	outcome(t, "one slips after the other completed", [2]string{"++++ +++++", "++++ ++++x"}, [2]int{10, 30}, game.Win(0))
	outcome(t, "the survivor slips too, further in", [2]string{"++++ +x", "++++ +++x"}, [2]int{10, 30}, game.Win(1))
	outcome(t, "both slip, the further wins", [2]string{"++++ +++x", "++++ +x"}, even, game.Win(0))
	outcome(t, "slip and timeout, the further wins", [2]string{"++++ +", "++++ ++x"}, even, game.Win(1))
	outcome(t, "level, the sooner there wins", [2]string{"++++ ++x", "++++ ++x"}, [2]int{12, 10}, game.Win(1))
	outcome(t, "level, sooner through the last", [2]string{"++++ x", "++++ x"}, [2]int{10, 12}, game.Win(0))
	outcome(t, "level, slip against timeout", [2]string{"++++ ++", "++++ ++x"}, [2]int{10, 11}, game.Win(0))
	outcome(t, "identical, a tie", [2]string{"++++ ++x", "++++ ++x"}, even, game.Tie)
	outcome(t, "both wrong at once, a tie", [2]string{"x", "x"}, even, game.Tie)
}

// limit sets each player's standing, written as "in" or "out", sequences
// completed, progress into this one, and the tick they got that far, and
// checks the result at the limit.
func limit(t *testing.T, name string, standing [2]string, want game.Result) {
	t.Helper()
	g := withTune(tune)
	for p, s := range standing {
		var state string
		pl := &g.P[p]
		fmt.Sscan(s, &state, &pl.Completed, &pl.Progress, &pl.ReachedAt)
		pl.Out = state == "out"
	}
	if got := g.atLimit(); got != want {
		t.Errorf("%s: %+v, want %+v", name, got, want)
	}
}

func TestLimit(t *testing.T) {
	limit(t, "in beats out", [2]string{"out 9 5 2000", "in 9 2 1900"}, game.Win(1))
	limit(t, "more completed", [2]string{"in 9 0 2500", "in 8 7 2600"}, game.Win(0))
	limit(t, "further in", [2]string{"in 9 3 2600", "in 9 5 2650"}, game.Win(1))
	limit(t, "sooner there", [2]string{"in 9 5 2600", "in 9 5 2650"}, game.Win(0))
	limit(t, "both out, further in", [2]string{"out 9 6 2600", "out 9 5 2500"}, game.Win(0))
	limit(t, "identical", [2]string{"in 9 5 2600", "in 9 5 2600"}, game.Tie)
}

func TestReachesLimit(t *testing.T) {
	g := withTune(strings.Repeat(tune, 3))
	perfect := strings.Repeat(strings.Repeat("+", 30)+" ", 30)
	run(g, [2]string{perfect, perfect}, [2]int{3, 4}, Limit, nil)
	if g.Tick != Limit || g.result != game.Win(0) {
		t.Errorf("ended at tick %d with %+v, want the limit and player 0", g.Tick, g.result)
	}
}

// heard plays tune with scripts at gaps and checks the events reported,
// each written as kind:player, with a * for one told only to its player,
// and that each is where it belongs: a playback note on the display, a
// press on the player's own pad, the rest at the middle of their pads.
func heard(t *testing.T, name string, scripts [2]string, gaps [2]int, want []string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := withTune(tune)
		var got []string
		run(g, scripts, gaps, Limit, func() {
			for _, ev := range g.Events() {
				s := fmt.Sprintf("%s:%d", ev.Kind, ev.Player)
				if ev.Private {
					s += "*"
				}
				got = append(got, s)
				pad := slices.Index(Pitches[:], ev.Pitch)
				var at Point
				switch {
				case ev.Kind == game.Note && ev.Player < 0:
					at = showPad(pad)
				case ev.Kind == game.Note:
					at = sidePad(ev.Player, pad)
				default:
					at = sideCenter(ev.Player)
				}
				if (Point{ev.X, ev.Y}) != at {
					t.Errorf("%s at %v, want %v", s, Point{ev.X, ev.Y}, at)
				}
			}
		})
		if !slices.Equal(got, want) {
			t.Errorf("events %v,\nwant %v", got, want)
		}
	})
}

func TestEvents(t *testing.T) {
	played := []string{"note:-1", "note:-1", "note:-1", "note:-1"}
	heard(t, "a slip", [2]string{"+++x", "++++"}, [2]int{10, 15}, append(played,
		"note:0*", "note:1*", "note:0*", "note:0*", "note:1*", "note:0*", "destroyed:0",
		"note:1*", "note:1*", "score:1"))
	heard(t, "a timeout", [2]string{"", "++++"}, [2]int{10, 10}, append(played,
		"note:1*", "note:1*", "note:1*", "note:1*", "score:1", "destroyed:0"))
}

// unseen plays scripts at gaps for ticks twice, with sequences differing
// in every note, and checks that the setup and view, and every event that
// isn't private or a note played on the display, are the same each tick
// in both.  While a note is lit, the view's Lit is that note; set aside,
// it's the same too.
func unseen(t *testing.T, name string, scripts [2]string, gaps [2]int, ticks int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		shifted := strings.Map(func(r rune) rune {
			if i := strings.IndexRune(padLetters, r); i >= 0 {
				return rune(padLetters[(i+1)%Pads])
			}
			return r
		}, tune)
		var games [2]*Game
		var sent [2][]string
		for k, notes := range []string{tune, shifted} {
			g := withTune(notes)
			games[k] = g
			run(g, scripts, gaps, ticks, func() {
				v := g.View().(view)
				if v.Note >= 0 && v.Lit >= 0 && v.Lit != g.seq[v.Note] {
					t.Fatalf("tick %d: lit %d playing note %d, %d", g.Tick, v.Lit, v.Note, g.seq[v.Note])
				}
				v.Lit = 0
				var public []game.Event
				for _, ev := range g.Events() {
					if ev.Kind == game.Note && ev.Player >= 0 && !ev.Private {
						t.Fatalf("tick %d: a press told to both: %+v", g.Tick, ev)
					}
					if !ev.Private && ev.Player >= 0 {
						public = append(public, ev)
					}
				}
				b, err := json.Marshal([]any{g.Setup(), v, public})
				if err != nil {
					t.Fatal(err)
				}
				sent[k] = append(sent[k], string(b))
			})
		}
		if games[0].Tick != ticks || games[1].Tick != ticks {
			t.Fatalf("ended at ticks %d and %d, before %d", games[0].Tick, games[1].Tick, ticks)
		}
		for i := range sent[0] {
			if sent[0][i] != sent[1][i] {
				t.Fatalf("tick %d: sent differs with the notes:\n%s\n%s", i+1, sent[0][i], sent[1][i])
			}
		}
	})
}

func TestSecrets(t *testing.T) {
	unseen(t, "waiting to begin", [2]string{}, [2]int{1, 1}, Pause-1)
	unseen(t, "a playback", [2]string{}, [2]int{1, 1}, repeat-1)
	unseen(t, "repeating", [2]string{"++++", "+++"}, [2]int{10, 20}, repeat+50)
	unseen(t, "into the next", [2]string{"++++ ++", "++++ +++"}, [2]int{10, 15}, repeat+60+Pause+100)
	unseen(t, "a slip", [2]string{"++++ +x", "++++ ++++"}, [2]int{10, 15}, repeat+60+Pause+146+40)
}

// wins plays rounds CPU rounds with skills and checks that player 0 wins
// a share of them from lo to hi.
func wins(t *testing.T, name string, skills [2]int, rounds int, lo, hi float64) {
	t.Helper()
	won := 0
	for seed := uint64(1); seed <= uint64(rounds); seed++ {
		if r, _ := gametest.Play(Info, seed, skills); r.Winner == 0 {
			won++
		}
	}
	if share := float64(won) / float64(rounds); share < lo || share > hi {
		t.Errorf("%s: player 0 won %.0f%%, want %.0f%% to %.0f%%", name, share*100, lo*100, hi*100)
	}
}

func TestCPUStrength(t *testing.T) {
	wins(t, "hard over easy", [2]int{game.Hard, game.Easy}, 200, 0.85, 1)
	wins(t, "easy under hard", [2]int{game.Easy, game.Hard}, 200, 0, 0.15)
	wins(t, "hard over normal", [2]int{game.Hard, game.Normal}, 200, 0.65, 1)
	wins(t, "normal over easy", [2]int{game.Normal, game.Easy}, 200, 0.65, 1)
	wins(t, "normal against normal", [2]int{game.Normal, game.Normal}, 400, 0.4, 0.6)
}

func TestCPURounds(t *testing.T) {
	gametest.CheckRounds(t, Info, 200, [2]int{game.Normal, game.Normal}, 0.05)
	gametest.CheckRounds(t, Info, 200, [2]int{game.Hard, game.Easy}, 0.05)
}
