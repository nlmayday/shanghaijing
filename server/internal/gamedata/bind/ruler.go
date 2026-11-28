package bind

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// rulerTable holds the ruler build assembly rows (DEC-2026-092).
const rulerTable = "combat/builds/ruler_loadout"

// Ruler loadout row kinds (combat/builds/ruler_loadout.kind).
const (
	rulerKindAffix = "AFFIX"
	rulerKindSets  = "SET_PIECES"
	rulerKindSoul  = "SOUL"
)

// RulerLoadoutParams are what a matrix ruler body wears on top of the 23 §6
// equipment coefficient: the ruler affixes per band and role group, the set
// pieces per manual and band, the standard souls per band
// (combat/builds/ruler_loadout, DEC-2026-092) and each manual's soul plan
// (build_recommendation.soul_plan, 23 §5).
type RulerLoadoutParams struct {
	Affixes map[build.Band]map[string]RulerAffixes
	Sets    map[build.ManualID]map[build.Band][]RulerSetPieces
	// Groups is each manual's role group (OUTPUT_KITE, TANK_HEAL), read
	// from its SET_PIECES rows; it selects the AFFIX row.
	Groups map[build.ManualID]string
	Souls  map[build.Band]RulerSouls
	Plans  map[build.ManualID]SoulPlan
}

// RulerAffixes is one AFFIX row. Tier is the affix tier of the row; 0 when
// the configuration does not carry one (the affixes cannot be valued).
type RulerAffixes struct {
	Tier  int
	Units []RulerAffix
}

// RulerAffix is one affix family on its listed slots (one copy per slot).
type RulerAffix struct {
	Affix build.AffixID
	Slots []build.SlotID
}

// RulerSetPieces puts one set on the listed slots.
type RulerSetPieces struct {
	Set   build.SetID
	Slots []build.SlotID
}

// RulerSouls is one SOUL row: the natal grade, the build slot grades in
// order (second active, passive) and the aptitude.
type RulerSouls struct {
	Natal    build.Grade
	Slots    []build.Grade
	Aptitude num.BPS
	// Passives is each manual's standard soul passives in slot order (natal,
	// second active, passive slot); DEC-2026-096.
	Passives map[build.ManualID][]build.PassiveID
}

// SoulPlan is a manual's soul plan in slot order (23 §5: natal, second
// active, third passive). Natal is the first listed natal species.
type SoulPlan struct {
	Natal, Second, Third build.SpeciesID
}

// RulerLoadouts binds RulerLoadoutParams. The gaps name what the rows do
// not carry.
func RulerLoadouts(src Source) (RulerLoadoutParams, []string, error) {
	c := &bctx{src: src}
	p := RulerLoadoutParams{Affixes: map[build.Band]map[string]RulerAffixes{}, Sets: map[build.ManualID]map[build.Band][]RulerSetPieces{},
		Groups: map[build.ManualID]string{}, Souls: map[build.Band]RulerSouls{}, Plans: map[build.ManualID]SoulPlan{}}
	rows := src.ActiveRows(rulerTable)
	if len(rows) == 0 {
		return p, nil, fmt.Errorf("%s: no rows", rulerTable)
	}
	for _, r := range rows {
		var err error
		switch asString(r["kind"]) {
		case rulerKindAffix:
			err = p.bindAffix(c, r)
		case rulerKindSets:
			err = p.bindSets(r)
		case rulerKindSoul:
			err = p.bindSoul(r)
		default:
			err = fmt.Errorf("%s %s: kind %q", rulerTable, asString(r["id"]), asString(r["kind"]))
		}
		if err != nil {
			return p, c.gaps, err
		}
	}
	for _, b := range src.ActiveRows("combat/builds/build_recommendation") {
		plan := asMap(b["soul_plan"])
		natal := stringsOf(plan["natal_species_ids"])
		if len(natal) == 0 {
			return p, c.gaps, fmt.Errorf("build_recommendation %s: no natal species", asString(b["manual_id"]))
		}
		p.Plans[build.ManualID(asString(b["manual_id"]))] = SoulPlan{Natal: build.SpeciesID(natal[0]),
			Second: build.SpeciesID(asString(plan["second_active_species_id"])), Third: build.SpeciesID(asString(plan["third_passive_species_id"]))}
	}
	c.gaps = append(c.gaps, p.setEffectGaps(src)...)
	return p, c.gaps, nil
}

