package formal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// P1-F03: presentation keys of the sword skills. Each skill names a client
// effect registry entry (DEC-2026-114, lowercase) for its warning, cast and
// impact; the client table web/src/world/fx/skill-fx.json carries the same
// keys because the client has no skill configuration (it only sees skill IDs
// in events).

var fxKeyRE = regexp.MustCompile(`^fx_[a-z0-9_]+$`)

type qmjFx struct {
	id, telegraph, cast, impact, vfx string
}

var qmjFxExpect = []qmjFx{
	{"qmj_a0", "fx_telegraph_circle", "fx_qmj_cast_slash", "fx_qmj_hit_light", ""},
	{"qmj_a1", "fx_telegraph_sector", "fx_qmj_cast_slash", "fx_qmj_hit_light", ""},
	{"qmj_a2", "fx_telegraph_circle", "fx_qmj_cast_dash", "fx_qmj_hit_light", ""},
	{"qmj_a3", "fx_telegraph_sector", "fx_qmj_cast_slash", "fx_qmj_hit_light", ""},
	{"qmj_s1", "fx_telegraph_circle", "fx_qmj_s1_cast", "fx_qmj_hit_heavy", ""},
	{"qmj_s2", "fx_telegraph_circle", "fx_qmj_cast_dash", "fx_qmj_hit_heavy", ""},
	{"qmj_q1", "fx_telegraph_circle", "fx_qmj_q1_cast", "fx_qmj_hit_light", ""},
	{"qmj_q2", "fx_telegraph_circle", "fx_qmj_q2_cast", "fx_qmj_q2_tick", "fx_qmj_q2_zone"},
}

// Every sword skill has an icon. DEC-2026-145: a skill whose windup reaches
// the configured threshold, or that leaves a lasting area, names a warning
// entry that draws the hit shape (a SINGLE skill gets the marker ring under
// the target, ISS-160); the others go without. The old VFX_… spelling is gone.
func TestP1F03TelegraphMatchesShape(t *testing.T) {
	rows := qmjRows(t)
	drawn := map[string]string{"CIRCLE": "fx_telegraph_circle", "SINGLE": "fx_telegraph_circle", "SECTOR": "fx_telegraph_sector"}
	for _, w := range qmjFxExpect {
		r := rows[w.id]
		if str(r["icon_id"]) == "" {
			t.Errorf("%s: no icon_id", w.id)
		}
		got := str(r["telegraph_asset"])
		if got != w.telegraph {
			t.Errorf("%s: telegraph_asset %q, want %q", w.id, got, w.telegraph)
		}
		needs := ival(t, r["windup_ms"]) > 0 || str(r["hit_timing"]) == "PER_TICK"
		if needs && got == "" {
			t.Errorf("%s: heavy or area skill has no telegraph_asset", w.id)
		}
		if !needs && got != "" {
			t.Errorf("%s: short skill with no windup should have no telegraph_asset, has %q", w.id, got)
		}
		if got != "" && got != drawn[str(r["shape"])] {
			t.Errorf("%s: shape %s is drawn by %q, config says %q", w.id, str(r["shape"]), drawn[str(r["shape"])], got)
		}
	}
}

func telegraphMinWindup(t *testing.T) int64 {
	t.Helper()
	ps, ok := snap(t).ParamSet("SKILL-SKILLS-V1")
	if !ok {
		t.Fatal("SKILL-SKILLS-V1 missing")
	}
	p, ok := ps.Params["telegraph.windup_min_ms"]
	if !ok {
		t.Fatal("telegraph.windup_min_ms missing from SKILL-SKILLS-V1 (DEC-2026-145)")
	}
	return ival(t, p.Value)
}

// Controller ruling 2026-12-25: any windup > 0 needs a warning, so the short ones (a0, a2, s2) are below the old threshold yet still have one.
func TestP1F03TelegraphThresholdSeparatesSkills(t *testing.T) {
	rows := qmjRows(t)
	min := telegraphMinWindup(t)
	for _, id := range []string{"qmj_a1", "qmj_a3", "qmj_s1", "qmj_q1", "qmj_q2"} {
		if w := ival(t, rows[id]["windup_ms"]); w < min {
			t.Errorf("%s: windup %d below threshold %d", id, w, min)
		}
	}
	for _, id := range []string{"qmj_a0", "qmj_a2", "qmj_s2"} {
		if w := ival(t, rows[id]["windup_ms"]); w >= min || w <= 0 {
			t.Errorf("%s: windup %d should be in (0, %d)", id, w, min)
		}
	}
}

