package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// P2-F03 测试先行 9: the alchemist's two area skills cast for real on the
// formal configuration send GroundArea with the kind, shape, duration and
// tick interval of their rows; friend or foe is judged by the caster.

// f03Areas casts skill at the point of target and returns the areas the
// caster and the onlooker c8 were sent, with the tick of the commit.
func f03Areas(t *testing.T, r *castRig, skill build.SkillID, target *entity.Entity) []*pb.GroundArea {
	t.Helper()
	r.sc.SetLoadout(r.pl, entity.Loadout{Class: "bcd", Manual: "bcd_du", Node: 5, Basic: "bcd_a0", Bar: []build.SkillID{skill}})
	env := r.submit(string(skill), 0)
	p := target.Move.Pos()
	env.GetSkillSubmit().TargetPosition = &pb.Vec2{XMm: int32(p.X), YMm: int32(p.Y)}
	r.tick(env)
	var ups []*pb.GroundArea
	for range 40 { // past the commit and the first tick
		r.tick()
		ups = append(ups, takeAreaNews(r).up["c8"]...)
	}
	return ups
}

// checkArea compares a GroundArea with its effects row and the skill's
// circle, and its shape's cue with cue ("": the skill's telegraph_asset).
func checkArea(t *testing.T, a *pb.GroundArea, skill build.SkillID, effect, cue string) {
	t.Helper()
	bk, _, _ := combatKit(t)
	d, _ := bk.Effect(effect)
	en, _ := bk.Entry(skill)
	if a.GetSkillId() != string(skill) || a.GetEffectId() != effect || a.GetRootEventId() == 0 {
		t.Fatalf("area %v, want skill %s effect %s", a, skill, effect)
	}
	if got := a.GetExpiresAtUnixMs() - a.GetStartedAtUnixMs(); got != int64(d.Duration) {
		t.Errorf("%s: lasts %d ms, row %d", effect, got, d.Duration)
	}
	if sh := a.GetShape(); sh.GetKind() != pb.ShapeKind_SHAPE_KIND_CIRCLE || int64(sh.GetRadiusMm()) != int64(en.Contract.Radius) {
		t.Errorf("%s: shape %v, skill radius %d", effect, sh, en.Contract.Radius)
	}
	if cue == "" {
		cue = en.Telegraph
	}
	if got := a.GetShape().GetCueId(); got != cue {
		t.Errorf("%s: cue %q, want %q", effect, got, cue)
	}
}

// 腐灵毒雾 (bcd_a1): a DAMAGE area ticking at its row's interval, and the
// in_poison_field mark area (sent as the aura kind, no ticks) on the same
// circle and root; the hostile dummy inside is marked and damaged.
func TestGroundAreaPoisonFog(t *testing.T) {
	r, log := areaRig(t, nil, nil)
	ups := f03Areas(t, r, "bcd_a1", r.dummy)
	if len(ups) != 2 || ups[0].GetRootEventId() != ups[1].GetRootEventId() {
		t.Fatalf("onlooker got %v, want the damage and the mark areas of one cast", ups)
	}
	bk, _, _ := combatKit(t)
	field, _ := bk.Effect("bcd_a1_field")
	for _, a := range ups {
		switch a.GetKind() {
		case pb.GroundAreaKind_GROUND_AREA_KIND_DAMAGE:
			checkArea(t, a, "bcd_a1", "bcd_a1_field", "")
			if a.GetTickIntervalMs() != uint32(field.Interval) {
				t.Errorf("damage area tick %d, row %d", a.GetTickIntervalMs(), field.Interval)
			}
		case pb.GroundAreaKind_GROUND_AREA_KIND_SLOW:
			checkArea(t, a, "bcd_a1", "bcd_a1_poison_field", "fx_zone_poison_field") // the mark area's own key (前端与总指挥 2026-12-30)
			if a.GetTickIntervalMs() != 0 {
				t.Errorf("mark area tick %d, want 0", a.GetTickIntervalMs())
			}
		default:
			t.Fatalf("area kind %v", a.GetKind())
		}
	}
	if r.dummy.StacksOf("in_poison_field", 0) == 0 {
		t.Fatal("the dummy inside the fog is not marked")
	}
	hits := 0
	for _, d := range *log {
		if d.Hit.Final > 0 {
			hits++
		}
	}
	if hits == 0 {
		t.Fatal("the fog damaged no one")
	}
	if r.peer.StacksOf("in_poison_field", 0) != 0 {
		t.Fatal("the caster's peer was marked as a foe")
	}
}

// 生息阵 (bcd_h1): one HEAL area at its row's interval; the caster's
// friendly peer inside is healed, the hostile dummy inside is not.
func TestGroundAreaLifeArray(t *testing.T) {
	r, _ := areaRig(t, nil, nil)
	r.dummy.Move.Place(r.peer.Move.Pos())
	setStat(r.dummy, "HP_MAX", 10_000)
	r.dummy.Combat.HP = 1_000
	hp0 := r.peer.Combat.HP
	ups := f03Areas(t, r, "bcd_h1", r.peer)
	if len(ups) != 1 || ups[0].GetKind() != pb.GroundAreaKind_GROUND_AREA_KIND_HEAL {
		t.Fatalf("onlooker got %v, want one heal area", ups)
	}
	checkArea(t, ups[0], "bcd_h1", "bcd_h1_field", "")
	bk, _, _ := combatKit(t)
	field, _ := bk.Effect("bcd_h1_field")
	if ups[0].GetTickIntervalMs() != uint32(field.Interval) {
		t.Errorf("heal area tick %d, row %d", ups[0].GetTickIntervalMs(), field.Interval)
	}
	if r.peer.Combat.HP <= hp0 {
		t.Fatal("the friendly peer inside was not healed")
	}
	if r.dummy.Combat.HP != 1_000 {
		t.Fatalf("the hostile dummy inside was healed to %d", r.dummy.Combat.HP)
	}
}

// 毒域 (e02_m105, a monster's): the windup warning keeps the skill's
// telegraph key; the two areas left after landing (damage e02_field and
// slow e02_slow) show the poison ground key fx_zone_poison_field (总指挥
// 2026-12-30).
func TestGroundAreaMonsterPoisonField(t *testing.T) {
	r, _ := areaRig(t, nil, nil)
	r.dummy.Template = "m105" // the skill's monster_owner
	if code := r.sc.Cast(r.dummy, "e02_m105", r.pl.ID); code != 0 {
		t.Fatalf("cast e02_m105: %v", code)
	}
	warn := r.dummy.Cast.Warning // what CastStarted sends (sync.CastStarted)
	if warn == nil {
		warn = r.dummy.Cast.Marker
	}
	var ups []*pb.GroundArea
	for range 40 { // past the 600 ms windup and the commit
		r.tick()
		ups = append(ups, takeAreaNews(r).up["c8"]...)
	}
	bk, _, _ := combatKit(t)
	en, _ := bk.Entry("e02_m105")
	if warn == nil || warn.GetCueId() != en.Telegraph || en.Telegraph != "fx_telegraph_zone_poison" {
		t.Fatalf("windup warning %v, want the skill's telegraph %q", warn, en.Telegraph)
	}
	got := map[string]bool{}
	for _, a := range ups {
		if a.GetSkillId() == "e02_m105" {
			got[a.GetEffectId()] = true
			checkArea(t, a, "e02_m105", a.GetEffectId(), "fx_zone_poison_field")
		}
	}
	if !got["e02_field"] || !got["e02_slow"] {
		t.Fatalf("landed areas %v, want e02_field and e02_slow", got)
	}
}
