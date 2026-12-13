package ziggurat

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"cybermat/game"
	"cybermat/game/gametest"
)

const never = math.MaxInt32

// quiet is a game with the players given, every cube blank and no
// hazards coming.
func quiet(p0, p1 Player) *Game {
	g := New(1)
	g.Players = [2]Player{p0, p1}
	for i := range g.Cubes {
		g.Cubes[i] = -1
	}
	g.Count = [2]int{}
	g.NextSpark, g.NextChaser, g.NextRevert = never, never, never
	return g
}

func stand(c Cell) Player { return Player{Cell: c, From: c, queued: None} }

// away is a player out of play for good, wherever it was.
var away = Player{Cell: Cell{-9, 0}, From: Cell{-9, 0}, Down: never, queued: None}

// paintCubes colours g's cubes from a string as View gives it.
func paintCubes(g *Game, cubes string) {
	for i, ch := range cubes {
		g.recolor(i, map[rune]int{'.': -1, '0': 0, '1': 1}[ch])
	}
}

// all is a board of every cube coloured fill, except those listed,
// coloured as given.
func all(fill byte, except map[Cell]byte) string {
	b := slices.Repeat([]byte{fill}, N)
	for c, ch := range except {
		b[c.Index()] = ch
	}
	return string(b)
}

func kinds(evs []game.Event) []string {
	var got []string
	for _, ev := range evs {
		if ev.Kind != game.Note {
			got = append(got, fmt.Sprintf("%s:%d", ev.Kind, ev.Player))
		}
	}
	return got
}

func press(b game.Buttons) game.Input { return game.Input{Held: b, Pressed: b} }
func hold(b game.Buttons) game.Input  { return game.Input{Held: b} }

// downTap is a tick of ↓ held with b tapped; downRest is n ticks with only
// ↓ held, the tapped arrow let go.
func downTap(b game.Buttons) []game.Input { return []game.Input{{Held: game.Down | b, Pressed: b}} }
func downRest(n int) []game.Input         { return script(hold(game.Down), n, 0) }

// script is n ticks of input in, then nothing for rest more.
func script(in game.Input, n, rest int) []game.Input {
	s := slices.Repeat([]game.Input{in}, n)
	return append(s, make([]game.Input, rest)...)
}

// hopping starts player 0 alone on cube from and plays it the inputs given,
// one per tick.  It should then be on (or hopping to) wantCell, wantHop
// ticks into a hop.
func hopping(t *testing.T, name string, from Cell, ins []game.Input, wantCell Cell, wantHop int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := quiet(stand(from), away)
		for _, in := range ins {
			g.Step([2]game.Input{in, {}})
		}
		if r := g.Players[0]; r.Cell != wantCell || r.Hop != wantHop {
			t.Errorf("at %v hop %d, want %v hop %d", r.Cell, r.Hop, wantCell, wantHop)
		}
	})
}

