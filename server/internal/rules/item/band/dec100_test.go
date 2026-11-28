package band

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// DEC-2026-100: the G1 soul condition is staged by realm. In lianqi and
// zhuji G1 asks only the natal soul; "another functional soul" (two souls,
// natal counted) is asked from jindan on.
func TestDEC100StagedSouls(t *testing.T) {
	order := []build.RealmID{"lianqi", "zhuji", "jindan", "yuanying", "huashen"}
	stages := []SoulStage{{From: "lianqi", Souls: 1}, {From: "jindan", Souls: 2}}
	for realm, want := range map[build.RealmID]int{"lianqi": 1, "zhuji": 1, "jindan": 2, "yuanying": 2, "huashen": 2} {
		if got := StagedSouls(order, 2, stages, realm); got != want {
			t.Errorf("%s: %d souls, want %d", realm, got, want)
		}
	}
	if got := StagedSouls(order, 3, nil, "lianqi"); got != 3 {
		t.Errorf("no stages: %d souls, want the base 3", got)
	}
	if got := StagedSouls(order, 2, []SoulStage{{From: "jindan", Souls: 1}}, "zhuji"); got != 2 {
		t.Errorf("before the first stage: %d souls, want the base 2", got)
	}
}

// The judgement reads the staged count: a G1 build with only its natal
// soul is G1 in zhuji and falls to G0 in jindan on SOUL_COUNT.
func TestDEC100G1NatalOnlyBeforeJindan(t *testing.T) {
	p := loadParams(t)
	for _, tc := range []struct {
		node build.Node
		want build.Band
	}{{5, build.BandG1}, {9, build.BandG0}} {
		lo := ruler(t, p, "sword_shafa", build.BandG1, tc.node)
		lo.Souls = lo.Souls[:1]
		r := judge(t, p, lo)
		if r.Band != tc.want {
			t.Errorf("node %d natal only: band %s, want %s; unmet G1 %v", tc.node, r.Band, tc.want, unmet(r, build.BandG1))
		}
	}
}

// Stage realms must be known and ascending.
func TestDEC100StagesValidated(t *testing.T) {
	for _, stages := range [][]SoulStage{
		{{From: "nowhere", Souls: 1}},
		{{From: "jindan", Souls: 2}, {From: "lianqi", Souls: 1}},
	} {
		p := loadParams(t)
		p.Bands[1].SoulStages = stages
		if err := p.Validate(); !errors.Is(err, ErrInvalidParams) {
			t.Errorf("stages %v: Validate %v", stages, err)
		}
	}
}
