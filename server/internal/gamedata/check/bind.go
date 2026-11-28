package check

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ/arb"
	"github.com/nlmayday/shanghaijing/server/internal/rules/forge"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
)

const chk007 = "CFG-CHK-007"

// ForgeBinding is what CFG-CHK-007 needs from a snapshot: the production
// parameters, the vendor price, and the edges of later systems (shop,
// buyback, market tax).
type ForgeBinding struct {
	Params forge.Params
	Vendor arb.VendorFunc
	Extra  []arb.EdgeSource
}

// Binders turn a snapshot into rules parameters. gamedata/bind (P0-D11)
// provides them; checks that need one wait for it while it is nil.
type Binders struct {
	Forge func(*gamedata.Snapshot) (ForgeBinding, error)
	Item  func(*gamedata.Snapshot) (item.Params, error)
}

const waitBind = "等 gamedata/bind（P0-D11）把配置绑定成 %s"

// requireForge disables CFG-CHK-007 until a forge binding exists.
func requireForge(c *Context) string {
	if c.Binders.Forge == nil {
		return fmt.Sprintf(waitBind, "forge.Params") + "；套利图本身已由 P0-B15 提供"
	}
	return ""
}

// checkArbitrage is CFG-CHK-007: build the static arbitrage graph with
// econ/arb (P0-B15) on the bound production parameters and reject any
// positive-gain cycle.
func checkArbitrage(c *Context) []Finding {
	b, err := c.Binders.Forge(c.Snap)
	if err != nil {
		return []Finding{failTable(chk007, "prod", "binding production parameters: %v", err)}
	}
	g, err := arb.Build(b.Params, b.Vendor, b.Extra...)
	if err != nil {
		return []Finding{failTable(chk007, "prod", "building the arbitrage graph: %v", err)}
	}
	if cycle, found := arb.FindPositiveCycle(g); found {
		return []Finding{failTable(chk007, "prod", "positive-gain cycle without outside input: %s", arb.FormatCycle(cycle))}
	}
	return nil
}

// effectPricing runs item.CheckEffectPricing (P0-B06) when an item binding
// exists (CFG-CHK-003).
func (c *Context) effectPricing() []Finding {
	if c.Binders.Item == nil {
		return nil
	}
	p, err := c.Binders.Item(c.Snap)
	if err != nil {
		return []Finding{failTable(chk003, "set", "binding item parameters: %v", err)}
	}
	vs, err := item.CheckEffectPricing(p)
	if err != nil {
		return []Finding{failTable(chk003, "set", "effect pricing: %v", err)}
	}
	var out []Finding
	for _, v := range vs {
		out = append(out, failTable(chk003, "set", "effect pricing of %s: %s EPU above the limit %s", v.Subject, v.Price, v.Limit))
	}
	return out
}
