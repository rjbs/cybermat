package pestcontrol

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"cybermat/game"
	"cybermat/game/gametest"
)

const never = math.MaxInt32

// alone is a game with player 0 at r, player 1 out of the arena for good,
// the pests given and no more coming.
func alone(r Player, pests ...Pest) *Game {
	g := New(1)
	g.Players = [2]Player{r, {Down: never, On: -1}}
	g.Pests = slices.Clone(pests)
	g.Next = never
	return g
}

func kinds(evs []game.Event) []string {
	var got []string
	for _, ev := range evs {
		got = append(got, fmt.Sprintf("%s:%d", ev.Kind, ev.Player))
	}
	return got
}

// near says whether two players are in the same state, give or take a
// hundredth of a unit.
func near(a, b Player) bool {
	close := func(x, y float64) bool { return math.Abs(x-y) < 0.01 }
	return close(a.X, b.X) && close(a.Y, b.Y) && close(a.VX, b.VX) && close(a.VY, b.VY) &&
		a.Face == b.Face && a.On == b.On && a.Down == b.Down && a.Shield == b.Shield && a.Stun == b.Stun
}

func show(r Player) string {
	return fmt.Sprintf("{x %.2f y %.2f vx %.2f vy %.2f face %d on %d down %d shield %d stun %d}",
		r.X, r.Y, r.VX, r.VY, r.Face, r.On, r.Down, r.Shield, r.Stun)
}

// motion starts player 0 alone at from and runs it for ticks, holding held
// throughout and tapping jump on each tick listed in jumps, counting from
// 0.  It should then be want.
func motion(t *testing.T, name string, from Player, held game.Buttons, jumps []int, ticks int, want Player) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := alone(from)
		for i := range ticks {
			in := game.Input{Held: held}
			if slices.Contains(jumps, i) {
				in.Held |= game.A
				in.Pressed |= game.A
			}
			g.Step([2]game.Input{in, {}})
		}
		if got := g.Players[0]; !near(got, want) {
			t.Errorf("player %s\n           want %s", show(got), show(want))
		}
	})
}

func TestMotion(t *testing.T) {
	right, none := game.Right, game.Buttons(0)
	floor := func(x, vx float64, face int) Player { return Player{X: x, Y: 540, VX: vx, Face: face, On: Floor} }
	air := func(x, y, vx, vy float64, face int) Player {
		return Player{X: x, Y: y, VX: vx, VY: vy, Face: face, On: -1}
	}

	motion(t, "running builds speed", floor(580, 0, 1), right, nil, 5, floor(584.5, 1.5, 1))
	motion(t, "running tops out", floor(580, 0, 1), right, nil, 20, floor(628.5, RunMax, 1))
	motion(t, "slides to a stop", floor(580, RunMax, 1), none, nil, 20, floor(595.5, 0, 1))
	motion(t, "turns to face its way", floor(580, 0, 1), game.Left, nil, 1, floor(579.7, -0.3, -1))
	motion(t, "wraps off the right edge", floor(958, RunMax, 1), right, nil, 1, floor(1.2, RunMax, 1))

	motion(t, "a jump rises", floor(580, 0, 1), none, []int{0}, 10, air(580, 452, 0, -7, 1))
	motion(t, "and peaks", floor(580, 0, 1), none, []int{0}, 27, air(580, 394.2, 0, -0.2, 1))
	motion(t, "and lands", floor(580, 0, 1), none, []int{0}, 60, floor(580, 0, 1))
	motion(t, "holding jump does nothing", floor(580, 0, 1), game.A, nil, 10, floor(580, 0, 1))
	motion(t, "a little air control", floor(580, 0, 1), right, []int{0}, 10, air(587.5, 452, 1.2, -7, 1))
	motion(t, "strikes its head under a ledge", floor(200, 0, 1), none, []int{0}, 9, air(200, 466, 0, 0, 1))

	motion(t, "lands on a ledge", air(200, 400, 0, 0, 1), none, nil, 30, Player{X: 200, Y: 420, Face: 1, On: 1})
	motion(t, "lands on the pulse block", air(480, 380, 0, 0, 1), none, nil, 30, Player{X: 480, Y: 404, Face: 1, On: BlockAt})
	motion(t, "walks off a ledge's end", Player{X: 328, Y: 420, VX: RunMax, Face: 1, On: 1}, right, nil, 3,
		air(337.6, 421.2, RunMax, 0.8, 1))
	motion(t, "walks across the wrap onto the joined ledge", Player{X: 958, Y: 420, VX: RunMax, Face: 1, On: 2}, right, nil, 1,
		Player{X: 1.2, Y: 420, VX: RunMax, Face: 1, On: 1})
}

