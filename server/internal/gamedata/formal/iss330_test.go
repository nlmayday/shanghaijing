package formal

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/tutorial"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
)

// ISS-330 (controller 2026-12-25): the tutorial fox m101_tut, its drops,
// its spawn pool near the camp and the two tutorial steps that target it.

const (
	tutFox       = "m101_tut"
	tutFoxSkill  = "n01_bite_m101_tut"
	tutPool      = "qingqiu_tutorial"
	tutMarker    = "lm_qh_tut_fox"
	tutPoint     = "sp_qh_tut_fox"
	tutProfile   = "tutorial"
	tutTier      = loot.Tier("TUTORIAL")
	tutorialKill = 1_000 // kills the expected-yield check averages over
)

// The variant is m101 with a weaker bite: same rank, nodes, walk and chase
// distance, its own sprite ID (derived from the template ID), its own skill
// (cast ownership is per template) with a clearly lower coefficient, the
// tutorial drop profile, and the tutorial_only tag. It is passive (aggro
// radius 0, controller 2026-12-26): it only fights back when hit.
func TestISS330TutorialFoxTemplate(t *testing.T) {
	mons := monsterRows(t)
	base, fox := mons["m101"], mons[tutFox]
	if fox == nil {
		t.Fatalf("monster template %s missing", tutFox)
	}
	if str(fox["status"]) != "active" || !slices.Contains(strs(fox["tags"]), "tutorial_only") {
		t.Errorf("%s: status %v tags %v, want active and tutorial_only", tutFox, fox["status"], fox["tags"])
	}
	if a := milli(t, fox["aggro_m"]); a != 0 {
		t.Errorf("%s: aggro_m %v, want 0 (passive)", tutFox, fox["aggro_m"])
	}
	for _, k := range []string{"rank", "region_tags", "realm_tags", "behavior_tree_id", "node_lo", "node_hi", "move_speed_mm_s",
		"leash_m", "collision", "contribution_rule_id"} {
		if str(fox[k]) != str(base[k]) && ival2(fox[k]) != ival2(base[k]) {
			t.Errorf("%s: %s %v, want m101's %v", tutFox, k, fox[k], base[k])
		}
	}
	if str(fox["asset_bundle_id"]) != "MON_M101TUT_DEFAULT_SPRITE_V001" {
		t.Errorf("%s: asset_bundle_id %v", tutFox, fox["asset_bundle_id"])
	}
	if got := strs(fox["skill_ids"]); !slices.Equal(got, []string{tutFoxSkill}) {
		t.Errorf("%s: skill_ids %v, want [%s]", tutFox, got, tutFoxSkill)
	}
	if str(fox["loot_profile_id"]) != tutProfile {
		t.Errorf("%s: loot_profile_id %v, want %s", tutFox, fox["loot_profile_id"], tutProfile)
	}
	skills := byKey(t, table(t, "skill/skills"), "id")
	bite, tut := skills["n01_bite"], skills[tutFoxSkill]
	if tut == nil {
		t.Fatalf("skill %s missing", tutFoxSkill)
	}
	if str(tut["monster_owner"]) != tutFox {
		t.Errorf("%s: monster_owner %v, want %s", tutFoxSkill, tut["monster_owner"], tutFox)
	}
	if c, b := ival(t, tut["coefficient_fp"]), ival(t, bite["coefficient_fp"]); c <= 0 || c*2 > b {
		t.Errorf("%s: coefficient %d, want positive and at most half of n01_bite's %d", tutFoxSkill, c, b)
	}
	for _, k := range []string{"cast_type", "target_rule", "range_m", "windup_ms", "commit_at_ms", "recovery_ms", "cooldown_ms",
		"shape", "damage_type", "telegraph_asset"} {
		if str(tut[k]) != str(bite[k]) && ival2(tut[k]) != ival2(bite[k]) {
			t.Errorf("%s: %s %v, want n01_bite's %v", tutFoxSkill, k, tut[k], bite[k])
		}
	}
}

// ival2 reads an integer field without failing (nil and strings read 0).
func ival2(v any) int64 {
	n, _ := v.(int64)
	return n
}

