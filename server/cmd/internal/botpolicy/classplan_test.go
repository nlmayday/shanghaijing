package botpolicy

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/cmd/internal/worldload"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Unit tests of the four classes' basic cast policies (P2-D11 测试先行
// “四个门派各有一套基础出手策略”). The skills here are synthetic: the
// policies read every number from the server's SkillDisplay.

func enemy(id string, cd uint32, dmg int64) SkillInfo {
	return SkillInfo{ID: id, CooldownMs: cd, DamageMax: dmg, Target: pb.SkillTargetRule_SKILL_TARGET_RULE_ENEMY}
}

func self(id string, cd uint32) SkillInfo {
	return SkillInfo{ID: id, CooldownMs: cd, Target: pb.SkillTargetRule_SKILL_TARGET_RULE_SELF}
}

func sampleSkills() []SkillInfo {
	dash := enemy("x_dash", 8000, 50)
	dash.Movement = pb.SkillMovement_SKILL_MOVEMENT_DASH_TO_TARGET
	fin := enemy("x_fin", 3000, 900)
	fin.Finisher = true
	heal := SkillInfo{ID: "x_heal", CooldownMs: 6000, Target: pb.SkillTargetRule_SKILL_TARGET_RULE_ALLY_OR_SELF}
	return []SkillInfo{enemy("x_a0", 0, 10), enemy("x_big", 12000, 300), enemy("x_small", 2000, 120), dash, fin, heal, self("x_buff", 20000)}
}

var allEquipped = []string{"x_big", "x_small", "x_dash", "x_fin", "x_heal", "x_buff"}

func TestClassPlansDiffer(t *testing.T) {
	cases := []struct {
		class                 string
		attacks, heals, buffs []string
	}{
		// sword: close the gap first, then the hardest hitter, finishers last
		{"qmj", []string{"x_dash", "x_big", "x_small", "x_fin"}, nil, []string{"x_buff"}},
		// long cooldowns first (burst opener), then the short ones
		{"zyw", []string{"x_big", "x_dash", "x_fin", "x_small"}, nil, []string{"x_buff"}},
		// healer: heals kept apart, short cooldowns first (keep the pressure up)
		{"bcd", []string{"x_small", "x_fin", "x_dash", "x_big"}, []string{"x_heal"}, []string{"x_buff"}},
		// buffs first, then damage
		{"wly", []string{"x_fin", "x_big", "x_small", "x_dash"}, nil, []string{"x_buff", "x_heal"}},
	}
	for _, c := range cases {
		p, err := ClassPlan(c.class, sampleSkills(), allEquipped, "x_a0")
		if err != nil {
			t.Fatalf("%s: %v", c.class, err)
		}
		if !slices.Equal(p.Attacks, c.attacks) || !slices.Equal(p.Heals, c.heals) || !slices.Equal(p.Buffs, c.buffs) {
			t.Errorf("%s: attacks %v heals %v buffs %v; want %v %v %v", c.class, p.Attacks, p.Heals, p.Buffs, c.attacks, c.heals, c.buffs)
		}
	}
}

func TestClassPlanOnlyEquippedNonBasic(t *testing.T) {
	p, err := ClassPlan("qmj", sampleSkills(), []string{"x_small", "", "x_a0"}, "x_a0")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(p.Attacks, []string{"x_small"}) || len(p.Heals)+len(p.Buffs) != 0 {
		t.Fatalf("plan %+v", p)
	}
}

func TestClassPlanUnknownClass(t *testing.T) {
	if _, err := ClassPlan("nope", sampleSkills(), allEquipped, "x_a0"); err == nil {
		t.Fatal("unknown class accepted")
	}
}

func castState(now int64) CastState {
	return CastState{Now: now, MP: 100, HPPct: 100, DistMm: 1000, ReadyAt: map[string]int64{}, HeldUntil: map[string]int64{},
		Skills: map[string]SkillInfo{}}
}

func TestPlanNextOrder(t *testing.T) {
	skills := sampleSkills()
	p, _ := ClassPlan("bcd", skills, allEquipped, "x_a0")
	st := castState(1000)
	for _, s := range skills {
		st.Skills[s.ID] = s
	}
	if got, self := p.Next(st); got != "x_buff" || !self {
		t.Fatalf("full HP: got %q self=%v, want the buff on self", got, self)
	}
	st.ReadyAt["x_buff"] = 5000
	if got, self := p.Next(st); got != "x_small" || self {
		t.Fatalf("buff on cooldown: got %q, want x_small on the enemy", got)
	}
	st.HPPct = HealBelowPct - 1
	if got, self := p.Next(st); got != "x_heal" || !self {
		t.Fatalf("low HP: got %q, want x_heal on self", got)
	}
	st.HPPct = 100
	st.HeldUntil["x_small"] = 2000
	if got, _ := p.Next(st); got != "x_fin" {
		t.Fatalf("x_small held back: got %q, want x_fin", got)
	}
}

func TestPlanNextRespectsCostAndRange(t *testing.T) {
	skills := []SkillInfo{enemy("a", 1000, 10), enemy("b", 500, 5)}
	skills[0].Cost, skills[0].RangeMm = 50, 3000
	p, _ := ClassPlan("zyw", skills, []string{"a", "b"}, "x_a0")
	st := castState(0)
	for _, s := range skills {
		st.Skills[s.ID] = s
	}
	st.MP = 40
	if got, _ := p.Next(st); got != "b" {
		t.Fatalf("not enough MP for a: got %q", got)
	}
	st.MP, st.DistMm = 100, 5000
	if got, _ := p.Next(st); got != "b" {
		t.Fatalf("a out of range: got %q", got)
	}
	st.ReadyAt["b"] = 10
	if got, _ := p.Next(st); got != "" {
		t.Fatalf("nothing castable: got %q, want the basic attack", got)
	}
}

// Every class in the configuration has a plan (a new class must get one).
func TestEveryConfiguredClassHasAPlan(t *testing.T) {
	data := filepath.Join("..", "..", "..", "..", "data")
	snap, err := worldload.Config(filepath.Join(data, "config"), filepath.Join(data, "schema"))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, r := range snap.TableRows("class/classes") {
		id, _ := r.Data["class_id"].(string)
		if _, err := ClassPlan(id, sampleSkills(), allEquipped, "x_a0"); err != nil {
			t.Errorf("class %s: %v", id, err)
		}
		n++
	}
	if n < 4 {
		t.Fatalf("%d classes in the configuration", n)
	}
}

func TestSkillInfoOf(t *testing.T) {
	d := &pb.SkillDisplay{SkillId: "s", Cost: 7, CooldownMs: 900, RangeMm: 4000, DamageMax: 33, IsFinisher: true,
		TargetRule: pb.SkillTargetRule_SKILL_TARGET_RULE_ENEMY, Movement: pb.SkillMovement_SKILL_MOVEMENT_DASH}
	got := SkillInfoOf(d)
	want := SkillInfo{ID: "s", Cost: 7, CooldownMs: 900, RangeMm: 4000, DamageMax: 33, Finisher: true,
		Target: pb.SkillTargetRule_SKILL_TARGET_RULE_ENEMY, Movement: pb.SkillMovement_SKILL_MOVEMENT_DASH}
	if got != want {
		t.Fatalf("got %+v", got)
	}
}
