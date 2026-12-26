package scene

import (
	"slices"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Manual and skill bar on the map loop (P2-A09; 02_requirements/04 §2.2,
// 06 §11). SKILL_LOADOUT_SET and MANUAL_SWITCH are asset commands: the
// loop checks the world state (combat, channel, safe zone: the manuals'
// switch_rule.precondition) and the kernel commits the rest
// (domain/loadout). Once one this loop submitted committed, the loop asks
// the world to read the character's loadout (LoadoutConfig.Reload, outside
// the loop) and the answer comes back through LoadoutLoaded: only a newer
// version is applied. Applying it replaces the manual, the bar and the
// switch record, swaps the manual's node passives and tells the player
// SelfSkillsChanged. Nothing here touches a cooldown: 换装、切功法和换技能
// 不能刷新冷却.

// LoadoutConfig wires the manual and the skill bar of a scene.
type LoadoutConfig struct {
	// SafeZone and OutOfCombat are the manuals' switch_rule.precondition
	// (skill/manuals): changes need a safe zone (WORLD_NOT_IN_SAFE_ZONE)
	// and the character out of combat (WORLD_IN_COMBAT). A scene without
	// a LoadoutConfig requires both.
	SafeZone    bool
	OutOfCombat bool
	// Realm prices the next switch for SelfSkillsChanged.manual_switch
	// (rules/realm.ManualSwitchCost), Currency is its currency.
	Realm    realm.Params
	Currency string
	// Reload receives the character whose committed change needs its
	// loadout read, on the loop (it must not block); nil reads nothing.
	Reload func(port.CharacterID)
}

func loadoutOp(op pb.AssetOperation) bool {
	return op == pb.AssetOperation_ASSET_OPERATION_SKILL_LOADOUT_SET ||
		op == pb.AssetOperation_ASSET_OPERATION_MANUAL_SWITCH
}

// loadoutPrecheck is the world precondition of SKILL_LOADOUT_SET and
// MANUAL_SWITCH (handled true): in combat, channelling or outside a safe
// zone they are refused, in that order (04 §2.2: 战斗、风险区域、撤离读条…
// 期间不能换技能或功法).
func (s *Scene) loadoutPrecheck(c port.CharacterID, ac *pb.AssetCommand) (pb.ErrorCode, bool) {
	if !loadoutOp(ac.GetOperation()) {
		return pb.ErrorCode_ERROR_CODE_UNSPECIFIED, false
	}
	e, inMap := s.ents.ByCharacter(c)
	if !inMap {
		return codeOutOfRange, true
	}
	combat, safe := true, true
	if lc := s.cfg.Loadout; lc != nil {
		combat, safe = lc.OutOfCombat, lc.SafeZone
	}
	switch {
	case combat && s.InCombat(e):
		return pb.ErrorCode_ERROR_CODE_WORLD_IN_COMBAT, true
	case s.channeling(e):
		return pb.ErrorCode_ERROR_CODE_WORLD_CHANNELING, true
	case safe && !s.InSafeZone(e.Move.Pos()):
		return pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_SAFE_ZONE, true
	}
	return pb.ErrorCode_ERROR_CODE_UNSPECIFIED, true
}

// loadoutCommitted asks for the loadout after a committed change and
// reports whether ac was one.
func (s *Scene) loadoutCommitted(c port.CharacterID, ac *pb.AssetCommand) bool {
	if !loadoutOp(ac.GetOperation()) {
		return false
	}
	if s.cfg.Loadout != nil && s.cfg.Loadout.Reload != nil {
		s.cfg.Loadout.Reload(c)
	}
	return true
}

// LoadoutLoaded applies a character's committed loadout read from the
// database when it is newer than the one the loop holds. A failed read, a
// character with no saved loadout, the same or an older version, or a
// character no longer here change nothing.
func (s *Scene) LoadoutLoaded(t zone.Tick, c port.CharacterID, l port.SavedLoadout, err error) {
	s.begin(t)
	e, ok := s.ents.ByCharacter(c)
	if !ok || err != nil || !l.Found || (e.Skills.LoadoutSaved && l.Version <= e.Skills.LoadoutVersion) {
		return
	}
	PutSaved(&e.Skills, l)
	s.skillsChanged(t, e)
}

// PutSaved puts a committed loadout into lo (the world does it on a join,
// before the character reaches a loop).
func PutSaved(lo *entity.Loadout, l port.SavedLoadout) {
	lo.Manual, lo.Bar, lo.Switch = l.Manual, slices.Clone(l.Bar), l.Switch
	lo.LoadoutVersion, lo.LoadoutSaved = l.Version, true
}

// manualSwitch is e's SelfSkillsChanged.manual_switch: the absolute end of
// the cooldown and what the next switch costs once it is over (the price
// of the current realm, free for the first trial and the first switch
// after a major breakthrough); nil without a LoadoutConfig.
func (s *Scene) manualSwitch(e *entity.Entity) *pb.ManualSwitchState {
	lc := s.cfg.Loadout
	if lc == nil || s.cfg.Skills == nil {
		return nil
	}
	st := e.Skills.Switch
	out := &pb.ManualSwitchState{CurrencyId: lc.Currency}
	if !st.CooldownUntil.IsZero() {
		out.ReadyAtUnixMs = st.CooldownUntil.UnixMilli()
	}
	if n, ok := skill.ManualUnlockNode(s.cfg.Skills.Book().Skill(), e.Skills.Class, e.Skills.Manual); ok {
		out.UnlockNode = uint32(n)
	}
	// Priced at the end of the cooldown: the price itself does not depend on the time.
	if res, err := realm.ManualSwitchCost(lc.Realm, st, e.Skills.Node, st.CooldownUntil); err == nil {
		out.NextCost, out.NextFree = res.Cost, res.Free
	}
	return out
}
