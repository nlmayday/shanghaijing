package wanling_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/content/skill/wanling"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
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

// Register adds every behaviour and handler key the beast tamer's rows
// name (skills.behavior_id, effects.handler_id of its skills and nodes),
// refuses to register twice, and the skills the modules name for the
// nodes are the node parameters' (契兽诀炼气 counts the basic attack,
// 契兽诀筑基 acts on 灵兽扑袭, 御风诀筑基 is [缚灵术, 御风步]).
func TestRegisterKeys(t *testing.T) {
	reg := registry(t, nil)
	effects := []string{"wly_a2_root", "wly_q1_mark", "wly_q2_strikes", "wly_f1_field", "wly_f1_slow", "wly_f2_return_point"}
	for _, realm := range []string{"lianqi", "zhuji", "jindan", "yuanying", "huashen"} {
		effects = append(effects, "wly_qi_"+realm, "wly_feng_"+realm)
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
		if h == "" || h == "return_point" { // return_point is the kernel's
			continue
		}
		if _, ok := reg.Effect(api.HandlerID(h)); !ok {
			t.Errorf("%s: handler_id %s not registered", e, h)
		}
	}
	if err := wanling.Register(reg); err == nil {
		t.Fatal("registering twice in one registry succeeded")
	}
	for effect, want := range map[string][]string{
		"wly_qi_lianqi": {"wly_a0"}, "wly_qi_zhuji": {"wly_a1"}, "wly_feng_zhuji": {"wly_a2", "wly_a3"},
	} {
		if got := nodeSkills(t, effect); !slices.Equal(got, want) {
			t.Errorf("node.%s.skill_ids %v; the module acts on %v", effect, got, want)
		}
	}
	if configRow(t, "wly_a0")["cast_type"] != "BASIC_ATTACK" {
		t.Error("wly_a0 is not the basic attack 契兽诀炼气 counts")
	}
}

// 契兽诀炼气 (04 §8.3): flat_value consecutive 灵弹 hits on the same target
// mark it for the row's duration; one hit fewer does not, and 灵兽扑袭
// hits do not count.
func TestQiLianqi(t *testing.T) {
	node := configRow(t, "wly_qi_lianqi")
	need := int(node.i64(t, "flat_value"))
	f := fixture(t, nil)
	me := caster(f, manualQi, topNode(t, "lianqi"), "wly_a1")
	d := dummy(f, east(3000))
	castAt(t, f, me, "wly_a1", combattest.Aim{Target: d})
	for range need - 1 {
		basicHit(t, f, me, d)
	}
	if f.Stacks(d, statusMark) != 0 {
		t.Fatalf("marked after %d basic hits and a pounce", need-1)
	}
	basicHit(t, f, me, d)
	expireAfter(t, f, d, statusMark, node.ms(t, "duration_ms"))
}

