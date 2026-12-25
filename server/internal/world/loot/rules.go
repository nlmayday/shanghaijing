package loot

import (
	"errors"
	"fmt"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	rloot "github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// ErrConfig: the loot configuration the planner needs is missing or invalid.
var ErrConfig = errors.New("loot: invalid configuration")

// Configuration the planner reads.
const (
	profilesTable  = "loot/loot_profiles"
	monstersTable  = "monster/monster_templates"
	inventoryTable = "account/inventory_rules"
	inventoryRow   = "inventory_default"
	currencyTable  = "eco/currencies"
	// spiritStoneCurrency is the currencies row of the spirit stone wallet
	// (the value stored in wallets.currency_id); an identifier, checked
	// against the table at load.
	spiritStoneCurrency = "spirit_stone"
	ttlEquipment        = "EQUIPMENT_AND_SOUL"
	contributionTable   = "monster/contribution_rules"
	basisContribution   = "CONTRIBUTION"
	contributionHintRef = "hint_interval_ms_ref"
	ttlMaterial         = "MATERIAL"
)

// Profile is one loot profile as the planner uses it (loot/loot_profiles).
type Profile struct {
	ID   string
	Tier rloot.Tier
	// Rule is the ownership strategy (ownership, ISS-290).
	Rule lootplan.AttributionRule
	// ProtectionMs is the drop protection (protection_ms_ref, 10 §12).
	ProtectionMs int64
	// FirstHitReleaseMs is the effective first-hit release window
	// (first_hit_release_ms_ref, 10 §7); FIRST_HIT profiles only.
	FirstHitReleaseMs int64
}

// GroundTTL are the ground lifetimes by item category
// (account/inventory_rules.ground_ttl_ms_ref, 15 §6.4).
type GroundTTL struct {
	EquipmentMs int64
	MaterialMs  int64
	// ConsumableMs and QuestItemMs: ISS-294, as materials for now.
	ConsumableMs int64
	QuestItemMs  int64
}

// Rules are the bound configuration of the kill settlement planner.
type Rules struct {
	ConfigHash string
	Loot       rloot.Params
	Item       item.Params
	// Econ prices the vendor liability of generated equipment (24 §7.1).
	Econ     econ.Params
	Profiles map[string]Profile
	// Monsters maps a monster template to its loot profile; templates on
	// the empty P1 placeholder (DEC-2026-135②) are absent: they drop nothing.
	Monsters  map[string]string
	GroundTTL GroundTTL
	Currency  string
	// HighValueRules (loot/high_value_rules, ISS-286) with the quality
	// orders they compare against (item/qualities.order).
	HighValueRules []HighValueRule
	QualityOrder   map[string]int64
	// Names are the templates' display name keys; Categories the item
	// templates' categories (ground lifetime and drop kind of stacks).
	Names      map[string]string
	Categories map[string]string
	// Icons are the templates' icon_asset_id as configured (item and
	// equipment tables); a template without one is absent.
	Icons map[string]string
	// Contributions maps a monster template whose contribution rule has
	// basis CONTRIBUTION (monster/contribution_rules, 10 §7) to its
	// weights and threshold; first-hit templates are absent (P2-A11).
	Contributions map[string]rloot.ContributionParams
	// HintIntervals maps the same templates to the least time in ms between
	// two hints to one participant on a changed share
	// (hint_interval_ms_ref, ISS-337④).
	HintIntervals map[string]int64
}

// ContributionOf is a monster template's boss contribution rule.
func (r Rules) ContributionOf(template string) (rloot.ContributionParams, bool) {
	p, ok := r.Contributions[template]
	return p, ok
}

// ContributionHintInterval is a boss template's contribution hint interval
// in ms (ISS-337④); 0 for a template without a contribution rule.
func (r Rules) ContributionHintInterval(template string) int64 { return r.HintIntervals[template] }

// ProfileOf returns the loot profile of a monster template.
func (r Rules) ProfileOf(template string) (Profile, bool) {
	p, ok := r.Profiles[r.Monsters[template]]
	return p, ok
}

// RulesFrom binds the planner's configuration. A missing value is an error:
// nothing here falls back to a number written in code.
func RulesFrom(src bind.Source) (Rules, error) {
	b := bind.Bind(src)
	if b.Loot.Err != nil {
		return Rules{}, fmt.Errorf("%w: loot params: %v", ErrConfig, b.Loot.Err)
	}
	if b.Item.Err != nil {
		return Rules{}, fmt.Errorf("%w: item params: %v", ErrConfig, b.Item.Err)
	}
	ep, _, err := bind.EconTrade(src)
	if err != nil {
		return Rules{}, fmt.Errorf("%w: econ params: %v", ErrConfig, err)
	}
	r := Rules{ConfigHash: src.Hash(), Loot: b.Loot.Params, Item: b.Item.Params, Econ: ep, Currency: spiritStoneCurrency}
	res := bind.Resolver{Src: src}
	if r.Profiles, err = profilesFrom(src, res); err != nil {
		return Rules{}, err
	}
	r.Monsters = monstersFrom(src, r.Profiles)
	if r.GroundTTL, err = groundTTLFrom(src, res); err != nil {
		return Rules{}, err
	}
	if err := currencyExists(src, r.Currency); err != nil {
		return Rules{}, err
	}
	r.QualityOrder = qualityOrders(src)
	if r.HighValueRules, err = highValueFrom(src, r.QualityOrder); err != nil {
		return Rules{}, err
	}
	r.Names, r.Categories, r.Icons = templateFacts(src)
	if r.Contributions, r.HintIntervals, err = contributionsFrom(src, res); err != nil {
		return Rules{}, err
	}
	return r, nil
}

func profilesFrom(src bind.Source, res bind.Resolver) (map[string]Profile, error) {
	out := map[string]Profile{}
	for _, row := range src.ActiveRows(profilesTable) {
		id, _ := row["id"].(string)
		if id == gamedata.EmptyLootProfileID {
			continue // drops nothing until P2 (DEC-2026-135②)
		}
		own, _ := row["ownership"].(string)
		p := Profile{ID: id, Tier: tierOf(id), Rule: lootplan.AttributionRule(own)}
		var err error
		if p.ProtectionMs, err = positive(res, row, "protection_ms_ref"); err != nil {
			return nil, fmt.Errorf("%w: loot profile %s: %v", ErrConfig, id, err)
		}
		switch p.Rule {
		case lootplan.RuleFirstHit:
			if p.FirstHitReleaseMs, err = positive(res, row, "first_hit_release_ms_ref"); err != nil {
				return nil, fmt.Errorf("%w: loot profile %s: %v", ErrConfig, id, err)
			}
		case lootplan.RuleContribution:
		default:
			return nil, fmt.Errorf("%w: loot profile %s: ownership %q", ErrConfig, id, own)
		}
		out[id] = p
	}
	return out, nil
}

// tierOf is the loot tier of a profile ID, as the loot binding names it
// (cave_boss → CAVE_BOSS).
func tierOf(profile string) rloot.Tier {
	return rloot.Tier(strings.ToUpper(strings.ReplaceAll(profile, "-", "_")))
}

func positive(res bind.Resolver, row map[string]any, field string) (int64, error) {
	ref, _ := row[field].(string)
	if ref == "" {
		return 0, fmt.Errorf("%s missing", field)
	}
	v, err := res.Int(ref)
	if err != nil {
		return 0, err
	}
	if v <= 0 {
		return 0, fmt.Errorf("%s = %d, want > 0", field, v)
	}
	return v, nil
}

func monstersFrom(src bind.Source, profiles map[string]Profile) map[string]string {
	out := map[string]string{}
	for _, row := range src.ActiveRows(monstersTable) {
		id, _ := row["id"].(string)
		p, _ := row["loot_profile_id"].(string)
		if _, ok := profiles[p]; ok && id != "" {
			out[id] = p
		}
	}
	return out
}

func groundTTLFrom(src bind.Source, res bind.Resolver) (GroundTTL, error) {
	for _, row := range src.ActiveRows(inventoryTable) {
		if id, _ := row["id"].(string); id != inventoryRow {
			continue
		}
		refs, _ := row["ground_ttl_ms_ref"].(map[string]any)
		var ttl GroundTTL
		var err error
		if ttl.EquipmentMs, err = positive(res, refs, ttlEquipment); err != nil {
			return GroundTTL{}, fmt.Errorf("%w: ground TTL: %v", ErrConfig, err)
		}
		if ttl.MaterialMs, err = positive(res, refs, ttlMaterial); err != nil {
			return GroundTTL{}, fmt.Errorf("%w: ground TTL: %v", ErrConfig, err)
		}
		if ttl.ConsumableMs, err = positive(res, refs, ttlConsumable); err != nil {
			return GroundTTL{}, fmt.Errorf("%w: ground TTL: %v", ErrConfig, err)
		}
		if ttl.QuestItemMs, err = positive(res, refs, ttlQuestItem); err != nil {
			return GroundTTL{}, fmt.Errorf("%w: ground TTL: %v", ErrConfig, err)
		}
		return ttl, nil
	}
	return GroundTTL{}, fmt.Errorf("%w: %s row %s missing", ErrConfig, inventoryTable, inventoryRow)
}

func currencyExists(src bind.Source, id string) error {
	for _, row := range src.ActiveRows(currencyTable) {
		if row["id"] == id {
			return nil
		}
	}
	return fmt.Errorf("%w: currency %s not in %s", ErrConfig, id, currencyTable)
}

// contributionParts are the weights_bps_ref keys in Parts order.
var contributionParts = [rloot.PartCount]string{rloot.PartDamage: "damage", rloot.PartHeal: "heal",
	rloot.PartTank: "tank", rloot.PartMechanic: "mechanic"}

// contributionsFrom binds every monster template whose contribution_rule_id
// names a CONTRIBUTION row (10 §7 weights and threshold, P2-A11) and its
// hint interval (ISS-337④).
func contributionsFrom(src bind.Source, res bind.Resolver) (map[string]rloot.ContributionParams, map[string]int64, error) {
	rules, hints := map[string]rloot.ContributionParams{}, map[string]int64{}
	for _, row := range src.ActiveRows(contributionTable) {
		id, _ := row["id"].(string)
		if basis, _ := row["basis"].(string); basis != basisContribution {
			continue
		}
		p, err := contributionRule(res, id, row)
		if err != nil {
			return nil, nil, err
		}
		hint, err := positive(res, row, contributionHintRef)
		if err != nil {
			return nil, nil, fmt.Errorf("%w: contribution rule %s hint interval: %v", ErrConfig, id, err)
		}
		rules[id], hints[id] = p, hint
	}
	out, intervals := map[string]rloot.ContributionParams{}, map[string]int64{}
	for _, row := range src.ActiveRows(monstersTable) {
		id, _ := row["id"].(string)
		rid, _ := row["contribution_rule_id"].(string)
		if p, ok := rules[rid]; ok && id != "" {
			out[id], intervals[id] = p, hints[rid]
		}
	}
	return out, intervals, nil
}

// contributionRule binds one CONTRIBUTION row's weights and threshold.
func contributionRule(res bind.Resolver, id string, row map[string]any) (rloot.ContributionParams, error) {
	var p rloot.ContributionParams
	refs, _ := row["weights_bps_ref"].(map[string]any)
	for k, key := range contributionParts {
		ref, _ := refs[key].(string)
		v, err := res.Int(ref)
		if err != nil {
			return p, fmt.Errorf("%w: contribution rule %s weight %s: %v", ErrConfig, id, key, err)
		}
		p.Weights[k] = num.BPS(v)
	}
	ref, _ := row["min_total_bps_ref"].(string)
	v, err := res.Int(ref)
	if err != nil {
		return p, fmt.Errorf("%w: contribution rule %s threshold: %v", ErrConfig, id, err)
	}
	p.MinTotal = num.BPS(v)
	if err := p.Validate(); err != nil {
		return p, fmt.Errorf("%w: contribution rule %s: %v", ErrConfig, id, err)
	}
	return p, nil
}
