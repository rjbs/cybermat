package volley

import (
	"fmt"
	"slices"
	"testing"

	"cybermat/game"
	"cybermat/game/gametest"
)

// afterServe serves the ball from center at velocity (vx, vy), parks the
// paddles at pads, and runs until a point is scored or ticks pass.  The
// score should then be want.
func afterServe(t *testing.T, name string, vx, vy float64, pads [2]float64, ticks int, want [2]int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		g.Serve = 0
		g.Ball = Ball{X: W / 2, Y: H / 2, VX: vx, VY: vy}
		g.Pads = pads
		for i := 0; i < ticks && g.Score == [2]int{}; i++ {
			g.Step([2]game.Input{})
		}
		if g.Score != want {
			t.Errorf("score %v, want %v", g.Score, want)
		}
	})
}

func TestPoints(t *testing.T) {
	mid := [2]float64{H / 2, H / 2}
	away := [2]float64{PaddleH / 2, PaddleH / 2}
	afterServe(t, "left misses", -8, 0, away, 200, [2]int{0, 1})
	afterServe(t, "right misses", 8, 0, away, 200, [2]int{1, 0})
	afterServe(t, "both return, no point", 8, 0, mid, 400, [2]int{0, 0})
	afterServe(t, "bounces off the wall, then missed", -8, 6, mid, 400, [2]int{0, 1})
}

// eventsAfterServe serves as afterServe does and runs until a point is
// scored, and checks the events reported along the way, each written as
// kind:player.
func eventsAfterServe(t *testing.T, name string, vx, vy float64, pads [2]float64, want []string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		g := New(1)
		g.Serve = 0
		g.Ball = Ball{X: W / 2, Y: H / 2, VX: vx, VY: vy}
		g.Pads = pads
		var got []string
		for i := 0; i < 1000 && g.Score == [2]int{}; i++ {
			g.Step([2]game.Input{})
			for _, ev := range g.Events() {
				got = append(got, fmt.Sprintf("%s:%d", ev.Kind, ev.Player))
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("events %v, want %v", got, want)
		}
	})
}

func TestEvents(t *testing.T) {
	away := [2]float64{PaddleH / 2, PaddleH / 2}
	high := [2]float64{H / 2, PaddleH / 2}
	eventsAfterServe(t, "straight miss", -8, 0, away, []string{"score:1"})
	eventsAfterServe(t, "returned, then missed", -8, 0, high, []string{"bounce:0", "score:0"})
	eventsAfterServe(t, "off the wall, then missed", -6, 8, away, []string{"bounce:-1", "score:1"})
}

// checkArrival says where arrival predicts a ball reaches x.
func checkArrival(t *testing.T, name string, b Ball, x, want float64) {
	t.Helper()
	if got := arrival(b, x); got < want-0.5 || got > want+0.5 {
		t.Errorf("%s: arrival %.1f, want %.1f", name, got, want)
	}
}

func TestArrival(t *testing.T) {
	checkArrival(t, "straight", Ball{X: 480, Y: 100, VX: -5}, 48, 100)
	checkArrival(t, "diagonal", Ball{X: 480, Y: 100, VX: -5, VY: -1}, 280, 60)
	checkArrival(t, "one bounce", Ball{X: 480, Y: 100, VX: -5, VY: -5}, 280, 112)
}

func TestCPURounds(t *testing.T) {
	gametest.CheckRounds(t, Info, 100, [2]int{game.Normal, game.Normal}, 0.25)
	gametest.CheckRounds(t, Info, 100, [2]int{game.Hard, game.Easy}, 0.25)
}
