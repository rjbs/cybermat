// Command cybermat serves Cyber Laundromat, a collection of two-player
// minigames.
//
//	cybermat [-addr :8080] [-dev web]
//
// With -dev, static files are served from the named directory instead of
// the copies embedded in the binary, so client changes need only a reload.
package main

import (
	"flag"
	"io/fs"
	"log/slog"
	"net/http"
	"os"

	"cybermat/server"
	"cybermat/web"
)

func main() {
	addr := flag.String("addr", "localhost:8080", "address to listen on")
	dev := flag.String("dev", "", "serve static files from this directory")
	flag.Parse()

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))

	var static fs.FS = web.Files
	if *dev != "" {
		static = os.DirFS(*dev)
	}

	srv := &server.Server{Static: static, Log: log}
	log.Info("listening", "url", "http://"+*addr+"/")
	if err := http.ListenAndServe(*addr, srv.Handler()); err != nil {
		log.Error("server failed", "err", err)
		os.Exit(1)
	}
}
