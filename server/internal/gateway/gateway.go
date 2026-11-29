// Package gateway is the WebSocket entry of the game server (P1-B07):
// Origin allow-list, the opening handshake with a one-time connection
// ticket, frame-size limit, Protobuf envelope decoding, the protocol
// version window, per-connection read and write goroutines with a bounded
// send queue, and connection metrics. Sequencing, heartbeats, rate limits
// and command delivery to the map loops arrive with P1-B08 on the P1-S04
// interfaces.
package gateway

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

// Protocol window the server accepts (common.proto ProtocolVersion; the
// C-line contract: P1 is protocol version 2). Only the protocol version is
// compared; client_build is logged, never refused.
const (
	MinProtocolVersion = uint32(pb.ProtocolVersion_PROTOCOL_VERSION_P1)
	MaxProtocolVersion = uint32(pb.ProtocolVersion_PROTOCOL_VERSION_P1)
)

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
	// SendQueue is the per-connection outbound queue length; a client that
	// lets it fill is disconnected as too slow.
	SendQueue   int
	ServerBuild string
	ConfigHash  string
	// OnEnvelope receives each decoded upstream envelope after the
	// handshake, with the connection's identity. P1-B08 replaces it with
	// command delivery to the map loops.
	OnEnvelope func(ConnInfo, *pb.Envelope)
}

// Gateway accepts WebSocket connections.
type Gateway struct {
	cfg     Config
	tickets TicketRedeemer
	clk     clock.Clock
	log     log.Logger
	origins map[string]bool
	seq     atomic.Uint64
	stats   Stats
}

// New validates the configuration.
func New(cfg Config, tickets TicketRedeemer, clk clock.Clock, logger log.Logger) (*Gateway, error) {
	if len(cfg.AllowedOrigins) == 0 || cfg.Net.MaxFrameBytes <= 0 || cfg.SendQueue <= 0 ||
		cfg.Net.DisconnectTimeout <= 0 || cfg.Net.HeartbeatInterval <= 0 {
		return nil, errors.New("gateway: incomplete configuration")
	}
	if tickets == nil || clk == nil || logger == nil {
		return nil, errors.New("gateway: missing dependency")
	}
	if cfg.OnEnvelope == nil {
		cfg.OnEnvelope = func(ConnInfo, *pb.Envelope) {}
	}
	origins := make(map[string]bool, len(cfg.AllowedOrigins))
	for _, o := range cfg.AllowedOrigins {
		origins[strings.ToLower(strings.TrimSuffix(o, "/"))] = true
	}
	return &Gateway{cfg: cfg, tickets: tickets, clk: clk, log: logger, origins: origins}, nil
}

// Stats returns the connection metrics.
func (g *Gateway) Stats() *Stats { return &g.stats }

func (g *Gateway) originAllowed(r *http.Request) bool {
	o := r.Header.Get("Origin")
	return o != "" && g.origins[strings.ToLower(o)]
}

// ServeHTTP upgrades GET /ws (or wherever it is mounted) to a WebSocket.
// A missing or foreign Origin is refused before the upgrade.
func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !g.originAllowed(r) {
		g.stats.disconnect(reasonOrigin)
		g.log.Warn(r.Context(), "security: websocket origin rejected", slog.String("reason", reasonOrigin))
		http.Error(w, pb.ErrorCode_ERROR_CODE_AUTH_ORIGIN_REJECTED.String(), http.StatusForbidden)
		return
	}
	key, ok := validUpgrade(r)
	if !ok {
		http.Error(w, "websocket upgrade required", http.StatusBadRequest)
		return
	}
	nc, rw, err := upgrade(w, key)
	if err != nil {
		g.log.Warn(r.Context(), "websocket upgrade failed", slog.String("error", err.Error()))
		return
	}
	c := newConn(g, nc, rw.Reader, fmt.Sprintf("c%d", g.seq.Add(1)))
	g.stats.Connections.Add(1)
	go c.run()
}
