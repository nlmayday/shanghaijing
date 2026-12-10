// Package gateway is the WebSocket entry of the game server (P1-B07):
// Origin allow-list, the opening handshake with a one-time connection
// ticket, frame-size limit, Protobuf envelope decoding, the protocol
// version window, per-connection read and write goroutines with a bounded
// send queue and a write timeout, and connection metrics. Sequencing,
// heartbeats, rate limits and command delivery to the map loops arrive with
// P1-B08 on the P1-S04 interfaces.
//
// The WebSocket protocol itself (RFC 6455 framing, masking, control frames,
// the close handshake) is github.com/coder/websocket; this package only
// adds the game's policy on top of it.
package gateway

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/asset/eligibility"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Protocol window the server accepts (common.proto ProtocolVersion; the
// C-line contract: P1 is protocol version 2). Only the protocol version is
// compared; client_build is logged, never refused.
const (
	MinProtocolVersion = uint32(pb.ProtocolVersion_PROTOCOL_VERSION_P1)
	MaxProtocolVersion = uint32(pb.ProtocolVersion_PROTOCOL_VERSION_P1)
)

// ErrUnknownConn is returned by Send for a connection that is not open.
var ErrUnknownConn = errors.New("gateway: unknown or closed connection")

// ErrNotQueued is returned by Send when the envelope could not be queued
// (the connection is closing, or its queue was full and it was dropped).
var ErrNotQueued = errors.New("gateway: envelope not queued")

// TicketRedeemer consumes connection tickets (account.Service).
type TicketRedeemer interface {
	RedeemTicket(ctx context.Context, ticket string) (account.TicketClaims, error)
}

// ConnInfo is the identity a connection is bound to by its ticket. Every
// frame of the connection acts for this character only.
type ConnInfo struct {
	ConnID         string
	AccountID      int64
	CharacterID    int64
	SessionVersion int64
	ClientBuild    string
}

// Config is the gateway's runtime configuration.
type Config struct {
	// AllowedOrigins are the exact Origin values accepted (scheme://host[:port]).
	AllowedOrigins []string
	Net            bind.WorldNet // WORLD-NET-V1
	// CorrectionThreshold is anti_cheat_rules.client_correction_m
	// (bind.AntiCheat.ClientCorrection), sent in the handshake so the client's
	// movement prediction does not keep its own copy (DEC-2026-120②).
	CorrectionThreshold num.Millimetres
	// PathMaxPoints is anti_cheat_rules.path_max_points, the most waypoints
	// a path move intent may carry (DEC-2026-129); 0 means not configured
	// and is sent as "no limit".
	PathMaxPoints uint32
	// SendQueue is the per-connection outbound queue length (runtime
	// configuration, suggested 256); a client that lets it fill is
	// disconnected as too slow.
	SendQueue int
	// WriteTimeout bounds one downstream write; a client that cannot take a
	// message within it is disconnected.
	WriteTimeout time.Duration
	ServerBuild  string
	ConfigHash   string
	// NodeID names this game server process in online leases
	// ("<node_id>:<conn_id>:<session_version>", persist/README.md §6.2).
	NodeID string
	// AntiCheat is govern/anti_cheat_rules: the command-class token buckets
	// (rate_buckets: MOVE and CAST are required in P1) and the 60-second
	// violation window (P1-B08).
	AntiCheat bind.AntiCheat
}

// Deps are the gateway's collaborators.
type Deps struct {
	Tickets TicketRedeemer
	// Router delivers authenticated commands to the map loops (P1-S04).
	Router CommandRouter
	// Sessions is the enter / leave orchestration (P1-S04): a bound
	// connection that ends leaves its map.
	Sessions WorldSessions
	// Leases holds the characters' online leases (P1-B09).
	Leases LeaseStore
	// Characters reads the character row for the joining entity's profile.
	Characters CharacterReader
	// TestAccounts reads the account-level test mark the joining profile
	// carries (P2-B17; persist/accountdb.Store.IsTestAccount).
	TestAccounts eligibility.TestAccounts
	Telemetry    telemetry.Emitter
	Clock        clock.Clock
	Log          log.Logger
}

// Gateway accepts WebSocket connections. It implements port.Downlink.
type Gateway struct {
	cfg     Config
	d       Deps
	rules   rateRules
	tickets TicketRedeemer
	clk     clock.Clock
	log     log.Logger
	origins map[string]bool
	seq     atomic.Uint64
	conns   sync.Map // conn ID → *conn
	// leaving holds closed connections whose character is still leaving
	// the world, so a takeover can wait for them too (P1-B10).
	leaving sync.Map // conn ID → *conn
	// resume keeps closed connections' last seq and recent request IDs for
	// their reconnecting successor (P1-B11).
	resume resumeBook
	stats  Stats
}

