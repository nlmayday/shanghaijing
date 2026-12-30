package check

import (
	"slices"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
)

const telegraphPrefix = "fx_telegraph_"

// telegraphShapes maps a client effect registry entry (DEC-2026-114) to the
// skill shape it draws and the geometry fields that shape needs.
var telegraphShapes = map[string]struct {
	shape  string
	fields []string
}{
	"circle": {"CIRCLE", []string{"radius"}},
	"sector": {"SECTOR", []string{"radius", "angle"}},
	// The line warning draws the rectangle hit shape: RECT is the protocol's
	// ShapeKind and rules/combat's ShapeRect (P2-D04, W02 tide, P01 charge).
	"line": {"RECT", []string{"length", "width"}},
	// Zone warnings (前端 P2-C15, keys registered under DEC-153): a circle
	// from the hit radius drawn with the zone type's edge style. Unlike the
	// plain circle they are no single-target marker ring.
	"zone_poison": {"CIRCLE", []string{"radius"}},
	"zone_fire":   {"CIRCLE", []string{"radius"}},
	"zone_heal":   {"CIRCLE", []string{"radius"}},
}

// heavyTags are the skill row tags of a heavy ability, shared with the
// runtime (gamedata.HeavyTags).
var heavyTags = gamedata.HeavyTags

// legacyTelegraph is the old VFX_… spelling that P1-F03 replaces.
func legacyTelegraph(asset string) bool { return strings.HasPrefix(asset, "VFX_") }

// checkSkillTelegraph is CFG-X-SKILL-TELEGRAPH. A skill's telegraph_asset
// names fx_telegraph_circle, _sector or _line, the skill's shape is the one
// that entry draws (a SINGLE skill takes fx_telegraph_circle: the marker ring
// under the target at a fixed client radius, ISS-160; a monster skill with no
// hit shape takes it as a ring around the caster, telegraph.self_radius_m),
// and the geometry fields it draws from are written. The client draws the
// warning from the hit geometry, so a mismatch would show a warning that is
// not where the hit lands. The old VFX_… spelling warns until P1-F03
// replaces it.
//
// Who must have one (controller ruling 2026-12-25, an error whatever the
// stage scope says): a monster skill with a windup; a player or soul skill
// with a hit shape and a windup (shape NONE draws no ground ring, it would
// read as an area hit); a heavy-tagged skill always.
func checkSkillTelegraph(c *Context) []Finding {
	var out []Finding
	for _, r := range c.rows("skill/skills") {
		asset := str(r.Data, "telegraph_asset")
		id := rowID(r)
		if asset == "" {
			if why := telegraphRequired(r); why != "" {
				if c.telegraphExempt(r) {
					if !hasSpawnPresentation(r) {
						out = append(out, fail(ExtraSkillTelegraph, r, "/vfx_cue",
							"skill %s needs no ground warning (no hit area, no damage, no control) but must have a visible spawn presentation: vfx_cue or cast_cue", id))
					}
					continue
				}
				out = append(out, fail(ExtraSkillTelegraph, r, "/telegraph_asset",
					"skill %s: telegraph_asset required: %s", id, why))
			}
			continue
		}
		fs := warnOutsideScope(c, checkTelegraphAsset(r, id, asset))
		if legacyTelegraph(asset) && c.Scope != nil && slices.Contains(c.Scope.Skills, id) {
			// In scope the stage needs fx_telegraph_*: the old spelling blocks (P2-D08).
			for i := range fs {
				fs[i].Blocking = true
			}
		}
		out = append(out, fs...)
	}
	return out
}

// telegraphRequired says why a skill must name a warning, "" when it need not.
func telegraphRequired(r gamedata.Row) string {
	windup, _ := r.Data["windup_ms"].(int64)
	switch {
	case hasHeavyTag(r):
		return "a heavy-tagged skill always warns"
	case windup <= 0:
		return ""
	case isMonsterSkill(r):
		return "a monster skill with a windup must show its warning"
	case str(r.Data, "shape") != "NONE":
		return "a player or soul skill with a hit shape and a windup must show its warning"
	}
	return ""
}

// isMonsterSkill: the skill row belongs to a monster (monster_owner).
func isMonsterSkill(r gamedata.Row) bool { return str(r.Data, "monster_owner") != "" }

