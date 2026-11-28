// Package itemtest loads the item package's testdata into item.Params for
// tests of other B-line packages (band, forge, econ). It is test support
// only: production code never imports it, and the formula packages stay
// free of IO. The loader mirrors item's own internal test loader.
package itemtest

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Load returns item.Params built from rulesDir/item/testdata and the node
// anchors in rulesDir/realm/testdata (rulesDir is server/internal/rules).
func Load(t testing.TB, rulesDir string) item.Params {
	t.Helper()
	return loadParams(t, rulesDir)
}

func readRows(t testing.TB, path string) [][]string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer func() { _ = f.Close() }()
	var rows [][]string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		rows = append(rows, strings.Fields(line))
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("scan %s: %v", path, err)
	}
	return rows
}

func atoi(t testing.TB, s string) int64 {
	t.Helper()
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	return v
}

func rounding(t testing.TB, s string) num.Rounding {
	t.Helper()
	m, err := num.ParseRounding(s)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// loadParams builds item item.Params from testdata. Node anchors come from the
// realm package's expectation file (same source table, 02_requirements/06 §3).
func loadParams(t testing.TB, rulesDir string) item.Params {
	t.Helper()
	p := item.Params{FormulaVersion: "ITEM-TEST"}
	for _, r := range readRows(t, rulesDir+"/realm/testdata/realm_nodes.txt") {
		p.Anchors = append(p.Anchors, attr.NodeAnchors{Node: build.Node(atoi(t, r[0])), Realm: build.RealmID(r[1]),
			Attack: atoi(t, r[4]), HP: atoi(t, r[5]), Defense: atoi(t, r[6]), K: atoi(t, r[7])})
	}
	for _, r := range readRows(t, rulesDir+"/item/testdata/slots.txt") {
		p.Slots = append(p.Slots, item.SlotRow{Slot: build.SlotID(r[0]), Weight: num.BPS(atoi(t, r[1])), ClassWeapon: r[2] == "1",
			BaseEPU: item.AxisValues{Attack: atoi(t, r[3]), HP: atoi(t, r[4]), Defense: atoi(t, r[5])}})
	}
	for _, r := range readRows(t, rulesDir+"/item/testdata/templates.txt") {
		row := item.TemplateRow{Template: build.TemplateID(r[0]), Slot: build.SlotID(r[1]), Realm: build.RealmID(r[2])}
		if r[3] != "-" {
			row.Classes = []build.ClassID{build.ClassID(r[3])}
		}
		p.Templates = append(p.Templates, row)
	}
	for _, r := range readRows(t, rulesDir+"/item/testdata/base_stats.txt") {
		p.BaseStats = append(p.BaseStats, item.BaseStatRow{Node: build.Node(atoi(t, r[0])), Slot: build.SlotID(r[1]),
			Stats: item.AxisValues{Attack: atoi(t, r[2]), HP: atoi(t, r[3]), Defense: atoi(t, r[4])}})
	}
	for _, r := range readRows(t, rulesDir+"/item/testdata/item.txt") {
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
			p.BaseRounding = rounding(t, r[1])
		default:
			t.Fatalf("item.txt: unknown key %s", r[0])
		}
	}
	loadAffixes(t, rulesDir, &p)
	loadRoll(t, rulesDir, &p)
	loadBudget(t, rulesDir, &p)
	loadSets(t, rulesDir, &p)
	return p
}

