# Circuit duel

A real-time circuit-board duel, after the transfer game in *Paradroid*.  Two
sides fire pulses down their own wiring to paint a center column of cells;
whoever holds more cells when time runs out wins.

The Go server runs the game; browsers send intents and draw what they're
sent.

    go run ./cmd/circuitduel            # then open http://localhost:8080/
    go run ./cmd/circuitduel -dev web   # serve web/ from disk while editing it
    go test ./...

## Layout

- `engine/` — the rules, wiring generation, and CPU player.  Deterministic
  from a seed plus the commands given each tick.
- `server/` — one match per WebSocket connection, ticking at 30 Hz.
- `web/` — the browser client, embedded in the binary.  It predicts only its
  own cursor; everything else comes from the server.
