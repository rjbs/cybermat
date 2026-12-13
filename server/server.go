// Package server runs series of minigames for browsers over WebSockets.
//
// The server is authoritative: clients send their button states and
// receive the series' state, including the current game's view, every
// tick.
//
// A connection to /ws plays the CPU.  One to /ws?host opens a room and is
// told its code; one to /ws?room=CODE joins that room, and the two play.
package server

import (
	"context"
	"io/fs"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"cybermat/game"
)

type Server struct {
	Static fs.FS
	Log    *slog.Logger
	// Tick is how long a game tick lasts; zero means the real rate.  Tests
	// shorten it.
	Tick time.Duration
	// Games are what series draw rounds from, and Demos what attract-mode
	// demos do; nil means every game.
	Games, Demos []game.Info
	// All is every game there is, playable or not, for the client's
	// gallery to list; nil means games.All.
	All []game.Info

	mu    sync.Mutex
	rooms map[string]*room
}

// room is a friend game waiting for its second player.
type room struct {
	guest chan *peer
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(s.Static))
	mux.HandleFunc("GET /ws", s.serveWS)
	return mux
}

func (s *Server) serveWS(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		s.Log.Warn("websocket accept failed", "err", err)
		return
	}
	defer conn.CloseNow()

	ctx, q := r.Context(), r.URL.Query()
	switch {
	case q.Get("room") != "":
		s.join(ctx, conn, q.Get("room"))
	case q.Has("host"):
		s.host(ctx, conn)
	default:
		s.Log.Info("cpu match started", "remote", r.RemoteAddr)
		s.newMatch([2]*peer{startPeer(ctx, conn), nil}).run()
		s.Log.Info("cpu match ended", "remote", r.RemoteAddr)
	}
}

const codeLetters = "abcdefghjkmnpqrstuvwxyz"

func (s *Server) openRoom() (string, *room) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rooms == nil {
		s.rooms = map[string]*room{}
	}
	for {
		b := make([]byte, 5)
		for i := range b {
			b[i] = codeLetters[rand.IntN(len(codeLetters))]
		}
		code := string(b)
		if _, taken := s.rooms[code]; !taken {
			rm := &room{guest: make(chan *peer, 1)}
			s.rooms[code] = rm
			return code, rm
		}
	}
}

// takeRoom removes a waiting room so no one else can join it.
func (s *Server) takeRoom(code string) *room {
	s.mu.Lock()
	defer s.mu.Unlock()
	rm := s.rooms[code]
	delete(s.rooms, code)
	return rm
}

func (s *Server) host(ctx context.Context, conn *websocket.Conn) {
	p := startPeer(ctx, conn)
	code, rm := s.openRoom()
	defer s.takeRoom(code)

	s.Log.Info("room opened", "code", code)
	p.send(noticeMsg{Type: "room", Code: code})

	select {
	case g := <-rm.guest:
		s.Log.Info("friend match started", "code", code)
		s.newMatch([2]*peer{p, g}).run()
		s.Log.Info("friend match ended", "code", code)
	case <-p.done():
		s.takeRoom(code)
		// A guest may have taken the room just as the host left.
		select {
		case g := <-rm.guest:
			g.farewell(noticeMsg{Type: "left", Text: "Your opponent left."})
		default:
		}
	}
}

func (s *Server) join(ctx context.Context, conn *websocket.Conn, code string) {
	rm := s.takeRoom(code)
	if rm == nil {
		wsjson.Write(ctx, conn, noticeMsg{
			Type: "error", Text: "That game link has expired or is already in use.",
		})
		conn.Close(websocket.StatusNormalClosure, "")
		return
	}
	g := startPeer(ctx, conn)
	rm.guest <- g
	<-g.done()
}
