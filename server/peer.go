package server

import (
	"context"
	"encoding/json"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

const writeTimeout = 2 * time.Second

// peer is one browser's connection.  It reads client messages into in and
// writes whatever is queued on out, until either side fails, at which point
// its context is canceled.
//
// Messages are encoded as they're queued, not as they're written, because
// a game's view may share memory with the game, which goes on changing
// while a message waits to be written.  A message that can't be encoded ends the
// connection, as one that can't be written does.
type peer struct {
	conn   *websocket.Conn
	in     chan clientMsg
	out    chan []byte
	ctx    context.Context
	cancel context.CancelFunc
}

func startPeer(ctx context.Context, conn *websocket.Conn) *peer {
	ctx, cancel := context.WithCancel(ctx)
	p := &peer{
		conn:   conn,
		in:     make(chan clientMsg, 32),
		out:    make(chan []byte, 16),
		ctx:    ctx,
		cancel: cancel,
	}
	go p.read()
	go p.write()
	return p
}

func (p *peer) done() <-chan struct{} { return p.ctx.Done() }

func (p *peer) read() {
	defer p.cancel()
	for {
		var msg clientMsg
		if err := wsjson.Read(p.ctx, p.conn, &msg); err != nil {
			return
		}
		// A ping is answered here, not by the match, so that the round trip
		// includes whatever is queued for the client but not a wait for the
		// next tick.  Like a state, the pong is dropped if the client is
		// behind.
		if msg.Type == "ping" {
			p.offer(pongMsg{Type: "pong", T: msg.T})
			continue
		}
		select {
		case p.in <- msg:
		case <-p.ctx.Done():
			return
		}
	}
}

func (p *peer) write() {
	defer p.cancel()
	for {
		select {
		case msg := <-p.out:
			ctx, cancel := context.WithTimeout(p.ctx, writeTimeout)
			err := p.conn.Write(ctx, websocket.MessageText, msg)
			cancel()
			if err != nil {
				return
			}
		case <-p.ctx.Done():
			return
		}
	}
}

// send queues a message that must arrive, such as a new round's layout.
func (p *peer) send(msg any) {
	b, err := json.Marshal(msg)
	if err != nil {
		p.cancel()
		return
	}
	select {
	case p.out <- b:
	case <-p.ctx.Done():
	}
}

// offer queues a message that may be dropped if the client is behind, such
// as a state update that the next tick's will supersede, and says whether
// it was queued.
func (p *peer) offer(msg any) bool {
	b, err := json.Marshal(msg)
	if err != nil {
		p.cancel()
		return false
	}
	select {
	case p.out <- b:
		return true
	default:
		return false
	}
}

// farewell sends one last message and closes the connection.
func (p *peer) farewell(msg any) {
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	wsjson.Write(ctx, p.conn, msg)
	p.conn.Close(websocket.StatusNormalClosure, "")
	p.cancel()
}