func TestHop(t *testing.T) {
	mid := Cell{4, 2}
	hopping(t, "↑→ is up and right", mid, script(press(UpRight.Button()), 1, HopTicks-1), Cell{3, 2}, 0)
	hopping(t, "↓→ is down and right", mid, script(press(DownRight.Button()), 1, HopTicks-1), Cell{5, 3}, 0)
	hopping(t, "↓← is down and left", mid, script(press(DownLeft.Button()), 1, HopTicks-1), Cell{5, 2}, 0)
	hopping(t, "↑← is up and left", mid, script(press(UpLeft.Button()), 1, HopTicks-1), Cell{3, 1}, 0)
	hopping(t, "in the air until it lands", mid, script(press(UpRight.Button()), 1, HopTicks-2), Cell{3, 2}, HopTicks-1)
	hopping(t, "a tap hops once", mid, script(press(UpRight.Button()), 1, 3*HopTicks), Cell{3, 2}, 0)
	hopping(t, "holding hops on", Cell{6, 3}, script(hold(UpRight.Button()), 2*HopTicks, 0), Cell{4, 3}, 0)
	hopping(t, "and on at once", Cell{6, 3}, script(hold(UpRight.Button()), 2*HopTicks+1, 0), Cell{3, 3}, 1)
	hopping(t, "one arrow alone stays put", mid, script(press(game.Down), 1, HopTicks), mid, 0)
	hopping(t, "nor does holding one", mid, script(hold(game.Left), 2*HopTicks, 0), mid, 0)
	hopping(t, "hold ↓, then tap ←", mid,
		slices.Concat(script(hold(game.Down), 5, 0), downTap(game.Left), downRest(HopTicks)), Cell{5, 2}, 0)
	hopping(t, "hold ↓, tap ←, ←, →", Cell{1, 0},
		slices.Concat(script(hold(game.Down), 5, 0),
			downTap(game.Left), downRest(HopTicks),
			downTap(game.Left), downRest(HopTicks),
			downTap(game.Right), downRest(HopTicks)),
		Cell{4, 1}, 0)
	hopping(t, "a tap in the air goes on landing", mid,
		append(script(press(UpRight.Button()), 1, 5), script(press(UpLeft.Button()), 1, HopTicks)...), Cell{2, 1}, 7)
}

// paints has player p land on a cube coloured before, and the cube
// should then be coloured want, with the counts as wanted.
func paints(t *testing.T, name string, p, before, want int, wantCount [2]int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := quiet(away, away)
		g.Players[p] = stand(Cell{4, 1})
		target := Cell{3, 1}
		g.recolor(target.Index(), before)
		var in [2]game.Input
		in[p] = press(UpRight.Button())
		g.Step(in)
		for range HopTicks - 1 {
			g.Step([2]game.Input{})
		}
		if got := g.Color(target); got != want || g.Count != wantCount {
			t.Errorf("colour %d counts %v, want %d %v", got, g.Count, want, wantCount)
		}
	})
}

func TestPaint(t *testing.T) {
	paints(t, "a blank cube turns yours", 0, -1, 0, [2]int{1, 0})
	paints(t, "for either player", 1, -1, 1, [2]int{0, 1})
	paints(t, "yours stays yours", 0, 0, 0, [2]int{1, 0})
	paints(t, "the other's is wiped blank", 0, 1, -1, [2]int{0, 0})
	paints(t, "whichever player", 1, 0, -1, [2]int{0, 0})
}

// edge has player 0 hop off cube from in direction d, with the disc on
// that side wait ticks from being back.  It should then be riding a disc,
// or falling, as wanted, with the events wanted.
func edge(t *testing.T, name string, from Cell, d Dir, wait int, wantRide, wantFall bool, wantEvents []string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := quiet(stand(from), away)
		g.Discs = [2]int{wait, wait}
		var evs []game.Event
		for i := range HopTicks {
			in := game.Input{}
			if i == 0 {
				in = press(d.Button())
			}
			g.Step([2]game.Input{in, {}})
			evs = append(evs, g.Events()...)
		}
		r := g.Players[0]
		if (r.Ride > 0) != wantRide || (r.Fall > 0) != wantFall {
			t.Errorf("ride %d fall %d, want riding %v falling %v", r.Ride, r.Fall, wantRide, wantFall)
		}
		if got := kinds(evs); !slices.Equal(got, wantEvents) {
			t.Errorf("events %v, want %v", got, wantEvents)
		}
	})
}

func TestEdge(t *testing.T) {
	edge(t, "off the bottom", Cell{6, 3}, DownLeft, 0, false, true, nil)
	edge(t, "off the left side", Cell{2, 0}, UpLeft, 0, false, true, nil)
	edge(t, "off the right side", Cell{2, 2}, UpRight, 0, false, true, nil)
	edge(t, "onto the left disc", Launch[0], UpLeft, 0, true, false, []string{"fire:0"})
	edge(t, "onto the right disc", Launch[1], UpRight, 0, true, false, []string{"fire:0"})
	edge(t, "where the disc has gone", Launch[0], UpLeft, 100, false, true, nil)
	edge(t, "where it's not back in time", Launch[0], UpLeft, HopTicks+1, false, true, nil)
	edge(t, "where it's just back", Launch[0], UpLeft, HopTicks, true, false, []string{"fire:0"})
}

