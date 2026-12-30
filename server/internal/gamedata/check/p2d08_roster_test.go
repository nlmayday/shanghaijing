package check

import (
	"strings"
	"testing"
)

// ISS-398⑤ (总指挥 2026-12-30): the stage plan names its service NPCs and
// monsters (planned_service_npcs, planned_monsters), and CFG-X-STAGE-SCOPE
// compares by roster instead of by count. Listed but absent warns; present
// but unlisted is only noted. Monsters count where they really spawn: on a
// planned map, via a spawn group or a quest personal unit, and in the list.

func cloneRow(base map[string]any, kv map[string]any) map[string]any {
	r := map[string]any{}
	for k, v := range base {
		r[k] = v
	}
	for k, v := range kv {
		r[k] = v
	}
	return r
}

func rosterFixture(t *testing.T) (*fixture, Scope) {
	f, s := scopeFixture(t)
	f.use("npc/npcs", "quest/personal_units")
	base := f.row("npc/npcs", 0)
	mk := func(id, mapID string, svcs ...any) map[string]any {
		return cloneRow(base, map[string]any{"id": id, "npc_id": id, "map_id": mapID, "service_ids": svcs})
	}
	f.setRows("npc/npcs", []map[string]any{
		mk("n_ok", "m_plan", "svc_a"),
		mk("n_noservice", "m_plan"),
		mk("n_extra", "m_plan", "svc_b"),
		mk("n_preview", "m_prev", "svc_c"),
	})
	h := strings.Repeat("a", 64)
	s.Maps = []ScopeMap{{ID: "m_plan", NavmeshVersion: 1, BakeContentHash: h}, {ID: "m_prev", NavmeshVersion: 1, BakeContentHash: h, Preview: true}}
	return f, s
}

func TestRosterServiceNPCsMissingWarnsExtraDoesNot(t *testing.T) {
	f, s := rosterFixture(t)
	s.PlannedServiceNPCs = []string{"n_ok", "n_noservice", "n_gone", "n_preview"}
	fs := runScope(f, &s, ExtraStageScope)
	mustWarn(t, fs, ExtraStageScope, "planned_service_npcs", "n_noservice")
	mustWarn(t, fs, ExtraStageScope, "planned_service_npcs", "n_gone")
	mustWarn(t, fs, ExtraStageScope, "planned_service_npcs", "n_preview") // on a preview map: not counted
	for _, fd := range fs {
		if fd.Check == ExtraStageScope && (strings.Contains(fd.String(), "n_ok") || strings.Contains(fd.String(), "n_extra")) {
			t.Fatalf("a present NPC and an unlisted extra must not warn: %s", fd)
		}
	}
}

func TestRosterServiceNPCsExtrasAreNotedNotWarned(t *testing.T) {
	f, s := rosterFixture(t)
	s.PlannedServiceNPCs = []string{"n_ok"}
	for _, fd := range runScope(f, &s, ExtraStageScope) {
		if fd.Check == ExtraStageScope && strings.Contains(fd.String(), "n_extra") {
			t.Fatalf("an extra must not warn: %s", fd)
		}
	}
	c, _ := Default().Get(ExtraStageScope)
	ctx := f.context()
	ctx.Scope = &s
	if c.Scoped == nil {
		t.Fatal("CFG-X-STAGE-SCOPE has no notes hook for the extras")
	}
	notes := strings.Join(c.Scoped(ctx), "\n")
	if !strings.Contains(notes, "n_extra") || strings.Contains(notes, "n_ok") {
		t.Fatalf("notes must list the extra n_extra only: %q", notes)
	}
}

func spawnMonsters(t *testing.T) (*fixture, Scope) {
	f, s := scopeFixture(t)
	f.use("quest/personal_units")
	base := f.row("world/spawn_groups", 0)
	f.setRows("world/spawn_groups", []map[string]any{
		cloneRow(base, map[string]any{"id": "g_plan", "pool_id": "g_plan", "map_id": "m_plan", "monster_pool": []any{"mon_a", "mon_b"}}),
		cloneRow(base, map[string]any{"id": "g_prev", "pool_id": "g_prev", "map_id": "m_prev", "monster_pool": []any{"mon_prev", "mon_a"}}),
	})
	pu := f.row("quest/personal_units", 0)
	f.setRows("quest/personal_units", []map[string]any{
		cloneRow(pu, map[string]any{"id": "pu_a", "unit_id": "pu_a", "map_id": "m_plan", "monster_id": "mon_unit"}),
	})
	h := strings.Repeat("a", 64)
	s.Maps = []ScopeMap{{ID: "m_plan", NavmeshVersion: 1, BakeContentHash: h}, {ID: "m_prev", NavmeshVersion: 1, BakeContentHash: h, Preview: true}}
	s.Monsters = []string{"mon_a", "mon_b", "mon_prev", "mon_unit", "mon_idle"}
	return f, s
}

// Monsters count where they spawn on a planned map (spawn group pool or quest
// personal unit) and are in the list: mon_a, mon_b, mon_unit = 3. mon_prev only
// spawns on the preview map, mon_idle spawns nowhere.
func TestMonsterCountIsSpawnedOnPlannedMaps(t *testing.T) {
	f, s := spawnMonsters(t)
	s.StageTargets = map[string]int64{"monsters": 3}
	for _, fd := range runScope(f, &s, ExtraStageScope) {
		if fd.Check == ExtraStageScope && strings.Contains(fd.String(), "stage_targets.monsters") {
			t.Fatalf("3 spawned monsters on planned maps must match: %s", fd)
		}
	}
	s.StageTargets = map[string]int64{"monsters": 5}
	mustWarn(t, runScope(f, &s, ExtraStageScope), ExtraStageScope, "stage_targets.monsters", "5", "3")
}

func TestRosterMonstersMissingWarns(t *testing.T) {
	f, s := spawnMonsters(t)
	s.PlannedMonsters = []string{"mon_a", "mon_prev", "mon_idle", "mon_gone"}
	fs := runScope(f, &s, ExtraStageScope)
	for _, id := range []string{"mon_prev", "mon_idle", "mon_gone"} {
		mustWarn(t, fs, ExtraStageScope, "planned_monsters", id)
	}
	for _, fd := range fs {
		if fd.Check == ExtraStageScope && strings.Contains(fd.String(), "planned_monsters: mon_b") {
			t.Fatalf("an unlisted extra must not warn: %s", fd)
		}
	}
}

func TestRepositoryRosterMatchesDesign(t *testing.T) {
	s, err := LoadScope(repoSchema)
	if err != nil || s == nil {
		t.Fatalf("stage scope list: %v", err)
	}
	if len(s.PlannedServiceNPCs) != 22 || len(s.PlannedMonsters) != 14 {
		t.Fatalf("design rosters: %d service NPCs, %d monsters; want 22 and 14", len(s.PlannedServiceNPCs), len(s.PlannedMonsters))
	}
	for _, k := range []string{"service_npcs", "monsters"} {
		if _, ok := s.StageTargets[k]; ok {
			t.Errorf("stage_targets.%s: the roster replaces the count", k)
		}
	}
}
