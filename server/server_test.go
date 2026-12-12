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

	"circuitduel/engine"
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
	s := &Server{Static: fstest.MapFS{}, Log: slog.New(slog.DiscardHandler)}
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

func TestCPUMatch(t *testing.T) {
	c := testServer(t)("")

	hello := await[helloMsg](c, "hello", nil)
	if hello.Rules.Rows != engine.Rows || hello.Player != 0 || hello.Opponent != "CPU" {
		t.Fatalf("unexpected hello: %+v", hello)
	}

	c.send(clientMsg{Type: "newRound", Skill: "bogus", Wiring: "bogus", Shots: [2]int{99, 3}})
	round := await[roundMsg](c, "round", nil)
	if len(round.Layouts[0].Stages) == 0 {
		t.Fatal("round arrived without layouts")
	}
	st := await[stateMsg](c, "state", nil)
	if st.Phase != "choose" || st.Shots != [2]int{5, 3} {
		t.Fatalf("after newRound: phase %s, shots %v (want choose, [5 3])", st.Phase, st.Shots)
	}

	c.send(clientMsg{Type: "side", Side: 1})
	await(c, "state", func(s stateMsg) bool { return s.SideOf == [2]int{1, 0} })

	c.send(clientMsg{Type: "start"})
	await(c, "state", func(s stateMsg) bool { return s.Phase == "play" })

	c.send(clientMsg{Type: "fire", Row: 2})
	st = await(c, "state", func(s stateMsg) bool { return s.Sides[1].Shots == 4 })
	if st.Sides[1].Cursor != 2 {
		t.Errorf("shot fired with cursor at %d, want 2", st.Sides[1].Cursor)
	}

	c.send(clientMsg{Type: "newRound"})
	await(c, "state", func(s stateMsg) bool { return s.Elapsed > 10 && s.Phase == "play" })
}

func TestFriendMatch(t *testing.T) {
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

	guest.send(clientMsg{Type: "newRound", Wiring: "busy", Shots: [2]int{9, 1}})
	st := await(host, "state", func(s stateMsg) bool { return s.Phase == "choose" })
	if st.Shots != [2]int{5, 5} || st.Chooser != 0 {
		t.Fatalf("guest-started round: shots %v chooser %d (want host's defaults, host chooses)", st.Shots, st.Chooser)
	}

	guest.send(clientMsg{Type: "side", Side: 0})
	host.send(clientMsg{Type: "side", Side: 1})
	await(guest, "state", func(s stateMsg) bool { return s.SideOf == [2]int{1, 0} })

	guest.send(clientMsg{Type: "start"})
	host.send(clientMsg{Type: "start"})
	await(guest, "state", func(s stateMsg) bool { return s.Phase == "play" })

	guest.send(clientMsg{Type: "fire", Row: 2})
	await(host, "state", func(s stateMsg) bool { return s.Sides[0].Shots == 4 && s.Sides[0].Cursor == 2 })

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

const (
	noRound = -99 // as prevWinner: there was no previous round
	tie     = -1
)

func checkChooser(t *testing.T, name string, prevChooser, prevWinner int, vsCPU bool, want int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		var prev *engine.Game
		if prevWinner != noRound {
			prev = &engine.Game{Chooser: prevChooser, Result: &engine.Result{WinnerPlayer: prevWinner}}
		}
		if got := nextChooser(prev, vsCPU); got != want {
			t.Errorf("got %d, want %d", got, want)
		}
	})
}

func TestNextChooser(t *testing.T) {
	checkChooser(t, "first round, friends", 0, noRound, false, 0)
	checkChooser(t, "host lost", 0, 1, false, 0)
	checkChooser(t, "guest lost", 0, 0, false, 1)
	checkChooser(t, "tie keeps chooser", 1, tie, false, 1)
	checkChooser(t, "vs CPU, human lost", 0, 1, true, 0)
	checkChooser(t, "vs CPU, human won", 0, 0, true, 0)
}