// outOfPlay has player 0, with player 1 as given, go out of play by way
// of: a fall, a catch, or a disc ride; and then run for ticks.  Player 0
// should then be on wantCell, in play or not, and the top painted its
// colour or not.
func outOfPlay(t *testing.T, name string, how string, them Player, ticks int, wantCell Cell, wantHere, wantTop bool) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := quiet(stand(Launch[0]), them)
		switch how {
		case "fall":
			g.fall(0, Launch[0])
		case "catch":
			g.Players[0] = Player{Cell: Launch[0], From: Launch[0], Down: RespawnTicks, queued: None}
		case "disc":
			g.Players[0].Cell = Discs[0]
			g.land(0)
		}
		for range ticks {
			g.Step([2]game.Input{})
		}
		r := g.Players[0]
		if r.Cell != wantCell || r.Here() != wantHere || (g.Color(Top) == 0) != wantTop {
			t.Errorf("at %v in play %v top %d, want %v %v and painted %v", r.Cell, r.Here(), g.Color(Top), wantCell, wantHere, wantTop)
		}
	})
}

func TestOutOfPlay(t *testing.T) {
	onTop := stand(Top)
	outOfPlay(t, "falling, still out", "fall", away, RespawnTicks-1, Launch[0], false, false)
	outOfPlay(t, "back at the top", "fall", away, RespawnTicks, Top, true, true)
	outOfPlay(t, "caught, back at the top", "catch", away, RespawnTicks, Top, true, true)
	outOfPlay(t, "the top taken, back on its side below", "fall", onTop, RespawnTicks, Cell{1, 0}, true, false)
	outOfPlay(t, "riding a disc", "disc", away, RideTicks-2, Discs[0], false, false)
	outOfPlay(t, "set down on the top", "disc", away, RideTicks-1, Top, true, true)
	outOfPlay(t, "or hovering while it's taken", "disc", onTop, RideTicks+30, Discs[0], false, false)
}

// comeBack has player p come back from a fall with the other player
// standing on cube them and sparks on the cubes given.  It should come back
// on want, or stay out if want is off the pyramid.
func comeBack(t *testing.T, name string, p int, them Cell, sparks []Cell, want Cell) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := quiet(away, away)
		g.Players[1-p] = stand(them)
		g.Players[p] = Player{Cell: Cell{6, 6}, Down: 1, queued: None}
		for _, c := range sparks {
			g.Hazards = append(g.Hazards, Hazard{Kind: Spark, Cell: c, From: c, Rest: never})
		}
		g.Step([2]game.Input{})
		r := g.Players[p]
		if want.On() && (r.Cell != want || !r.Here()) || !want.On() && r.Here() {
			t.Errorf("at %v in play %v, want %v", r.Cell, r.Here(), want)
		}
	})
}

func TestComeBack(t *testing.T) {
	off := Cell{-1, 0}
	comeBack(t, "at the top", 0, Cell{6, 6}, nil, Top)
	comeBack(t, "on its own side, the top taken", 0, Top, nil, Cell{1, 0})
	comeBack(t, "on its own side, for player 1 too", 1, Top, nil, Cell{1, 1})
	comeBack(t, "on the far side, with its own side unsafe", 0, Top, []Cell{{1, 0}}, Cell{1, 1})
	comeBack(t, "or waiting for a cube to clear", 0, Top, []Cell{{1, 0}, {1, 1}}, off)
}

