package recall

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"cybermat/game"
	"cybermat/game/gametest"
)

const (
	F = FlipTicks
	M = MatchShow
	S = MissShow
)

// The layout most tests deal: turning cards 0 and 1 finds a pair, 0 and 2
// a miss.
const pairsInRows = "aabb ccdd eeff gghh"

// deal makes a game whose boards are both laid out as layout, row by row
// with spaces ignored: a letter is a card face down, a for face 0 and so
// on, and '-' a card already taken.
func deal(layout string) *Game {
	g := New(1)
	cards := strings.ReplaceAll(layout, " ", "")
	for p := range g.P {
		pl := &g.P[p]
		for i, ch := range cards {
			if ch == '-' {
				pl.Cards[i] = Card{State: Taken}
				pl.Pairs++
				continue
			}
			pl.Cards[i] = Card{Face: int(ch - 'a')}
		}
		pl.Pairs /= 2
	}
	return g
}

// press is a turn of card Card at tick At: the cursor is put on it and
// Z pressed.
type press struct{ At, Card int }

// run steps g to tick at, making presses for the players in ps.
func run(g *Game, ps []int, presses []press, at int) {
	for g.Tick < at {
		var in [2]game.Input
		for _, pr := range presses {
			if pr.At != g.Tick+1 {
				continue
			}
			for _, p := range ps {
				g.P[p].CX, g.P[p].CY = pr.Card%Cols, pr.Card/Cols
				in[p] = game.Input{Pressed: game.A}
			}
		}
		g.Step(in)
	}
}

// stateChars writes each card's state as one character, rows apart.
var stateChars = [...]byte{Down: '.', Rising: '^', Up: 'U', Falling: 'v', Taken: 'x'}

func cards(g *Game, p int) string {
	var sb strings.Builder
	for i, c := range g.P[p].Cards {
		if i > 0 && i%Cols == 0 {
			sb.WriteByte(' ')
		}
		sb.WriteByte(stateChars[c.State])
	}
	return sb.String()
}

// after deals layout to both players, has both make presses, and checks
// both boards at tick at: the cards' states, written as stateChars, the
// pairs taken, and whether the player is locked out.
func after(t *testing.T, name, layout string, presses []press, at int, want string, wantPairs int, wantLocked bool) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := deal(layout)
		run(g, []int{0, 1}, presses, at)
		for p := range g.P {
			if got := cards(g, p); got != want {
				t.Errorf("player %d: cards %q, want %q", p, got, want)
			}
			b := g.board(p)
			if b.Pairs != wantPairs || b.Locked != wantLocked {
				t.Errorf("player %d: pairs %d locked %v, want %d %v", p, b.Pairs, b.Locked, wantPairs, wantLocked)
			}
		}
	})
}

func TestTurning(t *testing.T) {
	L := pairsInRows
	after(t, "turning up", L, []press{{1, 0}}, F-1, "^... .... .... ....", 0, true)
	after(t, "turned up", L, []press{{1, 0}}, F, "U... .... .... ....", 0, false)
	after(t, "no second card while the first turns", L, []press{{1, 0}, {F - 1, 1}}, F+2, "U... .... .... ....", 0, false)
	after(t, "a second card", L, []press{{1, 0}, {F + 1, 2}}, F+2, "U.^. .... .... ....", 0, true)
	after(t, "a card up can't be turned again", L, []press{{1, 0}, {F + 1, 0}}, 2*F+1, "U... .... .... ....", 0, false)

	after(t, "a pair, scored and shown", L, []press{{1, 0}, {F + 1, 1}}, 2*F, "UU.. .... .... ....", 1, true)
	after(t, "a pair, shown to the end", L, []press{{1, 0}, {F + 1, 1}}, 2*F+M-1, "UU.. .... .... ....", 1, true)
	after(t, "a pair, taken", L, []press{{1, 0}, {F + 1, 1}}, 2*F+M, "xx.. .... .... ....", 1, false)
	after(t, "a taken card can't be turned", L, []press{{1, 0}, {F + 1, 1}, {2*F + M + 1, 0}}, 2*F+M+2, "xx.. .... .... ....", 1, false)
	after(t, "turning on after a pair", L, []press{{1, 0}, {F + 1, 1}, {2*F + M + 1, 4}}, 2*F+M+1, "xx.. ^... .... ....", 1, true)

	after(t, "a miss, shown to the end", L, []press{{1, 0}, {F + 1, 2}}, 2*F+S-1, "U.U. .... .... ....", 0, true)
	after(t, "a miss, turning down", L, []press{{1, 0}, {F + 1, 2}}, 2*F+S, "v.v. .... .... ....", 0, true)
	after(t, "a miss, turned down", L, []press{{1, 0}, {F + 1, 2}}, 3*F+S, ".... .... .... ....", 0, false)
	after(t, "nothing turns while a miss shows", L, []press{{1, 0}, {F + 1, 2}, {2*F + 10, 4}}, 3*F+S, ".... .... .... ....", 0, false)
	after(t, "nothing turns while a miss turns down", L, []press{{1, 0}, {F + 1, 2}, {2*F + S + 1, 4}}, 3*F+S, ".... .... .... ....", 0, false)
	after(t, "turning on after a miss", L, []press{{1, 0}, {F + 1, 2}, {3*F + S + 1, 4}}, 3*F+S+1, ".... ^... .... ....", 0, true)
}

