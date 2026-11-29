package sim

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// extremeParams is what the CBT-B03 extreme scan (P1-D19) reads besides the
// combat environment: the G3 row of build_band (the structure an extreme
// build must keep), the qualified families per manual and slot
// (qualified_affix_rule), each manual's affix priority
// (build_recommendation, 23 §5) and the core metric of each role (the
// largest weight of role_weight_profile, 23 §4.2).
type extremeParams struct {
	Band         build.Band
	JudgeRealm   build.RealmID
	Slots        int
	KeySlots     []build.SlotID
	KeyApt       num.BPS
	Enhance      int
	MinTrue      int
	MinQualified int
	Natal        bool
	SoulCount    int
	SoulGrades   []gradeCount // min_quality_souls
	WildGrade    gradeCount   // wild_quality_required
	Distinct     bool
	Qualified    map[build.ManualID]map[build.SlotID][]build.AffixID
	Priority     map[build.ManualID][]build.AffixID
	RoleMetric   map[string]extremeMetric
}

type gradeCount struct {
	Grade build.Grade
	Count int
}

// extremeMetric is the objective an extreme build is selected on.
type extremeMetric string

const (
	metricDPS      extremeMetric = "PVE_DPS"
	metricEHP      extremeMetric = "PVP_EHP"
	metricRecovery extremeMetric = "RECOVERY_5"
)

// bindExtreme reads the extreme-scan tables for band b.
func bindExtreme(src bind.Source, b build.Band) (extremeParams, error) {
	p := extremeParams{Band: b, Qualified: map[build.ManualID]map[build.SlotID][]build.AffixID{},
		Priority: map[build.ManualID][]build.AffixID{}, RoleMetric: map[string]extremeMetric{}}
	found := false
	for _, r := range src.ActiveRows("combat/builds/build_band") {
		if build.Band(str(r["band_id"])) == b {
			p.readBand(r)
			found = true
		}
	}
	if !found {
		return p, fmt.Errorf("sim: build_band has no %s row", b)
	}
	for _, r := range src.ActiveRows("combat/builds/qualified_affix_rule") {
		m, s := build.ManualID(str(r["manual_id"])), build.SlotID(str(r["slot_id"]))
		if p.Qualified[m] == nil {
			p.Qualified[m] = map[build.SlotID][]build.AffixID{}
		}
		p.Qualified[m][s] = append(p.Qualified[m][s], affixList(r["qualified_affix_ids"])...)
	}
	for _, r := range src.ActiveRows("combat/builds/build_recommendation") {
		m := build.ManualID(str(r["manual_id"]))
		for _, rank := range list(r["affix_priority"]) {
			p.Priority[m] = append(p.Priority[m], affixList(mp(rank)["affix_ids"])...)
		}
	}
	for _, r := range src.ActiveRows("combat/builds/role_weight_profile") {
		p.RoleMetric[str(r["role_id"])] = coreMetric(mp(r["weights_bps"]))
	}
	if len(p.Qualified) == 0 || len(p.RoleMetric) == 0 {
		return p, fmt.Errorf("sim: qualified_affix_rule or role_weight_profile has no rows")
	}
	return p, nil
}

func (p *extremeParams) readBand(r map[string]any) {
	p.JudgeRealm = build.RealmID(str(r["judge_realm_id"]))
	p.Slots, p.Enhance = int(cfgInt(r["required_slot_count"])), int(cfgInt(r["enhance_min_level"]))
	p.MinTrue, p.MinQualified = int(cfgInt(r["min_true_set_pieces"])), int(cfgInt(r["min_qualified_affix_count"]))
	p.KeyApt = num.BPS(cfgInt(r["key_slot_min_aptitude_bps"]))
	for _, s := range list(r["key_slot_ids"]) {
		p.KeySlots = append(p.KeySlots, build.SlotID(str(s)))
	}
	sr := mp(r["soul_requirement"])
	p.Natal, p.Distinct = sr["natal_required"] == true, sr["distinct_active_required"] == true
	p.SoulCount = int(cfgInt(sr["min_equipped_count"]))
	for _, x := range list(sr["min_quality_souls"]) {
		p.SoulGrades = append(p.SoulGrades, gradeCount{Grade: build.Grade(str(mp(x)["quality_id"])), Count: int(cfgInt(mp(x)["min_count"]))})
	}
	if w := mp(sr["wild_quality_required"]); w != nil {
		p.WildGrade = gradeCount{Grade: build.Grade(str(w["quality_id"])), Count: int(cfgInt(w["min_count"]))}
	}
}

// coreMetric is the role's heaviest weight among DPS, EHP and recovery
// (control and mobility have no extreme lever on the timeline: no
// displacement field, ISS-105); ties keep the earlier one.
func coreMetric(w map[string]any) extremeMetric {
	best, out := int64(-1), metricDPS
	for _, c := range []struct {
		key string
		m   extremeMetric
	}{{"dps", metricDPS}, {"ehp", metricEHP}, {"recovery", metricRecovery}} {
		if v := cfgInt(w[c.key]); v > best {
			best, out = v, c.m
		}
	}
	return out
}

func affixList(v any) []build.AffixID {
	var out []build.AffixID
	for _, x := range list(v) {
		out = append(out, build.AffixID(str(x)))
	}
	return out
}
