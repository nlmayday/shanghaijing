package check

import (
	"errors"
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ/arb"
	"github.com/nlmayday/shanghaijing/server/internal/rules/forge"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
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

// SkillBinding is what the skill budget check needs: the skill parameters
// (validated or not) and the exception register.
type SkillBinding struct {
	Params     skill.Params
	Exceptions []skill.BudgetException
}

// Binders turn a snapshot into rules parameters. gamedata/bind (P0-D11)
// provides them through gamedata/checkbind; checks that need one wait for it
// while it is nil.
type Binders struct {
	Forge func(*gamedata.Snapshot) (ForgeBinding, error)
	Item  func(*gamedata.Snapshot) (item.Params, error)
	Loot  func(*gamedata.Snapshot) (loot.Params, error)
	Skill func(*gamedata.Snapshot) (SkillBinding, error)
}

// WaitError is returned by a binder when the configuration lacks data the
// binding needs; the check reports it as waiting rather than failing.
type WaitError struct{ Reason string }

func (e *WaitError) Error() string { return e.Reason }

func waiting(err error) (string, bool) {
	var w *WaitError
	if errors.As(err, &w) {
		return w.Reason, true
	}
	return "", false
}

const waitBind = "等 gamedata/bind（P0-D11）把配置绑定成 %s"

// requireForge disables CFG-CHK-007 until a forge binding exists and its
// data is in the configuration.
func requireForge(c *Context) string {
	if c.Binders.Forge == nil {
		return fmt.Sprintf(waitBind, "forge.Params") + "；套利图本身已由 P0-B15 提供"
	}
	if _, err := c.Binders.Forge(c.Snap); err != nil {
		if why, ok := waiting(err); ok {
			return "等数据：" + why
		}
	}
	return ""
}

// checkArbitrage is CFG-CHK-007: build the static arbitrage graph with
// econ/arb (P0-B15) on the bound production parameters and reject any
// positive-gain cycle.
func checkArbitrage(c *Context) []Finding {
	out := shopArbitrage(c)
	if c.Binders.Forge == nil {
		return out
	}
	b, err := c.Binders.Forge(c.Snap)
	if err != nil {
		return append(out, failTable(chk007, "prod", "binding production parameters: %v", err))
	}
	g, err := arb.Build(b.Params, b.Vendor, b.Extra...)
	if err != nil {
		return append(out, failTable(chk007, "prod", "building the arbitrage graph: %v", err))
	}
	if cycle, found := arb.FindPositiveCycle(g); found {
		return append(out, failTable(chk007, "prod", "positive-gain cycle without outside input: %s", arb.FormatCycle(cycle)))
	}
	return out
}

// effectPricing runs item.CheckEffectPricing (P0-B06) when an item binding
// exists (CFG-CHK-003).
func (c *Context) effectPricing() []Finding {
	if c.Binders.Item == nil {
		return nil
	}
	p, err := c.Binders.Item(c.Snap)
	if _, ok := waiting(err); ok {
		return nil
	}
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

// sourceReachability runs loot.EnumerateSources (P0-A11) when a loot
// binding exists (CFG-CHK-003): every set and unique must have a route.
func (c *Context) sourceReachability() []Finding {
	if c.Binders.Loot == nil {
		return nil
	}
	p, err := c.Binders.Loot(c.Snap)
	if _, ok := waiting(err); ok {
		return nil
	}
	if err != nil {
		return []Finding{failTable(chk003, "loot", "binding loot parameters: %v", err)}
	}
	routes, err := loot.EnumerateSources(p)
	if err != nil {
		return []Finding{failTable(chk003, "loot", "enumerating sources: %v", err)}
	}
	var sets []build.SetID
	var uniques []build.UniqueID
	for _, r := range routes {
		if r.SetID != "" {
			sets = append(sets, r.SetID)
		}
		if r.UniqueID != "" {
			uniques = append(uniques, r.UniqueID)
		}
	}
	var out []Finding
	for _, s := range p.Sets {
		if !slices.Contains(sets, s.ID) {
			out = append(out, failTable(chk003, "set/sets", "set %s is not reachable from any monster", s.ID))
		}
	}
	for _, u := range p.Uniques {
		if !slices.Contains(uniques, u.ID) {
			out = append(out, failTable(chk003, "set/unique_items", "unique %s is not reachable from any monster", u.ID))
		}
	}
	return out
}

// budgetInputMissing names the budget input a skill's range checks but the
// skill row leaves at zero: the table has no heal/shield share or control
// duration field, and persistent-area skills carry their coefficient on the
// effect ticks.
func budgetInputMissing(p skill.Params, k skill.Contract) string {
	for _, r := range p.Budget.Ranges {
		if r.Class != k.BudgetClass {
			continue
		}
		switch {
		case r.CoefMax > 0 && k.Coefficient == 0:
			return "coefficient_fp"
		case r.HPRatioMax > 0 && k.MaxHPRatio == 0:
			return "治疗护盾占比"
		case r.ControlMax > 0 && k.ControlDuration == 0:
			return "控制时长"
		}
	}
	return ""
}

// requireSkill disables the skill budget check until a skill binding exists.
func requireSkill(c *Context) string {
	if c.Binders.Skill == nil {
		return fmt.Sprintf(waitBind, "skill.Params")
	}
	return ""
}

// checkSkillBudget runs skill.BudgetCheck (P0-A08) on every skill with the
// exception register.
func checkSkillBudget(c *Context) []Finding {
	b, err := c.Binders.Skill(c.Snap)
	if err != nil {
		return []Finding{failTable(ExtraSkillBudget, "skill/skills", "binding skill parameters: %v", err)}
	}
	var out []Finding
	for _, k := range b.Params.Skills {
		if missing := budgetInputMissing(b.Params, k); missing != "" {
			f := failTable(ExtraSkillBudget, "skill/skills", "%s: %s 在技能行上为 0（字段未录入或写在效果里，ISS-105），跳过预算检查", k.SkillID, missing)
			f.Blocking = false
			out = append(out, f)
			continue
		}
		if err := skill.BudgetCheck(b.Params, k, b.Exceptions); err != nil {
			out = append(out, failTable(ExtraSkillBudget, "skill/skills", "%v", err))
		}
	}
	return out
}
