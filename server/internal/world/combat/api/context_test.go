package api

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// stubContext is an empty Context: it proves the interface is implementable
// without world internals and records the generic-settlement call.
type stubContext struct {
	settled []EntityID
	fail    error
}

var _ Context = (*stubContext)(nil)

func (*stubContext) Now() num.Millis                                  { return 0 }
func (*stubContext) Self() EntityID                                   { return 1 }
func (*stubContext) Position(EntityID) (Vec2, bool)                   { return Vec2{}, false }
func (*stubContext) Alive(EntityID) bool                              { return false }
func (*stubContext) Stacks(EntityID, StatusID) int                    { return 0 }
func (*stubContext) HasTag(EntityID, Tag) bool                        { return false }
func (*stubContext) Skill(SkillID) (SkillDef, bool)                   { return SkillDef{}, false }
func (*stubContext) Effect(EffectID) (EffectDef, bool)                { return EffectDef{}, false }
func (*stubContext) Targets(_ TargetQuery, buf []EntityID) []EntityID { return buf }
func (c *stubContext) SettleDefault(t EntityID, _ ...HitMod) (DamageReport, error) {
	c.settled = append(c.settled, t)
	return DamageReport{Target: t}, c.fail
}
func (*stubContext) Damage(DamageSpec) (DamageReport, error)         { return DamageReport{}, nil }
func (*stubContext) Shield(ShieldSpec) (ShieldReport, error)         { return ShieldReport{}, nil }
func (*stubContext) Heal(HealSpec) (HealReport, error)               { return HealReport{}, nil }
func (*stubContext) ApplyEffect(EffectSpec) error                    { return nil }
func (*stubContext) RemoveStatus(EntityID, StatusID) (bool, error)   { return false, nil }
func (*stubContext) RemoveOwnStatus(EntityID, StatusID) (int, error) { return 0, nil }
func (*stubContext) AddSchoolResource(EntityID, StatusID, int) (int, error) {
	return 0, nil
}
func (*stubContext) HitCount(EffectID, EntityID) int                { return 0 }
func (*stubContext) IncHitCount(EffectID, EntityID) (int, error)    { return 0, nil }
func (*stubContext) ResetHitCount(EffectID, EntityID)               {}
func (*stubContext) CountComplete(EffectID, EntityID) bool          { return true }
func (*stubContext) HasEffect(EntityID, EffectID) bool              { return false }
func (*stubContext) RefreshStatus(EntityID, StatusID) (bool, error) { return false, nil }
func (*stubContext) ReduceCooldown(SkillID, num.Millis) (num.Millis, error) {
	return 0, nil
}
func (*stubContext) Displace(DisplaceSpec) (DisplaceResult, error) {
	return DisplaceResult{}, ErrDestinationBlocked
}
func (*stubContext) SpawnZone(ZoneSpec) (ZoneID, error)  { return 0, nil }
func (*stubContext) AddThreat(EntityID, EntityID, int64) {}
func (*stubContext) HP(EntityID) (int64, int64, bool)    { return 0, 0, false }
func (*stubContext) AddFixedThreat(EntityID, EntityID, EffectID) (int64, error) {
	return 0, nil
}
func (*stubContext) Threat(EntityID, EntityID) int64      { return 0 }
func (*stubContext) FollowUp(EntityID, num.Millis) error  { return nil }
func (*stubContext) Emit(Event)                           {}
func (*stubContext) SettleDot(DotSettleSpec) (int, error) { return 0, nil }

// BaseSkill's hit timing is the generic settlement; its errors fail the
// cast.
func TestBaseSkillOnHitSettlesDefault(t *testing.T) {
	ctx := &stubContext{}
	if err := (BaseSkill{}).OnHit(ctx, Cast{}, 7); err != nil {
		t.Fatalf("OnHit: %v", err)
	}
	if len(ctx.settled) != 1 || ctx.settled[0] != 7 {
		t.Fatalf("settled %v, want [7]", ctx.settled)
	}
	boom := errors.New("boom")
	ctx.fail = boom
	if err := (BaseSkill{}).OnHit(ctx, Cast{}, 8); !errors.Is(err, boom) {
		t.Fatalf("OnHit error = %v, want wrapped boom", err)
	}
}
