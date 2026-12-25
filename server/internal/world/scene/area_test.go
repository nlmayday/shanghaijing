package scene_test

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/death"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// P2-A04 持续伤害、区域效果与净化（02_requirements/05 §7.0.1 末段、§8；
// 04 §7.2 回春术、BCD-H1 生息阵，§7.3 毒经炼气）。Areas tick in the loop's
// effect phase (Scene.SpawnArea is what Context.SpawnZone and a cast's
// generic commit call); damage over time lands through the status
// container; cleanses go through Scene.ApplyEffect, the path a module's
// Context.ApplyEffect takes.

var areaRows = []map[string]any{
	healRow("t_field", "DAMAGE", map[string]any{"duration_ms": int64(5000), "tick_interval_ms": int64(1000), "coefficient_fp": int64(10_000)}),
	healRow("t_heal_field", "HEAL", map[string]any{"duration_ms": int64(5000), "tick_interval_ms": int64(1000), "coefficient_fp": int64(10_000)}),
	healRow("t_tick_field", "TAG", map[string]any{"duration_ms": int64(5000), "tick_interval_ms": int64(1000)}),
	healRow("t_mark", "TAG", map[string]any{"status_id": "mark", "duration_ms": int64(4000)}),
	healRow("t_dot", "DAMAGE", map[string]any{"status_id": "poison_dot", "duration_ms": int64(5000), "tick_interval_ms": int64(1000),
		"coefficient_fp": int64(10_000)}),
	healRow("t_slow15", "STAT", map[string]any{"status_id": "slow", "duration_ms": int64(5000), "stat_id": "MOVE_SPEED_BONUS",
		"flat_value": int64(-1500)}),
	probeRow("t_probe", map[string]any{"event": "HIT"}),
	healRow("t_in_fog", "TAG", map[string]any{"status_id": "in_poison_field", "duration_ms": int64(4000)}),
}

// 04 §7.3 毒经炼气 reads TARGET_IN_POISON_FIELD: an area of a row putting
// in_poison_field (LEAVE_AREA) marks the enemies standing in the fog and
// unmarks them the tick they leave.
func TestAreaPoisonFieldMark(t *testing.T) {
	r, _ := areaRig(t, nil, nil)
	at := r.dummy.Move.Pos()
	r.spawn(t, r.pl, scene.AreaSpec{Effect: "t_in_fog", Skill: "bcd_a1", Shape: circle(at, 2500)})
	r.tick()
	if x := ccOf(r.dummy, "in_poison_field"); x == nil || x.Source != r.pl.ID {
		t.Fatalf("in the fog: %+v", x)
	}
	if ccOf(r.peer, "in_poison_field") != nil || ccOf(r.pl, "in_poison_field") != nil {
		t.Fatal("players marked by their own side's fog")
	}
	r.dummy.Move.Place(far)
	r.tick()
	if ccOf(r.dummy, "in_poison_field") != nil {
		t.Fatal("mark kept after leaving the fog")
	}
}

// areaRig is a cast rig whose book has the area test rows, skills columns
// overridden by cols and effect handlers reg: the swordsman (average attack
// 100) and the onlooker player (max HP 10 000) stand 5 m apart, the dummy
// 2 m east of the swordsman.
func areaRig(t testing.TB, cols map[string]map[string]any, reg *api.Registry) (*castRig, *[]resolve.Detail) {
	t.Helper()
	_, b, kit := combatKit(t)
	src := overlaySource{Source: formalCombat.snap, effects: areaRows, skillCols: cols}
	if cols != nil {
		b = bind.Bind(src)
		var err error
		if kit, _, err = bind.Timeline(src, b); err != nil {
			t.Fatal(err)
		}
	}
	bk, err := cast.NewBook(src, b, kit)
	if err != nil {
		t.Fatal(err)
	}
	res, err := resolve.New(resolve.Config{Combat: b.Combat.Params, Attr: b.Attr.Params})
	if err != nil {
		t.Fatal(err)
	}
	log := &[]resolve.Detail{}
	rules := testSession
	cfg := scene.Config{MapID: "w01", Skills: cast.New(bk, cast.Config{}), Resolver: res, Session: &rules,
		Respawn: &death.Rules{Restore: 5000}, Behaviors: reg, DamageLog: func(d *resolve.Detail) { *log = append(*log, d.Clone()) }}
	r := newCastRigOn(t, respawnFlat{spots: []mapdata.Spot{nearSpot}}, cast.Config{}, cfg)
	for _, e := range []*entity.Entity{r.pl, r.dummy, r.peer} {
		setStat(e, attr.StatAtkMin, 100)
		setStat(e, attr.StatAtkMax, 100)
		setStat(e, attr.StatCritMult, 15000)
		e.Attrs.SetAnchors(attr.NodeAnchors{K: 100})
	}
	setStat(r.peer, attr.StatHPMax, 10_000)
	r.peer.Combat.HP = 1_000
	return r, log
}

