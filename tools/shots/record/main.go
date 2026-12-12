// Command record plays one round of each game, CPU against CPU, and
// writes every view of it to DIR/KEY.json, as a gametest.Round, for
// tools/shots/shots.mjs to draw screenshots from.  DIR/games.json lists the games.
//
//	go run ./tools/shots/record [-seed 7] DIR
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"cybermat/game/gametest"
	"cybermat/games"
)

func main() {
	seed := flag.Uint64("seed", 7, "seed for every game's round")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: record [-seed N] DIR")
		os.Exit(2)
	}
	dir := flag.Arg(0)
	if err := writeJSON(filepath.Join(dir, "games.json"), games.All); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, info := range games.All {
		if err := writeJSON(filepath.Join(dir, info.Key+".json"), gametest.Sample(info, *seed, 1)); err != nil {
			fmt.Fprintln(os.Stderr, info.Key, err)
			os.Exit(1)
		}
	}
}

func writeJSON(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}
