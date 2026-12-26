package cast

import (
	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// forecastScene is the scene the skill tooltip's damage forecast is read
// under: the standard target is a PVE one (SkillDisplay.damage_min/max).
const forecastScene = combat.ScenePVE

// RangeErrors is the number of forecast ranges rules rejected (an invalid
// attack range on the panel); those show 0, 0 until the panel is valid.
func (m *Machine) RangeErrors() uint64 { return m.rangeErrs }

// damageRange is e's forecast range for one direct hit of en from its
// current panel (rules/combat.SkillDamageRange, the one damage pipeline,
// with the row's per-hit terms: field ticks and dots are not a hit).
func (m *Machine) damageRange(e *entity.Entity, en *Entry) (lo, hi int64) {
	lo, hi, err := combat.SkillDamageRange(m.book.combat, e.Stats, forecastScene, en.HitCoefficient, en.HitFlat)
	if err != nil {
		m.rangeErrs++
		return 0, 0
	}
	return lo, hi
}

// displayFor is en's SkillDisplay for e: the shared display when the skill
// deals no direct damage, else a copy carrying e's range (the shared one is
// never written).
func (m *Machine) displayFor(e *entity.Entity, en *Entry) *pb.SkillDisplay {
	lo, hi := m.damageRange(e, en)
	d := withRange(en.Display, lo, hi)
	if conds := m.conditionsOf(e, en.Contract.SkillID); len(conds) > 0 { // P2-C12: the caster's own
		if d == en.Display {
			d = proto.CloneOf(d)
		}
		d.Conditions = conds
	}
	return d
}

func withRange(d *pb.SkillDisplay, lo, hi int64) *pb.SkillDisplay {
	if d.GetDamageMin() == lo && d.GetDamageMax() == hi {
		return d
	}
	out := proto.CloneOf(d)
	out.DamageMin, out.DamageMax = lo, hi
	return out
}

// DamageSync recomputes e's forecast ranges for the skills of view (the
// view last sent) and returns those that changed, with a new view carrying
// them; with no change it returns nil and view itself. view is not
// written (it may still be queued in a frame).
func (m *Machine) DamageSync(e *entity.Entity, view *pb.SelfSkillsChanged) ([]*pb.SkillDamageRange, *pb.SelfSkillsChanged) {
	var ranges []*pb.SkillDamageRange
	var skills []*pb.SkillDisplay
	for i, d := range view.GetSkills() {
		en, ok := m.book.Entry(build.SkillID(d.GetSkillId()))
		if !ok {
			continue
		}
		lo, hi := m.damageRange(e, en)
		if lo == d.GetDamageMin() && hi == d.GetDamageMax() {
			continue
		}
		if skills == nil {
			skills = append([]*pb.SkillDisplay(nil), view.GetSkills()...)
		}
		skills[i] = withRange(en.Display, lo, hi)
		ranges = append(ranges, &pb.SkillDamageRange{SkillId: d.GetSkillId(), DamageMin: lo, DamageMax: hi})
	}
	if ranges == nil {
		return nil, view
	}
	return ranges, &pb.SelfSkillsChanged{Skills: skills, BasicAttackSkillId: view.GetBasicAttackSkillId(),
		ManualId: view.GetManualId(), EquippedSkillIds: view.GetEquippedSkillIds(), UnlockedSkillIds: view.GetUnlockedSkillIds(), ManualSwitch: view.GetManualSwitch(),
		Manuals: view.GetManuals(), SlotUnlockNodes: view.GetSlotUnlockNodes()}
}