// The tutorial drop profile drops no equipment, no soul, no material and no
// cultivation; only the spirit-stone floor (stone_min) is left. It keeps
// first-hit ownership, so a kill still settles and credits the killer (the
// tutorial's legal kill).
func TestISS330TutorialDrops(t *testing.T) {
	prof := byKey(t, table(t, "loot/loot_profiles"), "id")[tutProfile]
	if prof == nil {
		t.Fatalf("loot profile %s missing", tutProfile)
	}
	if ival(t, prof["death_roll_count"]) != 0 || str(prof["ownership"]) != "FIRST_HIT" {
		t.Errorf("profile %s: death_roll_count %v ownership %v, want 0 and FIRST_HIT", tutProfile, prof["death_roll_count"], prof["ownership"])
	}
	b := bind.Bind(snap(t))
	if b.Loot.Err != nil {
		t.Fatal(b.Loot.Err)
	}
	y, err := loot.ExpectedYield(b.Loot.Params, tutTier, 1, tutorialKill)
	if err != nil {
		t.Fatal(err)
	}
	if y.Equipment != 0 || y.Souls != 0 || y.Material != 0 || y.Cultivation != 0 {
		t.Errorf("tutorial yield over %d kills %+v, want no equipment, soul, material or cultivation", tutorialKill, y)
	}
	floor := paramNum(t, "param:LOOT-LOOT-PROFILES-V1/stone_min")
	if y.SpiritStone != float64(floor*tutorialKill) {
		t.Errorf("tutorial spirit stone over %d kills %v, want only the floor %d each", tutorialKill, y.SpiritStone, floor)
	}
}

// The tutorial pool: m101_tut on the one tutorial circle of w01, 4 alive,
// respawning QUEST-TUTORIAL-V1/target_respawn_ms (5 s, 14§7.2) after a death,
// keeping the tutorial safe-zone gap instead of the formal 18 m.
func TestISS330TutorialPool(t *testing.T) {
	p := byKey(t, table(t, "world/spawn_groups"), "id")[tutPool]
	if p == nil {
		t.Fatalf("spawn group %s missing", tutPool)
	}
	if str(p["map_id"]) != "w01" || !slices.Equal(strs(p["monster_pool"]), []string{tutFox}) ||
		!slices.Equal(strs(p["points"]), []string{tutPoint}) || !slices.Contains(strs(p["tags"]), "tutorial_only") {
		t.Errorf("%s: %v", tutPool, p)
	}
	if n := ival(t, p["alive_limit"]); n < 3 || n > 4 {
		t.Errorf("%s: alive_limit %d, want 3–4", tutPool, n)
	}
	if str(p["respawn_window_ref"]) != "param:QUEST-TUTORIAL-V1/target_respawn_ms" || paramNum(t, p["respawn_window_ref"]) != 5000 {
		t.Errorf("%s: respawn_window_ref %v, want QUEST-TUTORIAL-V1/target_respawn_ms (5000)", tutPool, p["respawn_window_ref"])
	}
	if str(p["safe_zone_margin_ref"]) != "param:WORLD-MAP-RULES-V1/map_rules.tutorial_spawn_safe_zone_gap_m" {
		t.Errorf("%s: safe_zone_margin_ref %v", tutPool, p["safe_zone_margin_ref"])
	}
}

// Steps 2 and 4 of the forced tutorial count only the tutorial fox and
// highlight the tutorial point; the marker is a LANDMARK of w01.
func TestISS330TutorialStepsTargetTheFox(t *testing.T) {
	r, err := tutorial.BindRules(snap(t))
	if err != nil {
		t.Fatal(err)
	}
	reg, err := schema.Load(filepath.Join(repoData, "schema"))
	if err != nil {
		t.Fatal(err)
	}
	maps, err := mapsrc.Load(reg, filepath.Join(repoData, "maps"))
	if err != nil {
		t.Fatal(err)
	}
	w01, ok := maps.Map("w01")
	if !ok {
		t.Fatal("map w01 not loaded")
	}
	if k, ok := w01.Kind(tutMarker); !ok || k != "markers/LANDMARK" {
		t.Fatalf("marker %s kind %q found %v, want a LANDMARK", tutMarker, k, ok)
	}
	seen := 0
	for _, s := range r.Forced().Steps {
		if s.ID != "tut_forced_kill" && s.ID != "tut_forced_skill" {
			continue
		}
		seen++
		if !slices.Equal(s.Targets, []string{tutFox}) {
			t.Errorf("%s: targets %v, want [%s]", s.ID, s.Targets, tutFox)
		}
		if s.MapID != "w01" || !slices.Equal(s.Markers, []string{tutMarker}) || !slices.Contains(s.Highlights, "WORLD") {
			t.Errorf("%s: map %q markers %v highlights %v, want w01 [%s] with WORLD", s.ID, s.MapID, s.Markers, s.Highlights, tutMarker)
		}
		if s.Recovery != "RESPAWN_TARGET" {
			t.Errorf("%s: recovery %q", s.ID, s.Recovery)
		}
	}
	if seen != 2 {
		t.Fatalf("%d of the two kill steps found", seen)
	}
}
