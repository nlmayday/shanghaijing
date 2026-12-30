package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Engineering sizes of the bot's connection (not gameplay values).
const (
	// readLimit bounds one downlink frame; snapshots of a crowded view are
	// tens of KB.
	readLimit = 4 << 20
	// sendQueue bounds frames waiting for the writer.
	sendQueue = 512
	// inboundQueue bounds received frames waiting for the bot loop.
	inboundQueue = 1024
	// handshakeTimeout bounds dial plus handshake.
	handshakeTimeout = 15 * time.Second
	// defaultGatewayPath is used when SelectCharacter gives none.
	defaultGatewayPath = "/ws"
)

// inbound is one received frame and when it was read.
type inbound struct {
	env *pb.Envelope
	at  time.Time
}

// outbound is one frame queued for the writer.
type outbound struct {
	env    *pb.Envelope
	queued time.Time
}

// conn is one WebSocket connection speaking the Envelope protocol: seq
// per direction from 1, ack = highest received downlink seq (P1-B08).
// send may be called from the bot loop and the heartbeat goroutine.
type conn struct {
	ws     *websocket.Conn
	out    chan outbound
	in     chan inbound
	closed chan struct{}

	mu      sync.Mutex
	seq     uint64
	ack     uint64 // highest downlink seq seen (written by reader)
	netem   *delayLine
	sentAt  map[uint64]time.Time // move intents awaiting the server's ack
	err     error
	closeMu sync.Once

	hs *pb.HandshakeResponse
	// written is the seq of the last frame written to the socket (the
	// disconnect suite drops the connection right after its command).
	written atomic.Uint64
}

func wsURL(base, path string) string {
	if path == "" {
		path = defaultGatewayPath
	}
	base = strings.TrimRight(base, "/")
	switch {
	case strings.HasPrefix(base, "https://"):
		base = "wss://" + strings.TrimPrefix(base, "https://")
	case strings.HasPrefix(base, "http://"):
		base = "ws://" + strings.TrimPrefix(base, "http://")
	}
	return base + path
}

// dialWorld connects and handshakes. resume is the previous connection's
// ID on a reconnect (P1-B11), empty on first entry.
func dialWorld(ctx context.Context, base, path, ticket, resume, build string, netem *delayLine) (*conn, error) {
	hctx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	ws, _, err := websocket.Dial(hctx, wsURL(base, path), &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {base}}})
	if err != nil {
		return nil, fmt.Errorf("dial: %w", err)
	}
	ws.SetReadLimit(readLimit)
	c := &conn{ws: ws, out: make(chan outbound, sendQueue), in: make(chan inbound, inboundQueue),
		closed: make(chan struct{}), netem: netem, sentAt: map[uint64]time.Time{}}
	go c.writeLoop(ctx)
	go c.readLoop(ctx)
	c.send(&pb.Envelope{Payload: &pb.Envelope_HandshakeRequest{HandshakeRequest: &pb.HandshakeRequest{
		ProtocolVersion: uint32(pb.ProtocolVersion_PROTOCOL_VERSION_P1), ClientBuild: build,
		ConnectionTicket: ticket, ResumeConnectionId: resume}}})
	select {
	case m := <-c.in:
		if hs := m.env.GetHandshakeResponse(); hs != nil {
			c.hs = hs
			return c, nil
		}
		c.close()
		if e := m.env.GetError(); e != nil {
			return nil, &apiError{Code: e.GetCode(), Detail: "handshake: " + e.GetDetail()}
		}
		if d := m.env.GetDisconnectNotice(); d != nil {
			return nil, &apiError{Code: d.GetCode(), Detail: "handshake: " + d.GetDetail()}
		}
		return nil, errors.New("handshake: unexpected first frame")
	case <-c.closed:
		return nil, fmt.Errorf("handshake: %w", c.closeErr())
	case <-hctx.Done():
		c.close()
		return nil, fmt.Errorf("handshake: %w", hctx.Err())
	}
}

// send numbers env and queues it; it returns the seq. Move intents are
// timed until the server's ack covers them. Frames are dropped once the
// connection is closed.
func (c *conn) send(env *pb.Envelope) uint64 { return c.enqueue(env, true) }

// sendUntimed is send without timing a move intent.
func (c *conn) sendUntimed(env *pb.Envelope) uint64 { return c.enqueue(env, false) }

func (c *conn) enqueue(env *pb.Envelope, timed bool) uint64 {
	c.mu.Lock()
	c.seq++
	env.Seq, env.Ack, env.ProtocolVersion = c.seq, c.ack, uint32(pb.ProtocolVersion_PROTOCOL_VERSION_P1)
	seq := c.seq
	now := time.Now()
	if _, ok := env.GetPayload().(*pb.Envelope_MoveIntent); ok && timed {
		c.sentAt[seq] = now
	}
	c.mu.Unlock()
	select {
	case c.out <- outbound{env: env, queued: now}:
	case <-c.closed:
	}
	return seq
}

// acked returns the move intents the server has acknowledged by ack and
// their latency.
func (c *conn) acked(ack uint64, at time.Time) []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []time.Duration
	for s, t := range c.sentAt {
		if s <= ack {
			out = append(out, at.Sub(t))
			delete(c.sentAt, s)
		}
	}
	return out
}

func (c *conn) writeLoop(ctx context.Context) {
	for {
		select {
		case <-c.closed:
			return
		case o := <-c.out:
			if c.netem != nil {
				c.mu.Lock()
				at := c.netem.deliverAt(o.queued)
				c.mu.Unlock()
				if d := time.Until(at); d > 0 {
					select {
					case <-time.After(d):
					case <-c.closed:
						return
					}
				}
			}
			b, err := proto.Marshal(o.env)
			if err == nil {
				err = c.ws.Write(ctx, websocket.MessageBinary, b)
			}
			if err != nil {
				c.fail(fmt.Errorf("write: %w", err))
				return
			}
			c.written.Store(o.env.GetSeq())
		}
	}
}

func (c *conn) readLoop(ctx context.Context) {
	for {
		_, b, err := c.ws.Read(ctx)
		if err != nil {
			c.fail(fmt.Errorf("read: %w", err))
			return
		}
		env := &pb.Envelope{}
		if err := proto.Unmarshal(b, env); err != nil {
			c.fail(fmt.Errorf("decode: %w", err))
			return
		}
		c.mu.Lock()
		if env.GetSeq() > c.ack {
			c.ack = env.GetSeq()
		}
		c.mu.Unlock()
		select {
		case c.in <- inbound{env: env, at: time.Now()}:
		case <-c.closed:
			return
		}
	}
}

func (c *conn) fail(err error) {
	c.closeMu.Do(func() {
		c.mu.Lock()
		c.err = err
		c.mu.Unlock()
		close(c.closed)
		_ = c.ws.CloseNow()
	})
}

// close ends the connection on the bot's side.
func (c *conn) close() {
	c.closeMu.Do(func() {
		c.mu.Lock()
		c.err = errClosedByBot
		c.mu.Unlock()
		close(c.closed)
		_ = c.ws.Close(websocket.StatusNormalClosure, "bye")
	})
}

var errClosedByBot = errors.New("closed by bot")

func (c *conn) closeErr() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}
