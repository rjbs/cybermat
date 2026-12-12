package server

import (
	"context"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

const writeTimeout = 2 * time.Second

// peer is one browser's connection.  It reads client messages into in and
// writes whatever is queued on out, until either side fails, at which point
// its context is canceled.
type peer struct {
	conn   *websocket.Conn
	in     chan clientMsg
	out    chan any
	ctx    context.Context
	cancel context.CancelFunc
}

func startPeer(ctx context.Context, conn *websocket.Conn) *peer {
	ctx, cancel := context.WithCancel(ctx)
	p := &peer{
		conn:   conn,
		in:     make(chan clientMsg, 32),
		out:    make(chan any, 16),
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
			err := wsjson.Write(ctx, p.conn, msg)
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
	select {
	case p.out <- msg:
	case <-p.ctx.Done():
	}
}

// offer queues a message that may be dropped if the client is behind, such
// as a state update that the next tick's will supersede, and says whether
// it was queued.
func (p *peer) offer(msg any) bool {
	select {
	case p.out <- msg:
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
