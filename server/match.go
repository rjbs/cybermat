package server

import (
	"math/rand/v2"
	"slices"
	"time"

	"cybermat/game"
	"cybermat/games"
)

// clientMsg is everything a client may send.  Fields not used by a given
// Type are ignored.
type clientMsg struct {
	Type  string       `json:"type"` // buttons, start, attract, lobby, pause, resume, quit, ping
	Held  game.Buttons `json:"held"`
	Skill int          `json:"skill"`
	// Mode is what a start begins: the machine wall, or a solo cycle,
	// "spin" or "delicate".
	Mode string `json:"mode"`
	// Games are the keys of the games to fill the wall from; none means all.
	Games []string `json:"games"`
	// T is the client's clock when it sent a ping, echoed in the pong.
	T float64 `json:"t,omitempty"`
}

// pongMsg answers a ping with the time the client sent it, so that the
// client can measure the round trip.
type pongMsg struct {
	Type string  `json:"type"` // pong
	T    float64 `json:"t"`
}

type helloMsg struct {
	Type       string `json:"type"`
	Player     int    `json:"player"`
	Opponent   string `json:"opponent"`
	VsCPU      bool   `json:"vsCPU"` // whether the opponent is the CPU
	Host       bool   `json:"host"`  // whether this player's settings are used
	TickHz     int    `json:"tickHz"`
	IntroTicks int    `json:"introTicks"`
	// Games are every game there is, for the gallery, kept out of play
	// or not, and Playable the keys of those a series may draw.
	Games    []game.Info `json:"games"`
	Playable []string    `json:"playable"`
}

type noticeMsg struct {
	Type string `json:"type"` // room, left, error
	Code string `json:"code,omitempty"`
	Text string `json:"text,omitempty"`
}

type stateMsg struct {
	Type  string `json:"type"`
	Phase Phase  `json:"phase"`
	// Seq numbers the states offered to this client, dropped or not, so a
	// gap shows how many were dropped because it had fallen behind.
	Seq int `json:"seq"`
	// Tick counts ticks since the phase began.
	Tick  int    `json:"tick"`
	Round int    `json:"round"`
	Wins  [2]int `json:"wins"`
	Game  string `json:"game,omitempty"`
	Limit int    `json:"limit,omitempty"`
	View  any    `json:"view,omitempty"`
	// Setup is the game's setup, sent with the first state of each phase
	// of a round.
	Setup any `json:"setup,omitempty"`
	// Events are what happened in the game since the last state this
	// client was sent.
	Events []game.Event `json:"events,omitempty"`
	// Winner is the last round's winner (-1 for a tie) in the result
	// phase, and the series winner once it's over.
	Winner int `json:"winner"`
	// Demo is set while the series is an attract-mode demo.
	Demo bool `json:"demo,omitempty"`
	// Names are what the two CPUs of a demo go by.
	Names []string `json:"names,omitempty"`
	// Wall is the machine wall, once a series has begun: each machine's
	// game and owner (-1 for none).  Picker is who picks the next machine,
	// Cursor the machine they're pointing at, Chosen the one being played
	// (-1 between rounds), and Line the winning line, once there is one.
	Wall   []machine `json:"wall,omitempty"`
	Picker int       `json:"picker"`
	Cursor int       `json:"cursor"`
	Chosen int       `json:"chosen"`
	Line   []int     `json:"line,omitempty"`
	// Cycle is set during a solo cycle.
	Cycle *cycleState `json:"cycle,omitempty"`
}

// cycleState is how a solo cycle stands: which cycle it is, how many of
// the player's machines still work (in a spin cycle), how many games
// they've won and how many rounds they've finished, and whether it's
// paused.
type cycleState struct {
	Mode    string `json:"mode"`
	Lives   int    `json:"lives"`
	Cleared int    `json:"cleared"`
	Played  int    `json:"played"`
	Paused  bool   `json:"paused,omitempty"`
}

// match connects a series to the players' connections, until a human in
// one of the seats leaves.  A nil peer is a seat played by the CPU.
type match struct {
	peers  [2]*peer
	every  time.Duration
	series *series
	// pending holds each player's events not yet sent: a state offered to
	// a client that's behind may be dropped, but its events mustn't be.
	pending [2][]game.Event
	// seq counts the states offered to each player.
	seq [2]int
	// all is every game there is, for the hello.
	all []game.Info
}

