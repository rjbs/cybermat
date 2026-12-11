// Package server runs circuit duel matches for browsers over WebSockets.
//
// The server is authoritative: clients send intents (move toward a row,
// fire at a row, pick a side) and receive the game's state every tick.
// For now each connection gets its own match against a CPU.
package server

import (
	"context"
	"io/fs"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"circuitduel/engine"
)

type Server struct {
	Static fs.FS
	Log    *slog.Logger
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

	s.Log.Info("match started", "remote", r.RemoteAddr)
	m := &match{
		in:  make(chan clientMsg, 32),
		out: make(chan any, 16),
	}
	m.run(r.Context(), conn)
	s.Log.Info("match ended", "remote", r.RemoteAddr)
}

// clientMsg is everything a client may send.  Fields not used by a given
// Type are ignored.
type clientMsg struct {
	Type   string `json:"type"` // newRound, side, start, move, fire
	Row    int    `json:"row"`
	Side   int    `json:"side"`
	Skill  string `json:"skill"`
	Shots  [2]int `json:"shots"`
	Wiring string `json:"wiring"`
}

type rules struct {
	Rows        int      `json:"rows"`
	Stages      int      `json:"stages"`
	TickHz      int      `json:"tickHz"`
	MoveTicks   int      `json:"moveTicks"`
	ChooseTicks int      `json:"chooseTicks"`
	RoundTicks  int      `json:"roundTicks"`
	Skills      []string `json:"skills"`
	Wirings     []string `json:"wirings"`
}

type helloMsg struct {
	Type     string `json:"type"`
	Player   int    `json:"player"`
	Opponent string `json:"opponent"`
	Rules    rules  `json:"rules"`
}

type roundMsg struct {
	Type    string           `json:"type"`
	Layouts [2]engine.Layout `json:"layouts"`
}

type sideView struct {
	Cursor int                                   `json:"cursor"`
	Shots  int                                   `json:"shots"`
	Power  [engine.Stages + 1][engine.Rows]uint8 `json:"power"`
}

type stateMsg struct {
	Type      string            `json:"type"`
	Tick      int               `json:"tick"`
	Phase     engine.Phase      `json:"phase"`
	Elapsed   int               `json:"elapsed"`
	Cells     [engine.Rows]int  `json:"cells"`
	Contested [engine.Rows]bool `json:"contested"`
	SideOf    [2]int            `json:"sideOf"`
	Shots     [2]int            `json:"shots"`
	Sides     [2]sideView       `json:"sides"`
	Result    *engine.Result    `json:"result"`
}

const (
	human        = 0
	cpuPlayer    = 1
	tieRestart   = engine.TickHz * 2
	writeTimeout = 2 * time.Second
)

type match struct {
	in  chan clientMsg
	out chan any

	game     *engine.Game
	cpu      *engine.CPU
	skill    string
	wiring   string
	shots    [2]int
	doneFor  int
	sentDone bool
}

func (m *match) run(ctx context.Context, conn *websocket.Conn) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	go func() {
		defer cancel()
		for {
			var msg clientMsg
			if err := wsjson.Read(ctx, conn, &msg); err != nil {
				return
			}
			select {
			case m.in <- msg:
			case <-ctx.Done():
				return
			}
		}
	}()

	go func() {
		defer cancel()
		for {
			select {
			case msg := <-m.out:
				wctx, wcancel := context.WithTimeout(ctx, writeTimeout)
				err := wsjson.Write(wctx, conn, msg)
				wcancel()
				if err != nil {
					return
				}
			case <-ctx.Done():
				return
			}
		}
	}()

	skills := make([]string, 0, len(engine.Skills))
	for _, k := range []string{"easy", "normal", "hard"} {
		if _, ok := engine.Skills[k]; ok {
			skills = append(skills, k)
		}
	}
	m.send(ctx, helloMsg{
		Type: "hello", Player: human, Opponent: "CPU",
		Rules: rules{
			Rows: engine.Rows, Stages: engine.Stages, TickHz: engine.TickHz,
			MoveTicks: engine.MoveTicks, ChooseTicks: engine.ChooseTicks,
			RoundTicks: engine.RoundTicks, Skills: skills,
			Wirings: []string{"simple", "normal", "busy"},
		},
	})

	ticker := time.NewTicker(time.Second / engine.TickHz)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-m.in:
			m.handle(ctx, msg)
		case <-ticker.C:
			m.tick(ctx)
		}
	}
}

// send queues a message that must arrive, such as a new round's layout.
func (m *match) send(ctx context.Context, msg any) {
	select {
	case m.out <- msg:
	case <-ctx.Done():
	}
}

// sendState queues a state update, dropping it if the client is behind:
// the next tick's state supersedes it anyway.
func (m *match) sendState() {
	select {
	case m.out <- m.state():
	default:
	}
}

func (m *match) handle(ctx context.Context, msg clientMsg) {
	g := m.game
	switch msg.Type {
	case "newRound":
		if g == nil || (g.Phase == engine.Done && g.Result.WinnerPlayer >= 0) {
			m.skill, m.shots = validSkill(msg.Skill), [2]int{validShots(msg.Shots[0]), validShots(msg.Shots[1])}
			m.wiring = validWiring(msg.Wiring)
			m.newRound(ctx)
		}
	case "side":
		if g != nil {
			g.ChooseSide(human, msg.Side)
		}
	case "start":
		if g != nil {
			g.Start(human)
		}
	case "move":
		if g != nil {
			g.MoveTo(human, msg.Row)
		}
	case "fire":
		if g != nil {
			g.Fire(human, msg.Row)
		}
	}
}

func validSkill(s string) string {
	if _, ok := engine.Skills[s]; ok {
		return s
	}
	return "normal"
}

func validWiring(w string) string {
	if _, ok := engine.Wirings[w]; ok {
		return w
	}
	return engine.DefaultWiring
}

func validShots(n int) int {
	if n < 1 || n > 9 {
		return 5
	}
	return n
}

func (m *match) newRound(ctx context.Context) {
	seed := rand.Uint64()
	m.game = engine.New(engine.Options{Seed: seed, Shots: m.shots, Wiring: m.wiring})
	m.cpu = engine.NewCPU(cpuPlayer, m.skill, seed^0x5851f42d4c957f2d)
	m.doneFor, m.sentDone = 0, false
	m.send(ctx, roundMsg{Type: "round", Layouts: m.game.Layouts})
	m.sendState()
}

func (m *match) tick(ctx context.Context) {
	g := m.game
	if g == nil {
		return
	}
	if g.Phase == engine.Done {
		if !m.sentDone {
			m.sentDone = true
			m.sendState()
		}
		if g.Result.WinnerPlayer < 0 {
			if m.doneFor++; m.doneFor >= tieRestart {
				m.newRound(ctx)
			}
		}
		return
	}
	m.cpu.Act(g)
	g.Step()
	m.sendState()
}

func (m *match) state() stateMsg {
	g := m.game
	st := stateMsg{
		Type: "state", Tick: g.Tick, Phase: g.Phase, Elapsed: g.Elapsed(),
		Cells: g.Cells, Contested: g.Contested, SideOf: g.SideOf, Shots: g.Shots,
		Result: g.Result,
	}
	for s, side := range g.Sides {
		st.Sides[s] = sideView{Cursor: side.Cursor, Shots: side.Shots, Power: side.Power}
	}
	return st
}
