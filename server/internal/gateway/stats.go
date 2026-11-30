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
	mu            sync.Mutex
	reasons       map[string]int64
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
