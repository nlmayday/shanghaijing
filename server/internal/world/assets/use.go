package assets

import (
	"slices"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Item use (P2-A16). The loop checks a use (cooldown, the world state)
// before the kernel consumes anything, so it needs the used item's
// template: the gate keeps, per character, the template of every stack and
// instance the views it relays name (a full view replaces the table,
// results and refreshes add and remove). It is a lookup aid, not an asset
// fact: the kernel still checks the item against the database. Once the
// kernel commits an ITEM_USE this loop submitted, the used hook runs once
// on the loop with the template as it was before the commit; the effect
// is the hook's (the scene).

// UsedFunc is the hook run for each committed ITEM_USE.
type UsedFunc func(c port.CharacterID, ac *pb.AssetCommand, template string)

// SetUsed installs the used hook (the scene that owns the gate). Call it
// on the loop, before the first command.
func (g *Gate) SetUsed(fn UsedFunc) { g.used = fn }

// CommittedFunc is the hook run for each committed command other than
// ITEM_USE that this loop submitted, with the kernel's result (its grants
// carry what the command committed, such as quest cultivation).
type CommittedFunc func(c port.CharacterID, ac *pb.AssetCommand, res *pb.AssetCommandResult)

// SetCommitted installs the committed hook (the scene that owns the
// gate). Call it on the loop, before the first command.
func (g *Gate) SetCommitted(fn CommittedFunc) { g.committed = fn }

// TemplateOf is the template of the character's item id as the relayed
// views last named it.
func (g *Gate) TemplateOf(c port.CharacterID, id string) (string, bool) {
	st := g.chars[c]
	if st == nil {
		return "", false
	}
	tp, ok := st.items[id]
	return tp, ok
}

// PendingUse reports an ITEM_USE of the character still in flight: uses
// are taken one at a time so a cooldown starts before the next is checked.
func (g *Gate) PendingUse(c port.CharacterID) bool {
	st := g.chars[c]
	if st == nil {
		return false
	}
	for _, p := range st.pend {
		if p.mark.GetOperation() == pb.AssetOperation_ASSET_OPERATION_ITEM_USE {
			return true
		}
	}
	return false
}

// learn records the templates a relayed view names.
func (st *charState) learn(v *pb.AssetViewSync) {
	if v == nil {
		return
	}
	if st.items == nil || v.GetFull() && slices.Contains(v.GetKindsIncluded(), pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS) {
		st.items = map[string]string{}
	}
	for _, s := range v.GetStacks() {
		st.items[s.GetStackId()] = s.GetTemplateId()
	}
	for _, it := range v.GetItems() {
		st.items[it.GetInstanceId()] = it.GetTemplateId()
	}
	for _, id := range v.GetRemovedItemIds() {
		delete(st.items, id)
	}
}

// settled runs the used hook for a committed ITEM_USE that was pending on
// this loop (p) and is not a stored result answered again for a resend:
// a result committed before the resend arrived.
// Other committed commands run the committed hook (P2-A15: a teleport
// lands only after its fee and position committed).
func (g *Gate) settled(c port.CharacterID, st *charState, p *pending, res *pb.AssetCommandResult) {
	if p == nil || p.cmd == nil || res.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		return
	}
	if at := res.GetCommittedAtUnixMs(); at != 0 && at < p.mark.GetSinceUnixMs() {
		return
	}
	if p.cmd.GetOperation() != pb.AssetOperation_ASSET_OPERATION_ITEM_USE {
		if g.committed != nil {
			g.committed(c, p.cmd, res)
		}
		return
	}
	if g.used == nil {
		return
	}
	tp, ok := st.items[p.cmd.GetItemUse().GetItemId()]
	if !ok {
		return
	}
	g.used(c, p.cmd, tp)
}
