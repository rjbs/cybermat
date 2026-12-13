package momentum

import (
	"fmt"
	"slices"
	"testing"

	"cybermat/game"
	"cybermat/game/gametest"
)

// lay makes a game whose boards, both alike, have rows as their top rows,
// each row's cells from the left, any not given empty: '#' a wall, 'o' a
// stop, '*' a mine, '$' a gem and '@' the start.  A board with no gems
// gets one in its bottom right corner, so that the round isn't over
// before it begins.
func lay(rows []string) *Game {
	var layout [Rows][Cols]uint8
	var start spot
	var gems []spot
	for y, row := range rows {
		for x, ch := range row {
			switch ch {
			case '#':
				layout[y][x] = Wall
			case 'o':
				layout[y][x] = Stop
			case '*':
				layout[y][x] = Mine
			case '$':
				gems = append(gems, spot{x, y})
			case '@':
				layout[y][x] = Stop
				start = spot{x, y}
			}
		}
	}
	if gems == nil {
		gems = []spot{{Cols - 1, Rows - 1}}
	}
	return newGame(newBoard(layout, start, gems))
}

// run steps g for ticks, with player 0 pressing the arrows given for each
// tick, by tick from 1, and player 1 idle.
func run(g *Game, ticks int, presses map[int]game.Buttons) {
	for tick := 1; tick <= ticks; tick++ {
		b := presses[tick]
		g.Step([2]game.Input{{Held: b, Pressed: b}})
	}
}

// rolls presses arrows once on a board laid out from rows, lets the ball
// come to rest, and checks where it is and how many gems it has.
func rolls(t *testing.T, name string, rows []string, arrows game.Buttons, want spot, wantGot int) {
	t.Helper()
	g := lay(rows)
	run(g, 120, map[int]game.Buttons{1: arrows})
	pl := &g.P[0]
	if got := (spot{pl.X, pl.Y}); got != want || pl.Got != wantGot || !pl.Ready() {
		t.Errorf("%s: ball at %v with %d gems, ready %v; want %v with %d", name, got, pl.Got, pl.Ready(), want, wantGot)
	}
}

func TestSlides(t *testing.T) {
	// The ball starts at 4, 3 of an open board, ten across and eight down.
	open := []string{"", "", "", "....@"}
	rolls(t, "north to the edge", open, game.Up, spot{4, 0}, 0)
	rolls(t, "south to the edge", open, game.Down, spot{4, 7}, 0)
	rolls(t, "east to the edge", open, game.Right, spot{9, 3}, 0)
	rolls(t, "west to the edge", open, game.Left, spot{0, 3}, 0)
	rolls(t, "northeast to the edge", open, game.Up|game.Right, spot{7, 0}, 0)
	rolls(t, "northwest to the edge", open, game.Up|game.Left, spot{1, 0}, 0)
	rolls(t, "southeast to the edge", open, game.Down|game.Right, spot{8, 7}, 0)
	rolls(t, "southwest to the corner", open, game.Down|game.Left, spot{0, 7}, 0)

	walls := []string{
		"....#",
		"..#...#",
		"",
		"#...@.#",
		"",
		"..#...#",
		"....#",
	}
	rolls(t, "north to a wall", walls, game.Up, spot{4, 1}, 0)
	rolls(t, "south to a wall", walls, game.Down, spot{4, 5}, 0)
	rolls(t, "east to a wall", walls, game.Right, spot{5, 3}, 0)
	rolls(t, "west to a wall", walls, game.Left, spot{1, 3}, 0)
	rolls(t, "northeast to a wall", walls, game.Up|game.Right, spot{5, 2}, 0)
	rolls(t, "northwest to a wall", walls, game.Up|game.Left, spot{3, 2}, 0)
	rolls(t, "southeast to a wall", walls, game.Down|game.Right, spot{5, 4}, 0)
	rolls(t, "southwest to a wall", walls, game.Down|game.Left, spot{3, 4}, 0)
	rolls(t, "nowhere, against a wall", []string{"", "", "", "...#@"}, game.Left, spot{4, 3}, 0)

	stops := []string{
		"",
		"..o.o...o",
		"",
		"..o.@..o",
		"",
		"",
		".o",
	}
	rolls(t, "north to a stop", stops, game.Up, spot{4, 1}, 0)
	rolls(t, "east to a stop", stops, game.Right, spot{7, 3}, 0)
	rolls(t, "west to a stop", stops, game.Left, spot{2, 3}, 0)
	rolls(t, "northwest to a stop", stops, game.Up|game.Left, spot{2, 1}, 0)
	rolls(t, "southwest to a stop", stops, game.Down|game.Left, spot{1, 6}, 0)
	rolls(t, "south past nothing", stops, game.Down, spot{4, 7}, 0)

	gems := []string{"", "", "", "$.$.@.$$o$"}
	rolls(t, "over two gems, to the edge", gems, game.Left, spot{0, 3}, 2)
	rolls(t, "over two gems, to a stop", gems, game.Right, spot{8, 3}, 2)
	rolls(t, "onto a gem against the edge", []string{"", "", "", "....@....$"}, game.Right, spot{9, 3}, 1)
	rolls(t, "over no gems", gems, game.Up, spot{4, 0}, 0)
}

