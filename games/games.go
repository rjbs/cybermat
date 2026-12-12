// Package games lists every minigame a series can draw from.
package games

import (
	"circuitduel/game"
	"circuitduel/games/combat"
	"circuitduel/games/cycles"
	"circuitduel/games/frogger"
	"circuitduel/games/gorillas"
	"circuitduel/games/gunfight"
	"circuitduel/games/lander"
	"circuitduel/games/pong"
	"circuitduel/games/stack"
	"circuitduel/games/transfer"
)

var All = []game.Info{
	transfer.Info,
	pong.Info,
	cycles.Info,
	combat.Info,
	lander.Info,
	frogger.Info,
	stack.Info,
	gorillas.Info,
	gunfight.Info,
}

func ByKey(key string) (game.Info, bool) {
	for _, info := range All {
		if info.Key == key {
			return info, true
		}
	}
	return game.Info{}, false
}
