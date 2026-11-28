package bind

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// shj-sim graduation reads the equipment conditions of build_band and the
// boss participants and weekly team-boss cap (P0-D14; 23 §3; 00 §9 item 7).
func TestGraduationInputsFromFormalConfig(t *testing.T) {
	src := formalSnapshot(t)
	bands, err := GraduationBands(src)
	if err != nil {
		t.Fatal(err)
	}
	want := map[build.Band]GraduationBand{
		build.BandG1: {Band: build.BandG1, Slots: 8, MinGrade: "ling", MinGradeCount: 3, Enhance: 3, TeachingCounts: true},
		build.BandG2: {Band: build.BandG2, JudgeRealm: "jindan", Slots: 8, MinGrade: "bao", MinGradeCount: 5, Enhance: 10, SetRule: SetRuleFour, MinTrueSet: 1},
		build.BandG3: {Band: build.BandG3, JudgeRealm: "huashen", Slots: 8, Enhance: 12, SetRule: SetRuleSixOrMixed, MinTrueSet: 4},
	}
	got := map[build.Band]GraduationBand{}
	for _, b := range bands {
		got[b.Band] = b
	}
	for band, w := range want {
		if got[band] != w {
			t.Errorf("%s = %+v, want %+v", band, got[band], w)
		}
	}
	caps, err := GraduationBossCaps(src)
	if err != nil {
		t.Fatal(err)
	}
	if caps.WeeklyTeamBoss != 2 || caps.Players["REGION_BOSS"] != 4 || caps.Players["RAID_BOSS"] != 4 || caps.Players["ELITE"] != 1 {
		t.Errorf("caps %+v", caps)
	}
}