func hasHeavyTag(r gamedata.Row) bool {
	tags, _ := r.Data["tags"].([]any)
	for _, t := range tags {
		if s, ok := t.(string); ok && slices.Contains(heavyTags, s) {
			return true
		}
	}
	return false
}

func checkTelegraphAsset(r gamedata.Row, id, asset string) []Finding {
	if legacyTelegraph(asset) {
		f := fail(ExtraSkillTelegraph, r, "/telegraph_asset",
			"skill %s: telegraph_asset %s is the old VFX_… form; 待 P1-F03 改为 fx_telegraph_*（DEC-2026-114）", id, asset)
		f.Blocking = false
		return []Finding{f}
	}
	kind, ok := strings.CutPrefix(asset, telegraphPrefix)
	want, known := telegraphShapes[kind]
	if !ok || !known {
		return []Finding{fail(ExtraSkillTelegraph, r, "/telegraph_asset",
			"skill %s: telegraph_asset %s is not fx_telegraph_circle, _sector, _line or _zone_poison, _zone_fire, _zone_heal", id, asset)}
	}
	shape := str(r.Data, "shape")
	if kind == "circle" && (shape == "SINGLE" || (shape == "NONE" && isMonsterSkill(r))) {
		// ISS-160: the marker ring under a single target, fixed client radius;
		// a monster's self skill: the ring around the caster, configured radius.
		return nil
	}
	if shape != want.shape {
		return []Finding{fail(ExtraSkillTelegraph, r, "/telegraph_asset",
			"skill %s: telegraph %s draws a %s but the hit shape is %s", id, asset, want.shape, shape)}
	}
	var out []Finding
	for _, field := range want.fields {
		if r.Data[field] == nil {
			out = append(out, fail(ExtraSkillTelegraph, r, "/"+field,
				"skill %s: telegraph %s needs %s, which the hit geometry does not give", id, asset, field))
		}
	}
	return out
}

// warnOutsideScope is DEC-2026-153①: with a stage scope list loaded, findings
// on skills the list has not switched on (content packs not yet live) are
// warnings, still listed, until the stage that enables them. The stage scope
// list (data/schema/_common/stage_scope.yaml) is the data basis for "live".
// Without a scope list every skill blocks. A missing warning is not covered:
// it blocks whatever the scope says (controller ruling 2026-12-25).
func warnOutsideScope(c *Context, fs []Finding) []Finding {
	if c.Scope == nil {
		return fs
	}
	for i := range fs {
		if !slices.Contains(c.Scope.Skills, fs[i].Row) {
			fs[i].Blocking = false
		}
	}
	return fs
}

// controlCategories are the status categories that count as control for the
// telegraph exemption (skill/status category).
var controlCategories = []string{"HARD_CC", "ROOT", "KNOCKBACK", "BEHAVIOR_LIMIT", "SLOW"}

// telegraphExempt is the ISS-303 exemption (controller 2026-12-14): a skill
// with a windup that hits no area (shape NONE), deals no damage and applies
// no control needs no ground warning. A heavy-tagged skill is never exempt.
func (c *Context) telegraphExempt(r gamedata.Row) bool {
	windup, _ := r.Data["windup_ms"].(int64)
	if windup <= 0 || hasHeavyTag(r) || str(r.Data, "shape") != "NONE" {
		return false
	}
	if v, _ := r.Data["coefficient_fp"].(int64); v > 0 {
		return false
	}
	if v, _ := r.Data["flat_value"].(int64); v > 0 {
		return false
	}
	effects := map[string]gamedata.Row{}
	for _, e := range c.rows("skill/effects") {
		effects[rowID(e)] = e
	}
	category := map[string]string{}
	for _, st := range c.rows("skill/status") {
		category[rowID(st)] = str(st.Data, "category")
	}
	for _, id := range strs(list(r.Data, "apply_effect_ids")) {
		e, ok := effects[id]
		if !ok {
			continue
		}
		if str(e.Data, "effect_kind") == "DAMAGE" || slices.Contains(controlCategories, category[str(e.Data, "status_id")]) {
			return false
		}
	}
	return true
}

// hasSpawnPresentation: an exempt skill shows something when it casts.
func hasSpawnPresentation(r gamedata.Row) bool {
	return str(r.Data, "vfx_cue") != "" || str(r.Data, "cast_cue") != ""
}
