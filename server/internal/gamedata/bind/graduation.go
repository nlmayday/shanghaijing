package bind

import (
	"fmt"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// SetRule is build_band.set_requirement.
type SetRule string

// Set requirements of build_band (02_requirements/23 §3; 00 §5).
const (
	SetRuleNone       SetRule = ""
	SetRuleFour       SetRule = "LEGAL_4_SET_OR_EQUIVALENT"
	SetRuleSixOrMixed SetRule = "CLASS_6_SET_OR_MIXED_4_3_4_2"
)

// GraduationBand is the equipment part of one combat/builds/build_band row:
// what shj-sim graduation checks (P0-D14). Affix, aptitude and soul
// conditions are not part of it.
type GraduationBand struct {
	Band           build.Band
	JudgeRealm     build.RealmID // empty: the character's current realm
	Slots          int
	MinGrade       build.Grade // grade at least this in MinGradeCount slots
	MinGradeCount  int
	Enhance        int
	SetRule        SetRule
	MinTrueSet     int // real set pieces among the counted ones (DEC-2026-095)
	TeachingCounts bool
}

// GraduationBands reads build_band.
func GraduationBands(src Source) ([]GraduationBand, error) {
	var out []GraduationBand
	for _, r := range src.ActiveRows("combat/builds/build_band") {
		g := GraduationBand{Band: build.Band(asString(r["band_id"])), JudgeRealm: build.RealmID(asString(r["judge_realm_id"])),
			Slots: int(intOf(r, "required_slot_count")), Enhance: int(intOf(r, "enhance_min_level")),
			SetRule: SetRule(asString(r["set_requirement"])), MinTrueSet: int(intOf(r, "min_true_set_pieces")), TeachingCounts: r["teaching_gear_counts"] == true}
		if q := asMap(r["min_quality_slot_count"]); q != nil {
			g.MinGrade, g.MinGradeCount = build.Grade(asString(q["quality_id"])), int(intOf(q, "count"))
		}
		switch g.SetRule {
		case SetRuleNone, SetRuleFour, SetRuleSixOrMixed:
		default:
			return nil, fmt.Errorf("combat/builds/build_band %s: unknown set_requirement %q", g.Band, g.SetRule)
		}
		out = append(out, g)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("combat/builds/build_band: no active row")
	}
	return out, nil
}

// BossCaps are the participants of each monster tier's shared pool
// (COMBAT-MATRIX-V1 monster.<tier>.players) and the weekly qualifying
// team-boss rewards per character (00 §9 item 7).
type BossCaps struct {
	WeeklyTeamBoss int64
	Players        map[string]int64 // by loot tier code (ELITE, REGION_BOSS, RAID_BOSS…)
}

// GraduationBossCaps reads the boss participants and the weekly cap.
func GraduationBossCaps(src Source) (BossCaps, error) {
	c := &bctx{src: src}
	m, err := newSetReader(c, matrixSet)
	if err != nil {
		return BossCaps{}, err
	}
	out := BossCaps{Players: map[string]int64{}}
	for _, id := range m.names("monster.", ".players") {
		out.Players[strings.ToUpper(id)] = m.int("monster." + id + ".players")
	}
	l, err := newSetReader(c, lootSet)
	if err != nil {
		return BossCaps{}, err
	}
	out.WeeklyTeamBoss = l.int("weekly_rare_reward_cap")
	if err := m.err(); err != nil {
		return BossCaps{}, err
	}
	return out, l.err()
}
