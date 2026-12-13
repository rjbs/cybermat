package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"cybermat/game"
	"cybermat/games"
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
	return dialServer(t, &Server{Static: fstest.MapFS{}, Log: slog.New(slog.DiscardHandler), Tick: 200 * time.Microsecond})
}

// dialServer starts the given server and returns a function that opens a
// client connection to its WebSocket endpoint with the given query string.
func dialServer(t *testing.T, s *Server) func(query string) *client {
	t.Helper()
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
	if hello.Player != 0 || !hello.VsCPU || !slices.Contains(cpuNames, hello.Opponent) || len(hello.Games) == 0 {
		t.Fatalf("unexpected hello: %+v", hello)
	}

	c.send(clientMsg{Type: "start", Games: []string{"volley"}})
	st := await[stateMsg](c, "state", func(s stateMsg) bool { return s.Phase == Pick })
	if len(st.Wall) != machines || st.Wall[0].Key != "volley" || st.Chosen != -1 {
		t.Fatalf("series opened with %+v", st)
	}
	st = await(c, "state", func(s stateMsg) bool { return s.Phase == Intro })
	if st.Game != "volley" || st.Round != 1 || st.View == nil || st.Chosen < 0 {
		t.Fatalf("first round opened with %+v", st)
	}
	await(c, "state", func(s stateMsg) bool { return s.Phase == Play })
	st = await(c, "state", func(s stateMsg) bool { return s.Phase == Over })
	if st.Winner < 0 || (st.Line == nil && st.Wins[0]+st.Wins[1] != machines) {
		t.Errorf("series over with winner %d, wins %v, line %v", st.Winner, st.Wins, st.Line)
	}

	c.send(clientMsg{Type: "start"})
	st = await(c, "state", func(s stateMsg) bool { return s.Phase == Pick })
	if st.Round != 0 || st.Wins != [2]int{} || st.Line != nil {
		t.Errorf("rematch opened with round %d, wins %v, line %v", st.Round, st.Wins, st.Line)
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

// TestAttract asks a connection against the CPU for a demo, watches it
// play a round through to the next, and sends it back to the lobby.
func TestAttract(t *testing.T) {
	c := testServer(t)("")
	await[helloMsg](c, "hello", nil)

	c.send(clientMsg{Type: "attract"})
	st := await(c, "state", func(s stateMsg) bool { return s.Demo && s.Phase == Intro })
	if st.Round != 1 || st.Limit > demoTicks {
		t.Fatalf("demo opened with round %d, limit %d", st.Round, st.Limit)
	}
	st = await(c, "state", func(s stateMsg) bool { return s.Demo && s.Round == 2 })
	if st.Wins != [2]int{} {
		t.Errorf("demo scored %v", st.Wins)
	}

	c.send(clientMsg{Type: "lobby"})
	await(c, "state", func(s stateMsg) bool { return s.Phase == Lobby && !s.Demo })
}

// TestShown checks that the hello tells the client of every game there
// is, for its gallery, whether it's kept out of play, out of demos, or
// both, while only those in play are playable.
func TestShown(t *testing.T) {
	s := &Server{Static: fstest.MapFS{}, Log: slog.New(slog.DiscardHandler), Tick: 200 * time.Microsecond}
	s.Games = games.All[:2]
	s.Demos = games.All[1:3]
	c := dialServer(t, s)("")
	h := await[helloMsg](c, "hello", nil)
	if got, want := keys(h.Games), keys(games.All); !slices.Equal(got, want) {
		t.Errorf("hello showed %v; want every game, %v", got, want)
	}
	if got, want := h.Playable, keys(games.All[:2]); !slices.Equal(got, want) {
		t.Errorf("hello made %v playable; want %v", got, want)
	}
}

// TestPing checks that a ping is answered with the time it was sent, and
// that the states of a round in play are numbered one after another.
func TestPing(t *testing.T) {
	c := testServer(t)("")
	await[helloMsg](c, "hello", nil)

	c.send(clientMsg{Type: "ping", T: 1234.5})
	if p := await[pongMsg](c, "pong", nil); p.T != 1234.5 {
		t.Errorf("pong carried %v, want 1234.5", p.T)
	}

	c.send(clientMsg{Type: "start", Games: []string{"volley"}})
	a := await(c, "state", func(s stateMsg) bool { return s.Phase == Play })
	b := await[stateMsg](c, "state", nil)
	if a.Seq < 1 || b.Seq <= a.Seq {
		t.Errorf("states numbered %d then %d", a.Seq, b.Seq)
	}
}

// TestSpinCycle plays a spin cycle over the WebSocket, with no one at
// the controls, so that every game is lost: it should be over after three
// rounds, of solo games only, with no machines left and nothing cleared.
func TestSpinCycle(t *testing.T) {
	c := testServer(t)("")
	await[helloMsg](c, "hello", nil)
	c.send(clientMsg{Type: "start", Mode: spin})
	seen := map[int]string{}
	st := await(c, "state", func(s stateMsg) bool {
		if s.Cycle != nil && s.Game != "" {
			seen[s.Round] = s.Game
		}
		return s.Phase == Over
	})
	if st.Cycle == nil || st.Cycle.Lives != 0 || st.Cycle.Cleared != 0 || len(seen) != lives || st.Wall != nil {
		t.Fatalf("run over with %+v, rounds %v", st.Cycle, seen)
	}
	for _, key := range seen {
		if i := slices.IndexFunc(games.All, func(g game.Info) bool { return g.Key == key }); i < 0 || !games.All[i].Solo {
			t.Errorf("the cycle played %s, which has no solo round", key)
		}
	}
}

// TestPauseInIntro pauses a spin cycle while its round's title card is
// up, where states go out only now and then, and checks that the pause
// is heard at once, and the resume after it.
func TestPauseInIntro(t *testing.T) {
	s := &Server{Static: fstest.MapFS{}, Log: slog.New(slog.DiscardHandler), Tick: 5 * time.Millisecond}
	c := dialServer(t, s)("")
	await[helloMsg](c, "hello", nil)
	c.send(clientMsg{Type: "start", Mode: spin})
	await(c, "state", func(s stateMsg) bool { return s.Phase == Intro && s.Tick > 0 && s.Tick%10 == 0 })
	time.Sleep(12 * time.Millisecond)
	c.send(clientMsg{Type: "pause"})
	st := await(c, "state", func(s stateMsg) bool { return s.Cycle != nil && s.Cycle.Paused })
	if st.Phase != Intro || st.View != nil {
		t.Fatalf("paused in phase %s, view %v", st.Phase, st.View != nil)
	}
	c.send(clientMsg{Type: "resume"})
	await(c, "state", func(s stateMsg) bool { return s.Cycle != nil && !s.Cycle.Paused })
	await(c, "state", func(s stateMsg) bool { return s.Phase == Play })
}
