package assets

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Orphaned uses (ISS-275① 补充). A character that leaves the loop drops
// its marks and the replies still on their way for it (Forget). A use the
// scene must still learn the outcome of — a 归营符 that was spent, or not,
// while its player disconnected — is watched before the character is
// forgotten: its kernel answer then runs the orphan hook once on the loop
// instead of being dropped. The hook gets the answer as it came: SUCCESS
// (consumed), a refusal (nothing consumed), or UNKNOWN (the kernel could
// not tell; the outcome is the database's).

// OrphanFunc is the hook run for the answer to a watched command.
type OrphanFunc func(c port.CharacterID, ac *pb.AssetCommand, res *pb.AssetCommandResult)

// SetOrphaned installs the orphan hook (the scene that owns the gate).
// Call it on the loop, before the first command.
func (g *Gate) SetOrphaned(fn OrphanFunc) { g.orphaned = fn }

// orphanKey names a watched command: the character, the generation it
// was submitted under and its request ID.
type orphanKey struct {
	char port.CharacterID
	gen  uint64
	req  string
}

// Watch keeps the character's in-flight command req watched past Forget
// (call it before). Nothing happens when req is not in flight.
func (g *Gate) Watch(c port.CharacterID, req string) {
	st := g.chars[c]
	if st == nil || st.pend[req] == nil {
		return
	}
	if g.orphans == nil {
		g.orphans = map[orphanKey]*pending{}
	}
	g.orphans[orphanKey{char: c, gen: st.gen, req: req}] = st.pend[req]
}

// applyOrphan runs the orphan hook for a command answer r of a character
// that left, once, when the command was watched. A stored result older
// than the submission (a resend's) is not this submission's outcome.
func (g *Gate) applyOrphan(r *reply) {
	k := orphanKey{char: r.char, gen: r.gen, req: r.requestID}
	p := g.orphans[k]
	if r.kind != replyCommand || p == nil {
		return
	}
	delete(g.orphans, k)
	res := r.body.Result
	if res == nil {
		res = &pb.AssetCommandResult{RequestId: r.requestID, Result: pb.AssetResult_ASSET_RESULT_UNKNOWN}
	}
	if at := res.GetCommittedAtUnixMs(); at != 0 && at < p.mark.GetSinceUnixMs() {
		return
	}
	if g.orphaned != nil {
		g.orphaned(r.char, p.cmd, res)
	}
}