func circle(at geom.Pt, radius int64) combat.Shape {
	return combat.Shape{Kind: combat.ShapeCircle, Origin: at, Radius: radius}
}

func (r *castRig) spawn(t testing.TB, owner *entity.Entity, spec scene.AreaSpec) {
	t.Helper()
	if _, err := r.sc.SpawnArea(r.now(), owner, spec); err != nil {
		t.Fatalf("spawn %s: %v", spec.Effect, err)
	}
}

func (r *castRig) player(t testing.TB, at geom.Pt) *entity.Entity {
	t.Helper()
	e, err := r.sc.Entities().Add(entity.Entity{Kind: entity.Player, Character: 7, Alive: true, Move: move.NewMover(at, 0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	setStat(e, attr.StatHPMax, 10_000)
	e.Combat.HP = 10_000
	e.Attrs.SetAnchors(attr.NodeAnchors{K: 100})
	return e
}

// periodic are the periodic settlements on target in log.
func periodic(log *[]resolve.Detail, target entity.ID) []resolve.Detail {
	var out []resolve.Detail
	for _, d := range *log {
		if d.Target == target && d.Periodic {
			out = append(out, d)
		}
	}
	return out
}

// healsOn are the combat.heal.applied events on target.
func (r *castRig) healsOn(target entity.ID) []int64 {
	var src []int64
	for _, ev := range r.ev.named(eventHeal) {
		if intField(ev, "target_entity") == int64(target) {
			src = append(src, intField(ev, "source_entity"))
		}
	}
	return src
}

var far = geom.Pt{X: start + 40_000, Y: start + 40_000}

// §8: a damage over time locks the attacker's attack and damage bonus when
// applied; the target's defense and vulnerability are read on each tick.
func TestDotLocksAttackReadsTargetPerTick(t *testing.T) {
	r, log := areaRig(t, nil, nil)
	r.apply(t, r.pl, r.dummy, "t_dot")
	r.ticks(20)
	setStat(r.pl, attr.StatAtkMin, 1000)
	setStat(r.pl, attr.StatAtkMax, 1000)
	setStat(r.pl, attr.StatDamageBonus, 5000)
	r.ticks(20)
	setStat(r.dummy, attr.StatDef, 300)
	r.ticks(20)
	setStat(r.dummy, attr.StatVulnerability, 5000)
	r.ticks(20)
	got := periodic(log, r.dummy.ID)
	if len(got) != 4 {
		t.Fatalf("%d ticks, want 4", len(got))
	}
	h := func(i int) int64 { return got[i].Applied.HPDamage }
	if h(1) != h(0) {
		t.Fatalf("tick 2 %d after the attacker's attack rose, want the locked %d", h(1), h(0))
	}
	if h(2) >= h(1) || h(3) <= h(2) {
		t.Fatalf("ticks %d, %d, %d: defense and vulnerability not read per tick", h(1), h(2), h(3))
	}
}

// TC-DOT-001 on the runtime path, for a damage area and a heal area: 5 s,
// one tick a second, the target leaves at 2.5 s: two ticks; none before a
// full interval.
func TestAreaTCDOT001(t *testing.T) {
	r, log := areaRig(t, nil, nil)
	r.spawn(t, r.pl, scene.AreaSpec{Effect: "t_field", Skill: "qmj_q2", Shape: circle(r.dummy.Move.Pos(), 1000)})
	r.spawn(t, r.pl, scene.AreaSpec{Effect: "t_heal_field", Skill: "bcd_h1", Shape: circle(r.peer.Move.Pos(), 1000)})
	r.ticks(19)
	if n, h := len(periodic(log, r.dummy.ID)), len(r.healsOn(r.peer.ID)); n != 0 || h != 0 {
		t.Fatalf("%d damage and %d heal ticks before one interval", n, h)
	}
	r.ticks(31) // 2.5 s
	r.dummy.Move.Place(far)
	r.peer.Move.Place(geom.Pt{X: far.X, Y: far.Y + 10_000})
	r.ticks(80)
	if n, h := len(periodic(log, r.dummy.ID)), len(r.healsOn(r.peer.ID)); n != 2 || h != 2 {
		t.Fatalf("damage area %d ticks, heal area %d ticks; want 2 and 2", n, h)
	}
	if r.peer.Combat.HP <= 1_000 {
		t.Fatal("the heal area healed nothing")
	}
}

// §8: the first tick of a damage over time comes one full interval after
// it was applied; a same-source refresh moves its expiry but adds no tick:
// applied at 0 and refreshed at 1.5 s for 5 s, it ticks at 1 s … 6 s.
func TestDotFirstTickAndRefresh(t *testing.T) {
	r, log := areaRig(t, nil, nil)
	r.apply(t, r.pl, r.dummy, "t_dot")
	r.ticks(19)
	if n := len(periodic(log, r.dummy.ID)); n != 0 {
		t.Fatalf("%d ticks before one interval", n)
	}
	r.ticks(11) // 1.5 s
	r.apply(t, r.pl, r.dummy, "t_dot")
	r.tick()
	if n := len(periodic(log, r.dummy.ID)); n != 1 {
		t.Fatalf("%d ticks right after the refresh, want 1 (no extra tick)", n)
	}
	r.ticks(200)
	if n := len(periodic(log, r.dummy.ID)); n != 6 {
		t.Fatalf("%d ticks in all, want floor((1.5 s + 5 s) ÷ 1 s) = 6", n)
	}
}

// §8: damage over time does not crit, does not lifesteal and triggers no
// derived effect.
func TestDotNoCritLifestealOrTrigger(t *testing.T) {
	var calls []string
	reg := registry(t, nil, map[api.HandlerID]api.EffectHandler{"t_probe": recorder{id: "t_probe", calls: &calls}})
	r, log := areaRig(t, nil, reg)
	setStat(r.pl, attr.StatCritChance, 10_000)
	setStat(r.pl, attr.StatSkillLifesteal, 5000)
	setStat(r.pl, attr.StatBasicLifesteal, 5000)
	r.pl.Combat.HP = 500_000
	r.apply(t, r.pl, r.pl, "t_probe")
	r.apply(t, r.pl, r.dummy, "t_dot")
	r.spawn(t, r.pl, scene.AreaSpec{Effect: "t_field", Skill: "qmj_q2", Shape: circle(r.dummy.Move.Pos(), 1000)})
	r.ticks(120)
	got := periodic(log, r.dummy.ID)
	if len(got) != 10 {
		t.Fatalf("%d periodic hits, want 5 DOT + 5 area ticks", len(got))
	}
	for _, d := range got {
		if d.Applied.Critical {
			t.Fatal("a periodic hit crit")
		}
	}
	if h := r.healsOn(r.pl.ID); len(h) != 0 || r.pl.Combat.HP != 500_000 {
		t.Fatalf("periodic hits lifestole: %d heals, HP %d", len(h), r.pl.Combat.HP)
	}
	for _, c := range calls {
		if strings.Contains(c, " hit ") || strings.Contains(c, "takehit") {
			t.Fatalf("periodic hit triggered %q", c)
		}
	}
}

// A slow area (WLY-F1 风缚场: "离开区域；减速取最高不叠加"): standing inside
// holds the slow, leaving takes it off on that very tick; two slow areas
// keep the highest one effective, never multiplied.
func TestAreaSlow(t *testing.T) {
	r, _ := areaRig(t, nil, nil)
	at := r.dummy.Move.Pos()
	r.spawn(t, r.pl, scene.AreaSpec{Effect: "wly_f1_slow", Skill: "wly_f1", Shape: circle(at, 1000)})
	r.tick()
	if x := ccOf(r.dummy, "slow"); x == nil || x.Value != 3000 {
		t.Fatalf("inside: slow %+v, want 30%%", x)
	}
	r.dummy.Move.Place(far)
	r.tick()
	if x := ccOf(r.dummy, "slow"); x != nil {
		t.Fatalf("slow %+v kept after leaving the area", x)
	}
	r.dummy.Move.Place(at)
	r.spawn(t, r.peer, scene.AreaSpec{Effect: "t_slow15", Skill: "wly_f1", Shape: circle(at, 1000)})
	r.tick()
	slows := 0
	for _, x := range r.dummy.Combat.Effects {
		if x.Status == "slow" {
			slows++
			if x.Value != 3000 {
				t.Fatalf("effective slow %d, want the highest 3000", x.Value)
			}
		}
	}
	if slows != 1 || len(r.dummy.Combat.Held) != 1 {
		t.Fatalf("%d effective slows, %d held; want 1 and 1", slows, len(r.dummy.Combat.Held))
	}
	r.dummy.Move.Place(far)
	r.tick()
	if ccOf(r.dummy, "slow") != nil || len(r.dummy.Combat.Held) != 0 {
		t.Fatal("slows kept after leaving both areas")
	}
}

// A heal area (BCD-H1 生息阵): several casters' areas of the same skill on
// one target heal only with the highest each tick (多丹修同阵取最高).
func TestAreaHealSameSkillHighest(t *testing.T) {
	r, _ := areaRig(t, nil, nil)
	strong := r.player(t, geom.Pt{X: start - 5000, Y: start})
	setStat(strong, attr.StatAtkMin, 300)
	setStat(strong, attr.StatAtkMax, 300)
	at := r.peer.Move.Pos()
	r.spawn(t, r.pl, scene.AreaSpec{Effect: "t_heal_field", Skill: "bcd_h1", Shape: circle(at, 1000)})
	r.spawn(t, strong, scene.AreaSpec{Effect: "t_heal_field", Skill: "bcd_h1", Shape: circle(at, 1000)})
	r.ticks(41)
	src := r.healsOn(r.peer.ID)
	if len(src) != 2 {
		t.Fatalf("%d heals in 2 s, want 2 (one per tick)", len(src))
	}
	for _, s := range src {
		if s != int64(strong.ID) {
			t.Fatalf("healed by %d, want only the strongest caster %d", s, strong.ID)
		}
	}
}

// The target cap of an area counts per tick (the skill's max_targets):
// each tick lands on the nearest targets up to the cap.
func TestAreaTargetCapPerTick(t *testing.T) {
	r, log := areaRig(t, map[string]map[string]any{"qmj_q2": {"max_targets": int64(2)}}, nil)
	o := geom.Pt{X: start + 10_000, Y: start}
	ms := []*entity.Entity{r.monster(t, geom.Pt{X: o.X + 300, Y: o.Y}), r.monster(t, geom.Pt{X: o.X + 100, Y: o.Y}),
		r.monster(t, geom.Pt{X: o.X + 200, Y: o.Y})}
	for _, m := range ms {
		m.Attrs.SetAnchors(attr.NodeAnchors{K: 100})
	}
	r.spawn(t, r.pl, scene.AreaSpec{Effect: "t_field", Skill: "qmj_q2", Shape: circle(o, 1000)})
	r.ticks(41)
	if a, b, c := len(periodic(log, ms[1].ID)), len(periodic(log, ms[2].ID)), len(periodic(log, ms[0].ID)); a != 2 || b != 2 || c != 0 {
		t.Fatalf("hits by distance %d, %d, %d; want 2, 2, 0", a, b, c)
	}
}

// A status area applies its row to the targets inside at each tick, the
// first one interval after spawning, within the cap.
func TestAreaAppliesStatusPerTick(t *testing.T) {
	r, _ := areaRig(t, nil, nil)
	o := r.dummy.Move.Pos()
	r.spawn(t, r.pl, scene.AreaSpec{Effect: "t_tick_field", Apply: "t_mark", Skill: "qmj_q2", Shape: circle(o, 1000)})
	r.ticks(19)
	if ccOf(r.dummy, "mark") != nil {
		t.Fatal("status put before one interval")
	}
	r.ticks(1)
	if x := ccOf(r.dummy, "mark"); x == nil || x.Source != r.pl.ID {
		t.Fatalf("mark %+v, want one from the area's owner", x)
	}
}

// §7.0.1 普通净化: one status per cleanse, chosen by filtering the
// uncleansable, then the longest remaining time, then the smallest
// creation event ID.
func TestNormalCleanseOrder(t *testing.T) {
	r, _ := areaRig(t, nil, nil)
	put := func(status string, dur int64) {
		t.Helper()
		if err := r.sc.ApplyStatus(r.now(), r.pl, r.peer, status, 1, num.Millis(dur)); err != nil {
			t.Fatal(err)
		}
	}
	put("poison_dot", 3000)
	put("slow", 9000)      // ties anti_heal, created first: removed first
	put("anti_heal", 9000) //
	put("super_armor", 60_000)
	cleanse := func() []string {
		t.Helper()
		r.apply(t, r.pl, r.peer, "bcd_a2_cleanse")
		var left []string
		for _, x := range r.peer.Combat.Effects {
			left = append(left, x.Status)
		}
		return left
	}
	for i, want := range []string{"poison_dot anti_heal super_armor", "poison_dot super_armor", "super_armor", "super_armor"} {
		if got := strings.Join(cleanse(), " "); got != want {
			t.Fatalf("after cleanse %d: %q, want %q", i+1, got, want)
		}
	}
}

// A cleanse never removes hard control, root, super armour or a school
// resource.
func TestCleanseKeepsHardStates(t *testing.T) {
	r, _ := areaRig(t, nil, nil)
	for _, s := range []string{"stun", "root", "super_armor", "flaw"} {
		if err := r.sc.ApplyStatus(r.now(), r.pl, r.peer, s, 1, 60_000); err != nil {
			t.Fatal(err)
		}
	}
	before := len(r.peer.Combat.Effects)
	if before != 4 {
		t.Fatalf("%d statuses set up, want 4", before)
	}
	r.apply(t, r.pl, r.peer, "bcd_a2_cleanse")
	if len(r.peer.Combat.Effects) != before {
		t.Fatalf("cleanse removed a hard state: %+v", r.peer.Combat.Effects)
	}
	if err := r.sc.ApplyStatus(r.now(), r.pl, r.peer, "slow", 1, 1000); err != nil {
		t.Fatal(err)
	}
	r.apply(t, r.pl, r.peer, "bcd_a2_cleanse") // the only cleansable one goes
	if len(r.peer.Combat.Effects) != before || ccOf(r.peer, "slow") != nil {
		t.Fatalf("after cleansing beside hard states: %+v", r.peer.Combat.Effects)
	}
}

// The generic commit of a ground skill spawns its areas on the cast's
// warning shape: 风缚场 (wly_f1) slows the enemies inside, not its caster,
// until they leave; 生息阵 (bcd_h1) heals the allies inside a tick a
// second.
func TestCastSpawnsAreas(t *testing.T) {
	r, log := areaRig(t, nil, nil)
	r.sc.SetLoadout(r.pl, entity.Loadout{Class: "wly", Manual: "wly_feng", Node: 5, Basic: "wly_a0", Bar: []build.SkillID{"wly_f1"}})
	env := r.submit("wly_f1", 0)
	p := r.dummy.Move.Pos()
	env.GetSkillSubmit().TargetPosition = &pb.Vec2{XMm: int32(p.X), YMm: int32(p.Y)}
	r.tick(env)
	r.ticks(12)
	if x := ccOf(r.dummy, "slow"); x == nil || x.Source != r.pl.ID || x.Value != 3000 {
		t.Fatalf("dummy slow %+v, want 30%% from the caster", x)
	}
	if x := ccOf(r.pl, "slow"); x != nil {
		t.Fatalf("caster slowed by its own area: %+v", x)
	}
	r.ticks(20)
	if len(periodic(log, r.dummy.ID)) == 0 {
		t.Fatal("风缚场 dealt no tick")
	}
	r.dummy.Move.Place(far)
	r.tick()
	if ccOf(r.dummy, "slow") != nil {
		t.Fatal("slow kept after leaving 风缚场")
	}

	h, _ := areaRig(t, nil, nil)
	h.sc.SetLoadout(h.pl, entity.Loadout{Class: "bcd", Manual: "bcd_hui", Node: 5, Basic: "bcd_a0", Bar: []build.SkillID{"bcd_h1"}})
	env = h.submit("bcd_h1", 0)
	q := h.pl.Move.Pos()
	env.GetSkillSubmit().TargetPosition = &pb.Vec2{XMm: int32(q.X), YMm: int32(q.Y)}
	h.pl.Combat.HP = 500_000
	h.tick(env)
	h.ticks(12 + 41)
	if n := len(h.healsOn(h.pl.ID)); n != 2 {
		t.Fatalf("生息阵 healed its caster %d times in 2 s, want 2", n)
	}
}
