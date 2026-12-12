package server

import (
	"math/rand/v2"
	"time"

	"circuitduel/engine"
)

// clientMsg is everything a client may send.  Fields not used by a given
// Type are ignored.
type clientMsg struct {
	Type   string `json:"type"` // newRound, side, start, move, fire
	Row    int    `json:"row"`
	Side   int    `json:"side"`
	Skill  string `json:"skill"`
	Shots  [2]int `json:"shots"` // [sender's, opponent's]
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
	Host     bool   `json:"host"` // whether this player's settings are used
	Rules    rules  `json:"rules"`
}

type roundMsg struct {
	Type    string           `json:"type"`
	Layouts [2]engine.Layout `json:"layouts"`
}

type noticeMsg struct {
	Type string `json:"type"` // room, left, error
	Code string `json:"code,omitempty"`
	Text string `json:"text,omitempty"`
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
	Chooser   int               `json:"chooser"`
	Cells     [engine.Rows]int  `json:"cells"`
	Contested [engine.Rows]bool `json:"contested"`
	SideOf    [2]int            `json:"sideOf"`
	Shots     [2]int            `json:"shots"`
	Sides     [2]sideView       `json:"sides"`
	Result    *engine.Result    `json:"result"`
}

const (
	host       = 0 // the player whose settings are used
	tieRestart = engine.TickHz * 2
)

// match runs games between two seats until a human in one of them leaves.
// A nil peer is a seat played by the CPU.
type match struct {
	peers [2]*peer

	game    *engine.Game
	cpu     *engine.CPU
	skill   string
	wiring  string
	shots   [2]int
	doneFor int
	sentEnd bool
}

func newMatch(peers [2]*peer) *match {
	return &match{
		peers:  peers,
		skill:  "normal",
		wiring: engine.DefaultWiring,
		shots:  [2]int{5, 5},
	}
}

func (m *match) vsCPU() bool { return m.peers[1] == nil }

// The channels for a seat; nil for the CPU's, so that selecting on them
// simply never fires.
func (m *match) inbox(player int) chan clientMsg {
	if p := m.peers[player]; p != nil {
		return p.in
	}
	return nil
}

func (m *match) gone(player int) <-chan struct{} {
	if p := m.peers[player]; p != nil {
		return p.done()
	}
	return nil
}

func (m *match) run() {
	for player, p := range m.peers {
		if p == nil {
			continue
		}
		opponent := "THEM"
		if m.vsCPU() {
			opponent = "CPU"
		}
		p.send(helloMsg{
			Type: "hello", Player: player, Opponent: opponent, Host: player == host,
			Rules: rules{
				Rows: engine.Rows, Stages: engine.Stages, TickHz: engine.TickHz,
				MoveTicks: engine.MoveTicks, ChooseTicks: engine.ChooseTicks,
				RoundTicks: engine.RoundTicks,
				Skills:     []string{"easy", "normal", "hard"},
				Wirings:    []string{"simple", "normal", "busy"},
			},
		})
	}

	ticker := time.NewTicker(time.Second / engine.TickHz)
	defer ticker.Stop()
	for {
		select {
		case <-m.gone(0):
			m.abandon(1)
			return
		case <-m.gone(1):
			m.abandon(0)
			return
		case msg := <-m.inbox(0):
			m.handle(0, msg)
		case msg := <-m.inbox(1):
			m.handle(1, msg)
		case <-ticker.C:
			m.tick()
		}
	}
}

func (m *match) abandon(survivor int) {
	if p := m.peers[survivor]; p != nil {
		p.farewell(noticeMsg{Type: "left", Text: "Your opponent left."})
	}
}

func (m *match) broadcast(msg any) {
	for _, p := range m.peers {
		if p != nil {
			p.send(msg)
		}
	}
}

func (m *match) broadcastState() {
	st := m.state()
	for _, p := range m.peers {
		if p != nil {
			p.offer(st)
		}
	}
}

func (m *match) handle(player int, msg clientMsg) {
	g := m.game
	if msg.Type == "newRound" {
		if g == nil || (g.Phase == engine.Done && g.Result.WinnerPlayer >= 0) {
			if player == host {
				m.skill = validSkill(msg.Skill)
				m.wiring = validWiring(msg.Wiring)
				m.shots = [2]int{validShots(msg.Shots[0]), validShots(msg.Shots[1])}
			}
			m.newRound()
		}
		return
	}
	if g == nil {
		return
	}
	switch msg.Type {
	case "side":
		g.ChooseSide(player, msg.Side)
	case "start":
		g.Start(player)
	case "move":
		g.MoveTo(player, msg.Row)
	case "fire":
		g.Fire(player, msg.Row)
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

// nextChooser says who picks a side in the next round.  Against the CPU,
// the human always does.  Between humans, the last round's loser does; the
// host picks first, and after a tie the same player picks again.
func nextChooser(prev *engine.Game, vsCPU bool) int {
	switch {
	case vsCPU || prev == nil || prev.Result == nil:
		return host
	case prev.Result.WinnerPlayer < 0:
		return prev.Chooser
	}
	return 1 - prev.Result.WinnerPlayer
}

func (m *match) newRound() {
	seed := rand.Uint64()
	chooser := nextChooser(m.game, m.vsCPU())
	m.game = engine.New(engine.Options{
		Seed: seed, Shots: m.shots, Wiring: m.wiring, Chooser: chooser,
	})
	m.cpu = nil
	if m.vsCPU() {
		m.cpu = engine.NewCPU(1, m.skill, seed^0x5851f42d4c957f2d)
	}
	m.doneFor, m.sentEnd = 0, false
	m.broadcast(roundMsg{Type: "round", Layouts: m.game.Layouts})
	m.broadcastState()
}

func (m *match) tick() {
	g := m.game
	if g == nil {
		return
	}
	if g.Phase == engine.Done {
		if !m.sentEnd {
			m.sentEnd = true
			m.broadcastState()
		}
		if g.Result.WinnerPlayer < 0 {
			if m.doneFor++; m.doneFor >= tieRestart {
				m.newRound()
			}
		}
		return
	}
	if m.cpu != nil {
		m.cpu.Act(g)
	}
	g.Step()
	m.broadcastState()
}

func (m *match) state() stateMsg {
	g := m.game
	st := stateMsg{
		Type: "state", Tick: g.Tick, Phase: g.Phase, Elapsed: g.Elapsed(),
		Chooser: g.Chooser, Cells: g.Cells, Contested: g.Contested,
		SideOf: g.SideOf, Shots: g.Shots, Result: g.Result,
	}
	for s, side := range g.Sides {
		st.Sides[s] = sideView{Cursor: side.Cursor, Shots: side.Shots, Power: side.Power}
	}
	return st
}