// bumpUnder puts a pest pe on or over the lowest left ledge, and player 0
// strikes the ledge from below dx across from it, as many times as bumps, letting the
// pest come down again between.  It should then be flipped and angry, or
// not, as wanted.
func bumpUnder(t *testing.T, name string, pe Pest, dx float64, bumps int, wantFlip, wantAngry bool) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := alone(Spawn(0), pe)
		l := Ledges[1]
		for i := range bumps {
			if i > 0 {
				for range 60 {
					g.Step([2]game.Input{})
				}
			}
			under := l.Y + l.Thick + PlayerH
			g.Players[0] = Player{X: g.Pests[0].X + dx, Y: under + 0.5, VY: -1, Face: 1, On: -1}
			g.Step([2]game.Input{})
			if i == 0 && !slices.Equal(kinds(g.Events()), []string{"bounce:0"}) {
				t.Errorf("events %v, want a bounce", kinds(g.Events()))
			}
		}
		got := g.Pests[0]
		if (got.Flip > 0) != wantFlip || got.Angry != wantAngry {
			t.Errorf("flipped %v angry %v, want %v and %v", got.Flip > 0, got.Angry, wantFlip, wantAngry)
		}
	})
}

func TestBump(t *testing.T) {
	on := func(kind Kind) Pest { return Pest{Kind: kind, X: 200, Y: 420, Face: 1, On: 1, Rest: HopRest} }
	hopping := Pest{Kind: Hopper, X: 200, Y: 400, VX: 2, VY: -2, Face: 1, On: -1}

	bumpUnder(t, "flips a crawler", on(Crawler), 0, 1, true, false)
	bumpUnder(t, "reaches a pest off to the side", on(Crawler), BumpReach-2, 1, true, false)
	bumpUnder(t, "but not one farther off", on(Crawler), BumpReach+2, 1, false, false)
	bumpUnder(t, "a second bump rights a flipped pest", on(Crawler), 0, 2, false, false)
	bumpUnder(t, "only angers an armoured pest", on(Plated), 0, 1, false, true)
	bumpUnder(t, "the second flips it", on(Plated), 0, 2, true, true)
	bumpUnder(t, "flips a hopper while it's down", on(Hopper), 0, 1, true, false)
	bumpUnder(t, "misses a hopper in the air", hopping, 0, 1, false, false)
}

// contact puts the players at rs and a pest at pe, and steps once with
// nobody touching the controls.  The score, the events, each written as
// kind:player, and which players are down should then be as wanted.
func contact(t *testing.T, name string, rs [2]Player, pe Pest, wantScore [2]int, wantDown [2]bool, wantEvents []string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := alone(rs[0], pe)
		g.Players[1] = rs[1]
		g.Step([2]game.Input{})
		if g.Score != wantScore {
			t.Errorf("score %v, want %v", g.Score, wantScore)
		}
		isDown := func(r Player) bool { return r.Down > 0 && r.Down <= RespawnTicks }
		if down := [2]bool{isDown(g.Players[0]), isDown(g.Players[1])}; down != wantDown {
			t.Errorf("down %v, want %v", down, wantDown)
		}
		if got := kinds(g.Events()); !slices.Equal(got, wantEvents) {
			t.Errorf("events %v, want %v", got, wantEvents)
		}
		if wantScore != [2]int{} && !g.Pests[0].Kicked {
			t.Errorf("pest not kicked")
		}
	})
}