// dies presses arrows once on a board laid out from rows, which should
// send the ball onto a mine at mine.  It checks the ball is destroyed
// there with wantGot gems, and put back at home, with them still, once
// RespawnTicks have passed, and not before.
func dies(t *testing.T, name string, rows []string, arrows game.Buttons, mine spot, wantGot int, home spot) {
	t.Helper()
	g := lay(rows)
	pl := &g.P[0]
	run(g, 1, map[int]game.Buttons{1: arrows})
	for range 100 {
		if pl.Dead > 0 {
			break
		}
		run(g, 1, nil)
	}
	if pl.Dead != RespawnTicks || (spot{pl.X, pl.Y}) != mine || pl.Got != wantGot {
		t.Errorf("%s: dead %d at %v with %d gems; want %d at %v with %d", name, pl.Dead, spot{pl.X, pl.Y}, pl.Got, RespawnTicks, mine, wantGot)
		return
	}
	run(g, RespawnTicks-1, nil)
	if pl.Dead != 1 {
		t.Errorf("%s: dead %d a tick before respawning", name, pl.Dead)
	}
	run(g, 1, nil)
	if got := (spot{pl.X, pl.Y}); got != home || pl.Got != wantGot || !pl.Ready() {
		t.Errorf("%s: respawned at %v with %d gems, ready %v; want %v with %d", name, got, pl.Got, pl.Ready(), home, wantGot)
	}
}

func TestMines(t *testing.T) {
	dies(t, "straight on", []string{"", "", "", "..*.@"}, game.Left, spot{2, 3}, 0, spot{4, 3})
	dies(t, "gems before it kept", []string{"", "", "", "$*$.@"}, game.Left, spot{1, 3}, 1, spot{4, 3})
	dies(t, "diagonally", []string{"", ".*", "", "...@"}, game.Up|game.Left, spot{1, 1}, 0, spot{3, 3})

	// The ball goes back to where the fatal move began, not the start.
	g := lay([]string{"", "", "", "@..o.*"})
	run(g, 200, map[int]game.Buttons{1: game.Right, 60: game.Right})
	if pl := &g.P[0]; (spot{pl.X, pl.Y}) != (spot{3, 3}) || !pl.Ready() {
		t.Errorf("respawned at %v, ready %v; want at the stop it left, %v", spot{pl.X, pl.Y}, pl.Ready(), spot{3, 3})
	}
}

// chord presses arrows at the ticks given on an open board and checks the
// direction of the first move, and the tick its ball starts to roll; -1
// and 0 for none.
func chord(t *testing.T, name string, presses map[int]game.Buttons, wantDir, wantTick int) {
	t.Helper()
	g := lay([]string{"", "", "", "....@"})
	for tick := 1; tick <= 60; tick++ {
		run(g, 1, map[int]game.Buttons{1: presses[tick]})
		if d := g.P[0].Move; d >= 0 {
			if d != wantDir || tick != wantTick {
				t.Errorf("%s: moved %d on tick %d, want %d on tick %d", name, d, tick, wantDir, wantTick)
			}
			return
		}
	}
	if wantDir >= 0 {
		t.Errorf("%s: never moved, want %d on tick %d", name, wantDir, wantTick)
	}
}

func TestChords(t *testing.T) {
	last := ChordTicks
	chord(t, "a lone arrow waits out the chord", map[int]game.Buttons{1: game.Up}, N, 1+last)
	chord(t, "two arrows at once go at once", map[int]game.Buttons{1: game.Up | game.Right}, NE, 1)
	chord(t, "a second arrow joining goes then", map[int]game.Buttons{1: game.Down, 3: game.Left}, SW, 3)
	chord(t, "the second arrow at the last moment", map[int]game.Buttons{1: game.Left, 1 + last - 1: game.Up}, NW, last)
	chord(t, "the second arrow too late", map[int]game.Buttons{1: game.Left, 2 + last: game.Up}, WW, 1+last)
	chord(t, "the same arrow twice", map[int]game.Buttons{1: game.Right, 2: game.Right}, E, 1+last)
	chord(t, "opposites cancel", map[int]game.Buttons{1: game.Up, 2: game.Down}, -1, 0)
	chord(t, "opposites and a third", map[int]game.Buttons{1: game.Up | game.Down, 2: game.Right}, E, 1+last)
	chord(t, "not the action buttons", map[int]game.Buttons{1: game.A | game.B}, -1, 0)
}

