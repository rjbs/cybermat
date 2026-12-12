// Package games lists every minigame a series can draw from.
package games

import (
	"cybermat/game"
	"cybermat/games/combat"
	"cybermat/games/cubes"
	"cybermat/games/cycles"
	"cybermat/games/frogger"
	"cybermat/games/gorillas"
	"cybermat/games/gunfight"
	"cybermat/games/inertia"
	"cybermat/games/jezz"
	"cybermat/games/joust"
	"cybermat/games/lander"
	"cybermat/games/memory"
	"cybermat/games/pests"
	"cybermat/games/pipes"
	"cybermat/games/pong"
	"cybermat/games/simon"
	"cybermat/games/spacewar"
	"cybermat/games/stack"
	"cybermat/games/transfer"
	"cybermat/games/virus"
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
	joust.Info,
	spacewar.Info,
	pipes.Info,
	jezz.Info,
	inertia.Info,
	memory.Info,
	simon.Info,
	virus.Info,
	pests.Info,
	cubes.Info,
}

func ByKey(key string) (game.Info, bool) {
	for _, info := range All {
		if info.Key == key {
			return info, true
		}
	}
	return game.Info{}, false
}
