package assets

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Taken commands (P2-A16 归营符; P2 README: the talisman is consumed when
// its channel completes, 24 §6: a failure charges nothing). The owning
// scene may take a command before anything is marked or submitted: the
// gate then keeps nothing of it. The scene later releases it (submitted as
// received at the release, through the world precheck) or drops it
// (refused through the kernel, so nothing is consumed and a resend or a
// result query gets the stored refusal).

// DeferFunc is offered every new asset command first. taken reports that
// the scene owns it now; a non-zero code (with taken) refuses it.
type DeferFunc func(tick uint64, c port.CharacterID, ac *pb.AssetCommand) (taken bool, code pb.ErrorCode)

// SetDefer installs the defer hook (the scene that owns the gate). Call it
// on the loop, before the first command.
func (g *Gate) SetDefer(fn DeferFunc) { g.deferred = fn }

// Release submits a command the scene took, received at receivedMs.
func (g *Gate) Release(tick uint64, c port.CharacterID, ac *pb.AssetCommand, receivedMs int64) {
	g.submit(tick, takenCmd(c, ac, receivedMs), g.state(c, ""), ac)
}

// Drop refuses a command the scene took with code.
func (g *Gate) Drop(tick uint64, c port.CharacterID, ac *pb.AssetCommand, receivedMs int64, code pb.ErrorCode) {
	g.reject(tick, takenCmd(c, ac, receivedMs), g.state(c, ""), ac, code)
}

// taken offers cmd to the defer hook and reports whether the scene took
// it; a refusal goes to the kernel.
func (g *Gate) taken(tick uint64, cmd *port.Command, st *charState, ac *pb.AssetCommand) bool {
	if g.deferred == nil {
		return false
	}
	took, code := g.deferred(tick, cmd.Character, ac)
	if took && code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		g.reject(tick, cmd, st, ac, code)
	}
	return took
}

func takenCmd(c port.CharacterID, ac *pb.AssetCommand, receivedMs int64) *port.Command {
	return &port.Command{Character: c, ReceivedUnixMs: receivedMs,
		Envelope: &pb.Envelope{RequestId: ac.GetRequestId(), Payload: &pb.Envelope_AssetCommand{AssetCommand: ac}}}
}
