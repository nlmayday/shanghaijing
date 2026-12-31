package gateway

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// errFrameTooLarge marks an upstream message over net.ws_max_frame_bytes.
var errFrameTooLarge = errors.New("gateway: frame exceeds net.ws_max_frame_bytes")

// errHeartbeatLost marks net.disconnect_timeout_ms without any upstream.
var errHeartbeatLost = errors.New("gateway: no upstream within net.disconnect_timeout_ms")

// errTextFrame marks a text message; only binary envelopes are accepted.
var errTextFrame = errors.New("gateway: text frames are not accepted")

// conn is one WebSocket connection. The read loop runs in run(); writes go
// through a bounded queue drained by the write loop, which alone writes to
// and closes the socket, so a DisconnectNotice always goes out as a frame
// before the close.
type conn struct {
	g    *Gateway
	ws   *websocket.Conn
	out  chan []byte // encoded envelopes
	done chan struct{}
	once sync.Once

	infoMu sync.Mutex
	info   ConnInfo

	seqMu sync.Mutex
	seq   uint64 // downstream envelope seq

	// holdMu guards holding and held: while an enter is in progress the
	// world's pushes wait here so the initial snapshot goes out first.
	holdMu  sync.Mutex
	holding bool
	held    []port.Outbound

	// lastSeq is the highest upstream seq accepted (written by the read
	// loop, read by send for the downstream ack).
	lastSeq atomic.Uint64
	// limits is the rate state, created at the handshake; only the read
	// loop touches it.
	limits *connLimits
	// entered is set once the character joined its map through this
	// connection; leased while this connection holds the online lease.
	entered atomic.Bool
	leased  atomic.Bool
	// readDone is closed when the read loop has returned, so leaving the
	// world never races an enter still in progress.
	readDone chan struct{}
	// left is closed once the connection has fully left the world (final
	// save done, lease released), or at close when it was never bound.
	left chan struct{}
	// revoked is set when the session was taken over: nothing more from
	// this connection is processed (P1-B10).
	revoked atomic.Bool
	// leaveReason is the port.LeaveReason given to the world on close.
	leaveReason atomic.Uint32
	// sent are the commands delivered within net.request_timeout_ms, dupes
	// the request IDs the previous connection delivered, resumeStartMs the
	// reconnect handshake time (P1-B11); read loop only.
	sent          []sentCommand
	dupes         map[string]struct{}
	resumeStartMs int64

	// Set once by close, read by the write loop after done is closed.
	reason string
	status websocket.StatusCode
}

func newConn(g *Gateway, ws *websocket.Conn, id string) *conn {
	c := &conn{g: g, ws: ws, info: ConnInfo{ConnID: id},
		out: make(chan []byte, g.cfg.SendQueue), done: make(chan struct{}), readDone: make(chan struct{}),
		left: make(chan struct{})}
	c.leaveReason.Store(uint32(port.LeaveDisconnect))
	return c
}

func (c *conn) ctx() context.Context { return context.Background() }

func (c *conn) identity() ConnInfo {
	c.infoMu.Lock()
	defer c.infoMu.Unlock()
	return c.info
}

func (c *conn) attrs() []slog.Attr {
	ci := c.identity()
	return []slog.Attr{slog.String("conn_id", ci.ConnID), slog.Int64("account_id", ci.AccountID),
		slog.Int64("character_id", ci.CharacterID)}
}

func (c *conn) run() {
	go c.writeLoop()
	defer close(c.readDone)
	defer c.close(reasonPeerGone, websocket.StatusGoingAway)
	handshaken := false
	for {
		msg, err := c.readMessage()
		if err != nil {
			c.readFailed(err)
			return
		}
		c.g.stats.BytesIn.Add(int64(len(msg)))
		env := &pb.Envelope{}
		if err := proto.Unmarshal(msg, env); err != nil || env.GetPayload() == nil {
			c.g.log.Warn(c.ctx(), "security: invalid envelope", append(c.attrs(), slog.Int("bytes", len(msg)))...)
			c.disconnect(pb.ErrorCode_ERROR_CODE_PROTOCOL_VIOLATION, reasonBadEnvelope, "not a protobuf envelope")
			return
		}
		if !handshaken {
			if !c.handshake(env) {
				return
			}
			handshaken = true
			continue
		}
		if env.GetHandshakeRequest() != nil {
			// A connection stays bound to the character of its first ticket.
			c.g.log.Warn(c.ctx(), "security: second handshake on a bound connection", c.attrs()...)
			c.disconnect(pb.ErrorCode_ERROR_CODE_PROTOCOL_VIOLATION, reasonRebind, "connection already bound")
			return
		}
		if !c.upstream(env) {
			return
		}
	}
}

