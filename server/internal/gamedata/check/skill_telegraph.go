package check

import (
	"slices"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
)

const (
	skillParamSet     = "SKILL-SKILLS-V1"
	telegraphMinKey   = "telegraph.windup_min_ms"
	persistentTimingV = "PER_TICK"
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
}

// legacyTelegraph is the old VFX_… spelling that P1-F03 replaces.
func legacyTelegraph(asset string) bool { return strings.HasPrefix(asset, "VFX_") }

// checkSkillTelegraph is CFG-X-SKILL-TELEGRAPH: a skill's telegraph_asset
// names fx_telegraph_circle, _sector or _line, the skill's shape is the one
// that entry draws (a SINGLE skill takes fx_telegraph_circle: the marker ring
// under the target at a fixed client radius, ISS-160), and the geometry
// fields it draws from are written. The
// client draws the warning from the hit geometry, so a mismatch would show a
// warning that is not where the hit lands. The old VFX_… spelling warns until
// P1-F03 replaces it.
func checkSkillTelegraph(c *Context) []Finding {
	var out []Finding
	minWindup, haveMin := telegraphMinWindup(c)
	for _, r := range c.rows("skill/skills") {
		asset := str(r.Data, "telegraph_asset")
		id := rowID(r)
		if asset == "" {
			if haveMin && needsTelegraph(r, minWindup) {
				out = append(out, fail(ExtraSkillTelegraph, r, "/telegraph_asset",
					"skill %s: windup or lasting area requires a telegraph_asset (windup >= %s %d ms, or per-tick area; DEC-2026-145)",
					id, telegraphMinKey, minWindup))
			}
			continue
		}
		if legacyTelegraph(asset) {
			f := fail(ExtraSkillTelegraph, r, "/telegraph_asset",
				"skill %s: telegraph_asset %s is the old VFX_… form; 待 P1-F03 改为 fx_telegraph_*（DEC-2026-114）", id, asset)
			f.Blocking = false
			out = append(out, f)
			continue
		}
		kind, ok := strings.CutPrefix(asset, telegraphPrefix)
		want, known := telegraphShapes[kind]
		if !ok || !known {
			out = append(out, fail(ExtraSkillTelegraph, r, "/telegraph_asset",
				"skill %s: telegraph_asset %s is not fx_telegraph_circle, fx_telegraph_sector or fx_telegraph_line", id, asset))
			continue
		}
		shape := str(r.Data, "shape")
		if shape == "SINGLE" && kind == "circle" {
			// ISS-160: the marker ring under a single target, fixed client radius.
			continue
		}
		if shape != want.shape {
			out = append(out, fail(ExtraSkillTelegraph, r, "/telegraph_asset",
				"skill %s: telegraph %s draws a %s but the hit shape is %s", id, asset, want.shape, shape))
			continue
		}
		for _, field := range want.fields {
			if r.Data[field] == nil {
				out = append(out, fail(ExtraSkillTelegraph, r, "/"+field,
					"skill %s: telegraph %s needs %s, which the hit geometry does not give", id, asset, field))
			}
		}
	}
	return warnOutsideScope(c, out)
}

// warnOutsideScope is DEC-2026-153①: with a stage scope list loaded, findings
// on skills the list has not switched on (content packs not yet live) are
// warnings, still listed, until the stage that enables them. The stage scope
// list (data/schema/_common/stage_scope.yaml) is the data basis for "live".
// Without a scope list every skill blocks.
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

// telegraphMinWindup reads the windup threshold (milliseconds) from the skill
// parameter set. A missing set or key is the parameter Schema's finding.
func telegraphMinWindup(c *Context) (int64, bool) {
	ps, ok := c.Snap.ParamSet(skillParamSet)
	if !ok || ps.Status == "deprecated" || ps.Status == "disabled" {
		return 0, false
	}
	return paramInt(ps, telegraphMinKey)
}

// needsTelegraph is DEC-2026-145: a windup at or above the threshold, or a
// lasting per-tick area, must warn; short single-target skills need not.
func needsTelegraph(r gamedata.Row, minWindup int64) bool {
	windup, _ := r.Data["windup_ms"].(int64)
	return windup >= minWindup || str(r.Data, "hit_timing") == persistentTimingV
}
