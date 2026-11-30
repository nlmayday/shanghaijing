package cast_test

import (
	"slices"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
)

func dir(seq uint32, id build.SkillID) cast.Request {
	return cast.Request{Seq: seq, Skill: id, HasFacing: true}
}

// Skills above the node are refused; a debug unlock lets them through
// only on a GM session or in a test range, and only when the build allows
// debug unlocks (DEC-2026-106①).
func TestUnlockByNodeAndDebug(t *testing.T) {
	bk := book(t)
	cases := []struct {
		name       string
		cfg        cast.Config
		gm, rng    bool
		debug      bool
		wantUnlock bool
	}{
		{"node only", debugOn, true, false, false, false},
		{"gm session", debugOn, true, false, true, true},
		{"test range", debugOn, false, true, true, true},
		{"plain session", debugOn, false, false, true, false},
		{"formal build", cast.Config{}, true, true, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := cast.New(bk, tc.cfg)
			w, c, _ := rig(t, 1, "qmj_a1")
			w.rng, c.GMSession = tc.rng, tc.gm
			if tc.debug {
				m.OpenDebug(c, "gm-1", true, nil)
			}
			code := m.Equip(w, c, []build.SkillID{"qmj_a1", "qmj_a2"})
			want := pb.ErrorCode(0)
			if !tc.wantUnlock {
				want = pb.ErrorCode_ERROR_CODE_SKILL_NOT_UNLOCKED
			}
			if code != want {
				t.Fatalf("equip a2 at node 1: %v, want %v", code, want)
			}
			c.Skills.Bar = append(c.Skills.Bar, "qmj_a2") // equipped by hand for the cast check
			got := m.Submit(w, c, dir(1, "qmj_a2"), t0)
			if (got == 0) != tc.wantUnlock {
				t.Fatalf("cast a2 at node 1: %v", got)
			}
			if !tc.wantUnlock && got != pb.ErrorCode_ERROR_CODE_SKILL_NOT_UNLOCKED {
				t.Errorf("code %v, want SKILL_NOT_UNLOCKED", got)
			}
			if tc.wantUnlock && !c.Cast.TestMarked {
				t.Error("debug-unlocked cast without the test mark")
			}
		})
	}
}

// The bar rules hold under a debug unlock: three active slots, finishers
// only with their own manual (04 §2.2).
func TestDebugUnlockKeepsBarRules(t *testing.T) {
	m := cast.New(book(t), debugOn)
	w, c, _ := rig(t, 1)
	c.GMSession = true
	m.OpenDebug(c, "gm-1", true, nil)
	if code := m.Equip(w, c, []build.SkillID{"qmj_a1", "qmj_a2", "qmj_a3"}); code != 0 {
		t.Fatalf("three slots: %v", code)
	}
	if code := m.Equip(w, c, []build.SkillID{"qmj_a1", "qmj_a2", "qmj_a3", "qmj_s1"}); code != pb.ErrorCode_ERROR_CODE_SKILL_LOADOUT_INVALID {
		t.Errorf("fourth slot: %v", code)
	}
	if code := m.Equip(w, c, []build.SkillID{"qmj_s1", "qmj_q2"}); code != pb.ErrorCode_ERROR_CODE_SKILL_LOADOUT_INVALID {
		t.Errorf("qmj_qing finisher under qmj_sha: %v", code)
	}
	if code := m.Equip(w, c, []build.SkillID{"qmj_s1", "qmj_s2", "qmj_q1"}); code != 0 {
		t.Errorf("two current-manual skills and the other shallow: %v", code)
	}
	if code := m.SwitchManual(w, c, "gm-1", "qmj_qing"); code != 0 {
		t.Fatalf("switch manual: %v", code)
	}
	if code := m.Equip(w, c, []build.SkillID{"qmj_q1", "qmj_q2", "qmj_s2"}); code != pb.ErrorCode_ERROR_CODE_SKILL_LOADOUT_INVALID {
		t.Errorf("qmj_sha finisher after switching to qmj_qing: %v", code)
	}
}

// The debug unlock is never persisted and ends with its GM session.
func TestDebugUnlockIsSessionOnly(t *testing.T) {
	m := cast.New(book(t), debugOn)
	w, c, _ := rig(t, 1, "qmj_a1")
	c.GMSession = true
	m.OpenDebug(c, "gm-1", true, nil)
	if code := m.Equip(w, c, []build.SkillID{"qmj_a1", "qmj_a2"}); code != 0 {
		t.Fatal(code)
	}
	saved := c.Skills.Persistent()
	if saved.Debug.Open() || !slices.Equal(saved.Bar, []build.SkillID{"qmj_a1"}) {
		t.Fatalf("persistent loadout carries session state: %+v", saved)
	}
	w2, reloaded, _ := rig(t, 1)
	reloaded.Skills, reloaded.GMSession = saved, true
	reloaded.Skills.Bar = append(reloaded.Skills.Bar, "qmj_a2")
	if code := m.Submit(w2, reloaded, dir(1, "qmj_a2"), t0); code != pb.ErrorCode_ERROR_CODE_SKILL_NOT_UNLOCKED {
		t.Errorf("reloaded character casts a2 at node 1: %v", code)
	}
	if m.CloseDebug(c, "gm-other") {
		t.Error("another session closed the unlock")
	}
	if !m.CloseDebug(c, "gm-1") {
		t.Fatal("close")
	}
	if !slices.Equal(m.Bar(c), []build.SkillID{"qmj_a1"}) {
		t.Errorf("bar after the session %v", m.Bar(c))
	}
	c.Skills.Bar = append(c.Skills.Bar, "qmj_a2")
	if code := m.Submit(w, c, dir(2, "qmj_a2"), t0); code != pb.ErrorCode_ERROR_CODE_SKILL_NOT_UNLOCKED {
		t.Errorf("cast after the GM session ended: %v", code)
	}
}

// Display rows: basic attack, the bar, then the other unlocked skills, with
// the numbers of the contracts.
func TestDisplays(t *testing.T) {
	bk := book(t)
	m := cast.New(bk, debugOn)
	w, c, _ := rig(t, 3, "qmj_a1", "qmj_s1")
	var ids []string
	for _, d := range m.Displays(w, c) {
		ids = append(ids, d.SkillId)
	}
	want := []string{"qmj_a0", "qmj_a1", "qmj_s1", "qmj_a2", "qmj_a3", "qmj_q1"}
	if !slices.Equal(ids, want) {
		t.Fatalf("displays %v, want %v", ids, want)
	}
	d := m.Displays(w, c)[1]
	if d.RangeMm != 2500 || d.Shape != pb.ShapeKind_SHAPE_KIND_SECTOR || d.AngleMdeg != 90000 || d.RadiusMm != 2500 ||
		d.AimKind != pb.SkillAimKind_SKILL_AIM_KIND_DIRECTION || d.Cost != 6 || d.CooldownMs != 5000 || d.NameKey != "loc.skill.qmj_a1.name" {
		t.Errorf("qmj_a1 display %v", d)
	}
}