func (s *Server) newMatch(peers [2]*peer) *match {
	every := s.Tick
	if every == 0 {
		every = time.Second / game.TickHz
	}
	rng := rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))
	all := s.All
	if all == nil {
		all = games.All
	}
	return &match{
		peers:  peers,
		every:  every,
		series: s.newSeries(rng, peers[1] == nil),
		all:    all,
	}
}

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
		if m.series.vsCPU {
			opponent = m.series.cpuName
		}
		p.send(helloMsg{
			Type: "hello", Player: player, Opponent: opponent, VsCPU: m.series.vsCPU, Host: player == host,
			TickHz: game.TickHz, IntroTicks: introTicks,
			Games: m.shown(), Playable: keys(m.series.games),
		})
	}
	m.broadcast(true)

	ticker := time.NewTicker(m.every)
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
			m.series.step()
			m.broadcast(false)
		}
	}
}

func (m *match) abandon(survivor int) {
	if p := m.peers[survivor]; p != nil {
		p.farewell(noticeMsg{Type: "left", Text: "Your opponent left."})
	}
}

func (m *match) handle(player int, msg clientMsg) {
	switch msg.Type {
	case "buttons":
		m.series.buttons(player, msg.Held)
	case "start":
		ok := false
		if msg.Mode != "" {
			ok = m.series.startCycle(msg.Mode, msg.Games)
		} else {
			ok = m.series.start(player, msg.Skill, msg.Games)
		}
		if ok {
			m.broadcast(true)
		}
	case "attract":
		if m.series.attract() {
			m.broadcast(true)
		}
	case "lobby":
		if m.series.lobby() {
			m.broadcast(true)
		}
	case "quit":
		if m.series.quit() {
			m.broadcast(true)
		}
	case "pause", "resume":
		if m.series.pause(msg.Type == "pause") {
			m.broadcast(true)
		}
	}
}

// broadcast sends the series' state to both players, as often as it needs
// to go.  The first state of a phase is sent outright, since nothing may
// follow it for a while.  After that, a round in play goes out every tick,
// offered, to be dropped by a client that has fallen behind, since the
// next tick's will replace it; the lobby and the timed screens between
// rounds go out only now and then, to keep clients in step.  With now set,
// as when a player's own message has changed things, the state goes out
// outright whatever the phase: a pause, which stops the ticks, would
// otherwise never be heard of until it ended.
func (m *match) broadcast(now bool) {
	s := m.series
	ev := s.takeEvents()
	for p := range m.pending {
		for _, e := range ev {
			if e.Sees(p) {
				m.pending[p] = append(m.pending[p], e)
			}
		}
	}
	fresh := s.fresh()
	if !now && !fresh && s.phase != Play && s.phase != Pick && (s.phase == Lobby || s.phase == Over || s.tick%10 != 0) {
		return
	}
	st := s.state()
	for i, p := range m.peers {
		if p == nil {
			continue
		}
		st.Events = m.pending[i]
		m.seq[i]++
		st.Seq = m.seq[i]
		if fresh || now {
			p.send(st)
		} else if !p.offer(st) {
			continue
		}
		m.pending[i] = nil
	}
}

// newSeries makes a series drawing on the server's games.
func (s *Server) newSeries(rng *rand.Rand, vsCPU bool) *series {
	list := s.Games
	if list == nil {
		list = games.All
	}
	sr := newSeries(list, rng, vsCPU)
	if s.Demos != nil {
		sr.demos = s.Demos
	}
	return sr
}

// shown is every game there is, in order, then any the series may play or
// show in demos that isn't among them, each once.  The client lists them
// all in its gallery, and marks those that aren't playable as out of
// order.
func (m *match) shown() []game.Info {
	out := slices.Clone(m.all)
	for _, g := range slices.Concat(m.series.games, m.series.demos) {
		if !slices.ContainsFunc(out, func(h game.Info) bool { return h.Key == g.Key }) {
			out = append(out, g)
		}
	}
	return out
}

func keys(list []game.Info) []string {
	out := make([]string, len(list))
	for i, g := range list {
		out[i] = g.Key
	}
	return out
}
