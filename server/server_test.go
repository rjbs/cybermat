package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"circuitduel/game"
	"circuitduel/games"
)

type client struct {
	t    *testing.T
	ctx  context.Context
	conn *websocket.Conn
}

// testServer starts a server and returns a function that opens a client
// connection to its WebSocket endpoint with the given query string.
func testServer(t *testing.T) func(query string) *client {
	t.Helper()
	s := &Server{Static: fstest.MapFS{}, Log: slog.New(slog.DiscardHandler), Tick: 200 * time.Microsecond}
	hs := httptest.NewServer(s.Handler())
	t.Cleanup(hs.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)

	return func(query string) *client {
		t.Helper()
		url := "ws" + strings.TrimPrefix(hs.URL, "http") + "/ws" + query
		conn, _, err := websocket.Dial(ctx, url, nil)
		if err != nil {
			t.Fatalf("dial %s: %v", query, err)
		}
		t.Cleanup(func() { conn.CloseNow() })
		return &client{t, ctx, conn}
	}
}

func (c *client) send(msg clientMsg) {
	c.t.Helper()
	if err := wsjson.Write(c.ctx, c.conn, msg); err != nil {
		c.t.Fatalf("send: %v", err)
	}
}

// await reads messages until one of the given type satisfies ok (or any
// one, if ok is nil), and returns it decoded.
func await[T any](c *client, typ string, ok func(T) bool) T {
	c.t.Helper()
	for {
		var raw json.RawMessage
		if err := wsjson.Read(c.ctx, c.conn, &raw); err != nil {
			c.t.Fatalf("waiting for %s: %v", typ, err)
		}
		var head struct{ Type string }
		json.Unmarshal(raw, &head)
		if head.Type != typ {
			continue
		}
		var msg T
		if err := json.Unmarshal(raw, &msg); err != nil {
			c.t.Fatalf("decoding %s: %v", typ, err)
		}
		if ok == nil || ok(msg) {
			return msg
		}
	}
}

func TestCPUSeries(t *testing.T) {
	c := testServer(t)("")

	hello := await[helloMsg](c, "hello", nil)
	if hello.Player != 0 || hello.Opponent != "CPU" || len(hello.Games) == 0 {
		t.Fatalf("unexpected hello: %+v", hello)
	}

	c.send(clientMsg{Type: "start", Only: "pong"})
	st := await[stateMsg](c, "state", func(s stateMsg) bool { return s.Phase == Intro })
	if st.Game != "pong" || st.Round != 1 || st.View == nil {
		t.Fatalf("series opened with %+v", st)
	}
	await(c, "state", func(s stateMsg) bool { return s.Phase == Play })
	st = await(c, "state", func(s stateMsg) bool { return s.Phase == Over })
	if st.Winner < 0 || st.Wins[st.Winner] != winsNeeded {
		t.Errorf("series over with winner %d, wins %v", st.Winner, st.Wins)
	}

	c.send(clientMsg{Type: "start"})
	st = await(c, "state", func(s stateMsg) bool { return s.Phase == Intro })
	if st.Round != 1 || st.Wins != [2]int{} {
		t.Errorf("rematch opened with round %d, wins %v", st.Round, st.Wins)
	}
}

func TestFriendSeries(t *testing.T) {
	dial := testServer(t)
	host := dial("?host")
	code := await[noticeMsg](host, "room", nil).Code
	guest := dial("?room=" + code)

	for player, c := range []*client{host, guest} {
		h := await[helloMsg](c, "hello", nil)
		if h.Player != player || h.Opponent != "THEM" || h.Host != (player == 0) {
			t.Fatalf("player %d got hello %+v", player, h)
		}
	}

	if again := dial("?room=" + code); await[noticeMsg](again, "error", nil).Text == "" {
		t.Error("third player joining a full room got no error text")
	}

	guest.send(clientMsg{Type: "start"})
	await(host, "state", func(s stateMsg) bool { return s.Phase == Intro })

	host.conn.CloseNow()
	if left := await[noticeMsg](guest, "left", nil); left.Text == "" {
		t.Error("guest was told the host left, but with no text")
	}
}

func TestJoinUnknownRoom(t *testing.T) {
	c := testServer(t)("?room=nope")
	if msg := await[noticeMsg](c, "error", nil); msg.Text == "" {
		t.Error("error had no text")
	}
}

// afterStarts sends a match in the lobby a start from each of the given
// players in turn, each asking to play only `only`, and checks which game
// the series settled on and whether it's running.
func afterStarts(t *testing.T, name string, from []int, only string, wantOnly string, wantPhase Phase) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		m := (&Server{}).newMatch([2]*peer{})
		for _, p := range from {
			m.handle(p, clientMsg{Type: "start", Only: only})
		}
		if m.only != wantOnly || m.phase != wantPhase {
			t.Errorf("only %q, phase %s; want %q, %s", m.only, m.phase, wantOnly, wantPhase)
		}
	})
}

func TestStart(t *testing.T) {
	afterStarts(t, "host picks the game", []int{host}, "pong", "pong", Intro)
	afterStarts(t, "guest can start, but not pick", []int{1}, "pong", "", Intro)
	afterStarts(t, "unknown game means all", []int{host}, "nope", "", Intro)
	afterStarts(t, "a running series ignores starts", []int{host, host}, "pong", "pong", Intro)
}

// checkPressed sends button states in turn, with no tick between, and
// checks what the next tick will see as pressed.
func checkPressed(t *testing.T, name string, helds []game.Buttons, want game.Buttons) {
	t.Helper()
	m := (&Server{}).newMatch([2]*peer{})
	for _, h := range helds {
		m.handle(0, clientMsg{Type: "buttons", Held: h})
	}
	if m.pressed[0] != want {
		t.Errorf("%s: pressed %b, want %b", name, m.pressed[0], want)
	}
}

func TestPressed(t *testing.T) {
	checkPressed(t, "tap within a tick", []game.Buttons{game.A, 0}, game.A)
	checkPressed(t, "held from before", []game.Buttons{game.Up, game.Up}, game.Up)
	checkPressed(t, "second button", []game.Buttons{game.Up, game.Up | game.A}, game.Up|game.A)
	checkPressed(t, "release only", []game.Buttons{0}, 0)
}

// TestPick plays three cycles through the games and checks that each
// cycle has every game once and that no game ever follows itself.
func TestPick(t *testing.T) {
	m := (&Server{}).newMatch([2]*peer{})
	n := len(games.All)
	prev := ""
	for cycle := 0; cycle < 3; cycle++ {
		seen := map[string]bool{}
		for i := 0; i < n; i++ {
			info := m.pick()
			if info.Key == prev && n > 1 {
				t.Fatalf("cycle %d: %s followed itself", cycle, info.Key)
			}
			seen[info.Key] = true
			m.info, prev = &info, info.Key
		}
		if len(seen) != n {
			t.Errorf("cycle %d saw %d of %d games", cycle, len(seen), n)
		}
	}
}