// readMessage reads one binary message of at most net.ws_max_frame_bytes
// (fragments counted together). The library's own limit is disabled so the
// gateway can send its DisconnectNotice before closing; at most limit+1
// bytes are ever buffered.
func (c *conn) readMessage() ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(c.g.cfg.Net.DisconnectTimeout)*time.Millisecond)
	defer cancel()
	typ, r, err := c.ws.Reader(ctx)
	if err != nil {
		if ctx.Err() != nil {
			// No upstream at all for net.disconnect_timeout_ms (three
			// heartbeat intervals): the client is gone (P1-B08).
			return nil, errHeartbeatLost
		}
		return nil, err
	}
	if typ != websocket.MessageBinary {
		return nil, errTextFrame
	}
	limit := c.g.cfg.Net.MaxFrameBytes
	msg, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(msg)) > limit {
		return nil, errFrameTooLarge
	}
	return msg, nil
}

func (c *conn) readFailed(err error) {
	switch {
	case errors.Is(err, errHeartbeatLost):
		c.g.log.Info(c.ctx(), "heartbeat lost", c.attrs()...)
		c.close(reasonHeartbeat, websocket.StatusGoingAway)
	case errors.Is(err, errFrameTooLarge):
		c.g.log.Warn(c.ctx(), "security: frame too large", c.attrs()...)
		c.disconnect(pb.ErrorCode_ERROR_CODE_FRAME_TOO_LARGE, reasonTooLarge, "frame too large")
	case errors.Is(err, errTextFrame):
		c.g.log.Warn(c.ctx(), "security: text frame", c.attrs()...)
		c.disconnect(pb.ErrorCode_ERROR_CODE_PROTOCOL_VIOLATION, reasonProtocol, err.Error())
	case websocket.CloseStatus(err) != -1:
		c.close(reasonPeerClosed, websocket.StatusNormalClosure)
	case peerGone(err):
		c.close(reasonPeerGone, websocket.StatusGoingAway)
	default:
		// The library refused the frame (unmasked, reserved bits, bad
		// opcode, fragmented control frame, ...).
		c.g.log.Warn(c.ctx(), "security: websocket protocol violation", append(c.attrs(), slog.String("error", err.Error()))...)
		c.disconnect(pb.ErrorCode_ERROR_CODE_PROTOCOL_VIOLATION, reasonProtocol, "websocket protocol violation")
	}
}

func peerGone(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, net.ErrClosed) ||
		errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)
}

// handshake checks the protocol version and redeems the ticket.
func (c *conn) handshake(env *pb.Envelope) bool {
	req := env.GetHandshakeRequest()
	if req == nil {
		c.disconnect(pb.ErrorCode_ERROR_CODE_PROTOCOL_VIOLATION, reasonProtocol, "first frame must be HandshakeRequest")
		return false
	}
	connID := c.identity().ConnID
	if v := req.GetProtocolVersion(); v < MinProtocolVersion || v > MaxProtocolVersion {
		c.g.log.Info(c.ctx(), "handshake: protocol version incompatible",
			slog.String("conn_id", connID), slog.Uint64("protocol_version", uint64(v)), slog.String("client_build", req.GetClientBuild()))
		c.reject(env, pb.ErrorCode_ERROR_CODE_VERSION_INCOMPATIBLE, reasonVersion)
		return false
	}
	claims, err := c.g.tickets.RedeemTicket(c.ctx(), req.GetConnectionTicket())
	if err != nil {
		code := account.CodeOf(err)
		c.g.log.Info(c.ctx(), "handshake: ticket refused", slog.String("conn_id", connID), slog.String("code", code.String()))
		if req.GetResumeConnectionId() != "" {
			c.reconnectRefused(code)
		}
		c.reject(env, code, reasonTicket)
		return false
	}
	c.infoMu.Lock()
	c.info.AccountID, c.info.CharacterID, c.info.SessionVersion = claims.AccountID, claims.CharacterID, claims.SessionVersion
	c.info.ClientBuild = req.GetClientBuild()
	c.infoMu.Unlock()
	c.limits = newConnLimits(c.g.rules, c.g.cfg.Net.MaxMessagesPerSec)
	c.lastSeq.Store(env.GetSeq())
	var resumeSeq uint64
	var resumeKnown bool
	if prev := req.GetResumeConnectionId(); prev != "" {
		resumeSeq, resumeKnown = c.resumeFrom(prev)
	}
	n := c.g.cfg.Net
	c.send(&pb.Envelope{RequestId: env.GetRequestId(), Payload: &pb.Envelope_HandshakeResponse{HandshakeResponse: &pb.HandshakeResponse{
		ProtocolVersion: req.GetProtocolVersion(), MinProtocolVersion: MinProtocolVersion, MaxProtocolVersion: MaxProtocolVersion,
		ServerBuild: c.g.cfg.ServerBuild, ConfigHash: c.g.cfg.ConfigHash, ServerTimeUnixMs: c.g.clk.Now().UnixMilli(),
		HeartbeatIntervalMs: int64(n.HeartbeatInterval), DisconnectTimeoutMs: int64(n.DisconnectTimeout),
		MaxFrameBytes: uint32(n.MaxFrameBytes), ConnectionId: connID,
		CharacterId:      strconv.FormatInt(claims.CharacterID, 10),
		RequestTimeoutMs: int64(n.RequestTimeout), CorrectionThresholdMm: int64(c.g.cfg.CorrectionThreshold),
		PathMaxPoints: c.g.cfg.PathMaxPoints, ResumeLastSeq: resumeSeq, ResumeSeqKnown: resumeKnown,
		MoveBudget: moveBudget(c.g.cfg.AntiCheat),
	}}})
	c.g.log.Info(c.ctx(), "handshake accepted", append(c.attrs(), slog.String("client_build", req.GetClientBuild()))...)
	return true
}

