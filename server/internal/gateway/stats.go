package gateway

import (
	"sync"
	"sync/atomic"
)

// Disconnect reasons recorded in the metrics and logs.
const (
	reasonOrigin       = "origin_rejected"
	reasonTicket       = "ticket_refused"
	reasonVersion      = "version_incompatible"
	reasonTooLarge     = "frame_too_large"
	reasonBadEnvelope  = "invalid_envelope"
	reasonProtocol     = "protocol_violation"
	reasonRebind       = "rebind_attempt"
	reasonSlow         = "send_queue_full"
	reasonPeerClosed   = "peer_closed"
	reasonPeerGone     = "peer_gone"
	reasonWriteTimeout = "write_timeout"
	reasonWorld        = "world_disconnect"    // the world asked (port.Downlink.Disconnect)
	reasonHeartbeat    = "heartbeat_lost"      // no upstream for net.disconnect_timeout_ms
	reasonRateTotal    = "rate_total_exceeded" // over net.ws_max_msgs_per_s
	reasonRateAbuse    = "rate_abuse"          // rate_violation_window reached
	reasonLeaseLost    = "lease_lost"          // the online lease is held by another connection
	reasonTakeover     = "session_taken_over"  // a newer session of the account took over (P1-B10)
	reasonReplaced     = "replaced"            // a newer connection of the same session entered (P1-B11)
)

// Stats are the gateway's connection metrics (NFR-OBS-002): open
// connections, bytes received and sent, and disconnects by reason.
type Stats struct {
	Connections atomic.Int64
	BytesIn     atomic.Int64
	BytesOut    atomic.Int64
	// SeqDropped counts upstream frames dropped for a repeated or
	// backwards seq (P1-B08).
	SeqDropped atomic.Int64
	// RateLimited counts command-class bucket hits (dropped or rejected).
	RateLimited atomic.Int64
	// Undeliverable counts commands the world refused (not in map, busy).
	Undeliverable atomic.Int64
	// Reconnects counts handshakes naming a previous connection (P1-B11,
	// NFR-OBS-002); ReconnectsCompleted those finished by the client's
	// ResumeAck, ReconnectMsTotal their summed duration from handshake to
	// ResumeAck; ResumeDuplicates resent commands dropped as already
	// delivered by the previous connection.
	Reconnects          atomic.Int64
	ReconnectsCompleted atomic.Int64
	ReconnectMsTotal    atomic.Int64
	ResumeDuplicates    atomic.Int64
	mu                  sync.Mutex
	reasons             map[string]int64
	reconnectFails      map[string]int64
}

func (s *Stats) reconnectFailed(code string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.reconnectFails == nil {
		s.reconnectFails = map[string]int64{}
	}
	s.reconnectFails[code]++
}

// ReconnectFailures returns a copy of the refused reconnects by error code.
func (s *Stats) ReconnectFailures() map[string]int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]int64, len(s.reconnectFails))
	for k, v := range s.reconnectFails {
		out[k] = v
	}
	return out
}

func (s *Stats) disconnect(reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.reasons == nil {
		s.reasons = map[string]int64{}
	}
	s.reasons[reason]++
}

// Disconnects returns a copy of the disconnect counts by reason.
func (s *Stats) Disconnects() map[string]int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]int64, len(s.reasons))
	for k, v := range s.reasons {
		out[k] = v
	}
	return out
}