// move puts player 0's cursor at from, locked out if locked, holds button
// b down for held ticks, and checks where the cursor ends up.
func move(t *testing.T, name string, from spot, locked bool, b game.Buttons, held int, want spot) {
	t.Helper()
	g := deal(pairsInRows)
	g.P[0].CX, g.P[0].CY = from.X, from.Y
	if locked {
		g.P[0].Stage, g.P[0].Wait, g.P[0].Picks = Miss, 1000, [2]int{14, 15}
	}
	g.Step([2]game.Input{{Held: b, Pressed: b}})
	for range held - 1 {
		g.Step([2]game.Input{{Held: b}})
	}
	if got := (spot{g.P[0].CX, g.P[0].CY}); got != want {
		t.Errorf("%s: cursor at %v, want %v", name, got, want)
	}
}

func TestCursor(t *testing.T) {
	move(t, "a tap steps once", spot{1, 1}, false, game.Right, 1, spot{2, 1})
	move(t, "held short of repeating", spot{1, 1}, false, game.Down, AutoDelay+AutoRepeat-1, spot{1, 2})
	move(t, "held to repeat", spot{1, 1}, false, game.Down, AutoDelay+AutoRepeat, spot{1, 3})
	move(t, "wraps off the left", spot{0, 2}, false, game.Left, 1, spot{3, 2})
	move(t, "wraps off the bottom", spot{2, 3}, false, game.Down, 1, spot{2, 0})
	move(t, "moves while locked out", spot{1, 1}, true, game.Up, 1, spot{1, 0})
}

// dealt checks that seed deals each player every face twice, in a
// different order for each, and the same again when dealt again.
func dealt(t *testing.T, seed uint64) {
	t.Helper()
	g, again := New(seed), New(seed)
	var order [2][Cards]int
	for p := range g.P {
		count := make([]int, Pairs)
		for i, c := range g.P[p].Cards {
			order[p][i] = c.Face
			count[c.Face]++
		}
		if slices.ContainsFunc(count, func(n int) bool { return n != 2 }) {
			t.Errorf("seed %d, player %d: faces dealt %v times each", seed, p, count)
		}
		if again.P[p].Cards != g.P[p].Cards {
			t.Errorf("seed %d, player %d: dealt differently the second time", seed, p)
		}
	}
	if order[0] == order[1] {
		t.Errorf("seed %d: both players dealt %v", seed, order[0])
	}
}

func TestDeals(t *testing.T) {
	for seed := uint64(1); seed <= 200; seed++ {
		dealt(t, seed)
	}
}

// secret plays presses on both boards of seed's game, then checks that
// the view shows the face of every card that isn't down and of none that
// is, and that the view and setup sent to clients are the same if the
// cards face down are dealt differently.
func secret(t *testing.T, name string, seed uint64, presses []press, at int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(seed)
		run(g, []int{0, 1}, presses, at)
		for p := range g.P {
			for i, c := range g.board(p).Cards {
				if (c.Face >= 0) != (c.State != "down") {
					t.Errorf("player %d, card %d: %s with face %d", p, i, c.State, c.Face)
				}
			}
		}
		sent := func() string {
			b, err := json.Marshal([]any{g.Setup(), g.View()})
			if err != nil {
				t.Fatal(err)
			}
			return string(b)
		}
		before := sent()
		for p := range g.P {
			var down []*Card
			for i := range g.P[p].Cards {
				if c := &g.P[p].Cards[i]; c.State == Down {
					down = append(down, c)
				}
			}
			moved := false
			for i := range down[1:] {
				if down[i].Face != down[i+1].Face {
					down[i].Face, down[i+1].Face = down[i+1].Face, down[i].Face
					moved = true
				}
			}
			if !moved {
				t.Fatalf("player %d: no cards down to deal differently", p)
			}
		}
		if now := sent(); now != before {
			t.Errorf("what's sent changed with the faces down:\n%s\n%s", before, now)
		}
	})
}

