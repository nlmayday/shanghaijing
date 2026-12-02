package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// newDetailRig is a cast rig whose panels are aggregated from sources: the
// swordsman gets attack 100–150 with a crit chance, recomputed on the next
// tick.
func newDetailRig(t *testing.T) *castRig {
	t.Helper()
	p := attr.Params{FormulaVersion: "t", CapVersion: "t"}
	r := newCastRig(t, cast.Config{}, scene.Config{MapID: "w01", Attr: &p})
	r.pl.Attrs.Put(body{attr.StatAtkMin: 100, attr.StatAtkMax: 150, attr.StatCritChance: 1000, attr.StatCritMult: 15000,
		attr.StatMPMax: 90, attr.StatHPMax: 1_000_000})
	return r
}

func damageSyncs(evs []*pb.WorldEvent) (syncs []*pb.SkillDamageSync, attrAt, syncAt int) {
	attrAt, syncAt = -1, -1
	for i, ev := range evs {
		if ev.GetAttributesSync() != nil && attrAt < 0 {
			attrAt = i
		}
		if s := ev.GetSkillDamageSync(); s != nil {
			syncs = append(syncs, s)
			syncAt = i
		}
	}
	return syncs, attrAt, syncAt
}

func forecast(t *testing.T, r *castRig, id string) (int64, int64) {
	t.Helper()
	bk, b, _ := combatKit(t)
	en, ok := bk.Entry(build.SkillID(id))
	if !ok {
		t.Fatalf("no entry %s", id)
	}
	lo, hi, err := combat.SkillDamageRange(b.Combat.Params, r.pl.Stats, combat.ScenePVE, en.HitCoefficient, en.HitFlat)
	if err != nil {
		t.Fatal(err)
	}
	return lo, hi
}

// 技能详情: the snapshot's skills carry the player's current forecast range
// (rules on its panel), not zero.
func TestSkillDetailSnapshotRange(t *testing.T) {
	r := newDetailRig(t)
	r.tick()
	r.fr.take()
	lo, hi := forecast(t, r, "qmj_a1")
	if lo == 0 || hi <= lo {
		t.Fatalf("fixture: forecast [%d, %d]", lo, hi)
	}
	self := r.sc.Snapshot(r.pl, pb.SnapshotReason_SNAPSHOT_REASON_RESUME).GetSelf()
	var got *pb.SkillDisplay
	for _, d := range self.GetSkills() {
		if d.GetSkillId() == "qmj_a1" {
			got = d
		}
	}
	if got.GetDamageMin() != lo || got.GetDamageMax() != hi || got.GetDamageType() != "DIRECT" || got.GetWindupMs() != 250 ||
		got.GetDescriptionKey() != "loc.skill.qmj_a1.desc" || got.GetEffectSummaryKey() != "loc.skill.qmj_a1.effect" {
		t.Fatalf("snapshot qmj_a1 %v, want range [%d, %d]", got, lo, hi)
	}
}

// An attack source raises the panel: the player alone gets
// skill_damage_sync after the tick's AttributesSync, with the recompute's
// panel version and larger ranges for the skills that deal direct damage;
// a panel change that leaves every range alone sends none.
func TestSkillDamageSyncOnPanelChange(t *testing.T) {
	r := newDetailRig(t)
	r.tick()
	r.fr.take()
	oldLo, oldHi := forecast(t, r, "qmj_a1")

	r.pl.Attrs.Put(attrs.GM{Sources: []attr.Source{
		{ID: "gm.atk_min", Stat: attr.StatAtkMin, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: 60},
		{ID: "gm.atk_max", Stat: attr.StatAtkMax, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: 60},
	}})
	r.tick()
	ups := updates(r.fr.take())
	if len(ups) == 0 {
		t.Fatal("no update after the attack source")
	}
	syncs, attrAt, syncAt := damageSyncs(ups[0].GetEvents())
	if len(syncs) != 1 || attrAt < 0 || syncAt < attrAt {
		t.Fatalf("events %v: want one skill_damage_sync after AttributesSync", ups[0].GetEvents())
	}
	s := syncs[0]
	if s.GetPanelVersion() != r.pl.Stats.PanelVersion {
		t.Errorf("panel version %d, want %d", s.GetPanelVersion(), r.pl.Stats.PanelVersion)
	}
	newLo, newHi := forecast(t, r, "qmj_a1")
	var a1 *pb.SkillDamageRange
	for _, rg := range s.GetRanges() {
		if rg.GetSkillId() == "qmj_a1" {
			a1 = rg
		}
	}
	if a1 == nil || a1.GetDamageMin() != newLo || a1.GetDamageMax() != newHi || newLo <= oldLo || newHi <= oldHi {
		t.Fatalf("qmj_a1 range %v, want [%d, %d] above [%d, %d]", a1, newLo, newHi, oldLo, oldHi)
	}
	for _, u := range ups[1:] {
		if ss, _, _ := damageSyncs(u.GetEvents()); len(ss) != 0 {
			t.Errorf("onlooker got skill_damage_sync %v", ss)
		}
	}

	r.pl.Attrs.Put(attrs.GM{Sources: []attr.Source{
		{ID: "gm.atk_min", Stat: attr.StatAtkMin, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: 60},
		{ID: "gm.atk_max", Stat: attr.StatAtkMax, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: 60},
		{ID: "gm.def", Stat: attr.StatDef, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: 40},
	}})
	r.tick()
	ups = updates(r.fr.take())
	if len(ups) == 0 {
		t.Fatal("no AttributesSync after the defense source")
	}
	if ss, attrAt, _ := damageSyncs(ups[0].GetEvents()); attrAt < 0 || len(ss) != 0 {
		t.Fatalf("defense only: attributes at %d, damage syncs %v", attrAt, ss)
	}
	r.tick()
	for _, u := range updates(r.fr.take()) {
		if ss, _, _ := damageSyncs(u.GetEvents()); len(ss) != 0 {
			t.Fatalf("idle tick sent %v", ss)
		}
	}
}
