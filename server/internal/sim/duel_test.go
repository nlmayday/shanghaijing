package sim

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
)

// Duel keys: "ab" puts A on side 0 with ID "a", "ba" puts A on side 1 with
// ID "b" (B takes "a" and side 0); a sixth part ttk_ab / ttk_ba makes the
// killer undying, so the run is the one-way kill time A→B or B→A.
func TestDuelSetupSidesAndOneWay(t *testing.T) {
	e := formalCombat(t)
	cases := []struct {
		key           string
		aID           string
		aSide         int
		aUndying, bUn bool
	}{
		{"G1/MID/zyw_xue/bcd_hui/ab", "a", 0, false, false},
		{"G1/MID/zyw_xue/bcd_hui/ba", "b", 1, false, false},
		{"G1/MID/zyw_xue/bcd_hui/ba/ttk_ab", "b", 1, true, false},
		{"G1/MID/zyw_xue/bcd_hui/ab/ttk_ba", "a", 0, false, true},
	}
	for _, c := range cases {
		_, cs, err := e.duelSetup(runSpec{Kind: kindDuel, Key: c.key, Seed: 1})
		if err != nil {
			t.Fatalf("%s: %v", c.key, err)
		}
		var a, b timeline.Combatant
		for _, x := range cs {
			if x.Loadout.Manual == "zyw_xue" {
				a = x
			} else {
				b = x
			}
		}
		if a.ID != c.aID || a.Side != c.aSide || b.Side != 1-c.aSide || a.Undying != c.aUndying || b.Undying != c.bUn {
			t.Errorf("%s: A %s side %d undying %v, B %s side %d undying %v", c.key, a.ID, a.Side, a.Undying, b.ID, b.Side, b.Undying)
		}
	}
	for _, bad := range []string{"G1/MID/zyw_xue/bcd_hui/ab/ttk", "G1/MID/zyw_xue/bcd_hui/xy"} {
		if _, _, err := e.duelSetup(runSpec{Kind: kindDuel, Key: bad, Seed: 1}); err == nil {
			t.Errorf("key %q accepted", bad)
		}
	}
}

// DuelOne plays half the games with A on each side, and judges DEC-2026-012
// on the one-way A→B kill time (DEC-2026-098, 04 §3.1): G2 defense 回春
// against 金刚 — 金刚 wins the fight long before 回春 could kill it, so the
// one-way 回春→金刚 time is far above the fight duration and above 金刚→回春.
func TestDuelOneJudgesOneWayKillTime(t *testing.T) {
	e := formalCombat(t)
	d := matrix.Duel{A: "bcd_hui", B: "zyw_jin", Band: "G2", End: "DEFENSE", Class: matrix.Classify(e.Matrix, "bcd_hui", "zyw_jin"), TimeLimit: e.Matrix.Duels.Limit}
	x, err := DuelOne(e, d, CombatOptions{Seed: 1, Seeds: 6})
	if err != nil {
		t.Fatal(err)
	}
	if x.Runs != 6 || x.AsSide0 != 3 {
		t.Fatalf("runs %d, A as side 0 in %d", x.Runs, x.AsSide0)
	}
	if x.Judgement.P50 <= x.Fight[1] || x.Judgement.P50 <= x.TTKBA[1] {
		t.Fatalf("one-way 回春→金刚 P50 %d, fight P50 %d, 金刚→回春 P50 %d", x.Judgement.P50, x.Fight[1], x.TTKBA[1])
	}
	t.Logf("回春→金刚 G2 防：单向 P50 %s / P90 %s 秒，对局 P50 %s 秒，金刚→回春 P50 %s 秒，%s",
		secs(x.Judgement.P50), secs(x.Judgement.P90), secs(x.Fight[1]), secs(x.TTKBA[1]), x.Judgement.Verdict)
}

// Matrix PVP cells measure side 0 and side 1 in alternate runs (each side
// is the measured A half the time); PVE cells always measure the player.
func TestMatrixSubjectAlternatesSides(t *testing.T) {
	pvp := matrix.Cell{Scene: combat.ScenePVP}
	pve := matrix.Cell{Scene: combat.ScenePVE}
	if subjectOf(pvp, 0) != "a" || subjectOf(pvp, 1) != "b" || subjectOf(pvp, 2) != "a" {
		t.Fatal("PVP subject does not alternate")
	}
	if subjectOf(pve, 1) != "a" {
		t.Fatal("PVE subject is not the player")
	}
}