func TestContact(t *testing.T) {
	at := func(x float64) Player { return Player{X: x, Y: 540, Face: 1, On: Floor} }
	gone := Player{Down: never, On: -1}
	flipped := Pest{Kind: Crawler, X: 500, Y: 540, Face: -1, On: Floor, Flip: 100}
	upright := Pest{Kind: Crawler, X: 500, Y: 540, Face: -1, On: Floor}
	above := Pest{Kind: Crawler, X: 200, Y: 420, Face: -1, On: 1}
	shielded := at(485)
	shielded.Shield = 10
	none := [2]bool{}

	contact(t, "kicks a flipped pest", [2]Player{at(485), gone}, flipped, [2]int{1, 0}, none, []string{"score:0"})
	contact(t, "the nearer player kicks it", [2]Player{at(485), at(510)}, flipped, [2]int{0, 1}, none, []string{"score:1"})
	contact(t, "an upright pest downs", [2]Player{at(485), gone}, upright, [2]int{}, [2]bool{true, false}, []string{"hit:0"})
	contact(t, "both at once", [2]Player{at(485), at(512)}, upright, [2]int{}, [2]bool{true, true}, []string{"hit:0", "hit:1"})
	contact(t, "a shield keeps it off", [2]Player{shielded, gone}, upright, [2]int{}, none, nil)
	contact(t, "too far to touch", [2]Player{at(470), gone}, upright, [2]int{}, none, nil)
	contact(t, "the ledge between keeps it off", [2]Player{at(200), gone}, above, [2]int{}, none, nil)
}

// afterFlip flips a pest of the given kind and level on the floor and
// runs for ticks.  It should then be flipped or not, at wantLevel, and
// walk at wantSpeed.
func afterFlip(t *testing.T, name string, kind Kind, level, ticks int, wantFlip bool, wantLevel int, wantSpeed float64) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := alone(Player{Down: never, On: -1}, Pest{Kind: kind, X: 480, Y: 540, Face: 1, On: Floor, Flip: FlipTicks, Level: level, Angry: true})
		for range ticks {
			g.Step([2]game.Input{})
		}
		pe := g.Pests[0]
		if (pe.Flip > 0) != wantFlip || pe.Level != wantLevel || math.Abs(pe.Speed()-wantSpeed) > 1e-9 {
			t.Errorf("flipped %v level %d speed %.3f, want %v %d %.3f", pe.Flip > 0, pe.Level, pe.Speed(), wantFlip, wantLevel, wantSpeed)
		}
	})
}

func TestRighting(t *testing.T) {
	afterFlip(t, "still helpless", Crawler, 0, FlipTicks-1, true, 0, speeds[Crawler]*AngryBoost)
	afterFlip(t, "rights itself, faster and calm", Crawler, 0, FlipTicks, false, 1, speeds[Crawler]*(1+LevelUp))
	afterFlip(t, "faster again", Plated, 1, FlipTicks, false, 2, speeds[Plated]*(1+2*LevelUp))
	afterFlip(t, "but only so fast", Hopper, MaxLevel, FlipTicks, false, MaxLevel, speeds[Hopper]*(1+MaxLevel*LevelUp))
}

// downed has an upright pest down player 0, takes the pest away, and runs
// for ticks.  Player 0 should then be want.
func downed(t *testing.T, name string, ticks int, want Player) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := alone(Player{X: 600, Y: 540, Face: -1, On: Floor}, Pest{Kind: Crawler, X: 600, Y: 540, Face: 1, On: Floor})
		g.Step([2]game.Input{})
		g.Pests = nil
		for range ticks {
			g.Step([2]game.Input{})
		}
		if got := g.Players[0]; !near(got, want) {
			t.Errorf("player %s\n           want %s", show(got), show(want))
		}
	})
}

func TestRespawn(t *testing.T) {
	back := Spawn(0)
	shielded := back
	shielded.Shield = ShieldTicks
	downed(t, "gone for a while", 30, Player{X: 600, Y: 540, Face: -1, On: -1, Down: RespawnTicks - 30})
	downed(t, "back at its start, shielded", RespawnTicks, shielded)
	downed(t, "shield worn off", RespawnTicks+ShieldTicks, back)
}

// bumpRival has player 0 strike the lowest left ledge from below at x 200
// with player 1 at them.  Player 1 should then be stunned for wantStun,
// and the events as wanted.
func bumpRival(t *testing.T, name string, them Player, wantStun int, wantEvents []string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := alone(Player{X: 200, Y: 466.5, VY: -1, Face: 1, On: -1})
		g.Players[1] = them
		g.Step([2]game.Input{})
		if got := g.Players[1].Stun; got != wantStun {
			t.Errorf("stun %d, want %d", got, wantStun)
		}
		if got := kinds(g.Events()); !slices.Equal(got, wantEvents) {
			t.Errorf("events %v, want %v", got, wantEvents)
		}
	})
}

