package scene

import (
	"testing"
	"time"
)

// Every per-drop kernel request carries the request's hand-out time
// (pickup stage latency, 总指挥 2026-12-31).
func TestPickupRequestsCarryTheHandOutTime(t *testing.T) {
	at := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	q := PickupRequest{Character: 9, RequestID: "q", Drops: []int64{1, 2}, HandedAt: at}
	for _, r := range q.Requests() {
		if !r.HandedAt.Equal(at) {
			t.Errorf("drop %d handed at %v", r.DropID, r.HandedAt)
		}
	}
}