func TestSecrets(t *testing.T) {
	secret(t, "at the start", 1, nil, 1)
	secret(t, "a card turning up", 2, []press{{1, 5}}, 4)
	secret(t, "two cards up", 3, []press{{1, 5}, {F + 1, 10}}, 2*F+5)
	secret(t, "two turning down", 4, []press{{1, 5}, {F + 1, 10}}, 2*F+S+3)
	secret(t, "after a turn", 5, []press{{1, 5}, {F + 1, 10}}, 4*F+S)
}

// outcome sets each player's pairs and the tick they reached them, and
// checks how the round stands at tick.
func outcome(t *testing.T, name string, pairs, at [2]int, tick int, want game.Result) {
	t.Helper()
	g := New(1)
	g.Tick = tick
	for p := range g.P {
		g.P[p].Pairs, g.P[p].At = pairs[p], at[p]
	}
	if got := g.decide(); got != want {
		t.Errorf("%s: %+v, want %+v", name, got, want)
	}
}

func TestOutcome(t *testing.T) {
	outcome(t, "under way", [2]int{6, 7}, [2]int{900, 800}, 1000, game.Ongoing)
	outcome(t, "player 0 clears", [2]int{Pairs, 7}, [2]int{900, 800}, 900, game.Win(0))
	outcome(t, "player 1 clears", [2]int{3, Pairs}, [2]int{300, 1000}, 1000, game.Win(1))
	outcome(t, "both clear at once", [2]int{Pairs, Pairs}, [2]int{1000, 1000}, 1000, game.Tie)
	outcome(t, "time, more pairs", [2]int{5, 4}, [2]int{2000, 1500}, Limit, game.Win(0))
	outcome(t, "time, level, first there", [2]int{5, 5}, [2]int{2000, 1500}, Limit, game.Win(1))
	outcome(t, "time, level on the same tick", [2]int{5, 5}, [2]int{2000, 2000}, Limit, game.Tie)
	outcome(t, "time, none at all", [2]int{0, 0}, [2]int{0, 0}, Limit, game.Tie)
}

// heard deals layout to both players, has player 0 alone make presses up
// to tick at, and checks the events reported, each written as
// kind:player, and the result.
func heard(t *testing.T, name, layout string, presses []press, at int, want []string, wantResult game.Result) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := deal(layout)
		var got []string
		for g.Tick < at && !g.result.Done {
			run(g, []int{0}, presses, g.Tick+1)
			for _, ev := range g.Events() {
				got = append(got, fmt.Sprintf("%s:%d", ev.Kind, ev.Player))
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("events %v, want %v", got, want)
		}
		if g.result != wantResult {
			t.Errorf("result %+v, want %+v", g.result, wantResult)
		}
	})
}

func TestEvents(t *testing.T) {
	L := pairsInRows
	heard(t, "a card turned", L, []press{{1, 0}}, F, []string{"fire:0"}, game.Ongoing)
	heard(t, "a pair", L, []press{{1, 0}, {F + 1, 1}}, 2*F+M, []string{"fire:0", "fire:0", "score:0"}, game.Ongoing)
	heard(t, "a miss", L, []press{{1, 0}, {F + 1, 2}}, 3*F+S, []string{"fire:0", "fire:0"}, game.Ongoing)
	heard(t, "the last pair", "-a-- ---- ---a ----", []press{{1, 1}, {F + 1, 11}}, 3*F,
		[]string{"fire:0", "fire:0", "score:0", "cleared:0"}, game.Win(0))
}

func TestEventPlaces(t *testing.T) {
	g := deal(pairsInRows)
	run(g, []int{0}, []press{{1, 0}, {F + 1, 1}}, F+1)
	ev := g.Events()[0]
	if x, y := cardCenter(0, 1); ev.X != x || ev.Y != y {
		t.Errorf("fire at %v, %v, want the card's middle, %v, %v", ev.X, ev.Y, x, y)
	}
	run(g, nil, nil, 2*F)
	ev = g.Events()[0]
	x0, y0 := cardCenter(0, 0)
	x1, y1 := cardCenter(0, 1)
	if ev.X != (x0+x1)/2 || ev.Y != (y0+y1)/2 {
		t.Errorf("score at %v, %v, want between the pair", ev.X, ev.Y)
	}
	if x1-x0 != CardW+Gap || boardX(1)-boardX(0) != boardW+Middle {
		t.Errorf("cards %v apart, boards %v", x1-x0, boardX(1)-boardX(0))
	}
}

