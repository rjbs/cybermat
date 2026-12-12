package server

import (
	"math/rand/v2"
	"slices"
	"time"

	"circuitduel/game"
	"circuitduel/games"
)

// clientMsg is everything a client may send.  Fields not used by a given
// Type are ignored.
type clientMsg struct {
	Type  string       `json:"type"` // buttons, start
	Held  game.Buttons `json:"held"`
	Skill int          `json:"skill"`
	Only  string       `json:"only"` // play only this game, if set
}

type helloMsg struct {
	Type       string      `json:"type"`
	Player     int         `json:"player"`
	Opponent   string      `json:"opponent"`
	Host       bool        `json:"host"` // whether this player's settings are used
	TickHz     int         `json:"tickHz"`
	IntroTicks int         `json:"introTicks"`
	WinsNeeded int         `json:"winsNeeded"`
	Games      []game.Info `json:"games"`
}

type noticeMsg struct {
	Type string `json:"type"` // room, left, error
	Code string `json:"code,omitempty"`
	Text string `json:"text,omitempty"`
}

// Phase is where a series stands.
type Phase string

const (
	Lobby  Phase = "lobby"  // no series yet; waiting for a start
	Intro  Phase = "intro"  // a round's game is shown, not yet running
	Play   Phase = "play"   // the round is running
	Result Phase = "result" // the round is over and its winner shown
	Over   Phase = "over"   // the series is decided; waiting for a rematch
)

type stateMsg struct {
	Type  string `json:"type"`
	Phase Phase  `json:"phase"`
	// Tick counts ticks since the phase began.
	Tick  int    `json:"tick"`
	Round int    `json:"round"`
	Wins  [2]int `json:"wins"`
	Game  string `json:"game,omitempty"`
	Limit int    `json:"limit,omitempty"`
	View  any    `json:"view,omitempty"`
	// Winner is the last round's winner (-1 for a tie) in the result
	// phase, and the series winner once it's over.
	Winner int `json:"winner"`
}

const (
	host        = 0 // the player whose settings are used
	winsNeeded  = 3
	introTicks  = game.TickHz * 5 / 2
	resultTicks = game.TickHz * 4 // the first 1.6 s show the game ending, before the card
)

// match runs series of minigames between two seats until a human in one of
// them leaves.  A nil peer is a seat played by the CPU.
type match struct {
	peers [2]*peer
	rng   *rand.Rand
	every time.Duration

	skill int
	only  string

	phase  Phase
	tick   int
	round  int
	wins   [2]int
	winner int
	bag    []game.Info // games still to come before any repeats

	info *game.Info
	g    game.Game
	cpu  game.CPU

	held, pressed [2]game.Buttons
}

func (s *Server) newMatch(peers [2]*peer) *match {
	every := s.Tick
	if every == 0 {
		every = time.Second / game.TickHz
	}
	return &match{
		peers: peers,
		every: every,
		rng:   rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())),
		skill: game.Normal,
		phase: Lobby,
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
			TickHz: game.TickHz, IntroTicks: introTicks, WinsNeeded: winsNeeded,
			Games: games.All,
		})
	}
	m.broadcastState()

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
			m.step()
		}
	}
}

func (m *match) abandon(survivor int) {
	if p := m.peers[survivor]; p != nil {
		p.farewell(noticeMsg{Type: "left", Text: "Your opponent left."})
	}
}

// broadcastState sends the state to both players.  Most states are offered,
// to be dropped by a client that has fallen behind, since the next tick's
// will replace it; but the first of a phase is sent, since nothing may
// follow it for a while.
func (m *match) broadcastState() {
	st := m.state()
	for _, p := range m.peers {
		switch {
		case p == nil:
		case m.tick == 0:
			p.send(st)
		default:
			p.offer(st)
		}
	}
}

func (m *match) handle(player int, msg clientMsg) {
	switch msg.Type {
	case "buttons":
		m.pressed[player] |= msg.Held &^ m.held[player]
		m.held[player] = msg.Held
	case "start":
		if m.phase != Lobby && m.phase != Over {
			return
		}
		if player == host {
			m.skill = max(game.Easy, min(game.Hard, msg.Skill))
			m.only = ""
			if _, ok := games.ByKey(msg.Only); ok {
				m.only = msg.Only
			}
		}
		m.wins, m.round, m.bag = [2]int{}, 0, nil
		m.nextRound()
	}
}

// pick chooses the next round's game.  Each game comes up once, in random
// order, before any comes up again, and no game follows itself.
func (m *match) pick() game.Info {
	if info, ok := games.ByKey(m.only); ok {
		return info
	}
	if len(m.bag) == 0 {
		m.bag = slices.Clone(games.All)
		m.rng.Shuffle(len(m.bag), func(i, j int) { m.bag[i], m.bag[j] = m.bag[j], m.bag[i] })
		if m.info != nil && len(m.bag) > 1 && m.bag[0].Key == m.info.Key {
			m.bag[0], m.bag[1] = m.bag[1], m.bag[0]
		}
	}
	info := m.bag[0]
	m.bag = m.bag[1:]
	return info
}

func (m *match) behind() int {
	switch {
	case m.wins[0] < m.wins[1]:
		return 0
	case m.wins[1] < m.wins[0]:
		return 1
	}
	return -1
}

func (m *match) nextRound() {
	info := m.pick()
	seed := m.rng.Uint64()
	m.info = &info
	m.g = info.New(seed, game.Options{Behind: m.behind()})
	m.cpu = nil
	if m.vsCPU() {
		m.cpu = info.CPU(m.g, 1, m.skill, seed^0x5851f42d4c957f2d)
	}
	m.round++
	m.setPhase(Intro)
}

func (m *match) setPhase(p Phase) {
	m.phase, m.tick = p, 0
	m.broadcastState()
}

func (m *match) step() {
	m.tick++
	switch m.phase {
	case Lobby, Over:
		return
	case Intro:
		if m.tick >= introTicks {
			m.pressed = [2]game.Buttons{}
			m.setPhase(Play)
			return
		}
	case Play:
		m.play()
		return
	case Result:
		if m.tick >= resultTicks {
			if w := m.winner; w >= 0 && m.wins[w] >= winsNeeded {
				m.setPhase(Over)
			} else {
				m.nextRound()
			}
			return
		}
	}
	// Intro and result screens only change on a timer, so the clients need
	// hearing from only now and then, to stay in step.
	if m.tick%10 == 0 {
		m.broadcastState()
	}
}

func (m *match) play() {
	var in [2]game.Input
	for p := range in {
		in[p] = game.Input{Held: m.held[p], Pressed: m.pressed[p]}
	}
	if m.cpu != nil {
		in[1] = m.cpu.Think(m.g)
	}
	m.pressed = [2]game.Buttons{}
	m.g.Step(in)

	r := m.g.Result()
	if !r.Done && m.tick >= m.info.Limit {
		r = game.Tie
	}
	if !r.Done {
		m.broadcastState()
		return
	}
	m.winner = r.Winner
	if r.Winner >= 0 {
		m.wins[r.Winner]++
	}
	m.setPhase(Result)
}

func (m *match) state() stateMsg {
	st := stateMsg{
		Type: "state", Phase: m.phase, Tick: m.tick, Round: m.round,
		Wins: m.wins, Winner: m.winner,
	}
	if m.info != nil && m.phase != Lobby {
		st.Game, st.Limit, st.View = m.info.Key, m.info.Limit, m.g.View()
	}
	return st
}
