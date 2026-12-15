package bind

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// The starter weapon (ISS-305① 总指挥 2026-12-14): class/classes
// starting_bundle_id names a quest/reward_bundles row whose one equipment
// grant is the class weapon generated as QR-E tutorial gear (25 §3).
const (
	classesTable       = "class/classes"
	rewardBundlesTable = "quest/reward_bundles"
	qualifiedTable     = "combat/builds/qualified_affix_rule"
	templatesTable     = "item/equipment_templates"

	classWeaponRule = "CLASS_WEAPON"
	weaponSlot      = build.SlotID("weapon")
	// starterClassSource is the bundle's source class (06_data/03 §2 plus STARTER).
	starterClassSource = "STARTER"
)

// StarterGen is the fixed generation of the tutorial weapon
// (reward_bundles equipment_grants[].tutorial_gen).
type StarterGen struct {
	Node       build.Node
	Grade      build.Grade
	Aptitude   num.BPS
	AffixCount int
	AffixTier  int
}

// StarterClass is one class's starter weapon.
type StarterClass struct {
	Bundle string
	// Template is the class weapon of Gen.Node's realm; NameKey its name.
	Template build.TemplateID
	NameKey  string
	// IconAssetID is the weapon template's icon_asset_id; "" when unset.
	IconAssetID string
	// Weapons are every weapon template the class may wear: a character
	// holding any of them already has a class weapon.
	Weapons []build.TemplateID
	// Qualified are the qualified weapon affix families of the class's
	// first manual (23 qualified_affix_rule).
	Qualified []build.AffixID
	Gen       StarterGen
}

// StarterKits are the starter weapons by class; classes without a
// starting_bundle_id have none.
type StarterKits map[build.ClassID]StarterClass

// BindStarter reads the starter weapon of every class that names a
// starting bundle. A bundle that is not one class weapon with a tutorial
// generation and source STARTER does not bind.
func BindStarter(src Source, p item.Params) (StarterKits, error) {
	bundles := map[string]map[string]any{}
	for _, r := range src.ActiveRows(rewardBundlesTable) {
		bundles[asString(r["id"])] = r
	}
	names, icons := map[build.TemplateID]string{}, map[build.TemplateID]string{}
	for _, r := range src.ActiveRows(templatesTable) {
		id := build.TemplateID(asString(r["template_id"]))
		names[id], icons[id] = asString(r["display_name_key"]), asString(r["icon_asset_id"])
	}
	kits := StarterKits{}
	for _, c := range src.ActiveRows(classesTable) {
		id := asString(c["starting_bundle_id"])
		if id == "" {
			continue
		}
		class := build.ClassID(asString(c["class_id"]))
		k, err := starterClass(src, p, class, firstManual(c), bundles[id])
		if err != nil {
			return nil, fmt.Errorf("starter: class %s bundle %s: %w", class, id, err)
		}
		k.Bundle, k.NameKey, k.IconAssetID = id, names[k.Template], icons[k.Template]
		kits[class] = k
	}
	return kits, nil
}

func firstManual(class map[string]any) string {
	if ms := asList(class["manual_ids"]); len(ms) > 0 {
		return asString(ms[0])
	}
	return ""
}

func starterClass(src Source, p item.Params, class build.ClassID, manual string, bundle map[string]any) (StarterClass, error) {
	var k StarterClass
	if bundle == nil {
		return k, fmt.Errorf("no active reward bundle")
	}
	grants := asList(bundle["equipment_grants"])
	if asString(bundle["source_class"]) != starterClassSource || len(grants) != 1 || len(asList(bundle["item_grants"])) != 0 {
		return k, fmt.Errorf("want source %s and exactly one equipment grant", starterClassSource)
	}
	g := asMap(grants[0])
	gen := asMap(g["tutorial_gen"])
	if asString(g["class_rule"]) != classWeaponRule || build.SlotID(asString(g["slot_id"])) != weaponSlot || gen == nil {
		return k, fmt.Errorf("the grant is not the class weapon with a tutorial generation")
	}
	k.Gen = StarterGen{Node: build.Node(intOf(gen, "node")), Grade: build.Grade(asString(gen["quality_id"])),
		Aptitude: num.BPS(intOf(gen, "aptitude_bps")), AffixCount: int(intOf(gen, "affix_count")), AffixTier: int(intOf(gen, "affix_tier"))}
	realm, err := realmOfNode(p, k.Gen.Node)
	if err != nil {
		return k, err
	}
	for _, t := range p.Templates {
		if t.Slot != weaponSlot || !slices.Contains(t.Classes, class) {
			continue
		}
		k.Weapons = append(k.Weapons, t.Template)
		if t.Realm == realm {
			k.Template = t.Template
		}
	}
	if k.Template == "" {
		return k, fmt.Errorf("no %s weapon template of realm %s", class, realm)
	}
	for _, r := range src.ActiveRows(qualifiedTable) {
		if asString(r["manual_id"]) == manual && build.SlotID(asString(r["slot_id"])) == weaponSlot {
			for _, a := range asList(r["qualified_affix_ids"]) {
				k.Qualified = append(k.Qualified, build.AffixID(asString(a)))
			}
		}
	}
	if len(k.Qualified) == 0 {
		return k, fmt.Errorf("manual %q has no qualified weapon affixes", manual)
	}
	return k, nil
}

func realmOfNode(p item.Params, n build.Node) (build.RealmID, error) {
	for _, a := range p.Anchors {
		if a.Node == n {
			return a.Realm, nil
		}
	}
	return "", fmt.Errorf("node %d has no realm", n)
}