// queues presses first, then second at tick at, on a board laid out from
// rows, and checks where the ball is once it has all come to rest.
func queues(t *testing.T, name string, rows []string, first, second game.Buttons, at int, want spot) {
	t.Helper()
	g := lay(rows)
	run(g, 300, map[int]game.Buttons{1: first, at: second})
	if got := (spot{g.P[0].X, g.P[0].Y}); got != want {
		t.Errorf("%s: ball at %v, want %v", name, got, want)
	}
}

func TestQueueing(t *testing.T) {
	open := []string{"", "", "", "....@"}
	mined := []string{"", "", "", "..*.@"}
	queues(t, "pressed mid-slide, made at rest", open, game.Up, game.Right, ChordTicks+2, spot{9, 0})
	queues(t, "pressed in the chord, joins it", open, game.Up, game.Right, 2, spot{7, 0})
	queues(t, "pressed while destroyed, dropped", mined, game.Left, game.Up, 30, spot{4, 3})
	queues(t, "pressed after, made", mined, game.Left, game.Up, 30+RespawnTicks, spot{4, 0})
}

// solves checks the board made from seed: that both players start alike;
// that wherever the ball can rest, it can get back to the start; that the
// gems are on empty cells; and that player 0, pressing the arrows of the
// quickest route, collects them all within the bounds and wins.
func solves(t *testing.T, seed uint64) {
	t.Helper()
	g := New(seed)
	if g.P[0] != g.P[1] {
		t.Errorf("seed %d: players start unalike: %+v, %+v", seed, g.P[0], g.P[1])
	}
	for s := range g.reach(g.Start) {
		if !g.reach(s)[g.Start] {
			t.Errorf("seed %d: no way back from %v", seed, s)
		}
	}
	if len(g.Gems) != Gems {
		t.Errorf("seed %d: %d gems, want %d", seed, len(g.Gems), Gems)
	}
	for _, s := range g.Gems {
		if g.Layout[s.Y][s.X] != Blank || s == g.Start {
			t.Errorf("seed %d: gem at %v on %c", seed, s, Kinds[g.Layout[s.Y][s.X]])
		}
	}
	route, ok := g.route(g.Start, g.all(), 1<<16)
	if !ok || len(route) < MinMoves || len(route) > MaxMoves {
		t.Errorf("seed %d: route of %d moves, ok %v", seed, len(route), ok)
		return
	}
	for _, d := range route {
		for !g.P[0].Ready() {
			run(g, 1, nil)
		}
		run(g, 1, map[int]game.Buttons{1: arrows[d]})
	}
	run(g, 200, nil)
	if g.Result() != game.Win(0) {
		t.Errorf("seed %d: after the route, %d gems and %+v", seed, g.P[0].Got, g.Result())
	}
}

func TestBoards(t *testing.T) {
	for seed := uint64(1); seed <= 40; seed++ {
		solves(t, seed)
	}
}

// decided gives the players gems, the tick each got their last, runs to
// tick, and checks the result.
func decided(t *testing.T, name string, got, at [2]int, tick int, want game.Result) {
	t.Helper()
	g := lay([]string{"@"})
	g.Gems = make([]spot, Gems)
	for p := range g.P {
		g.P[p].Got, g.P[p].At = got[p], at[p]
	}
	g.Tick = tick - 1
	g.Step([2]game.Input{})
	if r := g.Result(); r != want {
		t.Errorf("%s: result %+v, want %+v", name, r, want)
	}
}

func TestResults(t *testing.T) {
	decided(t, "every gem wins", [2]int{Gems, 7}, [2]int{900, 800}, 1000, game.Win(0))
	decided(t, "one short plays on", [2]int{Gems - 1, 7}, [2]int{900, 800}, 1000, game.Ongoing)
	decided(t, "both at once ties", [2]int{Gems, Gems}, [2]int{1000, 1000}, 1000, game.Tie)
	decided(t, "the limit, more wins", [2]int{4, 6}, [2]int{900, 2000}, Limit, game.Win(1))
	decided(t, "the limit, level, first there wins", [2]int{6, 6}, [2]int{2000, 1500}, Limit, game.Win(1))
	decided(t, "the limit, level at once", [2]int{6, 6}, [2]int{1500, 1500}, Limit, game.Tie)
	decided(t, "the limit, none each", [2]int{0, 0}, [2]int{0, 0}, Limit, game.Tie)
	decided(t, "before the limit, level plays on", [2]int{6, 6}, [2]int{2000, 1500}, Limit-1, game.Ongoing)
}

