package assets

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Commands the loop runs itself (P2-A13): a PickupRequest is prechecked by
// the scene and committed drop by drop through port.GroundLoot, not through
// the kernel's SubmitAsset. It still holds a pending mark here, so the
// character's pending count (kill settlement freeze, handoff wait), the
// reconnect view overlay and the pending_cleared rule cover it.

// Begin marks command ac of character c (on connection conn) pending and
// sends the mark. fresh is false when the request is already pending: the
// mark is sent again and nothing else changes.
func (g *Gate) Begin(tick uint64, c port.CharacterID, conn port.ConnID, ac *pb.AssetCommand, receivedMs int64) (fresh bool) {
	st := g.state(c, conn)
	req := ac.GetRequestId()
	if p := st.pend[req]; p != nil {
		g.sendPending(tick, st, req, p.mark)
		return false
	}
	p := newPending(ac, receivedMs)
	st.add(req, p)
	g.sendPending(tick, st, req, p.mark)
	return true
}

// Finish applies the result of a command the loop ran itself and sends it
// to the character: UNKNOWN keeps the mark (a result query settles it);
// any other result clears it and carries the request in pending_cleared.
// A result for a character no longer tracked here is dropped.
func (g *Gate) Finish(tick uint64, c port.CharacterID, res *pb.AssetCommandResult) {
	st := g.chars[c]
	if st == nil {
		return
	}
	req := res.GetRequestId()
	if res.GetResult() == pb.AssetResult_ASSET_RESULT_UNKNOWN {
		if p := st.pend[req]; p != nil {
			p.unknown = true
		}
	} else {
		st.learn(res.GetViews())
		st.clear(req)
		ensureCleared(res, req)
	}
	g.send(st, envelope(tick, req, &pb.Envelope_AssetCommandResult{AssetCommandResult: res}))
}
