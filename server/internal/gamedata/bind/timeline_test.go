package bind

import (
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline/timelinetest"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// formalTimeline binds the timeline kit from the formal configuration.
func formalTimeline(t *testing.T) (TimelineKit, []string) {
	t.Helper()
	snap := formalSnapshot(t)
	kit, gaps, err := Timeline(snap, Bind(snap))
	if err != nil {
		t.Fatalf("timeline: %v", err)
	}
	return kit, gaps
}

// The kernel parameters, the eight standard bars (23 §5,
// build_recommendation) and the basic attack intervals (class/classes) bind
// from the formal configuration; timeline.Params validates.
func TestTimelineBindsFromFormalConfig(t *testing.T) {
	kit, gaps := formalTimeline(t)
	p := kit.Params
	if err := p.Validate(); err != nil {
		t.Fatalf("timeline params: %v", err)
	}
	if p.Step != 50 || p.Metrics.Window != 60000 || p.Metrics.BurstWindow != 3000 || p.Metrics.RecoveryWindow != 5000 {
		t.Errorf("step %d metrics %+v", p.Step, p.Metrics)
	}
	if len(kit.Manuals) != 8 || len(kit.Realms) != 5 {
		t.Fatalf("manuals %d realms %v", len(kit.Manuals), kit.Realms)
	}
	sha := kit.Manuals["qmj_sha"]
	if sha.Class != "qmj" || sha.Role != "DPS" || sha.Basic.SkillID != "qmj_a0" || sha.Basic.Cooldown != 800 || sha.Basic.Route != skill.RouteBasic {
		t.Errorf("杀伐 %+v basic %+v", sha, sha.Basic)
	}
	var bar []build.SkillID
	for _, c := range sha.Bar {
		bar = append(bar, c.SkillID)
	}
	if !slices.Equal(bar, []build.SkillID{"qmj_a1", "qmj_a2", "qmj_s1"}) {
		t.Errorf("杀伐 bar %v", bar)
	}
	if kit.Manuals["zyw_jin"].Basic.Cooldown != 900 || kit.Manuals["zyw_jin"].Role != "TANK" || kit.Manuals["wly_feng"].Role != "CONTROL" {
		t.Errorf("金刚 basic %+v, 御风 role %s", kit.Manuals["zyw_jin"].Basic, kit.Manuals["wly_feng"].Role)
	}
	if len(gaps) == 0 {
		t.Error("effects the kernel cannot express are not reported")
	}
}

// Timeline contracts: field damage folds its ticks into the commit (腐灵毒雾
// 4 × 40% = 160%), repeated strikes multiply (万灵同契 3 × 65%), self shields
// and heals come from the skill's SHIELD and HEAL effects, and control
// effects become control status IDs (镇岳击 daze 0.6 s).
func TestTimelineContractsFromEffects(t *testing.T) {
	kit, _ := formalTimeline(t)
	get := func(m build.ManualID, id build.SkillID) skill.Contract {
		c, ok := kit.Manuals[m].Skills[id]
		if !ok {
			t.Fatalf("%s: no skill %s", m, id)
		}
		return c
	}
	if c := get("bcd_du", "bcd_a1"); c.Coefficient != 16000 {
		t.Errorf("腐灵毒雾 coefficient %d", c.Coefficient)
	}
	if c := get("wly_qi", "wly_q2"); c.Coefficient != 19500 {
		t.Errorf("万灵同契 coefficient %d", c.Coefficient)
	}
	if c := get("qmj_sha", "qmj_a2"); c.SelfShield != 1200 || c.Duration != 3000 {
		t.Errorf("御剑突进 shield %d for %d ms", c.SelfShield, c.Duration)
	}
	if c := get("zyw_jin", "zyw_a1"); !slices.Equal(c.ApplyEffectIDs, []string{"daze"}) || c.Duration != 600 {
		t.Errorf("镇岳击 controls %v for %d ms", c.ApplyEffectIDs, c.Duration)
	}
	if c := get("qmj_sha", "qmj_s1"); len(c.ApplyEffectIDs) != 0 {
		t.Errorf("断岳 carries non-control effects %v", c.ApplyEffectIDs)
	}
	hui := kit.Manuals["bcd_hui"].Mechanics[len(kit.Realms)-1]
	found := false
	for _, s := range hui.Skills {
		found = found || (s.Skill == "bcd_a2" && s.HealCoefficient == 12000 && s.HealMaxHP == 500)
	}
	if !found {
		t.Errorf("回春术 heal mod missing: %+v", hui.Skills)
	}
}

// testdataNames maps the timeline testdata manuals to the formal manual IDs.
var testdataNames = map[string]build.ManualID{
	"青冥·杀伐": "qmj_sha", "青冥·青元": "qmj_qing", "镇岳·金刚": "zyw_jin", "镇岳·血煞": "zyw_xue",
	"百草·毒经": "bcd_du", "百草·回春": "bcd_hui", "万灵·契兽": "wly_qi", "万灵·御风": "wly_feng",
}

// formalID turns a testdata skill ID (QMJ-A1) into the formal one (qmj_a1).
func formalID(id build.SkillID) build.SkillID {
	return build.SkillID(strings.ToLower(strings.ReplaceAll(string(id), "-", "_")))
}

// mechRules renders mechanics as comparable rule lines, keeping only the
// skills in keep (the standard bar and the basic attack) and splitting gains
// per skill; heal mods and self shields are compared separately.
func mechRules(m timeline.Mechanics, keep map[build.SkillID]bool, conv func(build.SkillID) build.SkillID) []string {
	ids := func(ss []build.SkillID) []string {
		var out []string
		for _, s := range ss {
			if s = conv(s); keep[s] {
				out = append(out, string(s))
			}
		}
		sort.Strings(out)
		return out
	}
	var out []string
	for _, r := range m.Resources {
		out = append(out, fmt.Sprintf("res %s target=%v dur=%d tick=%d/%d", r.Status, r.OnTarget, r.Duration, r.TickInterval, r.TickCoef))
		for _, g := range r.Gains {
			for _, s := range ids(g.Skills) {
				out = append(out, fmt.Sprintf("gain %s by %s hps=%d stacks=%d req=%s", r.Status, s, g.HitsPerStack, g.Stacks, g.RequireTarget))
			}
			for _, s := range ids(g.OnTakeHitAfter) {
				out = append(out, fmt.Sprintf("gain %s on take-hit after %s window=%d", r.Status, s, g.Window))
			}
			if g.WhileBuff != "" {
				out = append(out, fmt.Sprintf("gain %s on take-hit while %s min=%d", r.Status, g.WhileBuff, g.MinDamage))
			}
		}
		for _, c := range r.Consumes {
			if s := conv(c.Skill); keep[s] {
				out = append(out, fmt.Sprintf("consume %s by %s %s min=%d group=%d per=%d coefper=%d override=%d without=%d require=%v",
					r.Status, s, c.Mode, c.MinStacks, c.Group, c.GroupPerStack, c.CoefPerStack, c.CoefOverride, c.Without, c.Require))
			}
		}
	}
	for _, c := range m.Cooldowns {
		if keep[conv(c.OnHit)] && keep[conv(c.Reduce)] {
			out = append(out, fmt.Sprintf("cooldown %s→%s req=%s amount=%d icd=%d", conv(c.OnHit), conv(c.Reduce), c.RequireTarget, c.Amount, c.ICD))
		}
	}
	for _, s := range m.Skills {
		if keep[conv(s.Skill)] && (s.SingleTarget != 0 || s.Hits > 1 || s.Group != 0) {
			out = append(out, fmt.Sprintf("mod %s single=%d hits=%d group=%d", conv(s.Skill), s.SingleTarget, s.Hits, s.Group))
		}
	}
	for _, d := range m.Distance {
		out = append(out, fmt.Sprintf("distance %d-%d factor=%d", d.Min, d.Max, d.Factor))
	}
	out = append(out, nodeRules(m, keep, conv)...)
	sort.Strings(out)
	return out
}

// nodeRules renders the buffs and node rules of DEC-2026-089, sorted
// together with the other lines.
func nodeRules(m timeline.Mechanics, keep map[build.SkillID]bool, conv func(build.SkillID) build.SkillID) []string {
	var out []string
	for _, b := range m.Buffs {
		if keep[conv(b.Skill)] {
			out = append(out, fmt.Sprintf("buff %s by %s status=%s target=%v hit=%v stat=%s kind=%d value=%d dur=%d pvp=%v req=%s",
				b.ID, conv(b.Skill), b.Status, b.OnTarget, b.OnHit, b.Stat, b.Kind, b.Value, b.Duration, b.PVPSelfScale, b.RequireTarget))
		}
	}
	for _, r := range m.ManaRefunds {
		out = append(out, fmt.Sprintf("mana on %s min=%d mp=%d icd=%d", r.Status, r.MinStacks, r.MaxMP, r.ICD))
	}
	for _, s := range m.Shields {
		if s.Skill == "" || keep[conv(s.Skill)] {
			out = append(out, fmt.Sprintf("shield skill=%s min=%d after=%s consume=%s hp=%d dur=%d icd=%d", conv(s.Skill), s.MinTargets, s.AfterBuff, s.Consume, s.MaxHP, s.Duration, s.ICD))
		}
	}
	for _, r := range m.Interrupts {
		if keep[conv(r.Skill)] {
			out = append(out, fmt.Sprintf("interrupt %s mp=%d cd=%d", conv(r.Skill), r.MPCost, r.Cooldown))
		}
	}
	sort.Strings(out)
	return out
}

// mechDiff is one known difference between the formal configuration and the
// timeline testdata, with whose side is wrong or why both stand.
type mechDiff struct {
	formal, testdata string // rule line only on that side ("" = none)
	reason           string
}

// knownMechDiffs lists every difference the comparison accepts; anything
// else fails the test (the expectations are not adjusted to the data).
var knownMechDiffs = map[build.ManualID][]mechDiff{
	"zyw_xue": {
		{formal: "consume counter by zyw_a0 ALL min=1 group=5000 per=0 coefper=0 override=18000 without=0 require=false",
			testdata: "consume counter by zyw_a0 ALL min=1 group=0 per=0 coefper=0 override=27000 without=0 require=false",
			reason:   "写法不同：04§6.3 筑基“在180%的基础上再提高50%输出组”；测试数据折成270%，只在没有其他输出组加成时相等"},
	},
	"zyw_jin": {
		{testdata: "res steadfast target=false dur=0 tick=0/0", reason: "配置缺字段：node.zyw_jin_lianqi.skill_ids（金身诀）没有录入，坚守节点未绑定（已登记 D 线）"},
		{testdata: "gain steadfast on take-hit while zyw_a2_guard min=800", reason: "同上，04§6.3 金刚炼气"},
		{testdata: "shield skill= min=0 after=zyw_a2_guard consume=steadfast hp=600 dur=0 icd=0", reason: "配置缺字段：node.zyw_jin_zhuji.skill_ids（金身诀）没有录入，04§6.3 金刚筑基未绑定（已登记 D 线）"},
	},
	"bcd_du": {
		{testdata: "buff bcd_du_zhuji by bcd_a3 status=anti_heal target=true hit=false stat=ANTI_HEAL kind=0 value=4500 dur=4000 pvp=false req=poison_dot",
			reason: "配置缺字段：node.bcd_du_zhuji.skill_ids（封脉术）没有录入，04§7.3 毒经筑基未绑定（已登记 D 线）"},
	},
}

// The mechanics bound from the formal configuration (effects, status,
// skills, manuals and the SKILL-MANUALS-V1 node targets) agree with the
// timeline testdata (manuals.json, 04 §9.1 口径: nodes through 金丹) rule by
// rule, except for the listed differences (P0-D11; ISS-101).
func TestTimelineMechanicsMatchTimelineTestdata(t *testing.T) {
	kit, _ := formalTimeline(t)
	jindan := slices.Index(kit.Realms, "jindan")
	if jindan < 0 {
		t.Fatal("no jindan realm")
	}
	dir := filepath.Join("..", "..", "rules", "combat", "timeline", "testdata")
	for name, m := range timelinetest.Manuals(t, dir) {
		id := testdataNames[name]
		t.Run(string(id), func(t *testing.T) {
			mk, ok := kit.Manuals[id]
			if !ok {
				t.Fatalf("no formal manual %s", id)
			}
			keep := map[build.SkillID]bool{mk.Basic.SkillID: true}
			for _, c := range mk.Bar {
				keep[c.SkillID] = true
			}
			got := mechRules(mk.Mechanics[jindan], keep, func(s build.SkillID) build.SkillID { return s })
			want := mechRules(m.Mechanics, keep, formalID)
			onlyGot, onlyWant := diffLines(got, want)
			for _, d := range knownMechDiffs[id] {
				if (d.formal != "" && !slices.Contains(onlyGot, d.formal)) || (d.testdata != "" && !slices.Contains(onlyWant, d.testdata)) {
					t.Errorf("listed difference no longer occurs (%s): %+v", d.reason, d)
				}
				onlyGot = slices.DeleteFunc(onlyGot, func(l string) bool { return l == d.formal })
				onlyWant = slices.DeleteFunc(onlyWant, func(l string) bool { return l == d.testdata })
			}
			if len(onlyGot)+len(onlyWant) > 0 {
				t.Errorf("formal only:\n  %s\ntestdata only:\n  %s", strings.Join(onlyGot, "\n  "), strings.Join(onlyWant, "\n  "))
			}
			if !slices.Equal(mk.AssumeTarget, m.AssumeTarget) {
				t.Errorf("assume target %v, testdata %v", mk.AssumeTarget, m.AssumeTarget)
			}
		})
	}
}

func diffLines(a, b []string) (onlyA, onlyB []string) {
	for _, l := range a {
		if !slices.Contains(b, l) {
			onlyA = append(onlyA, l)
		}
	}
	for _, l := range b {
		if !slices.Contains(a, l) {
			onlyB = append(onlyB, l)
		}
	}
	return onlyA, onlyB
}

// knownBarDiffs are the accepted contract differences of the standard bars.
var knownBarDiffs = map[build.SkillID]string{
	"bcd_d1": "写法不同：正式配置存每层 70%（效果 consume_layers_per_layer），测试数据存满 3 层 210%；消耗规则按层替换系数，结算相同",
}

// The standard bars' timing, cost and effective coefficients agree with the
// testdata bars.
func TestTimelineBarsMatchTimelineTestdata(t *testing.T) {
	kit, _ := formalTimeline(t)
	dir := filepath.Join("..", "..", "rules", "combat", "timeline", "testdata")
	for name, m := range timelinetest.Manuals(t, dir) {
		mk := kit.Manuals[testdataNames[name]]
		if mk.Basic.Cooldown != m.Basic.Cooldown || mk.Basic.Coefficient != m.Basic.Coefficient {
			t.Errorf("%s basic %d ms %d, testdata %d ms %d", name, mk.Basic.Cooldown, mk.Basic.Coefficient, m.Basic.Cooldown, m.Basic.Coefficient)
		}
		for _, want := range m.Bar {
			id := formalID(want.SkillID)
			got, ok := mk.Skills[id]
			switch {
			case !ok:
				t.Errorf("%s: no skill %s", name, id)
			case got.Cooldown != want.Cooldown || got.Windup != want.Windup || got.Cost != want.Cost || got.Interruptible != want.Interruptible:
				t.Errorf("%s %s: cd %d windup %d cost %d interruptible %v; testdata %+v", name, id, got.Cooldown, got.Windup, got.Cost, got.Interruptible, want)
			case got.Coefficient != want.Coefficient && knownBarDiffs[id] == "":
				t.Errorf("%s %s: coefficient %d, testdata %d", name, id, got.Coefficient, want.Coefficient)
			}
		}
	}
}
