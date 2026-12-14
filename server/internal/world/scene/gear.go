package scene

import (
	"errors"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Equipment on the map loop (P2-B07; docs/architecture/combat-and-items.md
// §3, §4 rule I2). The asset kernel commits an equip or unequip; once it
// committed one this loop submitted, the loop asks the world to read the
// character's gear from the database (GearConfig.Reload, outside the loop)
// and the answer comes back through GearLoaded. Gear carries the equipped
// container's version: only a newer one is applied, so the same snapshot
// delivered twice adds nothing. Applying it replaces every equipment
// provider, recomputes the panel at once (whole, never += or -=) and pushes
// one AttributesSync. A character entering the world brings its gear in its
// loadout (read before the join), and it is in the panel before the saved
// HP is restored.
//
// Item comparison (ItemCompareRequest 1006 → ItemCompareReply 1106): the
// world reads the piece outside the loop (GearConfig.Compare), Compared
// answers on the loop: for each equip slot the piece may go to, the change
// of every stat between the current panel and the panel with the piece in
// that slot, aggregated the same way the swap would (CORE-004).

// GearConfig wires the equipment of a scene.
type GearConfig struct {
	// Items are the item parameters the pieces' sources are derived with.
	Items item.Params
	// EquipInCombat lets equip changes through in the combat state
	// (pk/scene_rules equip_change_in_combat; test ranges): false refuses
	// them with WORLD_IN_COMBAT (DEC-2026-054).
	EquipInCombat bool
	// Reload receives the character whose committed equip change needs
	// its gear read, on the loop (it must not block); nil reads nothing.
	Reload func(port.CharacterID)
	// Compare receives the comparison requests, on the loop (it must not
	// block); nil answers NOT_IMPLEMENTED.
	Compare func(CompareRequest)
}

// CompareRequest is an item comparison handed out of the loop.
type CompareRequest struct {
	Character port.CharacterID
	RequestID string
	ItemID    string
}

// gearPrecheck is the combat-state column of the precheck table for equip
// and unequip (DEC-2026-054); other commands pass.
func (s *Scene) gearPrecheck(c port.CharacterID, ac *pb.AssetCommand) (pb.ErrorCode, bool) {
	switch ac.GetOperation() {
	case pb.AssetOperation_ASSET_OPERATION_ITEM_EQUIP, pb.AssetOperation_ASSET_OPERATION_ITEM_UNEQUIP:
	default:
		return pb.ErrorCode_ERROR_CODE_UNSPECIFIED, false
	}
	e, inMap := s.ents.ByCharacter(c)
	switch {
	case !inMap:
		return codeOutOfRange, true
	case s.InCombat(e) && (s.cfg.Gear == nil || !s.cfg.Gear.EquipInCombat):
		return pb.ErrorCode_ERROR_CODE_WORLD_IN_COMBAT, true
	}
	return pb.ErrorCode_ERROR_CODE_UNSPECIFIED, true
}

// gearCommitted asks for the gear after a committed equip change and
// reports whether ac was one.
func (s *Scene) gearCommitted(c port.CharacterID, ac *pb.AssetCommand) bool {
	switch ac.GetOperation() {
	case pb.AssetOperation_ASSET_OPERATION_ITEM_EQUIP, pb.AssetOperation_ASSET_OPERATION_ITEM_UNEQUIP:
	default:
		return false
	}
	if s.cfg.Gear != nil && s.cfg.Gear.Reload != nil {
		s.cfg.Gear.Reload(c)
	}
	return true
}

// putGear makes the entity's equipment providers the gear's pieces.
func (s *Scene) putGear(e *entity.Entity, g port.Gear) {
	if s.cfg.Gear == nil {
		return
	}
	attrs.PutGear(e, s.cfg.Gear.Items, g)
}

// GearLoaded applies a character's gear read from the database when it is
// newer than the one the loop holds: the providers are replaced, the panel
// is recomputed now and AttributesSync goes out with this tick. A failed
// read, an older or the same version, or a character no longer here change
// nothing (the next committed change or entering the world reads again).
func (s *Scene) GearLoaded(t zone.Tick, c port.CharacterID, g port.Gear, err error) {
	s.begin(t)
	e, ok := s.ents.ByCharacter(c)
	if !ok || err != nil || s.cfg.Gear == nil {
		return
	}
	if e.Skills.GearLoaded && g.Version <= e.Skills.Gear.Version {
		return
	}
	e.Skills.Gear, e.Skills.GearLoaded = g, true
	s.putGear(e, g)
	s.refreshNow(t, e)
}

// refreshNow recomputes one player's stale panel and tells it, as the
// tick's refresh would.
func (s *Scene) refreshNow(t zone.Tick, e *entity.Entity) {
	if s.attrs == nil || !e.Attrs.Dirty() {
		return
	}
	old := e.Stats.Values
	if _, err := s.attrs.Refresh(e); err != nil {
		s.attrErrs++
		return
	}
	if e.Kind == entity.Player {
		s.attrSync(t, e, &old)
		s.skillDamageSync(t, e)
	}
}

// compareCommand handles ItemCompareRequest; it reports whether cmd was one.
func (s *Scene) compareCommand(t zone.Tick, cmd *port.Command, e *entity.Entity) bool {
	in := cmd.Envelope.GetItemCompareRequest()
	if in == nil {
		return false
	}
	switch {
	case s.cfg.Gear == nil || s.cfg.Gear.Compare == nil:
		s.reply(t, cmd, e, pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED)
	case in.GetItemId() == "":
		s.reply(t, cmd, e, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT)
	default:
		s.cfg.Gear.Compare(CompareRequest{Character: e.Character, RequestID: cmd.Envelope.GetRequestId(), ItemID: in.GetItemId()})
	}
	return true
}

// Compared answers comparison q on the loop with the piece the world read
// (or the failure's code as an ErrorReply). A player no longer here gets
// nothing.
func (s *Scene) Compared(t zone.Tick, q CompareRequest, p port.GearPiece, code pb.ErrorCode) {
	s.begin(t)
	e, ok := s.ents.ByCharacter(q.Character)
	if !ok {
		return
	}
	if code == pb.ErrorCode_ERROR_CODE_UNSPECIFIED && (s.cfg.Gear == nil || s.attrs == nil) {
		code = pb.ErrorCode_ERROR_CODE_UNAVAILABLE
	}
	var rep *pb.ItemCompareReply
	if code == pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		rep, code = s.compare(e, q.ItemID, p)
	}
	if code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		s.replyID(t, e, q.RequestID, code)
		return
	}
	if s.cfg.Downlink != nil && e.Conn != "" {
		s.sendLogged(e.Character, e.Conn, q.RequestID, "item compare not sent", &pb.Envelope{RequestId: q.RequestID,
			ServerTick: t.Seq, Payload: &pb.Envelope_ItemCompareReply{ItemCompareReply: rep}})
	}
}