// blind plays seed's game with a CPU of skill in seat 0 for ticks, then
// again with the cards it never saw in that time dealt among themselves
// differently, and checks that it plays the same both times.
func blind(t *testing.T, name string, seed uint64, skill, ticks int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		play := func(g *Game) ([]game.Input, [Cards]bool) {
			cpu := Info.CPU(g, 0, skill, seed)
			var ins []game.Input
			var seen [Cards]bool
			for range ticks {
				in := cpu.Think(g)
				ins = append(ins, in)
				g.Step([2]game.Input{in, {}})
				for i, c := range g.P[0].Cards {
					seen[i] = seen[i] || c.State != Down
				}
			}
			return ins, seen
		}
		first, seen := play(New(seed))
		g := New(seed)
		var unseen []int
		for i, ok := range seen {
			if !ok {
				unseen = append(unseen, i)
			}
		}
		c := &g.P[0].Cards
		was := *c
		for k, i := range unseen {
			c[i].Face = was[unseen[(k+1)%len(unseen)]].Face
		}
		if *c == was {
			t.Fatalf("too few cards unseen within %d ticks to deal differently", ticks)
		}
		second, _ := play(g)
		for i := range first {
			if first[i] != second[i] {
				t.Fatalf("tick %d: played %+v, then %+v with cards %v dealt differently", i+1, first[i], second[i], unseen)
			}
		}
	})
}

func TestCPUBlind(t *testing.T) {
	blind(t, "easy", 1, game.Easy, 6*game.TickHz)
	blind(t, "normal", 2, game.Normal, 6*game.TickHz)
	blind(t, "hard", 3, game.Hard, 5*game.TickHz)
	blind(t, "hard, another deal", 4, game.Hard, 5*game.TickHz)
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
	wins(t, "hard over easy", [2]int{game.Hard, game.Easy}, 100, 0.9, 1)
	wins(t, "easy under hard", [2]int{game.Easy, game.Hard}, 100, 0, 0.1)
	wins(t, "hard over normal", [2]int{game.Hard, game.Normal}, 100, 0.7, 1)
	wins(t, "normal over easy", [2]int{game.Normal, game.Easy}, 100, 0.6, 1)
	wins(t, "normal against normal", [2]int{game.Normal, game.Normal}, 200, 0.4, 0.6)
}

func TestCPURounds(t *testing.T) {
	gametest.CheckRounds(t, Info, 100, [2]int{game.Normal, game.Normal}, 0.1)
	gametest.CheckRounds(t, Info, 100, [2]int{game.Hard, game.Easy}, 0.1)
}

func TestSolo(t *testing.T) {
	gametest.CheckSolo(t, Info, 100, game.Normal, 0.6, 0)
}

func TestUntimed(t *testing.T) {
	gametest.CheckUntimed(t, Info, 20, Limit)
}

// Ticks from the start of a solo round to its board turned down.
const shown = Preview + F

// solo deals layout to player 0 alone, face down as if just after its
// preview, with mistakes left.
func solo(layout string, mistakes int) *Game {
	g := deal(layout)
	g.solo, g.mistakes, g.Tick = true, mistakes, shown
	return g
}

// late is presses made as many ticks after a solo board turns down.
func late(presses []press) []press {
	var out []press
	for _, pr := range presses {
		out = append(out, press{pr.At + shown, pr.Card})
	}
	return out
}

// soloTurns has player 0, alone with mistakes left, make presses on
// layout until tick at or the round ends, and checks the misses left, the
// result, and the events, each written kind:player.
func soloTurns(t *testing.T, name, layout string, mistakes int, presses []press, at int, wantMistakes int, want game.Result, events []string) {
	t.Helper()
	g := solo(layout, mistakes)
	var got []string
	for g.Tick < at+shown && !g.result.Done {
		run(g, []int{0}, late(presses), g.Tick+1)
		for _, ev := range g.Events() {
			got = append(got, fmt.Sprintf("%s:%d", ev.Kind, ev.Player))
		}
	}
	if g.mistakes != wantMistakes || g.Result() != want || !slices.Equal(got, events) {
		t.Errorf("%s: mistakes %d, result %+v, events %v; want %d, %+v, %v",
			name, g.mistakes, g.Result(), got, wantMistakes, want, events)
	}
}

// soloClock has player 0, alone and untimed or not, step to tick, and
// checks the result.
func soloClock(t *testing.T, name string, untimed bool, tick int, want game.Result) {
	t.Helper()
	g := solo(pairsInRows, 3)
	g.untimed, g.Tick = untimed, tick-1
	g.Step([2]game.Input{})
	if got := g.Result(); got != want {
		t.Errorf("%s: result %+v, want %+v", name, got, want)
	}
}