// meeting has player 0 hop up and right from {5, 2} onto {4, 2}, and
// player 1, starting on them, hop in direction d (or not at all, given
// None) after delay ticks.  After both have had time to land twice, they
// should be on wantCells, and out of play or not as wanted, with the
// events wanted.
func meeting(t *testing.T, name string, them Cell, d Dir, delay int, wantCells [2]Cell, wantDown [2]bool, wantEvents []string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := quiet(stand(Cell{5, 2}), stand(them))
		var evs []game.Event
		for i := range 4 * HopTicks {
			var in [2]game.Input
			if i == 0 {
				in[0] = press(UpRight.Button())
			}
			if i == delay && d != None {
				in[1] = press(d.Button())
			}
			g.Step(in)
			evs = append(evs, g.Events()...)
		}
		for p, r := range g.Players {
			if (r.Down > 0) != wantDown[p] || !wantDown[p] && r.Cell != wantCells[p] {
				t.Errorf("player %d at %v down %d, want %v and out %v", p, r.Cell, r.Down, wantCells[p], wantDown[p])
			}
		}
		if got := kinds(evs); !slices.Equal(got, wantEvents) {
			t.Errorf("events %v, want %v", got, wantEvents)
		}
	})
}

func TestMeeting(t *testing.T) {
	on, mine, theirs := Cell{4, 2}, Cell{5, 2}, Cell{5, 3}
	meeting(t, "landing on the other knocks them off", on, None, 0, [2]Cell{on}, [2]bool{false, true},
		[]string{"hit:1", "destroyed:1"})
	meeting(t, "landing on them together, both spring back", theirs, UpLeft, 0, [2]Cell{mine, theirs}, [2]bool{},
		[]string{"bounce:-1"})
	meeting(t, "landing second knocks the first off", theirs, UpLeft, 3, [2]Cell{{}, on}, [2]bool{true, false},
		[]string{"hit:0", "destroyed:0"})
	meeting(t, "missing them as they leave", on, DownRight, HopTicks-2, [2]Cell{on, theirs}, [2]bool{}, nil)
}

// touches puts player 0, shielded or not, on {3, 1} with a hazard of the
// given kind there, dropping in for drop more ticks, and steps once.
// Player 0 should then be stunned, out of play, and the hazard gone, or
// not, as wanted, with the events wanted.
func touches(t *testing.T, name string, kind Kind, drop, shield int, wantStun, wantOut, wantGone bool, wantEvents []string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		c := Cell{3, 1}
		r := stand(c)
		r.Shield = shield
		g := quiet(r, away)
		g.Hazards = []Hazard{{Kind: kind, Cell: c, From: c, Drop: drop, Rest: never, Prey: 0}}
		g.Step([2]game.Input{})
		r = g.Players[0]
		if (r.Stun > 0) != wantStun || r.Here() == wantOut || (len(g.Hazards) == 0) != wantGone {
			t.Errorf("stun %d in play %v hazards %d, want stunned %v out %v gone %v", r.Stun, r.Here(), len(g.Hazards), wantStun, wantOut, wantGone)
		}
		if got := kinds(g.Events()); !slices.Equal(got, wantEvents) {
			t.Errorf("events %v, want %v", got, wantEvents)
		}
	})
}

func TestTouch(t *testing.T) {
	touches(t, "a spark stuns and burns out", Spark, 0, 0, true, false, true, []string{"hit:0"})
	touches(t, "the chaser catches", Chaser, 0, 0, false, true, true, []string{"destroyed:0"})
	touches(t, "the reverter is swatted", Revert, 0, 0, false, false, true, []string{"cleared:0"})
	touches(t, "not while shielded", Spark, 0, 5, false, false, false, nil)
	touches(t, "nor while it drops in", Chaser, 5, 0, false, false, false, nil)
	touches(t, "but once it's down", Chaser, 1, 0, false, true, true, []string{"destroyed:0"})
}

// stunned has player 0 stunned on {4, 2} and holding ↑ for ticks.  It
// should then be on want.
func stunned(t *testing.T, name string, ticks int, want Cell) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		r := stand(Cell{4, 2})
		r.Stun = StunTicks
		g := quiet(r, away)
		for range ticks {
			g.Step([2]game.Input{hold(UpRight.Button()), {}})
		}
		if got := g.Players[0].Cell; got != want {
			t.Errorf("at %v, want %v", got, want)
		}
	})
}