// compare builds the reply for piece p, or a failure code.
func (s *Scene) compare(e *entity.Entity, itemID string, p port.GearPiece) (*pb.ItemCompareReply, pb.ErrorCode) {
	items := s.cfg.Gear.Items
	rep := &pb.ItemCompareReply{ItemId: itemID, PanelVersion: e.Stats.PanelVersion}
	in := p.Input
	if err := item.WearCheck(items, in.TemplateID, in.ItemLevel, e.Skills.Class, e.Skills.Node); err != nil {
		rep.BlockErrorCode = pb.ErrorCode_ERROR_CODE_EQUIP_REQUIREMENT_UNMET
		if errors.Is(err, item.ErrUnknown) {
			rep.BlockErrorCode = pb.ErrorCode_ERROR_CODE_EQUIP_SLOT_MISMATCH
		}
		return rep, pb.ErrorCode_ERROR_CODE_UNSPECIFIED
	}
	slots, err := item.EquipSlots(items, in.TemplateID)
	if err != nil {
		return nil, pb.ErrorCode_ERROR_CODE_INTERNAL
	}
	rep.Equippable = true
	for _, slot := range slots {
		en, err := s.compareSlot(e, slot, p)
		if err != nil {
			s.attrErrs++
			return nil, pb.ErrorCode_ERROR_CODE_INTERNAL
		}
		rep.Entries = append(rep.Entries, en)
	}
	return rep, pb.ErrorCode_ERROR_CODE_UNSPECIFIED
}

// compareSlot is the entry for p in slot: the preview with p there against
// the current panel.
func (s *Scene) compareSlot(e *entity.Entity, slot string, p port.GearPiece) (*pb.ItemCompareEntry, error) {
	p.EquipSlot = slot
	next, err := s.attrs.Preview(e, attrs.Equipment{Params: s.cfg.Gear.Items, Piece: p})
	if err != nil {
		return nil, err
	}
	en := &pb.ItemCompareEntry{EquipSlot: slot}
	for _, w := range e.Skills.Gear.Pieces {
		if w.EquipSlot == slot {
			en.EquippedInstanceId = w.InstanceID
		}
	}
	up, down := false, false
	for i, id := range attr.AllStats() {
		d := next.Values[i] - e.Stats.Values[i]
		if d == 0 {
			continue
		}
		up, down = up || d > 0, down || d < 0
		en.Deltas = append(en.Deltas, &pb.StatEntry{StatId: string(id), Value: d})
	}
	en.Verdict = verdict(en.EquippedInstanceId == "", up, down)
	return en, nil
}

// verdict judges a comparison by the signs of its changes: the design gives
// no combat power measure to weigh them (reported with P2-B07).
func verdict(empty, up, down bool) pb.CompareVerdict {
	switch {
	case empty:
		return pb.CompareVerdict_COMPARE_VERDICT_EMPTY_SLOT
	case up && down:
		return pb.CompareVerdict_COMPARE_VERDICT_MIXED
	case up:
		return pb.CompareVerdict_COMPARE_VERDICT_BETTER
	case down:
		return pb.CompareVerdict_COMPARE_VERDICT_WORSE
	}
	return pb.CompareVerdict_COMPARE_VERDICT_EQUAL
}
