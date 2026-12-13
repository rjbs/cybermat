# Cyber Laundromat

Duels between two players (or one and the CPU) across minigames after arcade
and home-computer classics, played on a wall of nine washing machines.  Each
machine runs a game behind its glass; the loser of the last round picks the
next machine, and whoever wins its game claims it.  Three in a row takes the
wall, or the most machines if it fills.  The games keep their originals' mechanics but share
one look of their own.

The Go server runs every game; browsers send button states and draw what
they're sent.

    go run ./cmd/cybermat            # then open http://localhost:8080/
    go run ./cmd/cybermat -dev web   # serve web/ from disk while editing it
    go test ./...

It opens in attract mode: a demo of CPU against CPU, silent, until a key is
pressed (no coin needed).  That key goes to the menus, all on the board:
Classic fills the wall with every game, and you choose an opponent: the CPU
at one of three skills, or a friend.  The two cycles are played alone, with
games that have a solo round (`Info.Solo`) coming up one after another.  In
the Spin Cycle the clock runs and you have three machines of your own: each
game lost breaks one, and when none is left it's over.  The Delicate Cycle
has no clock and no machines, and goes on until you quit.  Custom chooses
Classic or a cycle, and which games are in it.  The Games is a gallery of
every machine, each with a page on how to play it, its keys, frames of a
round, and the game it's after; the arrows go from page to page as they'd
move about the gallery.  Enter pauses a cycle: the
game is hidden while it's paused, so a pause can't be used to study the
board, and the pause menu can quit.  The keys are an emulator's: the
arrows, Z and X for the A and B buttons, and Enter for Start.  In the menus, Z (or Enter) is OK and X is
back.  Left alone in the menus for a minute, or at the end of a series for
twenty seconds, it goes back to attract mode.

Games are named by their keys.  To list every game's key and name:

    go run ./cmd/cybermat -list

To keep games out of play, give their keys, comma-separated, to `-skip`.  A
skipped game isn't put on the wall, and isn't offered in Custom's game
select; the gallery still shows it, with an OUT OF ORDER sign hung on
it.  To keep games out of the attract-mode demos,
use `-skip-demo`.  The two are independent, so a game still in development
can stay out of play but turn up in demos to tease, or the other way round:

    go run ./cmd/cybermat -skip ziggurat                      # in demos, not in play
    go run ./cmd/cybermat -skip ziggurat -skip-demo ziggurat  # nowhere
    go run ./cmd/cybermat -skip-demo recall                   # in play, not in demos

An unknown key is an error, so a typo can't quietly leave a game in.

To play someone else, choose *Human* as your opponent and send them the link
it shows.  Opening the link goes straight to your game, skipping attract
mode and the menus.
The server listens only on localhost by default; for a friend on another
machine, run it with something like `-addr :8080` and open the page by an
address they can reach, since the link uses whatever address you opened.

## Layout

- `game/` — what a minigame is: a deterministic two-player simulation
  stepped at 60 Hz with each player's buttons, producing a view to draw and,
  within its time limit, a result.  It may also have a setup, what holds
  all round and is sent once a phase, and report events, one-off
  happenings that the client sounds and marks.  `game/gametest` has checks
  every minigame should pass.
- `games/` — the minigames, one package each, and the list a series draws
  from.  `games/volley` is the simplest, and the model for the others.
  `games/circuitduel` adapts Circuit Duel, whose rules live in its `engine/`.
- `games/circuitduel/engine/` — Circuit Duel's rules, wiring generation, and
  CPU player, after the transfer game in *Paradroid*.
- `server/` — series against the CPU or between two players paired by
  invite link.  `series.go` has the rules of a series, apart from any
  connection; `match.go` joins one to the players.
- `web/` — the browser client, embedded in the binary.  `style.js` holds
  the shared look; `games/` has one renderer per minigame.  `smoke.mjs`
  replays recorded rounds through the renderers, as part of `go test` when
  Node is installed.

## Adding a minigame

Write a package under `games/` exporting a `game.Info`, with a CPU player
and a test that calls `gametest.CheckRounds`.  Put what's fixed for the
round, and any size or limit the renderer needs, in its setup, and report
what happens as events; `games/volley` shows both.  Add a renderer in
`web/games/` named for its key, drawing with `style.js` from the view and
`frame.setup`, and add the game to `games.All`.

To put a game in the cycles, set `Info.Solo` and handle `Options.Solo`:
leave seat 1 out of play, and judge player 0 alone, `game.Win(0)` or
`game.Beaten`.  Handle `Options.Untimed` too, for the Delicate Cycle: never
end the round at its limit.  Test them with `gametest.CheckSolo` and
`gametest.CheckUntimed`.  If the play area is two halves, player 0's on the
left, set `Info.Halves` too, and the cycles show that half alone, centred.

## The website

`docs/` is the game's website, served by GitHub Pages from this branch.
Its screenshots and icons are drawn from real CPU rounds by the games' own
renderers.  To draw them again, after changing a game or its look:

    go run ./tools/shots/record /tmp/rounds
    (cd tools/shots && npm install)
    FONTS=/path/to/chakra-petch node tools/shots/shots.mjs /tmp/rounds docs/shots web/shots

`FONTS` is optional: a directory with the Chakra Petch TTFs, so the text
in the screenshots is set as it is in the browser.  `shots.mjs` says how to
choose a better moment of a round for a game's screenshot.

The third directory, `web/shots`, gets the previews that Custom's game
select shows, so they're drawn from the same moments, and in
`web/shots/gallery` the three frames of each game that its gallery page
shows, from early, middle and late in the round (`FRAMES` in `shots.mjs`
can move them).  Redraw them along with the site's, or the menus will show
a game as it used to look.