// reject answers a failed handshake with an ErrorReply and closes.
func (c *conn) reject(env *pb.Envelope, code pb.ErrorCode, reason string) {
	c.send(&pb.Envelope{RequestId: env.GetRequestId(), Payload: &pb.Envelope_Error{Error: &pb.ErrorReply{Code: code}}})
	c.close(reason, websocket.StatusPolicyViolation)
}

// disconnect queues a DisconnectNotice, then closes: the write loop sends
// the notice as a frame before the close frame.
func (c *conn) disconnect(code pb.ErrorCode, reason, detail string) {
	c.send(&pb.Envelope{Payload: &pb.Envelope_DisconnectNotice{DisconnectNotice: &pb.DisconnectNotice{Code: code, Detail: detail}}})
	status := websocket.StatusPolicyViolation
	switch code {
	case pb.ErrorCode_ERROR_CODE_FRAME_TOO_LARGE:
		status = websocket.StatusMessageTooBig
	case pb.ErrorCode_ERROR_CODE_PROTOCOL_VIOLATION:
		status = websocket.StatusProtocolError
	}
	c.close(reason, status)
}

// send encodes an envelope and queues it; a full queue disconnects the
// connection as too slow. It reports whether the envelope was queued.
func (c *conn) send(env *pb.Envelope) bool { return c.sendOut(port.Outbound{Envelope: env}) }

// sendOut is send for a frame that may come pre-encoded (port.Outbound
// Body, ISS-412): only the header is encoded here.
func (c *conn) sendOut(out port.Outbound) bool {
	// The seq is assigned and the envelope queued under one lock: senders on
	// different goroutines (this connection's and the world's downlink) must
	// not queue seq n+1 before seq n. The enqueue never blocks.
	c.seqMu.Lock()
	c.seq++
	b, err := out.Wire(MaxProtocolVersion, c.seq, c.lastSeq.Load())
	if err != nil {
		c.seq-- // nothing goes out under this seq: keep the run unbroken
		c.seqMu.Unlock()
		c.g.log.Error(c.ctx(), "encode envelope", append(c.attrs(), slog.String("error", err.Error()))...)
		return false
	}
	select {
	case <-c.done:
		c.seqMu.Unlock()
		return false
	default:
	}
	select {
	case c.out <- b:
		c.seqMu.Unlock()
		return true
	default:
		c.seqMu.Unlock()
		c.g.log.Warn(c.ctx(), "slow client: send queue full", c.attrs()...)
		c.close(reasonSlow, websocket.StatusPolicyViolation)
		return false
	}
}

// holdWorldPushes starts holding the world's pushes (sendWorld) until
// releaseWorldPushes; the enter calls it before joining, because the world
// publishes tick updates as soon as the character is in.
func (c *conn) holdWorldPushes() {
	c.holdMu.Lock()
	c.holding = true
	c.holdMu.Unlock()
}

