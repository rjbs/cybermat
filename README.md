# Cyber Laundromat

Best-of-five duels between two players (or one and the CPU), each round a
different minigame after an arcade or home-computer classic: first to win
three takes the series.  The games keep their originals' mechanics but share
one look of their own.

The Go server runs every game; browsers send button states and draw what
they're sent.

    go run ./cmd/cybermat            # then open http://localhost:8080/
    go run ./cmd/cybermat -dev web   # serve web/ from disk while editing it
    go test ./...

To play someone else, click *Play a friend* and send them the link it shows.
The server listens only on localhost by default; for a friend on another
machine, run it with something like `-addr :8080` and open the page by an
address they can reach, since the link uses whatever address you opened.

## Layout

- `game/` — what a minigame is: a deterministic two-player simulation
  stepped at 60 Hz with each player's buttons, producing a view to draw and,
  within its time limit, a result.  `game/gametest` has checks every
  minigame should pass.
- `games/` — the minigames, one package each, and the list a series draws
  from.  `games/pong` is the simplest, and the model for the others.
  `games/transfer` adapts Circuit Duel, whose rules live in its `engine/`.
- `games/transfer/engine/` — Circuit Duel's rules, wiring generation, and
  CPU player, after the transfer game in *Paradroid*.
- `server/` — series against the CPU or between two players paired by
  invite link.
- `web/` — the browser client, embedded in the binary.  `style.js` holds
  the shared look; `games/` has one renderer per minigame.

## Adding a minigame

Write a package under `games/` exporting a `game.Info`, with a CPU player
and a test that calls `gametest.CheckRounds`; add a renderer in
`web/games/` named for its key, drawing with `style.js`; and add it to
`games.All`.