func TestP1F03CueKeysInConfig(t *testing.T) {
	rows := qmjRows(t)
	for _, w := range qmjFxExpect {
		r := rows[w.id]
		for field, want := range map[string]string{"cast_cue": w.cast, "impact_cue": w.impact, "vfx_cue": w.vfx} {
			got := str(r[field])
			if got != want {
				t.Errorf("%s: %s %q, want %q", w.id, field, got, want)
			}
			if got != "" && !fxKeyRE.MatchString(got) {
				t.Errorf("%s: %s %q is not an fx_ registry entry", w.id, field, got)
			}
		}
	}
}

// The skill test page (#/dev/fx) casts with the configured hit geometry, so
// what its warning shows is what the hit uses.
func TestP1F03PlaygroundMatchesConfig(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "web", "src", "world", "testing", "playground-skills.json"))
	if err != nil {
		t.Fatal(err)
	}
	var tbl struct {
		Skills []struct {
			ID       string   `json:"id"`
			Shape    string   `json:"shape"`
			Radius   *float64 `json:"radius"`
			Angle    *int64   `json:"angle"`
			WindupMs int64    `json:"windupMs"`
			RangeM   float64  `json:"rangeM"`
		} `json:"skills"`
	}
	if err := json.Unmarshal(raw, &tbl); err != nil {
		t.Fatal(err)
	}
	rows := qmjRows(t)
	if len(tbl.Skills) != len(qmjFxExpect) {
		t.Fatalf("playground has %d skills, want %d", len(tbl.Skills), len(qmjFxExpect))
	}
	for _, p := range tbl.Skills {
		r := rows[p.ID]
		if str(r["shape"]) != p.Shape {
			t.Errorf("%s: shape %s, config %s", p.ID, p.Shape, str(r["shape"]))
		}
		if got := optMilli(t, r["radius"]); (p.Radius == nil) != (got < 0) || (p.Radius != nil && got != int64(*p.Radius*1000+0.5)) {
			t.Errorf("%s: radius differs from config (%d mm)", p.ID, got)
		}
		if got := optInt(t, r["angle"]); (p.Angle == nil) != (got < 0) || (p.Angle != nil && got != *p.Angle) {
			t.Errorf("%s: angle differs from config (%d)", p.ID, got)
		}
		if got := ival(t, r["windup_ms"]); got != p.WindupMs {
			t.Errorf("%s: windup %d, config %d", p.ID, p.WindupMs, got)
		}
		if got := optMilli(t, r["range_m"]); got != int64(p.RangeM*1000+0.5) {
			t.Errorf("%s: range %v m, config %d mm", p.ID, p.RangeM, got)
		}
	}
}

// The client's skill-to-cue table is the same as the configuration.
func TestP1F03ClientTableMatchesConfig(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "web", "src", "world", "fx", "skill-fx.json"))
	if err != nil {
		t.Fatalf("client table: %v", err)
	}
	var tbl struct {
		Skills map[string]struct {
			Cast   string `json:"cast"`
			Impact string `json:"impact"`
			Vfx    string `json:"vfx"`
			ZoneMs int64  `json:"zoneMs"`
		} `json:"skills"`
	}
	if err := json.Unmarshal(raw, &tbl); err != nil {
		t.Fatal(err)
	}
	rows := qmjRows(t)
	if len(tbl.Skills) != len(qmjFxExpect) {
		t.Errorf("client table has %d skills, want %d", len(tbl.Skills), len(qmjFxExpect))
	}
	for _, w := range qmjFxExpect {
		c, ok := tbl.Skills[w.id]
		if !ok {
			t.Errorf("%s missing from client table", w.id)
			continue
		}
		r := rows[w.id]
		// A zone's displayed duration is the field effect's own duration.
		wantZone := int64(0)
		if w.vfx != "" {
			wantZone = ival(t, byKey(t, table(t, "skill/effects"), "id")["qmj_q2_field"]["duration_ms"])
		}
		if c.ZoneMs != wantZone {
			t.Errorf("%s: client zoneMs %d, want %d (effect duration_ms)", w.id, c.ZoneMs, wantZone)
		}
		if c.Cast != str(r["cast_cue"]) || c.Impact != str(r["impact_cue"]) || c.Vfx != str(r["vfx_cue"]) {
			t.Errorf("%s: client table %+v differs from config cast=%q impact=%q vfx=%q", w.id, c, str(r["cast_cue"]), str(r["impact_cue"]), str(r["vfx_cue"]))
		}
	}
}
