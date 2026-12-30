package gmgrant

import (
	"reflect"
	"sync"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item/itemtest"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

var (
	paramsOnce sync.Once
	params     item.Params
)

func testParams(t *testing.T) item.Params {
	t.Helper()
	paramsOnce.Do(func() { params = itemtest.Load(t, "../../rules") })
	return params
}

func u32(v uint32) *uint32 { return &v }
func i64(v int64) *int64   { return &v }

// Without aptitude and affixes the instance is rolled by the generation rule
// on RNG_GEN of the grant's own generation event: same event, same instance.
// Only generation input is stored (rule I1).
func TestGenerateEquipmentRolled(t *testing.T) {
	p := testParams(t)
	spec := &pb.GrantEquipmentSpec{TemplateId: "eq-lq-wpn-qm", QualityId: "ling"}
	eq, ref, err := generateEquipment(p, spec, 9001, 11)
	if err != nil || ref != nil || eq == nil {
		t.Fatalf("eq %v refusal %v err %v", eq, ref, err)
	}
	if eq.ItemLevel != 1 || eq.Node != 1 || eq.SlotID != "weapon" || eq.QualityID != "ling" || eq.AptitudeBandID == "" ||
		eq.AptitudeMicro <= 0 || eq.AptitudeMicro%microPerBPS != 0 || eq.RuleVersion == "" || eq.SeedBranch == "" ||
		eq.OriginalOwnerID != 11 || eq.BaseShare <= 0 {
		t.Errorf("rolled instance %+v", eq)
	}
	again, _, _ := generateEquipment(p, spec, 9001, 11)
	if !reflect.DeepEqual(eq, again) {
		t.Errorf("same generation event gave %+v then %+v", eq, again)
	}
}

// Given aptitude and affixes are used as is; affix values come from the
// formula library at the instance's node.
func TestGenerateEquipmentGiven(t *testing.T) {
	p := testParams(t)
	spec := &pb.GrantEquipmentSpec{TemplateId: "eq-lq-wpn-qm", QualityId: "ling", AptitudeMicro: i64(1_000_000),
		Affixes: []*pb.GrantAffixSpec{{AffixId: "aff_atk", Tier: 1}}}
	eq, ref, err := generateEquipment(p, spec, 9002, 11)
	if err != nil || ref != nil {
		t.Fatalf("refusal %v err %v", ref, err)
	}
	want, err := item.AffixValue(p, build.AffixID("aff_atk"), 1, build.Node(eq.Node))
	if err != nil {
		t.Fatal(err)
	}
	if eq.AptitudeMicro != 1_000_000 || len(eq.Affixes) != 1 || eq.Affixes[0].AffixID != "aff_atk" ||
		eq.Affixes[0].Tier != 1 || eq.Affixes[0].Value != want {
		t.Errorf("given instance %+v, want aff_atk T1 = %d", eq, want)
	}
}

// Specs the configuration does not allow are refused with a GM code.
func TestGenerateEquipmentRefusals(t *testing.T) {
	p := testParams(t)
	unknown, outOfRange := pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN, pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE
	for name, c := range map[string]struct {
		spec *pb.GrantEquipmentSpec
		want pb.ErrorCode
	}{
		"template":          {&pb.GrantEquipmentSpec{TemplateId: "eq-none", QualityId: "ling"}, unknown},
		"quality":           {&pb.GrantEquipmentSpec{TemplateId: "eq-lq-wpn-qm", QualityId: "gold"}, unknown},
		"level of realm":    {&pb.GrantEquipmentSpec{TemplateId: "eq-lq-wpn-qm", QualityId: "ling", ItemLevel: u32(100)}, outOfRange},
		"level zero":        {&pb.GrantEquipmentSpec{TemplateId: "eq-lq-wpn-qm", QualityId: "ling", ItemLevel: u32(0)}, outOfRange},
		"aptitude step":     {&pb.GrantEquipmentSpec{TemplateId: "eq-lq-wpn-qm", QualityId: "ling", AptitudeMicro: i64(1_000_050)}, outOfRange},
		"aptitude band":     {&pb.GrantEquipmentSpec{TemplateId: "eq-lq-wpn-qm", QualityId: "ling", AptitudeMicro: i64(100)}, outOfRange},
		"affix not in slot": {withAffix("aff_hp", 1), outOfRange},
		"affix unknown":     {withAffix("aff_none", 1), outOfRange},
		"affix tier":        {withAffix("aff_atk", 9), outOfRange},
		"affix twice": {&pb.GrantEquipmentSpec{TemplateId: "eq-lq-wpn-qm", QualityId: "ling",
			Affixes: []*pb.GrantAffixSpec{{AffixId: "aff_atk", Tier: 1}, {AffixId: "aff_atk", Tier: 2}}}, outOfRange},
	} {
		eq, ref, err := generateEquipment(p, c.spec, 9003, 11)
		if err != nil || ref == nil || ref.code != c.want || eq != nil {
			t.Errorf("%s: eq %v refusal %v err %v, want %s", name, eq, ref, err, c.want)
		}
	}
}

// P2-D09 (条文 2026-12-29: over budget reruns the generation, 总指挥): given
// affixes and aptitude that overrun the natural budget are not refused; the
// over-budget handling of the formula library (item.FitBudget) lowers the
// base share and downgrades tiers until the instance fits, and only that
// fitted generation input is stored.
func TestGenerateEquipmentOverBudgetRefits(t *testing.T) {
	p := testParams(t)
	spec := &pb.GrantEquipmentSpec{TemplateId: "eq-lq-ring", QualityId: "bao", AptitudeMicro: i64(1_200_000),
		Affixes: []*pb.GrantAffixSpec{{AffixId: "aff_atk", Tier: 5}, {AffixId: "aff_boss_dmg", Tier: 5},
			{AffixId: "aff_percent_pen", Tier: 5}}}
	eq, ref, err := generateEquipment(p, spec, 9004, 11)
	if err != nil || ref != nil || eq == nil {
		t.Fatalf("eq %v refusal %v err %v", eq, ref, err)
	}
	inst := build.EquipmentInstance{TemplateID: "eq-lq-ring", ItemLevel: eq.ItemLevel, Node: build.Node(eq.Node),
		Slot: build.SlotID(eq.SlotID), Grade: build.Grade(eq.QualityID), Aptitude: num.BPS(eq.AptitudeMicro / microPerBPS),
		BaseShare: num.BPS(eq.BaseShare)}
	lowered := false
	for _, a := range eq.Affixes {
		inst.Affixes = append(inst.Affixes, build.Affix{AffixID: build.AffixID(a.AffixID), Tier: a.Tier, Value: a.Value})
		lowered = lowered || a.Tier < 5
	}
	if len(eq.Affixes) == 0 || !lowered {
		t.Errorf("over-budget affixes kept as given: %+v", eq.Affixes)
	}
	fit, err := item.FitBudget(p, inst, contract.PlatformStreams{}, 9004)
	if err != nil || !fit.Budget.Fits || len(fit.Budget.Actions) != 0 {
		t.Errorf("stored instance does not fit: fits %v actions %v err %v", fit.Budget.Fits, fit.Budget.Actions, err)
	}
}

func withAffix(id string, tier uint32) *pb.GrantEquipmentSpec {
	return &pb.GrantEquipmentSpec{TemplateId: "eq-lq-wpn-qm", QualityId: "ling",
		Affixes: []*pb.GrantAffixSpec{{AffixId: id, Tier: tier}}}
}