// New validates the configuration.
func New(cfg Config, d Deps) (*Gateway, error) {
	if len(cfg.AllowedOrigins) == 0 || cfg.Net.MaxFrameBytes <= 0 || cfg.SendQueue <= 0 || cfg.WriteTimeout <= 0 ||
		cfg.Net.DisconnectTimeout <= 0 || cfg.Net.HeartbeatInterval <= 0 {
		return nil, errors.New("gateway: incomplete configuration")
	}
	if cfg.Net.RequestTimeout <= 0 || cfg.Net.RequestTimeout >= cfg.Net.DisconnectTimeout || cfg.CorrectionThreshold <= 0 {
		return nil, fmt.Errorf("gateway: request timeout %d ms must be in (0, %d) and correction threshold %d mm positive",
			cfg.Net.RequestTimeout, cfg.Net.DisconnectTimeout, cfg.CorrectionThreshold)
	}
	if cfg.Net.MaxMessagesPerSec <= 0 {
		return nil, errors.New("gateway: net.ws_max_msgs_per_s must be positive")
	}
	rules, err := newRateRules(cfg.AntiCheat)
	if err != nil {
		return nil, err
	}
	if cfg.NodeID == "" || strings.Contains(cfg.NodeID, ":") {
		return nil, fmt.Errorf("gateway: node id %q must be non-empty without ':'", cfg.NodeID)
	}
	if d.Tickets == nil || d.Router == nil || d.Sessions == nil || d.Leases == nil || d.Characters == nil ||
		d.TestAccounts == nil || d.Telemetry == nil || d.Clock == nil || d.Log == nil {
		return nil, errors.New("gateway: missing dependency")
	}
	origins := make(map[string]bool, len(cfg.AllowedOrigins))
	for _, o := range cfg.AllowedOrigins {
		origins[normOrigin(o)] = true
	}
	return &Gateway{cfg: cfg, d: d, rules: rules, tickets: d.Tickets, clk: d.Clock, log: d.Log, origins: origins}, nil
}

func normOrigin(o string) string { return strings.ToLower(strings.TrimSuffix(o, "/")) }

// Stats returns the connection metrics.
func (g *Gateway) Stats() *Stats { return &g.stats }

func (g *Gateway) originAllowed(r *http.Request) bool {
	o := r.Header.Get("Origin")
	return o != "" && g.origins[strings.ToLower(o)]
}

var _ port.Downlink = (*Gateway)(nil)

// Send queues a downstream frame on an open connection (port.Downlink). It
// never blocks: a full queue disconnects the client as too slow.
func (g *Gateway) Send(connID port.ConnID, out port.Outbound) error {
	v, ok := g.conns.Load(string(connID))
	if !ok {
		return ErrUnknownConn
	}
	if out.Envelope == nil || !v.(*conn).sendWorld(out.Envelope) {
		return ErrNotQueued
	}
	return nil
}

// Disconnect sends DisconnectNotice{code, detail} and closes the connection
// (port.Downlink). Unknown connections are ignored.
func (g *Gateway) Disconnect(connID port.ConnID, code pb.ErrorCode, detail string) {
	if v, ok := g.conns.Load(string(connID)); ok {
		v.(*conn).disconnect(code, reasonWorld, detail)
	}
}

// ServeHTTP upgrades GET /ws (or wherever it is mounted) to a WebSocket.
// A missing or foreign Origin is refused before the upgrade with the
// AUTH_ORIGIN_REJECTED code; the library performs the RFC 6455 handshake.
func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !g.originAllowed(r) {
		g.stats.disconnect(reasonOrigin)
		g.log.Warn(r.Context(), "security: websocket origin rejected", slog.String("reason", reasonOrigin))
		http.Error(w, pb.ErrorCode_ERROR_CODE_AUTH_ORIGIN_REJECTED.String(), http.StatusForbidden)
		return
	}
	// The exact allow-list above already decided; the library's own check
	// is given the same list as a second line of defence.
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: g.cfg.AllowedOrigins})
	if err != nil {
		g.log.Warn(r.Context(), "websocket upgrade failed", slog.String("error", err.Error()))
		return
	}
	// The gateway enforces net.ws_max_frame_bytes itself so it can send a
	// DisconnectNotice first (conn.readMessage).
	ws.SetReadLimit(-1)
	c := newConn(g, ws, fmt.Sprintf("c%d", g.seq.Add(1)))
	g.conns.Store(c.info.ConnID, c)
	g.stats.Connections.Add(1)
	go c.run()
}

// moveBudget is the handshake's copy of the move budget parameters of
// anti_cheat_rules (P1-S07): the client tunes its prediction with them.
func moveBudget(ac bind.AntiCheat) *pb.MoveBudget {
	return &pb.MoveBudget{ToleranceRatioFp: int64(ac.MoveTolerance), BucketWindowMs: int64(ac.MoveBucketWindow),
		BucketSlackMm: int64(ac.MoveBucketSlack), LagThresholdMs: int64(ac.LagThreshold)}
}
