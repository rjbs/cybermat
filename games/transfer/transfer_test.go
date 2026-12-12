package transfer

import (
	"testing"

	"circuitduel/game"
	"circuitduel/game/gametest"
)

// Ties are common in Circuit Duel; see the thread on an odd cell count.
func TestCPURounds(t *testing.T) {
	gametest.CheckRounds(t, Info, 100, [2]int{game.Normal, game.Normal}, 0.5)
	gametest.CheckRounds(t, Info, 100, [2]int{game.Hard, game.Easy}, 0.5)
}
