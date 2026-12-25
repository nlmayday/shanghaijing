package combattest

import (
	"slices"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/hit"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// P2-A11 区域妖王 on the formal configuration (02_requirements/10 §5):
// phases at 70% and 35% HP, each phase's skills as configured, W01's
// harmless phantoms, W02's attack-down as a cleansable stat debuff.

// bossFight places boss tpl next to an invincible caster and sets the
// boss's HP to hpBPS of its max.
func bossFight(t *testing.T, tpl string, hpBPS int64) (*fixture, api.EntityID, api.EntityID) {
	t.Helper()
	f := New(t, Options{Seed: 1}).(*fixture)
	me := f.Caster(CasterSpec{Class: "qmj", Node: 20})
	f.ent(me).Invincible = true
	boss := f.Monster(tpl, bitingDistance)
	b := f.ent(boss)
	b.Combat.HP = statOf(b, attr.StatHPMax) * hpBPS / num.BPSScale
	return f, me, boss
}

// castsSeen runs the fight for d and returns the skills the boss started.
func castsSeen(f *fixture, boss api.EntityID, d num.Millis) []string {
	var seen []string
	for end := f.Now() + d; f.Now() < end; {
		f.Advance(50)
		if e := f.ent(boss); e.Cast.Active && !slices.Contains(seen, string(e.Cast.Skill)) {
			seen = append(seen, string(e.Cast.Skill))
		}
	}
	slices.Sort(seen)
	return seen
}

// 10 §5: W01 and W02 cast, in each phase, the rank attack and exactly that
// phase's skill from configuration (ai_tags boss_phase.N).
func TestRegionBossPhaseSkills(t *testing.T) {
	for _, c := range []struct {
		tpl   string
		hp    int64
		want  []string
		phase uint8
	}{
		{"m108", 10000, []string{"n01_bite_m108", "w01_fan_m108"}, 1},
		{"m108", 6000, []string{"n01_bite_m108", "w01_phantom_m108"}, 2},
		{"m108", 3000, []string{"n01_bite_m108", "w01_field_m108"}, 3},
		{"m208", 10000, []string{"n02_bolt_m208", "w02_miasma_m208"}, 1},
		{"m208", 6000, []string{"n02_bolt_m208", "w02_pounce_m208"}, 2},
		{"m208", 3000, []string{"n02_bolt_m208", "w02_tide_m208"}, 3},
	} {
		f, _, boss := bossFight(t, c.tpl, c.hp)
		got := castsSeen(f, boss, 40_000)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s at %d bps cast %v, want %v", c.tpl, c.hp, got, c.want)
		}
		if p := f.ent(boss).Mob.Phase; p != c.phase {
			t.Errorf("%s at %d bps in phase %d, want %d", c.tpl, c.hp, p, c.phase)
		}
	}
}

// hitBoss lands one basic attack of me on boss and returns the HP it took.
func hitBoss(f *fixture, me, boss api.EntityID) int64 {
	before := f.HP(boss)
	f.Cast(me, f.book.Basic("qmj"), Aim{Target: boss})
	f.Advance(1000)
	return before - f.HP(boss)
}

// 10 §5: crossing 70% and 35% each enter a new phase once, announced by
// BossPhaseChanged; healed back up and crossing again announces nothing;
// the hit that crosses lands in full (no HP lock).
func TestRegionBossPhaseThresholds(t *testing.T) {
	f, me, boss := bossFight(t, "m108", 10000)
	b := f.ent(boss)
	max := statOf(b, attr.StatHPMax)
	b.Combat.HP = max*7000/num.BPSScale + 1
	took := hitBoss(f, me, boss)
	if took <= 1 || b.Combat.HP >= max*7000/num.BPSScale {
		t.Fatalf("crossing hit took %d (HP now %d): want the full hit below 70%%, no lock at the threshold", took, b.Combat.HP)
	}
	if len(f.phases) != 1 || f.phases[0].GetPhaseIndex() != 2 || f.phases[0].GetEntityId() != uint64(boss) ||
		f.phases[0].GetPhaseId() != "boss_phase.2" || f.phases[0].GetPhaseCount() != 3 || f.phases[0].GetHpThresholdBps() != 7000 {
		t.Fatalf("phase events after 70%% %+v", f.phases)
	}
	b.Combat.HP = max // healed back up
	f.Advance(200)
	b.Combat.HP = max*7000/num.BPSScale + 1
	hitBoss(f, me, boss)
	if len(f.phases) != 1 {
		t.Fatalf("crossing 70%% again announced %+v", f.phases[1:])
	}
	b.Combat.HP = max*3500/num.BPSScale + 1
	hitBoss(f, me, boss)
	if len(f.phases) != 2 || f.phases[1].GetPhaseIndex() != 3 || f.phases[1].GetHpThresholdBps() != 3500 {
		t.Fatalf("phase events after 35%% %+v", f.phases)
	}
}

