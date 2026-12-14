package starter

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
)

// microPerBPS converts aptitude basis points to the stored parts per
// million (equipment_instances.aptitude_micro).
const microPerBPS = 100

// generate builds the weapon's generation input through the formula
// library's QR-E generation (item.GenerateTutorial, RNG_GEN of genEvent);
// only generation input is kept (combat-and-items.md rule I1). The
// entitlement makes it tutorial gear: it sells and salvages for 0.
func (h handler) generate(kit bind.StarterClass, genEvent uint64, owner int64) (*instance.Equipment, error) {
	res, err := item.GenerateTutorial(h.d.Item, item.TutorialRequest{GenEventID: genEvent, Template: kit.Template,
		Node: kit.Gen.Node, Grade: kit.Gen.Grade, Aptitude: kit.Gen.Aptitude, AffixCount: kit.Gen.AffixCount,
		AffixTier: kit.Gen.AffixTier, Qualified: kit.Qualified, Entitlement: kit.Bundle}, contract.PlatformStreams{})
	if err != nil {
		return nil, fmt.Errorf("starter: generate %s: %w", kit.Template, err)
	}
	inst := res.Instance
	band, err := item.AptitudeBandOf(h.d.Item, inst.Aptitude)
	if err != nil {
		return nil, fmt.Errorf("starter: aptitude band: %w", err)
	}
	affixes := make([]instance.Affix, len(inst.Affixes))
	for i, a := range inst.Affixes {
		affixes[i] = instance.Affix{AffixID: string(a.AffixID), Tier: a.Tier, Value: a.Value}
	}
	return &instance.Equipment{ItemLevel: inst.ItemLevel, Node: int(inst.Node), SlotID: string(inst.Slot),
		QualityID: string(inst.Grade), AptitudeBandID: band, AptitudeMicro: int64(inst.Aptitude) * microPerBPS,
		Affixes: affixes, BaseShare: int64(inst.BaseShare), ProgressionEntitlement: inst.ProgressionEntitlement != "",
		OriginalOwnerID: owner, RuleVersion: res.FormulaVersion, SeedBranch: fmt.Sprintf("RNG_GEN/%d", genEvent)}, nil
}
