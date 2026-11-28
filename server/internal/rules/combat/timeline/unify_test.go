package timeline

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// kernelCalls counts the combat.X calls in the package's non-test sources.
func kernelCalls(t *testing.T) map[string]int {
	t.Helper()
	fset := token.NewFileSet()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int{}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == "combat" {
				out[sel.Sel.Name]++
			}
			return true
		})
	}
	return out
}

// Rule D1 (docs/architecture/combat-and-items.md §5, §6): the timeline has
// no settlement of its own. Statuses stack through combat.StackStatus and
// are consumed through combat.ConsumeStatus, DOT ticks go through
// combat.DotTick, shields expire through combat.ExpireShields, and direct
// hits enter combat.ResolveHit at exactly one place.
func TestTimelineSettlesThroughKernel(t *testing.T) {
	calls := kernelCalls(t)
	for _, fn := range []string{"StackStatus", "ConsumeStatus", "DotTick", "NewDot", "RefreshDot", "ExpireShields",
		"ApplyDamage", "ResolveHeal", "ResolveShield", "ResolveLifesteal", "ApplyControl", "Interrupt", "EvaluateTriggers", "LookupStatus"} {
		if calls[fn] == 0 {
			t.Errorf("timeline does not call combat.%s", fn)
		}
	}
	if calls["ResolveHit"] != 1 {
		t.Errorf("combat.ResolveHit called at %d places, want exactly one (DOT ticks use combat.DotTick)", calls["ResolveHit"])
	}
	// Stack limits and tick behaviour come from the status dictionary and
	// the effect, not from timeline-only resource fields.
	rt := reflect.TypeOf(ResourceDef{})
	for _, f := range []string{"ID", "MaxStacks", "TickCoefPerStack"} {
		if _, ok := rt.FieldByName(f); ok {
			t.Errorf("ResourceDef still has its own %s", f)
		}
	}
	if _, ok := rt.FieldByName("Status"); !ok {
		t.Error("ResourceDef has no Status (status dictionary ID)")
	}
}

// dotManual is 毒经 with only its basic attack: one application of 毒蚀 at
// the basic attack's commit, never refreshed.
func dotManual(t *testing.T, windup num.Millis) (Params, Combatant, Combatant, Scenario, string) {
	t.Helper()
	p, f := loadKernel(t)
	m := manual(t, "bcd_du")
	c := striker(f, m, 10000)
	c.SkillBar = nil
	c.BasicAttack.Cooldown = 100_000
	c.BasicAttack.Windup, c.BasicAttack.CommitAt = windup, windup
	dot := ""
	for _, r := range m.Mechanics.Resources {
		if r.TickInterval > 0 {
			dot = r.Status
		}
	}
	return p, c, woodDummy(f, m), manualScenario(m, 10_000), dot
}

func dotTicks(r Result, id string) []Event {
	var out []Event
	for _, e := range r.Events {
		if e.Kind == EventHit && string(e.Skill) == id {
			out = append(out, e)
		}
	}
	return out
}

// 05 §8 through combat.DotTick: ticks are scheduled from the application
// (not from a global grid), one full interval apart, and a tick at exactly
// the expiry counts: 6 s / 1 s gives 6 ticks. Each tick equals the kernel's
// DotTick on the locked attacker snapshot.
func TestDotTicksFollowKernelSchedule(t *testing.T) {
	for _, windup := range []num.Millis{0, 300} {
		p, c, d, sc, id := dotManual(t, windup)
		r := run(t, p, sc, c, d)
		ticks := dotTicks(r, id)
		want := combat.NewDot("a", id, snapshotOf(c.Panel), 1000, 0, windup, 6000, 1000)
		want.Stacks = 1
		if int64(len(ticks)) != want.TotalTicks() {
			var at []num.Millis
			for _, e := range ticks {
				at = append(at, e.At)
			}
			t.Fatalf("windup %d: ticks at %v, want %d ticks", windup, at, want.TotalTicks())
		}
		for i, e := range ticks {
			if at := windup + num.Millis(i+1)*1000; e.At != at {
				t.Errorf("windup %d: tick %d at %d, want %d", windup, i, e.At, at)
			}
			hit, err := combat.DotTick(p.Combat, want, combat.DotTickInput{Target: snapshotOf(d.Panel), TargetAnchors: d.Anchors, Scene: sc.Scene, EventID: sc.Seed, Seq: 1}, contract.PlatformStreams{})
			if err != nil {
				t.Fatal(err)
			}
			if e.Hit.Final != hit.Final || e.Hit.Raw != hit.Raw || e.Hit.Critical {
				t.Errorf("tick %d: %+v, kernel %+v", i, e.Hit, hit)
			}
		}
	}
}