// releaseWorldPushes ends the hold: with send true the held pushes are
// queued now, in order (call it right after the snapshot was queued), with
// false they are dropped (the enter failed).
func (c *conn) releaseWorldPushes(send bool) {
	c.holdMu.Lock()
	defer c.holdMu.Unlock()
	held := c.held
	c.held, c.holding = nil, false
	if !send {
		return
	}
	for _, out := range held {
		c.sendOut(out)
	}
}

// sendWorld queues a push from the world (port.Downlink); while an enter is
// in progress it is held behind the initial snapshot. The hold is bounded by
// the send queue: more than that is a slow client like any other.
func (c *conn) sendWorld(env *pb.Envelope) bool { return c.sendWorldOut(port.Outbound{Envelope: env}) }

// sendWorldOut is sendWorld for a frame that may come pre-encoded.
func (c *conn) sendWorldOut(out port.Outbound) bool {
	c.holdMu.Lock()
	if c.holding {
		defer c.holdMu.Unlock()
		if len(c.held) >= cap(c.out) {
			return false
		}
		c.held = append(c.held, out)
		return true
	}
	c.holdMu.Unlock()
	return c.sendOut(out)
}

func (c *conn) writeLoop() {
	for {
		select {
		case b := <-c.out:
			if reason, ok := c.write(b); !ok {
				c.close(reason, websocket.StatusGoingAway)
				_ = c.ws.CloseNow()
				return
			}
		case <-c.done:
			c.finish()
			return
		}
	}
}

// write sends one message within Config.WriteTimeout. On timeout the
// reason is recorded before the socket is torn down, so the read loop's
// resulting error cannot claim the disconnect first.
func (c *conn) write(b []byte) (string, bool) {
	timer := time.AfterFunc(c.g.cfg.WriteTimeout, func() {
		c.g.log.Warn(c.ctx(), "slow client: write timeout", c.attrs()...)
		c.close(reasonWriteTimeout, websocket.StatusPolicyViolation)
		_ = c.ws.CloseNow()
	})
	err := c.ws.Write(context.Background(), websocket.MessageBinary, b)
	if !timer.Stop() {
		return reasonWriteTimeout, false
	}
	if err != nil {
		return reasonPeerGone, false
	}
	c.g.stats.BytesOut.Add(int64(len(b)))
	return "", true
}

// finish flushes the queued frames (the final notice) and closes the
// socket with the recorded status. A slow client gets no flush.
func (c *conn) finish() {
	if c.reason == reasonSlow {
		_ = c.ws.CloseNow()
		return
	}
	for {
		select {
		case b := <-c.out:
			if _, ok := c.write(b); !ok {
				_ = c.ws.CloseNow()
				return
			}
		default:
			_ = c.ws.Close(c.status, c.reason)
			return
		}
	}
}

// close records the reason once and wakes the write loop.
func (c *conn) close(reason string, status websocket.StatusCode) {
	c.once.Do(func() {
		c.reason, c.status = reason, status
		c.g.stats.disconnect(reason)
		c.g.stats.Connections.Add(-1)
		c.g.conns.Delete(c.identity().ConnID)
		close(c.done)
		c.g.log.Info(c.ctx(), "connection closed", append(c.attrs(), slog.String("reason", reason))...)
		if c.identity().CharacterID != 0 {
			// close may run on a map loop (port.Downlink) or the write
			// loop: leaving blocks on the final save, so it runs apart.
			c.g.leaving.Store(c.identity().ConnID, c)
			go c.leaveWorld()
		} else {
			close(c.left)
		}
	})
}

// leaveWorld tells the world a bound connection ended (P1-B08 heartbeat
// loss and every other close), after the read loop has returned: the
// character leaves its map if this connection is still the one bound to
// it (otherwise Leave is a no-op), then the online lease is released.
func (c *conn) leaveWorld() {
	<-c.readDone
	c.recordForResume()
	ci := c.identity()
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(c.g.cfg.Net.DisconnectTimeout)*time.Millisecond)
	defer cancel()
	defer close(c.left)
	defer c.g.leaving.Delete(ci.ConnID)
	reason := port.LeaveReason(c.leaveReason.Load())
	_, err := c.g.d.Sessions.Leave(ctx, port.CharacterID(ci.CharacterID), port.ConnID(ci.ConnID), reason)
	if err != nil && port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP {
		c.g.log.Warn(c.ctx(), "leave world failed", append(c.attrs(), slog.String("error", err.Error()))...)
	}
	// The final snapshot is saved (or the save failed and was logged):
	// only now may another connection take the character (P1-B10 waits
	// for this).
	if c.leased.Load() {
		c.releaseLease()
	}
}
