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
)

// Stats are the gateway's connection metrics (NFR-OBS-002): open
// connections, bytes received and sent, and disconnects by reason.
type Stats struct {
	Connections atomic.Int64
	BytesIn     atomic.Int64
	BytesOut    atomic.Int64
	mu          sync.Mutex
	reasons     map[string]int64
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