// 契兽诀筑基 (04 §8.3; DEC-2026-089: 扑袭只刷新已带兽印目标): 灵兽扑袭 on a
// marked target adds the node row to its output group for that hit
// (DAMAGE_BONUS) and refreshes the mark once; on an unmarked target it
// neither gains the bonus nor marks. Below 筑基 there is no bonus.
func TestQiZhuji(t *testing.T) {
	markDur := configRow(t, "wly_q1_mark").ms(t, "duration_ms")
	f := fixture(t, nil)
	me := caster(f, manualQi, topNode(t, "zhuji"), "wly_q1", "wly_a1")
	plain, marked := dummy(f, east(3000)), dummy(f, north(3000))
	castAt(t, f, me, "wly_a1", combattest.Aim{Target: plain})
	if hs := hitsBy(f, me, "wly_a1"); len(modsOf(hs[0], api.ModDamageBonus)) != 0 || f.Stacks(plain, statusMark) != 0 {
		t.Fatalf("unmarked target: mods %v, mark %d", hs[0].Report.Mods, f.Stacks(plain, statusMark))
	}
	castAt(t, f, me, "wly_q1", combattest.Aim{Target: marked})
	marking := f.Now()
	f.Advance(f.CooldownEnd(me, "wly_a1") - f.Now())
	castAt(t, f, me, "wly_a1", combattest.Aim{Target: marked})
	pounced := f.Now()
	hs := hitsBy(f, me, "wly_a1")
	last := hs[len(hs)-1]
	if got := modsOf(last, api.ModDamageBonus); !slices.Equal(got, []api.EffectID{"wly_qi_zhuji"}) {
		t.Fatalf("pounce on a marked target: damage bonus rows %v", got)
	}
	f.AssertFormula(last)
	f.Advance(marking + markDur - f.Now())
	if f.Stacks(marked, statusMark) == 0 {
		t.Fatal("the mark was not refreshed by the pounce")
	}
	expireAfter(t, f, marked, statusMark, pounced+markDur-f.Now())

	g := fixture(t, nil)
	low := caster(g, manualQi, topNode(t, "lianqi"), "wly_q1", "wly_a1")
	d := dummy(g, east(3000))
	castAt(t, g, low, "wly_q1", combattest.Aim{Target: d})
	castAt(t, g, low, "wly_a1", combattest.Aim{Target: d})
	if hs := hitsBy(g, low, "wly_a1"); len(hs[0].Report.Mods) != 0 {
		t.Fatalf("炼气 pounce got modifiers %v", hs[0].Report.Mods)
	}
}

// 御风诀炼气 (04 §8.3): after 御风步 the tamer carries the node's speed
// buff (its row's status and stat) for the row's duration; it does not
// touch any windup. Below the node, or without 御风步, there is none.
func TestFengLianqi(t *testing.T) {
	node := configRow(t, "wly_feng_lianqi")
	f := fixture(t, nil)
	me := caster(f, manualFeng, topNode(t, "lianqi"), "wly_a3")
	if f.Stacks(me, statusBuff) != 0 {
		t.Fatal("speed buff before 御风步: the mounted node gives it")
	}
	bonus := func() int64 { return f.Stat(me, attr.StatMoveSpeedBonus) }
	before := bonus()
	castAt(t, f, me, "wly_a3", combattest.Aim{Facing: 0})
	f.Advance(tick(t)) // the panel is recomputed at the next movement phase
	if got, want := bonus(), before+node.i64(t, "flat_value"); got != want {
		t.Fatalf("MOVE_SPEED_BONUS after 御风步 %d, want %d", got, want)
	}
	expireAfter(t, f, me, statusBuff, node.ms(t, "duration_ms")-tick(t))
	f.Advance(tick(t))
	if bonus() != before {
		t.Fatalf("MOVE_SPEED_BONUS %d after the buff, want %d", bonus(), before)
	}
}

// 御风诀筑基 (04 §8.3): a 缚灵术 hit takes flat_value off 御风步's remaining
// cooldown, at most once per the row's trigger ICD; other skills' hits
// (灵弹) neither reduce it nor use up the ICD (api.ErrNotFired).
func TestFengZhuji(t *testing.T) {
	cut := num.Millis(configRow(t, "wly_feng_zhuji").i64(t, "flat_value"))
	f := fixture(t, nil)
	me := caster(f, manualFeng, topNode(t, "zhuji"), "wly_a2", "wly_a3")
	d := dummy(f, east(4000))
	f.Move(me, north(10_000))
	castAt(t, f, me, "wly_a3", combattest.Aim{Facing: 0})
	f.Move(me, origin)
	ready := f.CooldownEnd(me, "wly_a3")
	basicHit(t, f, me, d)
	if f.CooldownEnd(me, "wly_a3") != ready {
		t.Fatal("a 灵弹 hit reduced 御风步's cooldown")
	}
	castAt(t, f, me, "wly_a2", combattest.Aim{Point: east(4000)})
	if got := f.CooldownEnd(me, "wly_a3"); got != ready-cut {
		t.Fatalf("御风步 ready at %d after 缚灵术, want %d - %d", got, ready, cut)
	}
}
