package loot

import (
	"errors"
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
)

// ErrNotAllowed is a plan the configuration snapshot does not allow.
var ErrNotAllowed = errors.New("loot: plan not allowed by the configuration")

// sourceNatural is the source class of every kill drop. A test account's
// kill is NATURAL too; its test mark is the account's (ISS-288, ISS-285).
const sourceNatural = "NATURAL"

// Catalog checks a plan against the configuration snapshot (P2-B06: the
// templates exist, the grade lies in the source's pool, the currency is a
// character currency). Plan.Validate has already checked the structure.
type Catalog interface {
	CheckPlan(p lootplan.Plan) error
}

// StackTemplates gives the stack templates (item/item_templates); the
// bag's inventory.Templates implements it.
type StackTemplates interface {
	StackLimit(template string) (int64, bool)
	Category(template string) (string, bool)
	// Icon is a template's configured icon_asset_id (item or equipment
	// template); "" when unset or unknown.
	Icon(template string) string
	// NameKey is a template's display_name_key (item or equipment template);
	// "" when unknown.
	NameKey(template string) string
}

// ConfigCatalog is the Catalog over the bound loot parameters, the item
// templates and the currencies.
type ConfigCatalog struct {
	Loot       loot.Params
	Stacks     StackTemplates
	Currencies wallet.Currencies
}

// CheckPlan implements Catalog.
func (c ConfigCatalog) CheckPlan(p lootplan.Plan) error {
	for _, g := range p.Grants {
		if g.SpiritStone == 0 {
			continue
		}
		if k, ok := c.Currencies.Scope(g.CurrencyID); !ok || k != wallet.OwnerCharacter {
			return fmt.Errorf("%w: currency %q", ErrNotAllowed, g.CurrencyID)
		}
	}
	for _, d := range p.Drops {
		if err := c.checkDrop(p.Source, d); err != nil {
			return err
		}
	}
	return nil
}

func (c ConfigCatalog) checkDrop(src lootplan.Source, d lootplan.Drop) error {
	if d.Kind == lootplan.RollMaterial {
		if _, ok := c.Stacks.StackLimit(d.Item.TemplateID); !ok {
			return fmt.Errorf("%w: drop %d: stack template %q", ErrNotAllowed, d.DropID, d.Item.TemplateID)
		}
		return nil
	}
	i := slices.IndexFunc(c.Loot.Templates, func(t loot.TemplateDef) bool { return string(t.ID) == d.Item.TemplateID })
	if i < 0 {
		return fmt.Errorf("%w: drop %d: equipment template %q", ErrNotAllowed, d.DropID, d.Item.TemplateID)
	}
	if string(c.Loot.Templates[i].Slot) != d.Equipment.SlotID {
		return fmt.Errorf("%w: drop %d: slot %q of template %q", ErrNotAllowed, d.DropID, d.Equipment.SlotID, d.Item.TemplateID)
	}
	return c.checkGrade(src, d)
}

// checkGrade: the grade has weight in the source's pool before luck (luck
// only moves weight between grades the pool already has; 07 §10.1).
func (c ConfigCatalog) checkGrade(src lootplan.Source, d lootplan.Drop) error {
	dist, err := loot.GradePool(c.Loot, loot.DeathEvent{MonsterID: src.MonsterTemplateID, Tier: loot.Tier(src.Tier),
		Node: build.Node(src.Node), Region: src.Region, MapID: src.MapID})
	if err != nil {
		return fmt.Errorf("%w: drop %d: %v", ErrNotAllowed, d.DropID, err)
	}
	g := slices.Index(c.Loot.Grades, build.Grade(d.Equipment.QualityID))
	if g < 0 || g >= len(dist.Base) || dist.Base[g] == 0 {
		return fmt.Errorf("%w: drop %d: grade %q outside pool %s", ErrNotAllowed, d.DropID, d.Equipment.QualityID, dist.PoolID)
	}
	return nil
}

// checkSource: every drop is a natural drop of this death's map, region
// and monster (CORE-003 traceability; ISS-288).
func checkSource(p lootplan.Plan) error {
	if p.Source.MonsterEntityID > 1<<63-1 {
		return fmt.Errorf("%w: monster entity %d", ErrNotAllowed, p.Source.MonsterEntityID)
	}
	for _, d := range p.Drops {
		s := d.Item.Source
		if s.Class != sourceNatural || s.MapID != p.Source.MapID || s.Region != p.Source.Region ||
			s.MonsterTemplateID != p.Source.MonsterTemplateID || d.Item.Binding != instance.Unbound {
			return fmt.Errorf("%w: drop %d source %+v binding %s", ErrNotAllowed, d.DropID, s, d.Item.Binding)
		}
		if d.PosXMM < 0 || d.PosYMM < 0 {
			return fmt.Errorf("%w: drop %d position", ErrNotAllowed, d.DropID)
		}
	}
	return nil
}
