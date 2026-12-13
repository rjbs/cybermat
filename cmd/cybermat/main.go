// Command cybermat serves Cyber Laundromat, a collection of two-player
// minigames.
//
//	cybermat [-addr :8080] [-dev web] [-skip key,...] [-skip-demo key,...]
//	cybermat -list
//
// With -dev, static files are served from the named directory instead of
// the copies embedded in the binary, so client changes need only a reload.
//
// -skip keeps the named games out of play: no series draws them, and
// they aren't offered, though the gallery still lists them, as out of
// order.  -skip-demo keeps them out of
// attract-mode demos.  The two are independent, so a game can be kept out
// of play but still shown in demos, or the other way around.  Keys are
// those of the games' renderers, as in web/games; -list prints every
// game's key and name, and exits.
package main

import (
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"strings"

	"cybermat/game"
	"cybermat/games"
	"cybermat/server"
	"cybermat/web"
)

func main() {
	addr := flag.String("addr", "localhost:8080", "address to listen on")
	dev := flag.String("dev", "", "serve static files from this directory")
	skip := flag.String("skip", "", "comma-separated keys of games to keep out of play")
	skipDemo := flag.String("skip-demo", "", "comma-separated keys of games to keep out of attract-mode demos")
	list := flag.Bool("list", false, "list every game's key and name, and exit")
	flag.Parse()
	if flag.NArg() > 0 {
		// Flags stop at the first argument that isn't one, so anything left
		// over means some flags may have gone unread.
		fmt.Fprintf(os.Stderr, "cybermat: unexpected argument %q; it takes only flags\n", flag.Arg(0))
		flag.Usage()
		os.Exit(2)
	}

	if *list {
		width := 0
		for _, g := range games.All {
			width = max(width, len(g.Key))
		}
		for _, g := range games.All {
			fmt.Printf("%-*s  %s\n", width, g.Key, g.Name)
		}
		return
	}

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))

	play, err := without(*skip)
	if err == nil && len(play) == 0 {
		err = fmt.Errorf("every game skipped; nothing left to play")
	}
	if err != nil {
		log.Error("bad -skip", "err", err)
		os.Exit(2)
	}
	demos, err := without(*skipDemo)
	if err != nil {
		log.Error("bad -skip-demo", "err", err)
		os.Exit(2)
	}

	var static fs.FS = web.Files
	if *dev != "" {
		static = os.DirFS(*dev)
	}

	srv := &server.Server{Static: static, Log: log, Games: play, Demos: demos}
	log.Info("listening", "url", "http://"+*addr+"/", "games", len(play), "demos", len(demos))
	if err := http.ListenAndServe(*addr, srv.Handler()); err != nil {
		log.Error("server failed", "err", err)
		os.Exit(1)
	}
}

// without is every game but those whose keys are listed, comma-separated,
// in keys.
func without(keys string) ([]game.Info, error) {
	var skip []string
	for k := range strings.SplitSeq(keys, ",") {
		if k = strings.TrimSpace(k); k != "" {
			skip = append(skip, k)
		}
	}
	return games.Without(games.All, skip)
}
