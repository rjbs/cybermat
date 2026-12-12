# Circuit duel

A real-time circuit-board duel, after the transfer game in *Paradroid*.  Two
sides fire pulses down their own wiring to paint a center column of cells;
whoever holds more cells when time runs out wins.

The Go server runs the game; browsers send intents and draw what they're
sent.

    go run ./cmd/circuitduel            # then open http://localhost:8080/
    go run ./cmd/circuitduel -dev web   # serve web/ from disk while editing it
    go test ./...

To play someone else, click *Play a friend* and send them the link it shows.
The server listens only on localhost by default; for a friend on another
machine, run it with something like `-addr :8080` and open the page by an
address they can reach, since the link uses whatever address you opened.

## Layout

- `engine/` — the rules, wiring generation, and CPU player.  Deterministic
  from a seed plus the commands given each tick.
- `server/` — matches against the CPU or between two players paired by
  invite link, ticking at 30 Hz.
- `web/` — the browser client, embedded in the binary.  It predicts only its
  own cursor; everything else comes from the server.
