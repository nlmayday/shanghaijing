package cast_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

func displayOf(ds []*pb.SkillDisplay, id string) *pb.SkillDisplay {
	for _, d := range ds {
		if d.GetSkillId() == id {
			return d
		}
	}
	return nil
}

func armed(c *entity.Entity, lo, hi int64) {
	set(c, attr.StatAtkMin, lo)
	set(c, attr.StatAtkMax, hi)
	set(c, attr.StatCritChance, 1000)
	set(c, attr.StatCritMult, 15000)
}

// 技能详情: the configuration half of SkillDisplay 15–18 comes from the skill
// row (desc_key, effect_summary_key) and its contract (damage_type,
// windup_ms).
func TestDisplayDetailFromConfig(t *testing.T) {
	m := cast.New(book(t), debugOn)
	w, c, _ := rig(t, 5, "qmj_a1", "qmj_s1")
	ds := m.Displays(w, c)
	d := displayOf(ds, "qmj_a1")
	if d.GetDescriptionKey() != "loc.skill.qmj_a1.desc" || d.GetEffectSummaryKey() != "loc.skill.qmj_a1.effect" ||
		d.GetDamageType() != "DIRECT" || d.GetWindupMs() != 250 {
		t.Errorf("qmj_a1 detail %v", d)
	}
	if q := displayOf(ds, "qmj_q2"); q.GetDamageType() != "PERSISTENT" || q.GetWindupMs() != 800 || q.GetEffectSummaryKey() != "loc.skill.qmj_q2.effect" {
		t.Errorf("qmj_q2 detail %v", q)
	}
}

// The forecast range is the caster's own: rules.SkillDamageRange on its
// current panel under PVE; a skill dealing no direct damage shows 0, 0; the
// book's shared display is never written.
func TestDisplayDamageRange(t *testing.T) {
	bk := book(t)
	m := cast.New(bk, debugOn)
	w, c, _ := rig(t, 5, "qmj_a1", "qmj_s1")
	armed(c, 100, 150)
	ds := m.Displays(w, c)
	en, _ := bk.Entry("qmj_a1")
	lo, hi, err := combat.SkillDamageRange(bk.Combat(), c.Stats, combat.ScenePVE, en.HitCoefficient, en.HitFlat)
	if err != nil {
		t.Fatal(err)
	}
	if d := displayOf(ds, "qmj_a1"); lo == 0 || hi <= lo || d.GetDamageMin() != lo || d.GetDamageMax() != hi {
		t.Fatalf("qmj_a1 range [%d, %d], want [%d, %d]", d.GetDamageMin(), d.GetDamageMax(), lo, hi)
	}
	if q := displayOf(ds, "qmj_q2"); q.GetDamageMin() != 0 || q.GetDamageMax() != 0 {
		t.Errorf("qmj_q2 (no direct damage) range [%d, %d]", q.GetDamageMin(), q.GetDamageMax())
	}
	if en.Display.GetDamageMin() != 0 || en.Display.GetDamageMax() != 0 {
		t.Errorf("shared display written: %v", en.Display)
	}
}

// DamageSync lists only the skills whose range changed against the view
// last sent, and returns a new view carrying them; the old view is kept.
func TestDamageSync(t *testing.T) {
	m := cast.New(book(t), debugOn)
	w, c, _ := rig(t, 5, "qmj_a1", "qmj_s1")
	armed(c, 100, 150)
	view := &pb.SelfSkillsChanged{Skills: m.Displays(w, c)}
	if got, next := m.DamageSync(c, view); len(got) != 0 || next != view {
		t.Fatalf("unchanged panel: ranges %v", got)
	}
	armed(c, 200, 260)
	got, next := m.DamageSync(c, view)
	if len(got) == 0 || next == view {
		t.Fatal("attack raised: no ranges")
	}
	for _, r := range got {
		old, now := displayOf(view.Skills, r.GetSkillId()), displayOf(next.Skills, r.GetSkillId())
		if r.GetDamageMin() <= old.GetDamageMin() || r.GetDamageMax() <= old.GetDamageMax() ||
			now.GetDamageMin() != r.GetDamageMin() || now.GetDamageMax() != r.GetDamageMax() {
			t.Errorf("%s: old %v, sync %v, new view %v", r.GetSkillId(), old, r, now)
		}
		if old.GetDamageMin() == 0 {
			t.Errorf("%s: a skill with no direct damage listed", r.GetSkillId())
		}
	}
	if q := displayOf(next.Skills, "qmj_q2"); q.GetDamageMin() != 0 {
		t.Errorf("qmj_q2 in the new view %v", q)
	}
	if again, _ := m.DamageSync(c, next); len(again) != 0 {
		t.Errorf("second sync on the same panel: %v", again)
	}
}