func TestBumpRival(t *testing.T) {
	at := func(x float64) Player { return Player{X: x, Y: 420, Face: -1, On: 1} }
	shielded := at(210)
	shielded.Shield = 5
	aloft := Player{X: 200, Y: 410, VY: -1, Face: -1, On: -1}

	bumpRival(t, "stuns the rival above", at(210), StunTicks, []string{"bounce:0", "hit:1"})
	bumpRival(t, "not one off to the side", at(250), 0, []string{"bounce:0"})
	bumpRival(t, "not one shielded", shielded, 0, []string{"bounce:0"})
	bumpRival(t, "not one in the air", aloft, 0, []string{"bounce:0"})
}

// strikeBlock has player 0 strike the pulse block from below, with uses left in
// it, the rival at them and the pests given.  Each pest should then be
// flipped or not as in wantFlip, the rival stunned or not, the block left
// with wantUses, and the events as wanted.
func strikeBlock(t *testing.T, name string, uses int, them Player, pests []Pest, wantFlip []bool, wantStun bool, wantUses int, wantEvents []string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := alone(Player{X: 480, Y: Block.Y + Block.Thick + PlayerH + 0.5, VY: -1, Face: 1, On: -1}, pests...)
		g.Players[1] = them
		g.Uses = uses
		g.Step([2]game.Input{})
		var flips []bool
		for _, pe := range g.Pests {
			flips = append(flips, pe.Flip > 0)
		}
		if !slices.Equal(flips, wantFlip) {
			t.Errorf("flipped %v, want %v", flips, wantFlip)
		}
		if got := g.Players[1].Stun > 0; got != wantStun {
			t.Errorf("rival stunned %v, want %v", got, wantStun)
		}
		if g.Uses != wantUses {
			t.Errorf("uses %d, want %d", g.Uses, wantUses)
		}
		if got := kinds(g.Events()); !slices.Equal(got, wantEvents) {
			t.Errorf("events %v, want %v", got, wantEvents)
		}
	})
}

func TestPulse(t *testing.T) {
	pests := []Pest{
		{Kind: Crawler, X: 100, Y: 540, Face: 1, On: Floor},
		{Kind: Hopper, X: 700, Y: 180, Face: -1, On: 7, Rest: HopRest},
		{Kind: Hopper, X: 300, Y: 280, VY: -2, Face: 1, On: -1},
		{Kind: Plated, X: 400, Y: 300, Face: 1, On: 4},
	}
	rival := Player{X: 800, Y: 420, Face: -1, On: 2}
	gone := Player{Down: never, On: -1}

	strikeBlock(t, "flips everything standing", Uses, gone, pests, []bool{true, true, false, false}, false, Uses-1, []string{"cleared:0"})
	strikeBlock(t, "and stuns the rival", Uses, rival, nil, nil, true, Uses-1, []string{"cleared:0", "hit:1"})
	strikeBlock(t, "the last strike", 1, gone, pests[:1], []bool{true}, false, 0, []string{"cleared:0"})
	strikeBlock(t, "spent, there's nothing to strike", 0, rival, pests[:1], []bool{false}, false, 0, nil)
}

// crawl starts a pest alone at pe and runs it for ticks.  It should then
// be at (wantX, wantY), on wantOn, facing wantFace.
func crawl(t *testing.T, name string, pe Pest, ticks int, wantX, wantY float64, wantOn, wantFace int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := alone(Player{Down: never, On: -1}, pe)
		for range ticks {
			g.Step([2]game.Input{})
		}
		got := g.Pests[0]
		if math.Abs(got.X-wantX) > 0.01 || math.Abs(got.Y-wantY) > 0.01 || got.On != wantOn || got.Face != wantFace {
			t.Errorf("pest at (%.2f, %.2f) on %d facing %d, want (%.2f, %.2f) on %d facing %d",
				got.X, got.Y, got.On, got.Face, wantX, wantY, wantOn, wantFace)
		}
	})
}

