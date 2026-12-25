package spawn_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
)

// bossPool is a region boss pool: one boss on one of three points, window
// 35–60 min (03_content/10 §5.1 区域妖王).
func bossPool() spawn.Pool {
	p := spawn.Pool{ID: "boss", Monsters: []string{"m108"}, AliveLimit: 1, ReturnRadius: 49_000, Budget: 2,
		Circles: []mapdata.Circle{{ID: "a", Center: geom.Pt{X: 60_000, Y: 40_000}, Enabled: true},
			{ID: "b", Center: geom.Pt{X: 54_000, Y: 36_000}, Enabled: true}, {ID: "c", Center: geom.Pt{X: 66_000, Y: 36_000}, Enabled: true}}}
	p.Window.Lo, p.Window.Hi = 2_100_000, 3_600_000
	return p
}

// P2-A11 (09 §6 item 5: 妖王窗口公开，精确点位只在出现后显示): a region
// boss pool publishes its state — alive, or respawning with the window
// death+Lo .. death+Hi — and a revision that moves when it changes; other
// pools publish nothing. The window carries no position.
func TestRegionBossWindows(t *testing.T) {
	tpl := map[string]spawn.Template{"m108": {ID: "m108", NameKey: "loc.monster.m108.name", Rank: "REGION_BOSS", Node: 6},
		"m106": rareTemplates["m106"]}
	s, err := spawn.New(spawn.Config{Pools: []spawn.Pool{bossPool(), rarePool()}, Templates: tpl, Space: field{}, Builder: builder{},
		Placement: testPlacement, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	ents := entity.NewTable()
	s.Step(1000, ents)
	w := s.BossWindows(nil)
	if len(w) != 1 || w[0].Pool != "boss" || w[0].Template != "m108" || w[0].NameKey != "loc.monster.m108.name" || !w[0].Alive ||
		w[0].Opens != 0 || w[0].Closes != 0 {
		t.Fatalf("windows after the first spawn %+v", w)
	}
	rev := s.BossRevision()
	s.Step(2000, ents)
	if s.BossRevision() != rev {
		t.Fatal("revision moved without a change")
	}
	boss := monsters(ents)[0]
	if boss.Template != "m108" {
		boss = monsters(ents)[1]
	}
	boss.Alive = false
	s.Step(10_000, ents)
	w = s.BossWindows(w[:0])
	if len(w) != 1 || w[0].Alive || w[0].Opens != 10_000+2_100_000 || w[0].Closes != 10_000+3_600_000 {
		t.Fatalf("windows after the death %+v", w)
	}
	if s.BossRevision() == rev {
		t.Fatal("revision did not move at the death")
	}
	rev = s.BossRevision()
	st, _ := s.Stats("boss")
	s.Step(st.NextDue, ents)
	if w = s.BossWindows(w[:0]); !w[0].Alive || s.BossRevision() == rev {
		t.Fatalf("windows after the respawn %+v (revision %d → %d)", w, rev, s.BossRevision())
	}
	if d := st.NextDue - 10_000; d < num.Millis(2_100_000) || d > num.Millis(3_600_000) {
		t.Fatalf("respawned %d ms after the death, outside the window", d)
	}
}