// Every resource names a registered status (05 §7.0.1 "未登记状态不得进入");
// a DOT status needs a duration and a tick interval, other statuses none.
func TestResourceStatusFromDictionary(t *testing.T) {
	p, f := loadKernel(t)
	m := manual(t, "bcd_du")
	cases := map[string]ResourceDef{
		"unregistered":     {Status: "DU_SHI", OnTarget: true, Duration: 6000, TickInterval: 1000, TickCoef: 1000},
		"dot without tick": {Status: "poison_dot", OnTarget: true, Duration: 6000},
		"tick on non-DOT":  {Status: "sword_qi", Duration: 6000, TickInterval: 1000, TickCoef: 1000},
	}
	for name, d := range cases {
		c := striker(f, m, 10000)
		c.Mechanics = Mechanics{Resources: []ResourceDef{d}}
		_, err := Run(p, manualScenario(m, 1000), []Combatant{c, woodDummy(f, m)})
		if err == nil {
			t.Errorf("%s accepted", name)
		}
		if name == "unregistered" && !errors.Is(err, combat.ErrUnknownStatus) {
			t.Errorf("unregistered status: %v", err)
		}
	}
}

// Stack limits come from the status dictionary: lowering 剑气's max stacks in
// the dictionary lowers it in the timeline.
func TestStatusMaxStacksFromDictionary(t *testing.T) {
	p, f := loadKernel(t)
	st := p.Combat.Control.Statuses
	p.Combat.Control.Statuses = nil
	found := false
	for _, s := range st {
		if s.ID == "sword_qi" {
			s.MaxStacks, found = 2, true
		}
		p.Combat.Control.Statuses = append(p.Combat.Control.Statuses, s)
	}
	if !found {
		p.Combat.Control.Statuses = append(p.Combat.Control.Statuses, combat.StatusDef{ID: "sword_qi", Category: combat.CategorySchoolResource,
			Stack: combat.StackLayers, MaxStacks: 2, Dispel: combat.DispelNone, EndRules: []combat.EndRule{combat.EndExpire, combat.EndConsumed}})
	}
	m := manual(t, "qmj_qing")
	c := striker(f, m, 10000)
	c.SkillBar = nil
	r := run(t, p, manualScenario(m, 6000), c, woodDummy(f, m))
	gained := false
	for _, e := range r.Events {
		if e.Kind != EventResource {
			continue
		}
		gained = true
		if strings.HasSuffix(e.Note, "=3") {
			t.Fatalf("剑气 above the dictionary's 2 layers: %+v", e)
		}
	}
	if !gained {
		t.Fatal("no 剑气 gained")
	}
}

// 05 §6.2: a shield ends at its expiry; damage after it reaches HP.
func TestShieldExpires(t *testing.T) {
	p := metricKernel(t)
	_, f := loadKernel(t)
	s := plainStriker(f)
	s.BasicAttack = skill.Contract{}
	s.SkillBar = []skill.Contract{{SkillID: "shield", Route: skill.RouteCore, Cooldown: 100_000, SelfShield: 1000, Duration: 1500, ChargeCount: 1}}
	d := woodDummy(f, jsonManual{DummyIntervalMS: 1000})
	d.Panel.Stats[attr.StatAtkMin] = attr.StatValue{Stat: attr.StatAtkMin, Effective: 100}
	d.Panel.Stats[attr.StatAtkMax] = attr.StatValue{Stat: attr.StatAtkMax, Effective: 100}
	r := run(t, p, plainScenario(combat.ScenePVE), s, d)
	for _, e := range r.Events {
		if e.Kind != EventHit || e.Source != "z" || e.At > 3000 {
			continue
		}
		shielded := e.Damage.Shielded > 0
		if want := e.At < 1500; shielded != want {
			t.Errorf("hit at %d shielded=%v, want %v (shield expires at 1500)", e.At, shielded, want)
		}
	}
}

// 05 §7.0.1: only hard control (category HARD_CC) stops casting; a root
// leaves the target attacking.
func TestRootDoesNotStopCasting(t *testing.T) {
	p, f := loadKernel(t)
	a := anchorFighter(f, "a", 0)
	b := anchorFighter(f, "b", 1)
	root := skill.Contract{SkillID: "root", Route: skill.RouteCore, Cooldown: 100_000, Coefficient: 1000, ApplyEffectIDs: []string{"ROOT"}, Duration: 3000, ChargeCount: 1}
	b.SkillBar = []skill.Contract{root}
	b.Policy = Policy{Kind: PolicyPriority, Priority: []build.SkillID{"root"}}
	r := run(t, p, pvp(3, 3000), a, b)
	n := 0
	for _, e := range r.Events {
		if e.Kind == EventCommit && e.Source == "a" && e.At > 0 && e.At < 3000 {
			n++
		}
	}
	if n == 0 {
		t.Fatal("rooted combatant stopped attacking")
	}
}