func TestStun(t *testing.T) {
	stunned(t, "can't hop", StunTicks, Cell{4, 2})
	stunned(t, "until it wears off", StunTicks+1, Cell{3, 2})
}

// reverts has a reverter come down on a cube coloured before.  It should
// then be coloured want.
func reverts(t *testing.T, name string, kind Kind, before, want int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := quiet(away, away)
		c := Cell{3, 1}
		g.recolor(c.Index(), before)
		g.Hazards = []Hazard{{Kind: kind, Cell: c, From: c, Drop: 1, Prey: -1}}
		g.Step([2]game.Input{})
		if got := g.Color(c); got != want {
			t.Errorf("colour %d, want %d", got, want)
		}
	})
}

func TestRevert(t *testing.T) {
	reverts(t, "wipes pink", Revert, 0, -1)
	reverts(t, "wipes cyan", Revert, 1, -1)
	reverts(t, "a spark doesn't", Spark, 1, 1)
}

// chases has the chaser on cube from with the players on cubes at and
// counts as given, and lets it hop once.  It should be after wantPrey
// and wantDist hops from them.
func chases(t *testing.T, name string, from Cell, at [2]Cell, cubes string, wantPrey, wantDist int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := quiet(stand(at[0]), stand(at[1]))
		paintCubes(g, cubes)
		g.Hazards = []Hazard{{Kind: Chaser, Cell: from, From: from, Prey: -1}}
		for range HazardHop + 1 {
			g.Step([2]game.Input{})
		}
		h := g.Hazards[0]
		if h.Prey != wantPrey || Dist(h.Cell, at[wantPrey]) != wantDist {
			t.Errorf("after %d, %d away, want %d, %d away", h.Prey, Dist(h.Cell, at[h.Prey]), wantPrey, wantDist)
		}
	})
}

func TestChase(t *testing.T) {
	corners := [2]Cell{Start(0), Start(1)}
	pink := all('.', map[Cell]byte{{5, 5}: '0'})
	cyan := all('.', map[Cell]byte{{5, 0}: '1'})
	chases(t, "goes for pink in the lead", Cell{2, 1}, corners, pink, 0, 5)
	chases(t, "goes for cyan in the lead", Cell{2, 1}, corners, cyan, 1, 5)
	chases(t, "from anywhere", Cell{5, 4}, corners, pink, 0, 8)
}

// lures has player 0 ride the left disc away with the chaser after it on
// cube from, and runs for ticks.  The chaser should then be gone or not.
func lures(t *testing.T, name string, from Cell, ticks int, wantGone bool) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := quiet(stand(Launch[0]), away)
		g.Hazards = []Hazard{{Kind: Chaser, Cell: from, From: from, Prey: 0}}
		g.Step([2]game.Input{press(UpLeft.Button()), {}})
		for range ticks {
			g.Step([2]game.Input{})
		}
		if gone := len(g.Hazards) == 0; gone != wantGone {
			t.Errorf("gone %v, want %v", gone, wantGone)
		}
		if wantGone && (g.NextChaser <= g.Tick || g.NextChaser > g.Tick+ChaserGap) {
			t.Errorf("next chaser at %d, now %d", g.NextChaser, g.Tick)
		}
	})
}

func TestLure(t *testing.T) {
	lures(t, "follows it off the edge", Cell{6, 2}, 120, false)
	lures(t, "and is gone", Cell{6, 2}, 4*(HazardHop+ChaserRest)+FallOut, true)
}

// decides has the counts and when each last changed as given at the
// whistle.  The result should be want.
func decides(t *testing.T, name string, cubes string, since [2]int, want game.Result) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := quiet(away, away)
		paintCubes(g, cubes)
		g.Since = since
		g.Tick = Duration - 1
		g.Step([2]game.Input{})
		if got := g.Result(); got != want {
			t.Errorf("result %+v, want %+v", got, want)
		}
	})
}

