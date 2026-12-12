package server

import "math/rand/v2"

// cpuNames are what the CPU goes by: the staff of a laundromat of the
// future, as imagined in 1982.
var cpuNames = []string{
	"SPIN-9", "SUDZ-80", "RINSE-1", "LINT-X", "TUMBLR", "AGITRON",
	"BLEACH7", "STARCH", "PRESS-3", "FOLDO", "DRYKA", "WRING-2",
	"SOAPTRN", "DRUM-64", "FLUFF", "STEAM-5", "MANGL-R", "CYCLO",
}

// pickNames chooses n different names for CPU players.
func pickNames(rng *rand.Rand, n int) []string {
	perm := rng.Perm(len(cpuNames))
	out := make([]string, n)
	for i := range out {
		out[i] = cpuNames[perm[i]]
	}
	return out
}
