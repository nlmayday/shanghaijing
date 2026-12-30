package tutorial_test

import (
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/domain/tutorial"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

var t0 = time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)

var (
	cfgOnce sync.Once
	cfgSnap *gamedata.Snapshot
	cfgErr  error
)

func formal(t *testing.T) *gamedata.Snapshot {
	t.Helper()
	cfgOnce.Do(func() {
		data := filepath.Join("..", "..", "..", "..", "data")
		reg, err := schema.Load(filepath.Join(data, "schema"))
		if err != nil {
			cfgErr = err
			return
		}
		cfgSnap, cfgErr = (&gamedata.Loader{Schemas: reg, Clock: clock.NewFake(t0)}).Load(filepath.Join(data, "config"))
	})
	if cfgErr != nil {
		t.Fatal(cfgErr)
	}
	return cfgSnap
}

func rules(t *testing.T) tutorial.Rules {
	t.Helper()
	r, err := tutorial.BindRules(formal(t))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// 强制教学五步按 14§7.2 的顺序：进入区域、合法击杀、穿戴成功、技能命中并击杀、提交对话；第三步交付门派武器、背包满直入暂存。
func TestForcedTutorialHasFiveOrderedSteps(t *testing.T) {
	r := rules(t)
	f := r.Forced()
	if f.Mode != tutorial.ModeForced || !f.SkipAll || f.ItemSkip || f.SkipBundle != "bundle_tutorial_weapon" {
		t.Fatalf("forced flow %+v", f)
	}
	want := []string{tutorial.EnterRadius, tutorial.LegalKill, tutorial.EquipSuccess, tutorial.SkillHitAndKill,
		tutorial.SubmitDialogue}
	var got []string
	for i, s := range f.Steps {
		if s.Order != i+1 {
			t.Fatalf("step %s order %d at %d", s.ID, s.Order, i)
		}
		got = append(got, s.Completion)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("completions %v, want %v", got, want)
	}
	if g := f.Steps[2]; g.GrantBundle != "bundle_tutorial_weapon" || g.Recovery != "TO_TUTORIAL_STAGING" {
		t.Fatalf("equip step %+v", g)
	}
	// ISS-330: steps 2 and 4 count only the tutorial fox.
	if f.Steps[1].Recovery != "RESPAWN_TARGET" || !slices.Equal(f.Steps[1].Targets, []string{"m101_tut"}) ||
		!slices.Equal(f.Steps[3].Targets, []string{"m101_tut"}) {
		t.Fatalf("kill step %+v", f.Steps[1])
	}
	if f.Steps[4].NPC != "npc_qh_01" {
		t.Fatalf("talk step %+v", f.Steps[4])
	}
}

// 数值只来自配置：强制教学 3 分钟上限、教学怪 5 秒重生、进入 3 米区域（14§7.2）。
func TestTutorialParamsFromConfig(t *testing.T) {
	r := rules(t)
	if r.TimeLimit() != 3*time.Minute || r.TargetRespawn() != 5*time.Second || r.EnterRadiusMM() != 3000 {
		t.Fatalf("time limit %v respawn %v radius %d", r.TimeLimit(), r.TargetRespawn(), r.EnterRadiusMM())
	}
}

// 本阶段的可跳过教学三项：精英预警（随 MQ105，节点 3）、属性比较、锁定；每项可跳过、可重看。
func TestThreeOptionalTutorials(t *testing.T) {
	r := rules(t)
	var ids []string
	for _, f := range r.Flows() {
		if f.Mode != tutorial.ModeOptional {
			continue
		}
		ids = append(ids, f.ID)
		if !f.ItemSkip || !f.Replayable || f.UnlockNode != 3 || len(f.Steps) != 1 ||
			f.Steps[0].Completion != tutorial.PanelAction {
			t.Errorf("optional flow %+v", f)
		}
	}
	if !slices.Equal(ids, []string{"tut_elite_warning", "tut_compare", "tut_lock"}) {
		t.Fatalf("optional flows %v", ids)
	}
}

// The HUD highlight of a step is what it shows that the step before did
// not (frontend playtest 2026-12-25): step 2 already shows the loot list
// (its kills drop spirit stone), so step 3 (equip the weapon from the bag)
// highlights only the bag button; later steps keep the bag.
func TestForcedStepHUDHighlights(t *testing.T) {
	r := rules(t)
	f := r.Forced()
	if got := r.HUDHighlights(f, 3); !slices.Equal(got, []string{"bag"}) {
		t.Fatalf("step 3 HUD highlights %v, want [bag]", got)
	}
	if !slices.Contains(f.Steps[1].HUD, "loot") {
		t.Fatalf("step 2 HUD %v has no loot list", f.Steps[1].HUD)
	}
	for _, s := range f.Steps[2:] {
		if !slices.Contains(s.HUD, "bag") {
			t.Errorf("step %s HUD %v has no bag", s.ID, s.HUD)
		}
	}
}

// 每步完成条件由服务端判定：事实要与本步的完成条件和目标都相符。
func TestStepMatchesOnlyItsFact(t *testing.T) {
	f := rules(t).Forced()
	cases := []struct {
		step int
		fact tutorial.Fact
		want bool
	}{
		{0, tutorial.Fact{Kind: tutorial.EnterRadius, Ref: "lm_qh_waystone"}, true},
		{0, tutorial.Fact{Kind: tutorial.EnterRadius, Ref: "lm_qh_guci"}, false},
		{1, tutorial.Fact{Kind: tutorial.LegalKill, Ref: "m101_tut"}, true},
		{1, tutorial.Fact{Kind: tutorial.LegalKill, Ref: "m101"}, false}, // ISS-330: only the tutorial fox
		{1, tutorial.Fact{Kind: tutorial.LegalKill, Ref: "m104"}, false},
		{1, tutorial.Fact{Kind: tutorial.EquipSuccess}, false},
		{2, tutorial.Fact{Kind: tutorial.EquipSuccess}, true},
		{3, tutorial.Fact{Kind: tutorial.LegalKill, Ref: "m101_tut"}, false},
		{3, tutorial.Fact{Kind: tutorial.LegalKill, Ref: "m101_tut", SkillHit: true}, true},
		{3, tutorial.Fact{Kind: tutorial.LegalKill, Ref: "m102", SkillHit: true}, false}, // ISS-330: only the tutorial fox
		{4, tutorial.Fact{Kind: tutorial.SubmitDialogue, Ref: "npc_qh_02"}, false},
		{4, tutorial.Fact{Kind: tutorial.SubmitDialogue, Ref: "npc_qh_01"}, true},
	}
	for _, c := range cases {
		if got := f.Steps[c.step].Matches(c.fact); got != c.want {
			t.Errorf("step %s matches %+v = %v, want %v", f.Steps[c.step].ID, c.fact, got, c.want)
		}
	}
}
