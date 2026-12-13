// Package games lists every minigame a series can draw from.
package games

import (
	"fmt"
	"slices"

	"cybermat/game"
	"cybermat/games/antivirus"
	"cybermat/games/bastion"
	"cybermat/games/circuitduel"
	"cybermat/games/coolant"
	"cybermat/games/crossing"
	"cybermat/games/echo"
	"cybermat/games/gravitywell"
	"cybermat/games/gridlock"
	"cybermat/games/lather"
	"cybermat/games/lightline"
	"cybermat/games/momentum"
	"cybermat/games/partition"
	"cybermat/games/patchbay"
	"cybermat/games/pestcontrol"
	"cybermat/games/recall"
	"cybermat/games/ricochet"
	"cybermat/games/showdown"
	"cybermat/games/skyline"
	"cybermat/games/stackdown"
	"cybermat/games/tankduel"
	"cybermat/games/touchdown"
	"cybermat/games/updraft"
	"cybermat/games/volley"
	"cybermat/games/ziggurat"
)

var All = []game.Info{
	circuitduel.Info,
	volley.Info,
	lightline.Info,
	tankduel.Info,
	touchdown.Info,
	crossing.Info,
	stackdown.Info,
	skyline.Info,
	showdown.Info,
	updraft.Info,
	gravitywell.Info,
	coolant.Info,
	partition.Info,
	momentum.Info,
	recall.Info,
	echo.Info,
	antivirus.Info,
	pestcontrol.Info,
	ziggurat.Info,
	patchbay.Info,
	gridlock.Info,
	bastion.Info,
	ricochet.Info,
	lather.Info,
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
