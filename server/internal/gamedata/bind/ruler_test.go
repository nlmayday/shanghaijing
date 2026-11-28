package bind

import (
	"slices"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
)

// ruler_loadout binds the DEC-2026-092 rows: the G3 output affixes on their
// slots, the G2 镇岳 four-piece set, the G3 血煞 4+3 sets, the standard souls
// and the 23 §5 soul plans.
func TestRulerLoadoutsFromFormalConfig(t *testing.T) {
	p, gaps, err := RulerLoadouts(formalSnapshot(t))
	if err != nil {
		t.Fatal(err)
	}
	out := p.Affixes["G3"]["OUTPUT_KITE"]
	var onWeapon []build.AffixID
	for _, u := range out.Units {
		if slices.Contains(u.Slots, "weapon") {
			onWeapon = append(onWeapon, u.Affix)
		}
	}
	if !slices.Equal(onWeapon, []build.AffixID{"aff_atk", "aff_percent_pen", "aff_atk_speed"}) {
		t.Errorf("G3 output weapon affixes = %v", onWeapon)
	}
	if n := len(p.Affixes["G2"]["TANK_HEAL"].Units); n != 3 {
		t.Errorf("G2 tank affix families = %d, want 3", n)
	}
	jin := p.Sets["zyw_jin"]["G2"]
	if len(jin) != 1 || jin[0].Set != "set_zy" || !slices.Equal(jin[0].Slots, []build.SlotID{"weapon", "crown", "bracer", "necklace"}) {
		t.Errorf("G2 zyw_jin sets = %+v", jin)
	}
	if xue := p.Sets["zyw_xue"]["G3"]; len(xue) != 2 || xue[1].Set != "set_gd" || len(xue[1].Slots) != 3 {
		t.Errorf("G3 zyw_xue sets = %+v", xue)
	}
	if p.Groups["zyw_jin"] != "TANK_HEAL" || p.Groups["qmj_sha"] != "OUTPUT_KITE" {
		t.Errorf("groups = %v", p.Groups)
	}
	g3 := p.Souls["G3"]
	if g3.Natal != "bao" || !slices.Equal(g3.Slots, []build.Grade{"xian", "bao"}) || g3.Aptitude != 10000 {
		t.Errorf("G3 souls = %+v", g3)
	}
	if g1 := p.Souls["G1"]; g1.Natal != "bao" || len(g1.Slots) != 1 {
		t.Errorf("G1 souls = %+v", g1)
	}
	if plan := p.Plans["qmj_sha"]; plan != (SoulPlan{Natal: "qiongqi", Second: "kuiniu", Third: "yinglong"}) {
		t.Errorf("qmj_sha plan = %+v", plan)
	}
	if len(p.Plans) != 8 {
		t.Errorf("%d soul plans, want 8", len(p.Plans))
	}
	// Every AFFIX row carries its tier (DEC-2026-096): no gap.
	tierGaps := 0
	for _, g := range gaps {
		if strings.Contains(g, "词条档位") {
			tierGaps++
		}
	}
	if out.Tier != 3 || tierGaps != 0 {
		t.Errorf("tier %d, gaps %v", out.Tier, gaps)
	}
}

// Set effects carry their permanent stats (skill/effects STAT rows with no
// status, handler, trigger or duration; 07 §9): 玄武 2 is HP +8% (a ratio),
// 归藏 3 is crit resist +3pp (fixed); conditional and triggered parts carry
// none (玄武 4 shield).
func TestSetEffectStatsBind(t *testing.T) {
	b := Bind(formalSnapshot(t))
	stats := map[string][]item.EffectStat{}
	for _, e := range b.Item.Params.Effects {
		stats[e.Effect] = e.Stats
	}
	want := map[string][]item.EffectStat{
		"set_zy_2": {{Stat: "HP_MAX", Kind: attr.KindRatio, Raw: 800}},
		"set_gd_3": {{Stat: "CRIT_RESIST", Kind: attr.KindFixed, Raw: 300}},
		"set_wl_2": {{Stat: "ATK_AVG", Kind: attr.KindRatio, Raw: 400}, {Stat: "MOVE_SPEED_BONUS", Kind: attr.KindFixed, Raw: 150}},
		"set_zy_4": nil,
	}
	for id, w := range want {
		if !slices.Equal(stats[id], w) {
			t.Errorf("%s stats = %+v, want %+v", id, stats[id], w)
		}
	}
}

// The set effects a ruler reaches that are not permanent stats are listed
// as gaps (青冥 4 skill damage bonus, 青冥 6 attack speed after a cast, 玄武 4 triggered shield).
func TestRulerLoadoutsSetEffectGaps(t *testing.T) {
	_, gaps, err := RulerLoadouts(formalSnapshot(t))
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(gaps, "\n")
	for _, id := range []string{"set_qm_4", "set_zy_4", "set_qm_6"} {
		if !strings.Contains(all, id) {
			t.Errorf("gaps lack %s:\n%s", id, all)
		}
	}
	for _, id := range []string{"set_zy_2", "set_gd_3"} {
		if strings.Contains(all, id+"（") {
			t.Errorf("permanent stat %s listed as a gap:\n%s", id, all)
		}
	}
}

// tierSource adds affix_tier to the AFFIX rows of a source.
type tierSource struct {
	Source
	tier map[string]int64 // band → tier
}

func (s tierSource) ActiveRows(table string) []map[string]any {
	rows := s.Source.ActiveRows(table)
	if table != rulerTable {
		return rows
	}
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		c := make(map[string]any, len(r)+1)
		for k, v := range r {
			c[k] = v
		}
		if t, ok := s.tier[asString(r["band_id"])]; ok && asString(r["kind"]) == rulerKindAffix {
			c["affix_tier"] = t
		}
		out = append(out, c)
	}
	return out
}

// An affix_tier column, when present, is bound per row and closes the gap.
func TestRulerLoadoutsAffixTier(t *testing.T) {
	p, gaps, err := RulerLoadouts(tierSource{Source: formalSnapshot(t), tier: map[string]int64{"G2": 2, "G3": 3}})
	if err != nil {
		t.Fatal(err)
	}
	if p.Affixes["G2"]["OUTPUT_KITE"].Tier != 2 || p.Affixes["G3"]["TANK_HEAL"].Tier != 3 || strings.Contains(strings.Join(gaps, ""), "词条档位") {
		t.Errorf("tiers %d %d gaps %v", p.Affixes["G2"]["OUTPUT_KITE"].Tier, p.Affixes["G3"]["TANK_HEAL"].Tier, gaps)
	}
}