func TestResult(t *testing.T) {
	half := all('1', nil)[:N/2] + all('0', nil)[:N/2]
	decides(t, "more cubes wins", all('.', map[Cell]byte{{0, 0}: '1'}), [2]int{}, game.Win(1))
	decides(t, "level, the first to the count wins", half, [2]int{40, 30}, game.Win(1))
	decides(t, "whichever it was", half, [2]int{30, 40}, game.Win(0))
	decides(t, "level at the same moment is a tie", half, [2]int{30, 30}, game.Tie)
	decides(t, "all of them wins at once", all('0', nil), [2]int{}, game.Win(0))
}

// picks asks a CPU of skill sk, seated as player 0 on cube at with the
// cubes coloured as given, the other player on them, and the hazards
// given, which way it will hop.  It should be want.
func picks(t *testing.T, name string, sk int, at Cell, cubes string, them Cell, hazards []Hazard, want Dir) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := quiet(stand(at), stand(them))
		paintCubes(g, cubes)
		g.Hazards = hazards
		cpu := Info.CPU(g, 0, sk, 1).(*CPU)
		cpu.skill.miss = 0
		var in game.Input
		for range 30 {
			if in = cpu.Think(g); in.Pressed != 0 {
				break
			}
		}
		if got := arrow(in, true); got != want {
			t.Errorf("hops %d, want %d", got, want)
		}
	})
}

func TestCPU(t *testing.T) {
	far := Cell{0, 0}
	chaser := func(c Cell) []Hazard { return []Hazard{{Kind: Chaser, Cell: c, From: c, Prey: 0, Rest: 4}} }
	spark := func(c Cell) []Hazard { return []Hazard{{Kind: Spark, Cell: c, From: c, Rest: never}} }

	picks(t, "goes for a blank cube", game.Normal, Cell{6, 3}, all('0', map[Cell]byte{{5, 3}: '.'}), far, nil, UpRight)
	picks(t, "or the other's", game.Normal, Cell{6, 3}, all('0', map[Cell]byte{{5, 2}: '1'}), far, nil, UpLeft)
	picks(t, "round the corner, not off the edge", game.Hard, Cell{6, 0}, all('0', map[Cell]byte{{6, 1}: '.'}), far, nil, UpRight)
	picks(t, "rides the disc away from the chaser", game.Normal, Launch[0], all('0', nil), far, chaser(Cell{5, 1}), UpLeft)
	picks(t, "but an easy one doesn't", game.Easy, Launch[0], all('0', nil), far, chaser(Cell{5, 1}), UpRight)
	picks(t, "steers clear of a spark", game.Normal, Cell{4, 2},
		all('0', map[Cell]byte{{3, 1}: '.', {3, 2}: '.'}), far, spark(Cell{3, 2}), UpLeft)
	picks(t, "knocks the other off", game.Hard, Cell{5, 2}, all('0', nil), Cell{4, 2}, nil, UpRight)
}

func TestMirrored(t *testing.T) {
	for p := range 2 {
		x, _ := Discs[p].Pos()
		lx, _ := Launch[p].Pos()
		sx, _ := Start(p).Pos()
		if Launch[p].Step(Board[p]) != Discs[p] {
			t.Errorf("disc %d isn't a hop from its launch cube", p)
		}
		for _, v := range []float64{x, lx, sx} {
			if p == 0 && v >= OX || p == 1 && v <= OX {
				t.Errorf("side %d: %v on the wrong side", p, v)
			}
		}
	}
	for _, pair := range [][2]Cell{Discs, Launch, {Start(0), Start(1)}} {
		x0, y0 := pair[0].Pos()
		x1, y1 := pair[1].Pos()
		if x0+x1 != 2*OX || y0 != y1 {
			t.Errorf("%v isn't mirrored", pair)
		}
	}
}

func TestRounds(t *testing.T) {
	gametest.CheckRounds(t, Info, 100, [2]int{game.Normal, game.Normal}, 0.05)
	gametest.CheckRounds(t, Info, 100, [2]int{game.Hard, game.Easy}, 0.05)
}

