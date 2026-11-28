package item

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// frac parses "a" or "a/b".
func frac(t *testing.T, s string) EPU {
	t.Helper()
	if n, d, ok := strings.Cut(s, "/"); ok {
		return NewEPU(atoi(t, n), atoi(t, d))
	}
	return NewEPU(atoi(t, s), 1)
}

func dash[T ~string](s string) T {
	if s == "-" {
		return ""
	}
	return T(s)
}

func loadSets(t *testing.T, p *Params) {
	t.Helper()
	for _, r := range readRows(t, "testdata/sets.txt") {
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
			p.Uniques = append(p.Uniques, UniqueRow{Unique: build.UniqueID(r[1]), Slot: build.SlotID(r[2]),
				Class: dash[build.ClassID](r[3]), Reserve: num.BPS(atoi(t, r[4])), Effect: r[5], MinGrade: build.Grade(r[6])})
		case "effect":
			p.Effects = append(p.Effects, parseEffect(t, r))
		case "effstat":
			e := effectRef(t, p, r[1])
			kind := attr.KindFixed
			if r[3] == "ratio" {
				kind = attr.KindRatio
			}
			e.Stats = append(e.Stats, EffectStat{Stat: attr.StatID(r[2]), Kind: kind, Raw: atoi(t, r[4]), Condition: dash[attr.ConditionTag](r[5])})
		case "efftrig":
			effectRef(t, p, r[1]).Trigger = &TriggerSpec{On: r[2], ICD: num.Millis(atoi(t, r[3])), PVPSelfScale: r[4] == "1"}
		case "special":
			p.Affixes = append(p.Affixes, AffixRow{Affix: build.AffixID(r[1]), Special: true})
		default:
			t.Fatalf("sets.txt: unknown key %s", r[0])
		}
	}
}

func effectRef(t *testing.T, p *Params, id string) *EffectRow {
	t.Helper()
	for i := range p.Effects {
		if p.Effects[i].Effect == id {
			return &p.Effects[i]
		}
	}
	t.Fatalf("sets.txt: effect %s not declared", id)
	return nil
}

func parseSet(t *testing.T, r []string) SetRow {
	s := SetRow{Set: build.SetID(r[1]), PieceCount: int(atoi(t, r[2])), Class: dash[build.ClassID](r[4]),
		Reserve: num.BPS(atoi(t, r[6])), MinGrade: build.Grade(r[7]), TopRealm: dash[build.RealmID](r[8])}
	for _, slot := range strings.Split(r[3], ",") {
		s.Slots = append(s.Slots, build.SlotID(slot))
	}
	for _, th := range strings.Split(r[5], ",") {
		n, e, _ := strings.Cut(th, ":")
		s.Thresholds = append(s.Thresholds, SetThreshold{Pieces: int(atoi(t, n)), Effect: e})
	}
	return s
}

func parseEffect(t *testing.T, r []string) EffectRow {
	e := EffectRow{Effect: r[1], Pricing: PricingRule(r[2]), CooldownGroup: dash[string](r[3])}
	for _, tok := range r[4:] {
		body, cov, hasCov := strings.Cut(tok, "@")
		parts := strings.Split(body, ":")
		c := PriceComponent{}
		switch parts[0] {
		case "pct":
			c = PriceComponent{Kind: CompAxisPercent, Axis: AnchorAxis(parts[1]), Amount: frac(t, parts[2])}
		case "aff":
			c = PriceComponent{Kind: CompAffixLinear, Affix: build.AffixID(parts[1]), Amount: frac(t, parts[2])}
		case "luck":
			c = PriceComponent{Kind: CompLuck, Amount: frac(t, parts[1])}
		case "shield":
			c = PriceComponent{Kind: CompCDShield, Amount: frac(t, parts[1])}
		case "func":
			c = PriceComponent{Kind: CompFunctional}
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
