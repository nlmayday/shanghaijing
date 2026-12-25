package spawn_test

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/affix"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
)

// testAffixes: swift (move speed +15%, interval −10%), hard shell, and
// siphon banned for node-1 monsters (10 §6 shapes, test values).
func testAffixes(t *testing.T) *affix.Set {
	t.Helper()
	s, err := affix.SetFrom([]map[string]any{
		{"affix_id": "swift", "extra_loot_rolls": int64(0), "modifiers": []any{
			map[string]any{"kind": "STAT_RATIO", "stat_id": "MOVE_SPEED", "value_bps": int64(1500)},
			map[string]any{"kind": "ATTACK_INTERVAL_RATIO", "value_bps": int64(-1000)}}},
		{"affix_id": "hard_shell", "extra_loot_rolls": int64(0), "modifiers": []any{
			map[string]any{"kind": "STAT_RATIO", "stat_id": "DEF", "value_bps": int64(2000)}}},
		{"affix_id": "siphon", "extra_loot_rolls": int64(0), "banned_targets": []any{"newbie_node_1"}, "modifiers": []any{
			map[string]any{"kind": "ON_HIT_STATUS", "stat_id": "HEAL_RECEIVED", "value_bps": int64(-1000), "duration_ms": int64(3000),
				"stackable": false, "effect_id": "x"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

var rareRoute = []geom.Pt{{X: 60_000, Y: 20_000}, {X: 80_000, Y: 20_000}, {X: 100_000, Y: 30_000}, {X: 100_000, Y: 45_000}}

// rarePool is a patrol pool: one rare on a route, return 25 m off it.
func rarePool() spawn.Pool {
	p := spawn.Pool{ID: "rare", Monsters: []string{"m106"}, AliveLimit: 1, ReturnRadius: 25_000, Budget: 7,
		Route: rareRoute, Circles: spawn.RoutePoints("route", rareRoute)}
	p.Window.Lo, p.Window.Hi = 480_000, 900_000
	return p
}

var rareTemplates = map[string]spawn.Template{"m106": {ID: "m106", Rank: "RARE", Node: 1, MoveSpeed: 3000}}

// 03_content/10 §5.1 稀有巡游 and 10 §6: the rare spawns on a vertex of its
// route, carries the route (patrol and legal zone), and draws one affix
// from its legal pool at spawn: a node-1 rare never draws siphon. The
// affix's attribute provider and interval change come with it.
func TestRareSpawnsOnRouteWithLegalAffix(t *testing.T) {
	set := testAffixes(t)
	drawn := map[string]int{}
	for seed := range uint64(60) {
		s, err := spawn.New(spawn.Config{Pools: []spawn.Pool{rarePool()}, Templates: rareTemplates, Space: field{}, Builder: intervalBuilder{},
			Placement: testPlacement, Seed: seed + 1, Affixes: set})
		if err != nil {
			t.Fatal(err)
		}
		ents := entity.NewTable()
		s.Step(0, ents)
		ms := monsters(ents)
		if len(ms) != 1 {
			t.Fatalf("seed %d: %d rares", seed, len(ms))
		}
		m := ms[0]
		at := slices.Index(rareRoute, m.Move.Pos())
		if at < 0 || !slices.Equal(m.Mob.Patrol, rareRoute) || !slices.Equal(m.Home.Route, rareRoute) || m.Home.ReturnRadius != 25_000 ||
			m.Mob.PatrolNext != at {
			t.Fatalf("seed %d: rare at %v patrol %v home %+v next %d", seed, m.Move.Pos(), m.Mob.Patrol, m.Home, m.Mob.PatrolNext)
		}
		if m.Mob.Affix == nil {
			t.Fatalf("seed %d: no affix", seed)
		}
		drawn[m.Mob.Affix.ID]++
		hasProvider := slices.ContainsFunc(m.Attrs.Providers(), func(p attr.SourceProvider) bool { return p.ProviderKey() == affix.ProviderKey })
		if !hasProvider {
			t.Fatalf("seed %d: no affix provider", seed)
		}
		wantInterval := num.Millis(1600)
		if m.Mob.Affix.ID == "swift" {
			wantInterval = 1440
		}
		if m.Combat.Interval != wantInterval {
			t.Fatalf("seed %d: %s interval %d, want %d", seed, m.Mob.Affix.ID, m.Combat.Interval, wantInterval)
		}
	}
	if drawn["siphon"] != 0 || drawn["swift"] == 0 || drawn["hard_shell"] == 0 {
		t.Fatalf("draws %v", drawn)
	}
}

// Only rares draw: a normal monster of an affix spawner has none.
func TestNormalsDrawNoAffix(t *testing.T) {
	s, err := spawn.New(spawn.Config{Pools: []spawn.Pool{testPool()}, Templates: templates, Space: field{}, Builder: builder{},
		Placement: testPlacement, Seed: 3, Affixes: testAffixes(t)})
	if err != nil {
		t.Fatal(err)
	}
	ents := entity.NewTable()
	s.Step(0, ents)
	for _, m := range monsters(ents) {
		if m.Mob.Affix != nil || len(m.Mob.Patrol) != 0 {
			t.Fatalf("normal %s has affix %v patrol %v", m.Template, m.Mob.Affix, m.Mob.Patrol)
		}
	}
}

// intervalBuilder builds monsters with the rare's 10 §2 attack interval.
type intervalBuilder struct{ builder }

func (b intervalBuilder) Monster(t spawn.Template, at geom.Pt) (entity.Entity, error) {
	e, err := b.builder.Monster(t, at)
	e.Combat.Interval = 1600
	return e, err
}