func TestSoloRules(t *testing.T) {
	L := pairsInRows
	soloTurns(t, "a pair costs nothing", L, 3, []press{{1, 0}, {F + 1, 1}}, 2*F+M, 3, game.Ongoing,
		[]string{"fire:0", "fire:0", "score:0"})
	soloTurns(t, "a miss costs one", L, 3, []press{{1, 0}, {F + 1, 2}}, 3*F+S, 2, game.Ongoing,
		[]string{"fire:0", "fire:0", "hit:0"})
	soloTurns(t, "the last miss loses", L, 1, []press{{1, 0}, {F + 1, 2}}, 3*F+S, 0, game.Beaten,
		[]string{"fire:0", "fire:0", "destroyed:0"})
	soloTurns(t, "the last pair wins", "-a-- ---- ---a ----", 1, []press{{1, 1}, {F + 1, 11}}, 3*F, 1, game.Win(0),
		[]string{"fire:0", "fire:0", "score:0", "cleared:0"})

	soloClock(t, "before the limit", false, Limit-1, game.Ongoing)
	soloClock(t, "the limit loses", false, Limit, game.Beaten)
	soloClock(t, "untimed, the limit passes", true, Limit, game.Ongoing)
}

// preview starts seed's solo round, idle, and checks at tick at how many
// of player 0's cards are up, whether they're locked out, and that the
// view shows the face of every card that isn't down and of none that is.
func preview(t *testing.T, name string, seed uint64, at int, wantUp string, wantLocked bool) {
	t.Helper()
	g := Info.New(seed, game.Options{Solo: true}).(*Game)
	run(g, nil, nil, at)
	b := g.View().(view).Players[0]
	if got := cards(g, 0); got != wantUp || b.Locked != wantLocked {
		t.Errorf("%s: cards %q, locked %v; want %q, %v", name, got, b.Locked, wantUp, wantLocked)
	}
	for i, c := range b.Cards {
		if (c.Face >= 0) != (c.State != "down") {
			t.Errorf("%s, card %d: %s with face %d", name, i, c.State, c.Face)
		}
	}
}

func TestSoloPreview(t *testing.T) {
	preview(t, "shown at the start", 1, 0, "UUUU UUUU UUUU UUUU", true)
	preview(t, "shown to the end", 2, Preview-1, "UUUU UUUU UUUU UUUU", true)
	preview(t, "turning down", 3, Preview, "vvvv vvvv vvvv vvvv", true)
	preview(t, "turned down", 4, shown, ".... .... .... ....", false)
}

// soloSecret plays presses on player 0's board of seed's solo round, the
// preview over, then checks that the view and setup sent are the same if
// the cards face down on either board are dealt differently.
func soloSecret(t *testing.T, name string, seed uint64, presses []press, at int) {
	t.Helper()
	g := Info.New(seed, game.Options{Solo: true}).(*Game)
	run(g, []int{0}, late(presses), at+shown)
	sent := func() string {
		b, err := json.Marshal([]any{g.Setup(), g.View()})
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	before := sent()
	for p := range g.P {
		var down []*Card
		for i := range g.P[p].Cards {
			if c := &g.P[p].Cards[i]; c.State == Down {
				down = append(down, c)
			}
		}
		for i := range down[1:] {
			down[i].Face, down[i+1].Face = down[i+1].Face, down[i].Face
		}
	}
	if now := sent(); now != before {
		t.Errorf("%s: what's sent changed with the faces down:\n%s\n%s", name, before, now)
	}
}

func TestSoloSecrets(t *testing.T) {
	soloSecret(t, "the preview over", 1, nil, 0)
	soloSecret(t, "a card up", 2, []press{{1, 5}}, F+5)
	soloSecret(t, "a miss turning down", 3, []press{{1, 5}, {F + 1, 10}}, 2*F+S+3)
}

// TestSoloLeavesPlayerOneOut checks that, alone, player 1's board stays as
// it was dealt and their cursor unmoved, whatever their input.
func TestSoloLeavesPlayerOneOut(t *testing.T) {
	g := Info.New(7, game.Options{Solo: true}).(*Game)
	before := g.P[1]
	for range 600 {
		g.Step([2]game.Input{{}, {Held: game.Right, Pressed: game.Right | game.A}})
	}
	if g.P[1] != before {
		t.Errorf("player 1 moved: %+v", g.P[1])
	}
}