func TestCrawl(t *testing.T) {
	floor := func(x float64, face int) Pest { return Pest{Kind: Crawler, X: x, Y: 540, Face: face, On: Floor} }
	flipped := floor(20, -1)
	flipped.Flip = FlipTicks

	crawl(t, "walks", floor(480, 1), 10, 496, 540, Floor, 1)
	crawl(t, "walks off a ledge and falls to the floor", Pest{Kind: Crawler, X: 329, Y: 420, Face: 1, On: 1}, 30, 377, 540, Floor, 1)
	crawl(t, "walks across the wrap", Pest{Kind: Crawler, X: 958, Y: 420, Face: 1, On: 2}, 3, 2.8, 420, 1, 1)
	crawl(t, "into the bottom-left duct and out the top", floor(40, -1), 7, 24, 180, 6, 1)
	crawl(t, "into the bottom-right duct and out the top", floor(W-40, 1), 7, W-24, 180, 7, -1)
	crawl(t, "a flipped pest stays put", flipped, 10, 20, 540, Floor, -1)
	crawl(t, "a hopper sits between hops", Pest{Kind: Hopper, X: 480, Y: 540, Face: 1, On: Floor, Rest: 10}, 10, 480, 540, Floor, 1)
}

// spawning runs a game for ticks, and checks which side each pest came
// out of, in order, and that they come in pairs of a kind.
func spawning(t *testing.T, name string, seed uint64, ticks int, wantSides []int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(seed)
		g.Players = [2]Player{{Down: never, On: -1}, {Down: never, On: -1}}
		for range ticks {
			g.Step([2]game.Input{})
		}
		var sides []int
		for i, pe := range g.Pests {
			side := 0
			if pe.Face < 0 {
				side = 1
			}
			sides = append(sides, side)
			if i%2 == 1 && pe.Kind != g.Pests[i-1].Kind {
				t.Errorf("pests %d and %d are %s and %s, want a pair", i-1, i, g.Pests[i-1].Kind, pe.Kind)
			}
		}
		if !slices.Equal(sides, wantSides) {
			t.Errorf("sides %v, want %v", sides, wantSides)
		}
	})
}

func TestSpawning(t *testing.T) {
	spawning(t, "none at first", 1, FirstSpawn-1, nil)
	spawning(t, "the first from the left", 1, FirstSpawn, []int{0})
	spawning(t, "pairs, alternating which goes first", 1, FirstSpawn+5*SpawnGap, []int{0, 1, 1, 0, 0, 1})
	spawning(t, "another seed, the same sides", 7, FirstSpawn+5*SpawnGap, []int{0, 1, 1, 0, 0, 1})
	spawning(t, "no more than the arena holds", 1, FirstSpawn+(MaxPests+4)*SpawnGap, []int{0, 1, 1, 0, 0, 1})
}

// resultAt sets the clock to tick and the score to score, and steps once
// with no pests about.  The round should then have come to want.
func resultAt(t *testing.T, name string, tick int, score [2]int, want game.Result) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		g.Next = never
		g.Tick, g.Score = tick-1, score
		g.Step([2]game.Input{})
		if g.Result() != want {
			t.Errorf("result %+v, want %+v", g.Result(), want)
		}
	})
}

func TestResult(t *testing.T) {
	resultAt(t, "a lead early", LeadWins-1, [2]int{2, 1}, game.Ongoing)
	resultAt(t, "first to the mark", 100, [2]int{1, PointsToWin}, game.Win(1))
	resultAt(t, "a lead in sudden death", LeadWins, [2]int{0, 1}, game.Win(1))
	resultAt(t, "level in sudden death", LeadWins, [2]int{2, 2}, game.Ongoing)
	resultAt(t, "level at the limit", Limit, [2]int{2, 2}, game.Tie)
}

// firstLeg checks the first leg of the route from x on surface s to x2 on
// s2: its kind and where it leads.
func firstLeg(t *testing.T, name string, s int, x float64, s2 int, x2 float64, wantKind, wantTo int) {
	t.Helper()
	_, l, ok := route(s, x, s2, x2)
	if !ok || l == nil || l.kind != wantKind || l.to != wantTo {
		t.Errorf("%s: first leg %+v (ok %v), want kind %d to %d", name, l, ok, wantKind, wantTo)
	}
}