// setEffectGaps lists the set effect parts the ruler sets reach that are not
// permanent stats (skill bonuses, triggered shields and buffs, refunds): the
// matrix and duels do not settle them.
func (p RulerLoadoutParams) setEffectGaps(src Source) []string {
	sets := map[string]map[string]any{}
	for _, s := range src.ActiveRows("set/sets") {
		sets[asString(s["id"])] = s
	}
	applies := map[string][]string{}
	for _, e := range src.ActiveRows("set/effects") {
		applies[asString(e["id"])] = stringsOf(e["apply_effect_ids"])
	}
	effects := effectsByID(src)
	var out []string
	for _, byBand := range p.Sets {
		for _, pieces := range byBand {
			for _, sp := range pieces {
				for _, raw := range asList(sets[string(sp.Set)]["thresholds"]) {
					th := asMap(raw)
					if intOf(th, "piece_count") > int64(len(sp.Slots)) {
						continue
					}
					set := asString(th["effect_id"])
					for _, id := range applies[set] {
						if _, ok := permanentStat(effects[id]); ok {
							continue
						}
						e := effects[id]
						why := strings.Trim(strings.Join([]string{e.Kind, e.Handler, e.Event}, " "), " ")
						out = append(out, fmt.Sprintf("套装效果 %s（%s：%s）不是常驻属性，内核没有对应机制，矩阵与对局不结算", set, id, why))
					}
				}
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// permanentStat returns the stat a skill/effects row adds for as long as
// it is held: a STAT row with no status, handler, trigger or duration (the
// set stat lines of 07 §9). coefficient_fp is a ratio of the stat, flat_value
// a fixed amount.
func permanentStat(e effect) (item.EffectStat, bool) {
	if e.Kind != "STAT" || e.Stat == "" || e.Status != "" || e.Handler != "" || e.Event != "" || e.Duration != 0 {
		return item.EffectStat{}, false
	}
	if e.Coef != 0 {
		return item.EffectStat{Stat: attr.StatID(e.Stat), Kind: attr.KindRatio, Raw: e.Coef * num.BPSScale / num.RatioScale}, true
	}
	return item.EffectStat{Stat: attr.StatID(e.Stat), Kind: attr.KindFixed, Raw: e.Flat}, true
}

func (p RulerLoadoutParams) bindAffix(c *bctx, r map[string]any) error {
	band, group := build.Band(asString(r["band_id"])), asString(r["role_group"])
	row := RulerAffixes{Tier: int(intOf(r, "affix_tier"))}
	if row.Tier == 0 {
		c.gap("%s %s：没有词条档位列，标尺词条无法取值（23§6 写 G2 为 T2、G3 为 T3；ISS-124）", rulerTable, asString(r["id"]))
	}
	for _, raw := range asList(r["affixes"]) {
		a := asMap(raw)
		slots := slotIDs(a["slot_ids"])
		if int64(len(slots)) != intOf(a, "count") {
			return fmt.Errorf("%s %s: %s has %d slots for count %d", rulerTable, asString(r["id"]), asString(a["affix_id"]), len(slots), intOf(a, "count"))
		}
		row.Units = append(row.Units, RulerAffix{Affix: build.AffixID(asString(a["affix_id"])), Slots: slots})
	}
	if p.Affixes[band] == nil {
		p.Affixes[band] = map[string]RulerAffixes{}
	}
	p.Affixes[band][group] = row
	return nil
}

func (p RulerLoadoutParams) bindSets(r map[string]any) error {
	m, band := build.ManualID(asString(r["manual_id"])), build.Band(asString(r["band_id"]))
	group := asString(r["role_group"])
	if g, ok := p.Groups[m]; ok && g != group {
		return fmt.Errorf("%s %s: role group %s, earlier rows say %s", rulerTable, asString(r["id"]), group, g)
	}
	p.Groups[m] = group
	if p.Sets[m] == nil {
		p.Sets[m] = map[build.Band][]RulerSetPieces{}
	}
	for _, raw := range asList(r["sets"]) {
		s := asMap(raw)
		p.Sets[m][band] = append(p.Sets[m][band], RulerSetPieces{Set: build.SetID(asString(s["set_id"])), Slots: slotIDs(s["slot_ids"])})
	}
	return nil
}

func (p RulerLoadoutParams) bindSoul(r map[string]any) error {
	row := RulerSouls{Natal: build.Grade(asString(r["natal_quality_id"])), Aptitude: num.BPS(intOf(r, "aptitude_bps")),
		Passives: map[build.ManualID][]build.PassiveID{}}
	for _, raw := range asList(r["passives"]) {
		e := asMap(raw)
		var ids []build.PassiveID
		for _, id := range stringsOf(e["slot_passives"]) {
			ids = append(ids, build.PassiveID(id))
		}
		row.Passives[build.ManualID(asString(e["manual_id"]))] = ids
	}
	for _, g := range stringsOf(r["build_slot_quality_ids"]) {
		row.Slots = append(row.Slots, build.Grade(g))
	}
	if row.Natal == "" || row.Aptitude == 0 {
		return fmt.Errorf("%s %s: natal quality or aptitude missing", rulerTable, asString(r["id"]))
	}
	p.Souls[build.Band(asString(r["band_id"]))] = row
	return nil
}

func slotIDs(v any) []build.SlotID {
	var out []build.SlotID
	for _, s := range stringsOf(v) {
		out = append(out, build.SlotID(s))
	}
	return out
}
