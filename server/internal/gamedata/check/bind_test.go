package check

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ/arb"
	"github.com/nlmayday/shanghaijing/server/internal/rules/forge/forgetest"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item/itemtest"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// CFG-CHK-007 and the pricing part of CFG-CHK-003 call econ/arb (P0-B15) and
// item.CheckEffectPricing (P0-B06) on parameters bound from the snapshot.
// The binding is gamedata/bind (P0-D11); until it exists the checks report
// that they wait for it, and these tests inject the rules packages' own test
// parameters.

const rulesDir = "../../rules"

func unitVendor(num.BPS, num.RatioFP, build.RealmID) (int64, error) { return 1, nil }

// profitable is a shop edge that turns material into a piece for free.
type profitable struct{}

func (profitable) Edges(*arb.Graph) ([]arb.Edge, error) {
	from := arb.Node{Kind: arb.KindMaterial, Realm: "huashen"}
	to := arb.Node{Kind: arb.KindEquipment, Node: 20, Slot: "weapon", Grade: "fan"}
	return []arb.Edge{{From: from, To: to, Num: 1, Den: 1, Process: "TEST_SHOP"}}, nil
}

func forgeBinder(t *testing.T, extra ...arb.EdgeSource) func(*gamedata.Snapshot) (ForgeBinding, error) {
	fp := forgetest.Load(t, rulesDir)
	return func(*gamedata.Snapshot) (ForgeBinding, error) {
		return ForgeBinding{Params: fp, Vendor: unitVendor, Extra: extra}, nil
	}
}

func TestArbitrageWaitsForBinding(t *testing.T) {
	rep := newFixture(t).use("prod/inherit_rules").report()
	l := line(rep, "CFG-CHK-007")
	if l.Status != StatusDisabled || !strings.Contains(l.Reason, "P0-D11") {
		t.Fatalf("CFG-CHK-007 without a binding: %+v", l)
	}
}

func TestArbitrageNoCycle(t *testing.T) {
	ctx := newFixture(t).use("prod/inherit_rules").context()
	ctx.Binders.Forge = forgeBinder(t)
	mustPass(t, checkArbitrage(ctx))
}

func TestArbitrageProfitableRecipeRejected(t *testing.T) {
	ctx := newFixture(t).use("prod/inherit_rules").context()
	ctx.Binders.Forge = forgeBinder(t, profitable{})
	mustFail(t, checkArbitrage(ctx), "CFG-CHK-007", "TEST_SHOP")
}

func TestPricingThroughBinding(t *testing.T) {
	ip := itemtest.Load(t, rulesDir)
	ctx := newFixture(t).use("set/sets").context()
	ctx.Binders.Item = func(*gamedata.Snapshot) (item.Params, error) { return ip, nil }
	mustPass(t, ctx.effectPricing())

	bad := ip
	bad.Pricing.FunctionalEPU = item.NewEPU(1_000_000, 1)
	ctx.Binders.Item = func(*gamedata.Snapshot) (item.Params, error) { return bad, nil }
	mustFail(t, ctx.effectPricing(), "CFG-CHK-003", "pricing")
}
