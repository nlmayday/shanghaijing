package gateway

import (
	"bufio"
	"context"
	"errors"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// conn is one WebSocket connection. The read loop runs in run(); writes go
// through a bounded queue drained by the write loop.
type conn struct {
	g      *Gateway
	nc     net.Conn
	br     *bufio.Reader
	info   ConnInfo
	out    chan []byte // encoded frames
	done   chan struct{}
	once   sync.Once
	seq    uint64 // downstream envelope seq, write side only via send
	seqMu  sync.Mutex
	reason string
}

func newConn(g *Gateway, nc net.Conn, br *bufio.Reader, id string) *conn {
	return &conn{g: g, nc: nc, br: br, info: ConnInfo{ConnID: id},
		out: make(chan []byte, g.cfg.SendQueue), done: make(chan struct{})}
}

func (c *conn) ctx() context.Context {
	return context.Background()
}

func (c *conn) attrs() []slog.Attr {
	return []slog.Attr{slog.String("conn_id", c.info.ConnID), slog.Int64("account_id", c.info.AccountID),
		slog.Int64("character_id", c.info.CharacterID)}
}

func (c *conn) deadline() {
	_ = c.nc.SetReadDeadline(c.g.clk.Now().Add(time.Duration(c.g.cfg.Net.DisconnectTimeout) * time.Millisecond))
}

func (c *conn) run() {
	go c.writeLoop()
	r := &wsReader{r: c.br, maxSize: c.g.cfg.Net.MaxFrameBytes, pong: c.pong}
	defer c.close(reasonPeerGone)
	handshaken := false
	for {
		c.deadline()
		msg, err := r.next()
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
		c.g.cfg.OnEnvelope(c.info, env)
	}
}

func (c *conn) readFailed(err error) {
	switch {
	case errors.Is(err, errFrameTooLarge):
		c.g.log.Warn(c.ctx(), "security: frame too large", c.attrs()...)
		c.disconnect(pb.ErrorCode_ERROR_CODE_FRAME_TOO_LARGE, reasonTooLarge, "frame too large")
	case errors.Is(err, errProtocol), errors.Is(err, errTextFrame):
		c.g.log.Warn(c.ctx(), "security: websocket protocol violation", c.attrs()...)
		c.disconnect(pb.ErrorCode_ERROR_CODE_PROTOCOL_VIOLATION, reasonProtocol, err.Error())
	case errors.Is(err, errPeerClosed):
		c.close(reasonPeerClosed)
	default:
		c.close(reasonPeerGone)
	}
}

// handshake checks the protocol version and redeems the ticket.
func (c *conn) handshake(env *pb.Envelope) bool {
	req := env.GetHandshakeRequest()
	if req == nil {
		c.disconnect(pb.ErrorCode_ERROR_CODE_PROTOCOL_VIOLATION, reasonProtocol, "first frame must be HandshakeRequest")
		return false
	}
	c.info.ClientBuild = req.GetClientBuild()
	if v := req.GetProtocolVersion(); v < MinProtocolVersion || v > MaxProtocolVersion {
		c.g.log.Info(c.ctx(), "handshake: protocol version incompatible",
			slog.String("conn_id", c.info.ConnID), slog.Uint64("protocol_version", uint64(v)), slog.String("client_build", req.GetClientBuild()))
		c.reject(env, pb.ErrorCode_ERROR_CODE_VERSION_INCOMPATIBLE, reasonVersion)
		return false
	}
	claims, err := c.g.tickets.RedeemTicket(c.ctx(), req.GetConnectionTicket())
	if err != nil {
		code := account.CodeOf(err)
		c.g.log.Info(c.ctx(), "handshake: ticket refused", slog.String("conn_id", c.info.ConnID), slog.String("code", code.String()))
		c.reject(env, code, reasonTicket)
		return false
	}
	c.info.AccountID, c.info.CharacterID, c.info.SessionVersion = claims.AccountID, claims.CharacterID, claims.SessionVersion
	n := c.g.cfg.Net
	c.send(&pb.Envelope{RequestId: env.GetRequestId(), Payload: &pb.Envelope_HandshakeResponse{HandshakeResponse: &pb.HandshakeResponse{
		ProtocolVersion: req.GetProtocolVersion(), MinProtocolVersion: MinProtocolVersion, MaxProtocolVersion: MaxProtocolVersion,
		ServerBuild: c.g.cfg.ServerBuild, ConfigHash: c.g.cfg.ConfigHash, ServerTimeUnixMs: c.g.clk.Now().UnixMilli(),
		HeartbeatIntervalMs: int64(n.HeartbeatInterval), DisconnectTimeoutMs: int64(n.DisconnectTimeout),
		MaxFrameBytes: uint32(n.MaxFrameBytes), ConnectionId: c.info.ConnID,
		CharacterId: strconv.FormatInt(claims.CharacterID, 10),
	}}})
	c.g.log.Info(c.ctx(), "handshake accepted", append(c.attrs(), slog.String("client_build", req.GetClientBuild()))...)
	return true
}

// reject answers a failed handshake with an ErrorReply and closes.
func (c *conn) reject(env *pb.Envelope, code pb.ErrorCode, reason string) {
	c.send(&pb.Envelope{RequestId: env.GetRequestId(), Payload: &pb.Envelope_Error{Error: &pb.ErrorReply{Code: code}}})
	c.closeWith(reason, closePolicy)
}

// disconnect sends a DisconnectNotice as a frame, then closes.
func (c *conn) disconnect(code pb.ErrorCode, reason, detail string) {
	c.send(&pb.Envelope{Payload: &pb.Envelope_DisconnectNotice{DisconnectNotice: &pb.DisconnectNotice{Code: code, Detail: detail}}})
	status := closePolicy
	switch code {
	case pb.ErrorCode_ERROR_CODE_FRAME_TOO_LARGE:
		status = closeTooBig
	case pb.ErrorCode_ERROR_CODE_PROTOCOL_VIOLATION:
		status = closeProtocol
	}
	c.closeWith(reason, status)
}

// send encodes an envelope and queues it; a full queue disconnects the
// connection as too slow.
func (c *conn) send(env *pb.Envelope) {
	c.seqMu.Lock()
	c.seq++
	env.Seq = c.seq
	env.ProtocolVersion = MaxProtocolVersion
	c.seqMu.Unlock()
	b, err := proto.Marshal(env)
	if err != nil {
		c.g.log.Error(c.ctx(), "encode envelope", slog.String("error", err.Error()))
		return
	}
	c.enqueue(appendFrame(nil, opBinary, b))
}

// enqueue queues an encoded frame; a full queue disconnects the client as
// too slow.
func (c *conn) enqueue(frame []byte) {
	select {
	case <-c.done:
	case c.out <- frame:
	default:
		c.g.log.Warn(c.ctx(), "slow client: send queue full", c.attrs()...)
		c.close(reasonSlow)
	}
}

func (c *conn) pong(p []byte) error {
	c.enqueue(appendFrame(nil, opPong, p))
	return nil
}

func (c *conn) writeLoop() {
	for {
		select {
		case f := <-c.out:
			if !c.write(f) {
				c.close(reasonPeerGone)
				return
			}
		case <-c.done:
			c.drain()
			return
		}
	}
}

func (c *conn) write(f []byte) bool {
	_ = c.nc.SetWriteDeadline(c.g.clk.Now().Add(time.Duration(c.g.cfg.Net.DisconnectTimeout) * time.Millisecond))
	if _, err := c.nc.Write(f); err != nil {
		return false
	}
	c.g.stats.BytesOut.Add(int64(len(f)))
	return true
}

// drain flushes queued frames (the final notice) before the socket closes.
func (c *conn) drain() {
	for {
		select {
		case f := <-c.out:
			if !c.write(f) {
				_ = c.nc.Close()
				return
			}
		default:
			_ = c.nc.Close()
			return
		}
	}
}

func (c *conn) closeWith(reason string, status int) {
	c.enqueue(appendFrame(nil, opClose, closePayload(status, reason)))
	c.close(reason)
}

func (c *conn) close(reason string) {
	c.once.Do(func() {
		c.reason = reason
		c.g.stats.disconnect(reason)
		c.g.stats.Connections.Add(-1)
		close(c.done)
		c.g.log.Info(c.ctx(), "connection closed", append(c.attrs(), slog.String("reason", reason))...)
	})
}