func loadBudget(t testing.TB, rulesDir string, p *item.Params) {
	t.Helper()
	p.Shares = map[item.EquipType]item.ShareRange{}
	for _, r := range readRows(t, rulesDir+"/item/testdata/budget.txt") {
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

func ints(t testing.TB, fs []string) []int64 {
	out := make([]int64, len(fs))
	for i, f := range fs {
		out[i] = atoi(t, f)
	}
	return out
}

func uints(t testing.TB, fs []string) []uint64 {
	out := make([]uint64, len(fs))
	for i, f := range fs {
		out[i] = uint64(atoi(t, f))
	}
	return out
}

func loadAffixes(t testing.TB, rulesDir string, p *item.Params) {
	t.Helper()
	p.Roll.Pools = map[build.SlotID][]build.AffixID{}
	for _, r := range readRows(t, rulesDir+"/item/testdata/affixes.txt") {
		row := item.AffixRow{Affix: build.AffixID(r[0]), Stat: attr.StatID(r[1]), Tiers: ints(t, r[4:9]),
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

func loadRoll(t testing.TB, rulesDir string, p *item.Params) {
	t.Helper()
	p.Roll.Count = map[build.Grade][]uint64{}
	p.Roll.Tier = map[build.Grade][]uint64{}
	p.AptitudeSchemes = map[item.AptitudeScheme][]uint64{}
	for _, r := range readRows(t, rulesDir+"/item/testdata/roll.txt") {
		switch r[0] {
		case "rule_version":
			p.Roll.Version = r[1]
		case "affix_rounding":
			p.AffixRounding = rounding(t, r[1])
		case "tier_cost":
			p.TierCost = ints(t, r[1:])
		case "band":
			p.AptitudeBands = append(p.AptitudeBands, item.AptitudeBand{Band: r[1], Min: num.BPS(atoi(t, r[2])), Max: num.BPS(atoi(t, r[3]))})
		case "scheme":
			p.AptitudeSchemes[item.AptitudeScheme(r[1])] = uints(t, r[2:])
		case "count":
			p.Roll.Count[build.Grade(r[1])] = uints(t, r[2:])
		case "tier":
			p.Roll.Tier[build.Grade(r[1])] = uints(t, r[2:])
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
			if r[5] != "-" {
				row.ConflictGroups = strings.Split(r[5], ",")
			}
			p.Exclusions = append(p.Exclusions, row)
		default:
			t.Fatalf("roll.txt: unknown key %s", r[0])
		}
	}
}

// frac parses "a" or "a/b".
func frac(t testing.TB, s string) item.EPU {
	t.Helper()
	if n, d, ok := strings.Cut(s, "/"); ok {
		return item.NewEPU(atoi(t, n), atoi(t, d))
	}
	return item.NewEPU(atoi(t, s), 1)
}

func dash[T ~string](s string) T {
	if s == "-" {
		return ""
	}
	return T(s)
}

func loadSets(t testing.TB, rulesDir string, p *item.Params) {
	t.Helper()
	for _, r := range readRows(t, rulesDir+"/item/testdata/sets.txt") {
		switch r[0] {
		case "functional_epu":
			p.Pricing.FunctionalEPU = frac(t, r[1])
		case "cd_shield_hp_ratio_bps":
			p.Pricing.CDShieldHPRatio = num.BPS(atoi(t, r[1]))
		case "luck_epu_per_rating":
			p.Pricing.LuckEPUPerRating = frac(t, r[1])
		case "pricing_grade":
			p.Pricing.Grade = build.Grade(r[1])
		case "pricing_aptitude_bps":
			p.Pricing.Aptitude = num.BPS(atoi(t, r[1]))
		case "set":
			p.Sets = append(p.Sets, parseSet(t, r))
		case "unique":
			p.Uniques = append(p.Uniques, item.UniqueRow{Unique: build.UniqueID(r[1]), Slot: build.SlotID(r[2]),
				Class: dash[build.ClassID](r[3]), Reserve: num.BPS(atoi(t, r[4])), Effect: r[5], MinGrade: build.Grade(r[6])})
		case "effect":
			p.Effects = append(p.Effects, parseEffect(t, r))
		case "effstat":
			e := effectRef(t, p, r[1])
			kind := attr.KindFixed
			if r[3] == "ratio" {
				kind = attr.KindRatio
			}
			e.Stats = append(e.Stats, item.EffectStat{Stat: attr.StatID(r[2]), Kind: kind, Raw: atoi(t, r[4]), Condition: dash[attr.ConditionTag](r[5])})
		case "efftrig":
			effectRef(t, p, r[1]).Trigger = &item.TriggerSpec{On: r[2], ICD: num.Millis(atoi(t, r[3])), PVPSelfScale: r[4] == "1"}
		case "special":
			p.Affixes = append(p.Affixes, item.AffixRow{Affix: build.AffixID(r[1]), Special: true})
		default:
			t.Fatalf("sets.txt: unknown key %s", r[0])
		}
	}
}

func effectRef(t testing.TB, p *item.Params, id string) *item.EffectRow {
	t.Helper()
	for i := range p.Effects {
		if p.Effects[i].Effect == id {
			return &p.Effects[i]
		}
	}
	t.Fatalf("sets.txt: effect %s not declared", id)
	return nil
}

func parseSet(t testing.TB, r []string) item.SetRow {
	s := item.SetRow{Set: build.SetID(r[1]), PieceCount: int(atoi(t, r[2])), Class: dash[build.ClassID](r[4]),
		Reserve: num.BPS(atoi(t, r[6])), MinGrade: build.Grade(r[7]), TopRealm: dash[build.RealmID](r[8])}
	for _, slot := range strings.Split(r[3], ",") {
		s.Slots = append(s.Slots, build.SlotID(slot))
	}
	for _, th := range strings.Split(r[5], ",") {
		n, e, _ := strings.Cut(th, ":")
		s.Thresholds = append(s.Thresholds, item.SetThreshold{Pieces: int(atoi(t, n)), Effect: e})
	}
	return s
}

func parseEffect(t testing.TB, r []string) item.EffectRow {
	e := item.EffectRow{Effect: r[1], Pricing: item.PricingRule(r[2]), CooldownGroup: dash[string](r[3])}
	for _, tok := range r[4:] {
		body, cov, hasCov := strings.Cut(tok, "@")
		parts := strings.Split(body, ":")
		c := item.PriceComponent{}
		switch parts[0] {
		case "pct":
			c = item.PriceComponent{Kind: item.CompAxisPercent, Axis: item.AnchorAxis(parts[1]), Amount: frac(t, parts[2])}
		case "aff":
			c = item.PriceComponent{Kind: item.CompAffixLinear, Affix: build.AffixID(parts[1]), Amount: frac(t, parts[2])}
		case "luck":
			c = item.PriceComponent{Kind: item.CompLuck, Amount: frac(t, parts[1])}
		case "shield":
			c = item.PriceComponent{Kind: item.CompCDShield, Amount: frac(t, parts[1])}
		case "func":
			c = item.PriceComponent{Kind: item.CompFunctional}
		default:
			t.Fatalf("effect %s: component %q", e.Effect, tok)
		}
		if hasCov {
			c.Coverage = frac(t, cov)
		}
		e.Components = append(e.Components, c)
	}
	return e
}