// reports presses arrows once on a board laid out from rows, lets it all
// play out, and checks the events reported, each written kind:player@x,y
// with x, y in cells.
func reports(t *testing.T, name string, rows []string, arrows game.Buttons, want []string) {
	t.Helper()
	g := lay(rows)
	var got []string
	for tick := 1; tick <= 200; tick++ {
		var b game.Buttons
		if tick == 1 {
			b = arrows
		}
		run(g, 1, map[int]game.Buttons{1: b})
		for _, ev := range g.Events() {
			got = append(got, fmt.Sprintf("%s:%d@%g,%g", ev.Kind, ev.Player, (ev.X-boardX(0))/Cell, (ev.Y-BoardTop)/Cell))
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("%s: events %v, want %v", name, got, want)
	}
}

func TestEvents(t *testing.T) {
	reports(t, "against the edge", []string{"", "", "", "....@"}, game.Right, []string{"bounce:0@10,3.5"})
	reports(t, "against a wall", []string{"", "", "", "..#.@"}, game.Left, []string{"bounce:0@3,3.5"})
	reports(t, "onto a stop", []string{"", "", "", ".o..@"}, game.Left, nil)
	reports(t, "a row of gems, one score", []string{"", "", "", "$$$.@"}, game.Left, []string{"score:0@2.5,3.5", "bounce:0@0,3.5"})
	reports(t, "the last gem wins", []string{"", "", "", "o$.$@"}, game.Left, []string{"score:0@3.5,3.5"})
	reports(t, "a mine", []string{"", "", "", ".$*.@"}, game.Left, []string{"destroyed:0@2.5,3.5"})
}

// beats plays n rounds between CPUs of the given skills and fails unless
// each seat wins at least least of them.
func beats(t *testing.T, skills [2]int, n int, least [2]int) {
	t.Helper()
	var wins [2]int
	for seed := uint64(1); seed <= uint64(n); seed++ {
		if r, _ := gametest.Play(Info, seed, skills); r.Winner >= 0 {
			wins[r.Winner]++
		}
	}
	if wins[0] < least[0] || wins[1] < least[1] {
		t.Errorf("skills %v: wins %v, want at least %v", skills, wins, least)
	}
}

func TestCPUs(t *testing.T) {
	beats(t, [2]int{game.Hard, game.Easy}, 60, [2]int{55, 0})
	beats(t, [2]int{game.Normal, game.Normal}, 60, [2]int{20, 20})
}

func TestCPURounds(t *testing.T) {
	gametest.CheckRounds(t, Info, 100, [2]int{game.Normal, game.Normal}, 0.05)
	gametest.CheckRounds(t, Info, 100, [2]int{game.Hard, game.Easy}, 0.05)
}

func TestSolo(t *testing.T) {
	gametest.CheckSolo(t, Info, 100, game.Normal, 0.7, 0)
}

// alone plays a solo round on a board laid out from rows, player 0
// starting with lives balls and pressing arrows at tick 1, for ticks, and
// checks the balls they have left and the result.
func alone(t *testing.T, name string, rows []string, lives int, arrows game.Buttons, ticks, wantLives int, want game.Result) {
	t.Helper()
	g := lay(rows)
	g.goSolo()
	g.P[0].Lives = lives
	run(g, ticks, map[int]game.Buttons{1: arrows})
	if pl := &g.P[0]; pl.Lives != wantLives || g.Result() != want {
		t.Errorf("%s: %d lives, result %+v; want %d, %+v", name, pl.Lives, g.Result(), wantLives, want)
	}
}

func TestSoloRules(t *testing.T) {
	mined := []string{"", "", "", ".$*.@"}
	alone(t, "a mine costs a ball", mined, Lives, game.Left, 200, Lives-1, game.Ongoing)
	alone(t, "the last ball lost is beaten", mined, 1, game.Left, 200, 0, game.Beaten)
	alone(t, "every gem wins", []string{"", "", "", "o$.$@"}, Lives, game.Left, 200, Lives, game.Win(0))
	alone(t, "playing on to the limit", mined, Lives, 0, SoloLimit-1, Lives, game.Ongoing)
	alone(t, "the limit is beaten", mined, Lives, 0, SoloLimit, Lives, game.Beaten)

	// The empty seat's ball never moves, nor collects anything.
	g := lay([]string{"", "", "", "o$.$@"})
	g.goSolo()
	for range 200 {
		g.Step([2]game.Input{{}, {Held: game.Left, Pressed: game.Left}})
	}
	if pl := &g.P[1]; pl.Got != 0 || (spot{pl.X, pl.Y}) != g.Start || g.Result() != game.Ongoing {
		t.Errorf("empty seat: at %v with %d gems, result %+v; want unmoved, none, ongoing", spot{pl.X, pl.Y}, pl.Got, g.Result())
	}
}

func TestUntimed(t *testing.T) {
	gametest.CheckUntimed(t, Info, 20, SoloLimit)
}
