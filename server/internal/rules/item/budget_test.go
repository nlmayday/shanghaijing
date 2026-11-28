package item

import (
	"reflect"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

type affixSpec struct {
	id   build.AffixID
	tier int
}

func makeInstance(t *testing.T, p Params, node build.Node, slot build.SlotID, grade build.Grade, apt num.BPS, specs ...affixSpec) build.EquipmentInstance {
	t.Helper()
	tmpl := map[build.SlotID]build.TemplateID{"ring": "eq-lq-ring", "bracer": "eq-lq-wrist", "pendant": "eq-lq-jade"}[slot]
	level := int(node) * 5
	if node > 4 {
		tmpl = slotTemplates[slot]
	}
	inst := build.EquipmentInstance{TemplateID: tmpl, ItemLevel: level, Node: node, Slot: slot, Grade: grade,
		Aptitude: apt, BaseShare: 7000, RuleVersion: p.Roll.Version}
	for _, s := range specs {
		v, err := AffixValue(p, s.id, s.tier, node)
		if err != nil {
			t.Fatal(err)
		}
		inst.Affixes = append(inst.Affixes, build.Affix{AffixID: s.id, Tier: s.tier, Value: v})
	}
	return inst
}

func phases(actions []string) []string {
	var out []string
	for _, a := range actions {
		if !strings.Contains(a, " ") {
			out = append(out, a)
		}
	}
	return out
}

// 02_requirements/07 §7.2 example 1: shen ring, aptitude 0.95, three T5
// (attack, lifesteal, percent pen): lowering the base share to 65% is enough;
// no tier is lowered. At aptitude 1.00 nothing triggers.
func TestBudgetExample1Ring(t *testing.T) {
	p := loadParams(t)
	inst := makeInstance(t, p, 20, "ring", "shen", 9500, affixSpec{"aff_atk", 5}, affixSpec{"aff_lifesteal", 5}, affixSpec{"aff_percent_pen", 5})
	rc, err := Recheck(p, inst)
	if err != nil {
		t.Fatal(err)
	}
	if rc.Fits {
		t.Fatalf("aptitude 0.95 should exceed: %+v", rc)
	}
	out, err := FitBudget(p, inst, contract.PlatformStreams{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := phases(out.Budget.Actions); !reflect.DeepEqual(got, []string{ActionLowerBaseShare}) {
		t.Errorf("actions %v", out.Budget.Actions)
	}
	if out.Instance.BaseShare != 6500 || !out.Budget.Fits || !reflect.DeepEqual(out.Instance.Affixes, inst.Affixes) {
		t.Errorf("result %+v", out.Instance)
	}
	inst.Aptitude = 10000
	rc, _ = Recheck(p, inst)
	if !rc.Fits {
		t.Errorf("aptitude 1.00 should fit: %+v", rc)
	}
	out, _ = FitBudget(p, inst, contract.PlatformStreams{}, 1)
	if len(out.Budget.Actions) != 0 || out.Instance.BaseShare != 7000 {
		t.Errorf("aptitude 1.00 handled: %+v", out.Budget)
	}
}

// Example 2: shen set bracer, aptitude 1.00: lowering the base share is not
// enough, tiers are lowered one by one in reverse draw order.
func TestBudgetExample2SetBracer(t *testing.T) {
	p := loadParams(t)
	inst := makeInstance(t, p, 20, "bracer", "shen", 10000, affixSpec{"aff_atk", 5}, affixSpec{"aff_atk_speed", 5}, affixSpec{"aff_crit", 5})
	inst.SetID = "test_set"
	out, err := FitBudget(p, inst, contract.PlatformStreams{}, 2)
	if err != nil {
		t.Fatal(err)
	}
	ph := phases(out.Budget.Actions)
	if len(ph) != 2 || ph[0] != ActionLowerBaseShare || ph[1] != ActionDowngradeTier {
		t.Fatalf("actions %v", out.Budget.Actions)
	}
	first := ""
	for _, a := range out.Budget.Actions {
		if strings.HasPrefix(a, ActionDowngradeTier+" ") {
			first = a
			break
		}
	}
	if !strings.HasPrefix(first, ActionDowngradeTier+" 3:") {
		t.Errorf("first downgrade should hit the last affix: %q", first)
	}
	if !out.Budget.Fits || len(out.Instance.Affixes) != 3 || out.Instance.Grade != "shen" || out.Instance.Aptitude != 10000 {
		t.Errorf("result %+v %+v", out.Instance, out.Budget)
	}
	for _, a := range out.Instance.Affixes {
		if a.Tier < 3 {
			t.Errorf("tier below the shen minimum: %+v", a)
		}
	}
}

// ITEM-015: unique jade, shen, aptitude 0.90, unique effect at the 35% cap:
// all four steps run and two T3 affixes remain; at 34% or aptitude 0.91 the
// three T3 affixes fit.
func TestBudgetUniqueJadeDropsAffix(t *testing.T) {
	p := loadParams(t)
	inst := makeInstance(t, p, 20, "pendant", "shen", 9000, affixSpec{"aff_hp", 3}, affixSpec{"aff_move", 3}, affixSpec{"aff_shield", 3})
	inst.UniqueID = "test_jade_cap"
	out, err := FitBudget(p, inst, contract.PlatformStreams{}, 77)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{ActionLowerBaseShare, ActionDowngradeTier, ActionRerollCheaper, ActionDropLast}
	if got := phases(out.Budget.Actions); !reflect.DeepEqual(got, want) {
		t.Fatalf("phases %v, want %v (actions %v)", got, want, out.Budget.Actions)
	}
	if len(out.Instance.Affixes) != 2 || !out.Budget.Fits || out.Instance.BaseShare != 5500 {
		t.Fatalf("result %+v %+v", out.Instance, out.Budget)
	}
	for _, a := range out.Instance.Affixes {
		if a.Tier != 3 {
			t.Errorf("tier %d", a.Tier)
		}
	}
	if out.Instance.Grade != "shen" || out.Instance.Aptitude != 9000 {
		t.Error("grade or aptitude changed")
	}
	again, _ := FitBudget(p, inst, contract.PlatformStreams{}, 77)
	if !reflect.DeepEqual(again, out) {
		t.Error("replay differs")
	}
	for _, c := range []struct {
		unique build.UniqueID
		apt    num.BPS
	}{{"test_jade_low", 9000}, {"test_jade_cap", 9100}} {
		inst.UniqueID, inst.Aptitude = c.unique, c.apt
		r, err := FitBudget(p, inst, contract.PlatformStreams{}, 77)
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Instance.Affixes) != 3 || !r.Budget.Fits {
			t.Errorf("%s aptitude %d: %d affixes, actions %v", c.unique, c.apt, len(r.Instance.Affixes), r.Budget.Actions)
		}
		for _, a := range r.Budget.Actions {
			if a == ActionDropLast {
				t.Errorf("%s aptitude %d dropped an affix", c.unique, c.apt)
			}
		}
	}
}

// Over budget is refused, exactly at budget accepted, just under through
// rounding accepted. The rounding case would be rejected by an
// implementation that reads nominal tier costs.
func TestRecheckThreeClasses(t *testing.T) {
	p := loadParams(t)
	exact := makeInstance(t, p, 1, "ring", "ling", 10000, affixSpec{"aff_crit_dmg", 5}, affixSpec{"aff_elite_dmg", 5})
	rc, err := Recheck(p, exact)
	if err != nil {
		t.Fatal(err)
	}
	total := rc.Exact.Base.Add(rc.Exact.Affix).Add(rc.Exact.Reserved)
	if !rc.Fits || !total.Equal(rc.Exact.Natural) || !rc.Exact.Natural.Equal(NewEPU(270, 1)) {
		t.Errorf("exact case: %+v total %v", rc, total)
	}
	over := makeInstance(t, p, 1, "ring", "ling", 10000, affixSpec{"aff_crit_dmg", 5}, affixSpec{"aff_elite_dmg", 5}, affixSpec{"aff_lifesteal", 1})
	if rc, _ := Recheck(p, over); rc.Fits {
		t.Errorf("over case accepted: %+v", rc)
	}
	under := makeInstance(t, p, 20, "ring", "ling", 10000, affixSpec{"aff_atk", 5}, affixSpec{"aff_normal_dmg", 4}, affixSpec{"aff_crit_dmg", 3})
	rc, _ = Recheck(p, under)
	if !rc.Fits || total.Cmp(rc.Exact.Natural) > 0 {
		t.Errorf("rounding-under case: %+v", rc)
	}
	nominal := NewEPU(189, 1)
	for _, a := range under.Affixes {
		c, _ := AffixNominalCost(p, a.AffixID, a.Tier)
		nominal = nominal.Add(c)
	}
	if nominal.Cmp(rc.Exact.Natural) <= 0 {
		t.Errorf("nominal total %v should exceed natural %v", nominal, rc.Exact.Natural)
	}
	// The recheck reports the three parts separately.
	if !rc.Exact.Base.Equal(NewEPU(138*2200, 1615)) || !rc.Exact.Affix.Equal(NewEPU(40*2200, 1615).Add(NewEPU(144, 10)).Add(NewEPU(12, 1))) || rc.Exact.Reserved.Sign() != 0 {
		t.Errorf("parts %v %v %v", rc.Exact.Base, rc.Exact.Affix, rc.Exact.Reserved)
	}
	if rc.Natural != 270000 || rc.Base != rc.Exact.Base.mustMilli() {
		t.Errorf("milli-EPU audit fields %+v", rc)
	}
	set := makeInstance(t, p, 20, "bracer", "shen", 10000)
	set.SetID = "test_set"
	rc, _ = Recheck(p, set)
	if !rc.Exact.Reserved.Equal(NewEPU(99, 1)) {
		t.Errorf("set reserve %v, want 99", rc.Exact.Reserved)
	}
}

// Unused budget turns into nothing: a piece far under budget keeps its
// sources and base share.
func TestUnusedBudgetStaysUnused(t *testing.T) {
	p := loadParams(t)
	inst := makeInstance(t, p, 20, "ring", "shen", 15000)
	before, err := InstanceSources(p, inst, 0)
	if err != nil {
		t.Fatal(err)
	}
	out, err := FitBudget(p, inst, contract.PlatformStreams{}, 5)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := InstanceSources(p, out.Instance, 0)
	if !reflect.DeepEqual(before, after) || len(out.Budget.Actions) != 0 || out.Instance.BaseShare != 7000 {
		t.Errorf("unused budget changed the instance: %+v", out.Budget)
	}
}

// Generate runs the recheck: every generated unique jade fits its budget.
func TestGenerateAppliesRecheck(t *testing.T) {
	p := loadParams(t)
	for ev := uint64(1); ev <= 300; ev++ {
		req := request(ev, "pendant", "shen")
		req.UniqueID = "test_jade_cap"
		req.AptitudeScheme = "natural"
		r, err := Generate(p, req, contract.PlatformStreams{})
		if err != nil {
			t.Fatal(err)
		}
		if !r.Budget.Fits {
			t.Fatalf("event %d over budget: %+v", ev, r.Budget)
		}
		rc, _ := Recheck(p, r.Instance)
		if !rc.Fits {
			t.Fatalf("event %d instance fails its own recheck", ev)
		}
		checkLegal(t, p, r.Instance)
	}
}
