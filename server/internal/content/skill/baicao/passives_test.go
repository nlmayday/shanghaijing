package baicao_test

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/content/skill/baicao"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/combattest"
)

const manualsFile = "skill/params/SKILL-MANUALS-V1.yaml"

// nodeSkills is SKILL-MANUALS-V1 node.<effect>.skill_ids.
func nodeSkills(t *testing.T, effect string) []string {
	t.Helper()
	v := strings.Trim(paramLine(t, manualsFile, "node."+effect+".skill_ids"), "[] ")
	var out []string
	for _, s := range strings.Split(v, ",") {
		out = append(out, strings.TrimSpace(s))
	}
	return out
}

// Register adds every behaviour and handler key the alchemist's rows name
// (skills.behavior_id, effects.handler_id of its skills and nodes) and
// refuses to register twice; 毒经炼气 acts on 丹火, the basic attack, as
// its node parameter lists first.
func TestRegisterKeys(t *testing.T) {
	reg := registry(t, nil)
	effects := []string{"bcd_a1_field", "bcd_a1_poison_field", "bcd_a2_heal", "bcd_a3_anti_heal",
		"bcd_d1_detonate", "bcd_d2_settle", "bcd_h1_field", "bcd_h2_shield", "bcd_h2_heal_received"}
	for _, realm := range []string{"lianqi", "zhuji", "jindan", "yuanying", "huashen"} {
		effects = append(effects, "bcd_du_"+realm, "bcd_hui_"+realm)
	}
	for _, s := range allSkills {
		if b := configRow(t, string(s))["behavior_id"]; b != "" && b != "null" {
			if _, ok := reg.Skill(api.BehaviorID(b)); !ok {
				t.Errorf("%s: behavior_id %s not registered", s, b)
			}
		}
	}
	for _, e := range effects {
		h := configRow(t, e)["handler_id"]
		if h == "" || h == "null" {
			continue
		}
		if _, ok := reg.Effect(api.HandlerID(h)); !ok {
			t.Errorf("%s: handler_id %s not registered", e, h)
		}
	}
	if err := baicao.Register(reg); err == nil {
		t.Fatal("registering twice in one registry succeeded")
	}
	if got := nodeSkills(t, "bcd_du_lianqi"); len(got) == 0 || got[0] != "bcd_a0" {
		t.Errorf("node.bcd_du_lianqi.skill_ids %v; the module acts on bcd_a0", got)
	}
	if configRow(t, "bcd_a0")["cast_type"] != "BASIC_ATTACK" {
		t.Error("bcd_a0 is not the basic attack 毒经炼气 counts")
	}
}

// The rows the modules combine agree with the design's numbers as the
// configuration holds them: 毒蚀's layer cap is the status's max_stacks and
// 蚀骨引's cap (04 §7.3 最多 3 层); 封脉术's raised 禁疗 is the plain row plus
// 毒经筑基's 10 percentage points, with the plain row's duration.
func TestCombinedRows(t *testing.T) {
	maxStacks := configRow(t, string(statusPoison)).i64(t, "max_stacks")
	if got := configRow(t, string(rowPoison)).i64(t, "flat_value"); got != maxStacks {
		t.Errorf("bcd_du_lianqi flat_value %d, poison_dot max_stacks %d", got, maxStacks)
	}
	if got := configRow(t, "bcd_d1_detonate").i64(t, "flat_value"); got != maxStacks {
		t.Errorf("bcd_d1_detonate flat_value %d, poison_dot max_stacks %d", got, maxStacks)
	}
	plain, raised := configRow(t, "bcd_a3_anti_heal"), configRow(t, "bcd_du_zhuji_anti_heal")
	node := configRow(t, "bcd_du_zhuji")
	if got, want := raised.i64(t, "flat_value"), plain.i64(t, "flat_value")+node.i64(t, "flat_value"); got != want {
		t.Errorf("bcd_du_zhuji_anti_heal %d, want bcd_a3_anti_heal + bcd_du_zhuji = %d", got, want)
	}
	if raised.ms(t, "duration_ms") != plain.ms(t, "duration_ms") || raised["status_id"] != plain["status_id"] || raised["stat_id"] != plain["stat_id"] {
		t.Error("the raised 禁疗 row differs from the plain one beyond its value")
	}
}

// 毒经炼气 (04 §7.3; every 炼气 node mounts it) counts 丹火 only: 封脉术
// hitting a target in the fog adds no 毒蚀.
func TestDuLianqiOnlyBasicInFog(t *testing.T) {
	f := fixture(t, nil)
	me := caster(f, manualDu, topNode(t, "lianqi"), "bcd_a3")
	d := dummy(f, east(3000))
	f.ApplyEffect(me, d, rowField)
	castAt(t, f, me, "bcd_a3", combattest.Aim{Target: d})
	if n := f.Stacks(d, statusPoison); n != 0 {
		t.Fatalf("封脉术 in the fog added %d layers", n)
	}
	basicHit(t, f, me, d)
	if n := f.Stacks(d, statusPoison); n != 1 {
		t.Fatalf("丹火 in the fog: %d layers", n)
	}

}

// 封脉术 below 毒经筑基 puts the plain 禁疗 on a poisoned target.
func TestSealBelowZhujiPlain(t *testing.T) {
	f := fixture(t, nil)
	me := caster(f, manualDu, topNode(t, "lianqi"), "bcd_a3")
	d := dummy(f, east(3000))
	poison(f, me, d, 2)
	castAt(t, f, me, "bcd_a3", combattest.Aim{Target: d})
	f.Advance(tick(t))
	if got, want := f.Stat(d, "ANTI_HEAL"), configRow(t, "bcd_a3_anti_heal").i64(t, "flat_value"); got != want {
		t.Fatalf("禁疗 %d below 毒经筑基, want %d", got, want)
	}
}

// The nodes past 筑基 are not opened: they are registered (the
// configuration check) and fail when mounted instead of silently doing
// nothing. The 炼气 and 筑基 nodes of both manuals mount (回春经's since the
// P2-F03b post-heal timing).
func TestUnopenedNodesFail(t *testing.T) {
	reg := registry(t, nil)
	for _, k := range []string{"bcd_du_jindan", "bcd_du_yuanying", "bcd_du_huashen", "bcd_hui_jindan", "bcd_hui_yuanying", "bcd_hui_huashen"} {
		h, ok := reg.Effect(api.HandlerID(k))
		if !ok {
			t.Fatalf("%s not registered", k)
		}
		if err := h.OnApply(nil, api.EffectInstance{Effect: api.EffectID(k)}); err == nil {
			t.Errorf("%s mounted without an error", k)
		}
	}
	for _, k := range []string{"bcd_du_lianqi", "bcd_du_zhuji", "bcd_hui_lianqi", "bcd_hui_zhuji"} {
		h, _ := reg.Effect(api.HandlerID(k))
		if err := h.OnApply(nil, api.EffectInstance{Effect: api.EffectID(k)}); err != nil {
			t.Errorf("%s: %v", k, err)
		}
	}
}
