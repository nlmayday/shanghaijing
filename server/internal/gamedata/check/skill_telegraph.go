package check

import "strings"

const telegraphPrefix = "fx_telegraph_"

// telegraphShapes maps a client effect registry entry (DEC-2026-114) to the
// skill shape it draws and the geometry fields that shape needs.
var telegraphShapes = map[string]struct {
	shape  string
	fields []string
}{
	"circle": {"CIRCLE", []string{"radius"}},
	"sector": {"SECTOR", []string{"radius", "angle"}},
	"line":   {"LINE", []string{"length", "width"}},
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
	for _, r := range c.rows("skill/skills") {
		asset := str(r.Data, "telegraph_asset")
		if asset == "" {
			continue
		}
		id := rowID(r)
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
	return out
}