func TestRoute(t *testing.T) {
	firstLeg(t, "up from the floor", Floor, 180, 6, 200, climb, 1)
	firstLeg(t, "the far way round", Floor, 780, 7, 760, climb, 2)
	firstLeg(t, "down off a stub to go up", 3, 60, 6, 300, walkOff, 1)
	firstLeg(t, "down to the floor", 4, 300, Floor, 100, walkOff, 1)
	firstLeg(t, "off the pulse block", BlockAt, 480, 1, 100, walkOff, Floor)
	firstLeg(t, "across the wrap", 1, 40, 2, 900, walkOff, 2)
}

func TestCPURounds(t *testing.T) {
	gametest.CheckRounds(t, Info, 100, [2]int{game.Normal, game.Normal}, 0.1)
	gametest.CheckRounds(t, Info, 100, [2]int{game.Hard, game.Easy}, 0.1)
}

func TestSolo(t *testing.T) {
	gametest.CheckSolo(t, Info, 100, game.Normal, 0.45, 0)
}

// soloAt starts a solo round with lives left, kicks to go and the clock
// at tick, then steps once with player 0 standing at r, a pest pe beside
// it and nobody at the controls.  Lives left and the result should then
// be as wanted.
func soloAt(t *testing.T, name string, lives, kicked, tick int, r Player, pe Pest, wantLives int, want game.Result) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := Info.New(1, game.Options{Behind: -1, Solo: true}).(*Game)
		g.Players[0], g.Pests, g.Next = r, []Pest{pe}, never
		g.Lives, g.Score[0], g.Tick = lives, kicked, tick-1
		g.Step([2]game.Input{})
		if g.Lives != wantLives || g.Result() != want {
			t.Errorf("lives %d result %+v, want %d %+v", g.Lives, g.Result(), wantLives, want)
		}
	})
}

func TestSoloRules(t *testing.T) {
	at := Player{X: 485, Y: 540, Face: 1, On: Floor}
	upright := Pest{Kind: Crawler, X: 500, Y: 540, Face: -1, On: Floor}
	flipped := upright
	flipped.Flip = 100
	far := upright
	far.X = 800

	soloAt(t, "a pest costs a life", SoloLives, 0, 100, at, upright, SoloLives-1, game.Ongoing)
	soloAt(t, "the last life lost is beaten", 1, 0, 100, at, upright, 0, game.Beaten)
	soloAt(t, "a kick short of the mark", SoloLives, 0, 100, at, flipped, SoloLives, game.Ongoing)
	soloAt(t, "the last kick wins", SoloLives, SoloKicks-1, 100, at, flipped, SoloLives, game.Win(0))
	soloAt(t, "a lead is not enough", SoloLives, 1, LeadWins, at, far, SoloLives, game.Ongoing)
	soloAt(t, "the clock runs out", SoloLives, SoloKicks-1, Limit, at, far, SoloLives, game.Beaten)
}

// emptySeat has player 0 strike the lowest left ledge from below in a
// solo round, with an upright pest and a flipped one where the empty
// seat's player stands, above the strike.  The empty seat should be left
// alone: not stunned, not downed and kicking nothing.
func emptySeat(t *testing.T, name string, them Player) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := Info.New(1, game.Options{Behind: -1, Solo: true}).(*Game)
		g.Players = [2]Player{{X: 200, Y: 466.5, VY: -1, Face: 1, On: -1}, them}
		g.Pests = []Pest{
			{Kind: Crawler, X: them.X, Y: them.Y, Face: 1, On: them.On},
			{Kind: Crawler, X: them.X, Y: them.Y, Face: 1, On: them.On, Flip: 100},
		}
		g.Next = never
		g.Step([2]game.Input{{}, {Held: game.Right}})
		if got := g.Players[1]; got != them || g.Score[1] != 0 {
			t.Errorf("empty seat %s score %d, want %s untouched", show(got), g.Score[1], show(them))
		}
	})
}

func TestSoloEmptySeat(t *testing.T) {
	emptySeat(t, "over a bump", Player{X: 200, Y: 420, Face: -1, On: 1})
	emptySeat(t, "on the floor", Player{X: 700, Y: 540, Face: -1, On: Floor})
}

func TestUntimed(t *testing.T) {
	gametest.CheckUntimed(t, Info, 20, Limit)
}