// 10 §5 W01 phase 2: two harmless phantoms for 4 s. They appear near the
// boss as PHANTOM entities pointing at it, deal no damage, are nobody's
// target and leave after their 4 s.
func TestW01Phantoms(t *testing.T) {
	f, me, boss := bossFight(t, "m108", 6000)
	f.ent(boss).Mob.Aggro = 0
	f.monsterCast(f.ent(boss), "w01_phantom_m108", me)
	f.Advance(700) // 0.6 s windup
	var ph []*entity.Entity
	for _, e := range f.sc.Entities().All() {
		if e.Kind == entity.Phantom {
			ph = append(ph, e)
		}
	}
	if len(ph) != 2 {
		t.Fatalf("%d phantoms after the commit, want 2", len(ph))
	}
	b := f.ent(boss)
	for _, p := range ph {
		if p.PhantomOf != b.ID || p.Template != "m108" || p.Profile.ArtID != b.Profile.ArtID {
			t.Errorf("phantom %+v does not copy boss %d", p.Profile, b.ID)
		}
		if d := geom.Dist2(p.Move.Pos(), b.Move.Pos()); d > 10_000*10_000 {
			t.Errorf("phantom %d mm² from the boss", d)
		}
		if hit.Hostile(f.ent(me), p) || hit.Hostile(p, f.ent(me)) {
			t.Errorf("phantom %d is hostile", p.ID)
		}
	}
	var shown int
	for _, a := range f.entered {
		if a.GetRef().GetKind() == pb.EntityKind_ENTITY_KIND_PHANTOM && a.GetPhantomSourceEntityId() == uint64(boss) {
			shown++
		}
	}
	if shown != 2 {
		t.Fatalf("%d phantoms entered view with their source, want 2", shown)
	}
	f.Advance(4000)
	for _, e := range f.sc.Entities().All() {
		if e.Kind == entity.Phantom {
			t.Fatalf("phantom %d still on the map after 4 s", e.ID)
		}
	}
	var gone int
	for _, l := range f.left {
		if l.GetReason() == pb.LeaveReason_LEAVE_REASON_DESPAWNED {
			gone++
		}
	}
	if gone != 2 {
		t.Fatalf("%d phantoms left view as despawned, want 2", gone)
	}
	for _, h := range f.Hits() {
		if h.Source != boss && h.Source != me {
			t.Fatalf("hit from %d: phantoms deal no damage", h.Source)
		}
	}
}

// 10 §5 W02 phase 2: the pounce lowers the target's attack by 10% for 3 s
// as a stat debuff (ISS-302: status class STAT_DEBUFF, cleansable), which
// the attribute panel takes in.
func TestW02PounceAttackDown(t *testing.T) {
	f, me, boss := bossFight(t, "m208", 6000)
	f.ent(boss).Mob.Aggro = 0
	f.Move(me, api.Vec2{X: 3000})
	pl := f.ent(me)
	base := atkAvg(pl)
	f.monsterCast(f.ent(boss), "w02_pounce_m208", me)
	f.Advance(1500)
	if _, ok := statusExpiry(pl, "atk_down"); !ok {
		t.Fatal("no atk_down after the pounce")
	}
	if got, want := atkAvg(pl), base*9000/num.BPSScale; got > want+1 || got < want-1 {
		t.Fatalf("ATK_AVG %d under atk_down, want about %d (-10%% of %d)", got, want, base)
	}
	f.Advance(3500)
	if got := atkAvg(pl); got != base {
		t.Fatalf("ATK_AVG %d after atk_down ended, want %d", got, base)
	}
	row := statusRow(t, f, "atk_down")
	if row["category"] != "STAT_DEBUFF" || row["dispel_level"] != "NORMAL_CLEANSE" {
		t.Fatalf("atk_down row %v, want STAT_DEBUFF cleansable", row)
	}
}

// atkAvg is the panel's average attack: ATK_AVG is not a panel stat, a
// source on it adds to ATK_MIN and ATK_MAX alike (rules/attr).
func atkAvg(e *entity.Entity) int64 {
	return (statOf(e, attr.StatAtkMin) + statOf(e, attr.StatAtkMax)) / 2
}

func statusRow(t *testing.T, f *fixture, id string) map[string]any {
	t.Helper()
	for _, r := range f.env.src.ActiveRows("skill/status") {
		if r["id"] == id {
			return r
		}
	}
	t.Fatalf("no status %s", id)
	return nil
}

// 主数值表 / 10 §2 (ISS-299⑤): the boss's rank attack is a plain 100% N01;
// the tier multiplier is in its attack (region boss 1.05 A), not in the
// skill.
func TestBossBasicAttackUsesRankAttack(t *testing.T) {
	f, me, boss := bossFight(t, "m108", 10000)
	b := f.ent(boss)
	an, err := realm.Anchors(f.env.bundle.Realm.Params, b.Attrs.Anchors().Node)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := atkAvg(b), (an.Attack*10500+5000)/num.BPSScale; got != want {
		t.Fatalf("m108 ATK_AVG %d, want 1.05 A = %d", got, want)
	}
	for range 100 {
		f.Advance(100)
		for _, h := range f.Hits() {
			if h.Source == boss && h.Ref.Skill == "n01_bite_m108" {
				if h.Report.BaseCoefficient != 10000 || h.Report.Target != me {
					t.Fatalf("bite %+v, want 100%%", h.Report)
				}
				return
			}
		}
	}
	t.Fatal("the boss never bit")
}