func TestSolo(t *testing.T) {
	gametest.CheckSolo(t, Info, 100, game.Normal, 0.55, 0)
}

// alone is a quiet game with player 0 painting alone, as given, with
// lives left.
func alone(p0 Player, lives int) *Game {
	g := quiet(p0, away)
	g.goSolo()
	g.Lives = lives
	return g
}

// spends has player 0, alone with lives left on {3, 1}, go out by way of
// a fall or a catch, and then run for ticks.  It should then have
// wantLives left, be in play or not, and the round be as wanted.
func spends(t *testing.T, name, how string, lives, ticks, wantLives int, wantHere bool, want game.Result) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		c := Cell{3, 1}
		g := alone(stand(c), lives)
		switch how {
		case "fall":
			g.fall(0, c)
		case "catch":
			g.Hazards = []Hazard{{Kind: Chaser, Cell: c, From: c, Rest: never, Prey: 0}}
		}
		for range ticks {
			g.Step([2]game.Input{})
		}
		if g.Lives != wantLives || g.Players[0].Here() != wantHere || g.Result() != want {
			t.Errorf("lives %d in play %v result %+v, want %d %v %+v", g.Lives, g.Players[0].Here(), g.Result(), wantLives, wantHere, want)
		}
	})
}

func TestSoloLives(t *testing.T) {
	spends(t, "a fall costs a life", "fall", 3, 1, 2, false, game.Ongoing)
	spends(t, "and play goes on", "fall", 3, RespawnTicks, 2, true, game.Ongoing)
	spends(t, "so does being caught", "catch", 3, RespawnTicks+1, 2, true, game.Ongoing)
	spends(t, "the last life lost is the round lost", "fall", 1, RespawnTicks, 0, false, game.Beaten)
	spends(t, "however it went", "catch", 1, RespawnTicks+1, 0, false, game.Beaten)
	spends(t, "but not until it would have come back", "fall", 1, RespawnTicks-2, 0, false, game.Ongoing)
}

// soloEnds has player 0, alone with the cubes coloured as given, hop from
// {4, 1} onto {3, 1}, starting at tick.  The round should then be as
// wanted.
func soloEnds(t *testing.T, name, cubes string, tick int, want game.Result) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := alone(stand(Cell{4, 1}), Lives)
		paintCubes(g, cubes)
		g.Tick = tick
		g.Step([2]game.Input{press(UpRight.Button()), {}})
		for range HopTicks - 1 {
			g.Step([2]game.Input{})
		}
		if got := g.Result(); got != want {
			t.Errorf("result %+v, want %+v", got, want)
		}
	})
}

func TestSoloResult(t *testing.T) {
	last := all('0', map[Cell]byte{{3, 1}: '.'})
	short := all('0', map[Cell]byte{{3, 1}: '.', {6, 6}: '.'})
	soloEnds(t, "painting every cube wins", last, 0, game.Win(0))
	soloEnds(t, "even at the whistle", last, Duration-HopTicks, game.Win(0))
	soloEnds(t, "one short is still going", short, 0, game.Ongoing)
	soloEnds(t, "and at the whistle, lost", short, Duration-HopTicks, game.Beaten)
}

// TestSoloSeat checks that a solo round leaves seat 1 out: its corner
// blank, and itself out of play and unmoved however it's driven.
func TestSoloSeat(t *testing.T) {
	g := Info.New(1, game.Options{Behind: -1, Solo: true}).(*Game)
	before := g.Players[1]
	for range 3 * HopTicks {
		g.Step([2]game.Input{{}, press(UpLeft.Button())})
	}
	if g.Color(Start(1)) != -1 || g.Count[1] != 0 || g.Players[1].Here() || g.Players[1] != before {
		t.Errorf("seat 1 %+v, corner %d, count %d", g.Players[1], g.Color(Start(1)), g.Count[1])
	}
}

func TestUntimed(t *testing.T) {
	gametest.CheckUntimed(t, Info, 20, Limit)
}
