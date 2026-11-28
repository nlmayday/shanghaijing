package forge

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// The loader below mirrors item's test loader so forge tests can build
// item.Params from the same expectation files.

func itemRounding(t *testing.T, s string) num.Rounding {
	t.Helper()
	m, err := num.ParseRounding(s)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// loadParams builds item Params from testdata. Node anchors come from the
// realm package's expectation file (same source table, 02_requirements/06 §3).
func loadItemParams(t *testing.T) item.Params {
	t.Helper()
	p := item.Params{FormulaVersion: "ITEM-TEST"}
	for _, r := range readRows(t, "../realm/testdata/realm_nodes.txt") {
		p.Anchors = append(p.Anchors, attr.NodeAnchors{Node: build.Node(atoi(t, r[0])), Realm: build.RealmID(r[1]),
			Attack: atoi(t, r[4]), HP: atoi(t, r[5]), Defense: atoi(t, r[6]), K: atoi(t, r[7])})
	}
	for _, r := range readRows(t, "../item/testdata/slots.txt") {
		p.Slots = append(p.Slots, item.SlotRow{Slot: build.SlotID(r[0]), Weight: num.BPS(atoi(t, r[1])), ClassWeapon: r[2] == "1",
			BaseEPU: item.AxisValues{Attack: atoi(t, r[3]), HP: atoi(t, r[4]), Defense: atoi(t, r[5])}})
	}
	for _, r := range readRows(t, "../item/testdata/templates.txt") {
		row := item.TemplateRow{Template: build.TemplateID(r[0]), Slot: build.SlotID(r[1]), Realm: build.RealmID(r[2])}
		if r[3] != "-" {
			row.Classes = []build.ClassID{build.ClassID(r[3])}
		}
		p.Templates = append(p.Templates, row)
	}
	for _, r := range readRows(t, "../item/testdata/base_stats.txt") {
		p.BaseStats = append(p.BaseStats, item.BaseStatRow{Node: build.Node(atoi(t, r[0])), Slot: build.SlotID(r[1]),
			Stats: item.AxisValues{Attack: atoi(t, r[2]), HP: atoi(t, r[3]), Defense: atoi(t, r[4])}})
	}
	for _, r := range readRows(t, "../item/testdata/item.txt") {
		switch r[0] {
		case "quality":
			p.Qualities = append(p.Qualities, item.QualityRow{Grade: build.Grade(r[1]), Order: int(atoi(t, r[2])), Multiplier: num.RatioFP(atoi(t, r[3]))})
		case "levels_per_node":
			p.LevelsPerNode = int(atoi(t, r[1]))
		case "natural_total_epu":
			p.NaturalTotal = atoi(t, r[1])
		case "axis_share_attack_bps":
			p.AxisShare.Attack = num.BPS(atoi(t, r[1]))
		case "axis_share_hp_bps":
			p.AxisShare.HP = num.BPS(atoi(t, r[1]))
		case "axis_share_defense_bps":
			p.AxisShare.Defense = num.BPS(atoi(t, r[1]))
		case "base_rounding":
			p.BaseRounding = itemRounding(t, r[1])
		default:
			t.Fatalf("item.txt: unknown key %s", r[0])
		}
	}
	loadItemAffixes(t, &p)
	loadItemRoll(t, &p)
	loadItemBudget(t, &p)
	return p
}

func loadItemBudget(t *testing.T, p *item.Params) {
	t.Helper()
	p.Shares = map[item.EquipType]item.ShareRange{}
	for _, r := range readRows(t, "../item/testdata/budget.txt") {
		switch r[0] {
		case "share":
			p.Shares[item.EquipType(r[1])] = item.ShareRange{BaseMin: num.BPS(atoi(t, r[2])), BaseMax: num.BPS(atoi(t, r[3])),
				ReserveMin: num.BPS(atoi(t, r[4])), ReserveMax: num.BPS(atoi(t, r[5]))}
		case "unique":
			p.Uniques = append(p.Uniques, item.UniqueRow{Unique: build.UniqueID(r[1]), Slot: build.SlotID(r[2]), Reserve: num.BPS(atoi(t, r[3]))})
		default:
			t.Fatalf("budget.txt: unknown key %s", r[0])
		}
	}
}

func itemInts(t *testing.T, fs []string) []int64 {
	out := make([]int64, len(fs))
	for i, f := range fs {
		out[i] = atoi(t, f)
	}
	return out
}

func itemUints(t *testing.T, fs []string) []uint64 {
	out := make([]uint64, len(fs))
	for i, f := range fs {
		out[i] = uint64(atoi(t, f))
	}
	return out
}

func loadItemAffixes(t *testing.T, p *item.Params) {
	t.Helper()
	p.Roll.Pools = map[build.SlotID][]build.AffixID{}
	for _, r := range readRows(t, "../item/testdata/affixes.txt") {
		row := item.AffixRow{Affix: build.AffixID(r[0]), Stat: attr.StatID(r[1]), Tiers: itemInts(t, r[4:9]),
			CostCoef: num.RatioFP(atoi(t, r[9]))}
		if r[2] != "-" {
			row.Condition = attr.ConditionTag(r[2])
		}
		if r[3] != "-" {
			row.Axis = item.AnchorAxis(r[3])
		}
		for _, s := range strings.Split(r[10], ",") {
			row.Slots = append(row.Slots, build.SlotID(s))
			p.Roll.Pools[build.SlotID(s)] = append(p.Roll.Pools[build.SlotID(s)], row.Affix)
		}
		p.Affixes = append(p.Affixes, row)
	}
}

func loadItemRoll(t *testing.T, p *item.Params) {
	t.Helper()
	p.Roll.Count = map[build.Grade][]uint64{}
	p.Roll.Tier = map[build.Grade][]uint64{}
	p.AptitudeSchemes = map[item.AptitudeScheme][]uint64{}
	for _, r := range readRows(t, "../item/testdata/roll.txt") {
		switch r[0] {
		case "rule_version":
			p.Roll.Version = r[1]
		case "affix_rounding":
			p.AffixRounding = itemRounding(t, r[1])
		case "tier_cost":
			p.TierCost = itemInts(t, r[1:])
		case "band":
			p.AptitudeBands = append(p.AptitudeBands, item.AptitudeBand{Band: r[1], Min: num.BPS(atoi(t, r[2])), Max: num.BPS(atoi(t, r[3]))})
		case "scheme":
			p.AptitudeSchemes[item.AptitudeScheme(r[1])] = itemUints(t, r[2:])
		case "count":
			p.Roll.Count[build.Grade(r[1])] = itemUints(t, r[2:])
		case "tier":
			p.Roll.Tier[build.Grade(r[1])] = itemUints(t, r[2:])
		case "exclusion":
			row := item.ExclusionRow{Group: r[1], Max: int(atoi(t, r[2]))}
			for _, m := range strings.Split(r[3], ",") {
				row.Members = append(row.Members, build.AffixID(m))
			}
			if r[4] != "-" {
				for _, s := range strings.Split(r[4], ",") {
					row.CoexistOnly = append(row.CoexistOnly, build.SlotID(s))
				}
			}
			p.Exclusions = append(p.Exclusions, row)
		default:
			t.Fatalf("roll.txt: unknown key %s", r[0])
		}
	}
}
