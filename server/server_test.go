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
)

type client struct {
	t    *testing.T
	ctx  context.Context
	conn *websocket.Conn
}

func dial(t *testing.T) *client {
	t.Helper()
	s := &Server{Static: fstest.MapFS{}, Log: slog.New(slog.DiscardHandler)}
	hs := httptest.NewServer(s.Handler())
	t.Cleanup(hs.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(hs.URL, "http")+"/ws", nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { conn.CloseNow() })
	return &client{t, ctx, conn}
}

func (c *client) send(msg clientMsg) {
	c.t.Helper()
	if err := wsjson.Write(c.ctx, c.conn, msg); err != nil {
		c.t.Fatalf("send: %v", err)
	}
}

// await reads messages until one of the given type satisfies ok, decoding
// it into into.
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

func TestMatchFlow(t *testing.T) {
	c := dial(t)

	hello := await[helloMsg](c, "hello", nil)
	if hello.Rules.Rows != 12 || hello.Player != 0 {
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
