// Package games lists every minigame a series can draw from.
package games

import (
	"fmt"
	"slices"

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
	"cybermat/games/lanes"
	"cybermat/games/memory"
	"cybermat/games/missile"
	"cybermat/games/net"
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
	net.Info,
	lanes.Info,
	missile.Info,
}

func ByKey(key string) (game.Info, bool) {
	for _, info := range All {
		if info.Key == key {
			return info, true
		}
	}
	return game.Info{}, false
}

// Without returns the games in list whose keys aren't among skip, in the
// same order.  It's an error to skip a key no game has, so that a typo
// doesn't quietly leave a game in.
func Without(list []game.Info, skip []string) ([]game.Info, error) {
	out := slices.Clone(list)
	for _, key := range skip {
		i := slices.IndexFunc(out, func(g game.Info) bool { return g.Key == key })
		if i < 0 {
			return nil, fmt.Errorf("no game %q to skip", key)
		}
		out = slices.Delete(out, i, i+1)
	}
	return out, nil
}
