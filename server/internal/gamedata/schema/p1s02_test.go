package schema

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
)

// P1-S02: parameter-set schemas (world_runtime, net, login rate limit), the
// new skill/status/manual fields, and rejection of wrong units and missing
// fields.

var p1s02Sets = []struct {
	domain, id string
	keys       int
}{
	{"world", "WORLD-RUNTIME-V1", 35}, // + monster AI x6 (DEC-2026-136①), body radii x2 (DEC-2026-141③), feel and dev tuning x6 (P1-S07), mob spread x2 (ISS-173), HP regen x4 (DEC-2026-169), claim resend x2, low realm HP regen x2 (ISS-360), threat weights x2 (P2-A06)
	//// + zone_queue_cap (DEC-2026-129), spawn placement x3 (DEC-2026-135), downlink budget
	{"world", "WORLD-NET-V1", 10}, // DEC-2026-116 net.request_timeout_ms
	{"account", "ACCOUNT-AUTH-RATE-V1", 11},
	{"account", "ACCOUNT-SESSION-V1", 4}, // P2-B16 adds reverify.ttl_ms
	{"account", "ACCOUNT-PASSWORD-V1", 9},
	{"world", "NEW-CHARACTER-SPAWN-V1", 3}, // ISS-321 adds hub_map_id (optional)
}

func paramExample(t *testing.T, domain, id string) (string, map[string]any) {
	t.Helper()
	src, err := os.ReadFile(filepath.Join(repoSchemaDir, domain, "params", "examples", id+".yaml"))
	if err != nil {
		t.Fatalf("parameter set %s has no example: %v", id, err)
	}
	doc, err := yamlx.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	return domain + "/params/" + id + ".yaml", doc.(map[string]any)
}

func paramsOf(doc map[string]any) map[string]any { return doc["params"].(map[string]any) }

func TestP1S02ParamSetSchemasDeclared(t *testing.T) {
	reg := repoRegistry(t)
	for _, s := range p1s02Sets {
		ps, ok := reg.ParamSet(s.id)
		if !ok {
			t.Errorf("parameter set %s has no schema", s.id)
			continue
		}
		if ps.Domain != s.domain || len(ps.Keys) != s.keys {
			t.Errorf("%s: domain %q with %d keys, want %q with %d", s.id, ps.Domain, len(ps.Keys), s.domain, s.keys)
		}
	}
}

func TestP1S02ParamSetExamples(t *testing.T) {
	reg := repoRegistry(t)
	for _, s := range p1s02Sets {
		file, doc := paramExample(t, s.domain, s.id)
		if is := reg.ValidateDocument(ParamSetDocument, file, doc); len(is) != 0 {
			t.Errorf("%s example breaks the common param_set schema:\n%s", s.id, issuesText(is))
		}
		if is := reg.ValidateParamSet(file, doc); len(is) != 0 {
			t.Errorf("%s example rejected:\n%s", s.id, issuesText(is))
		}
		for key := range paramsOf(doc) {
			broken := cloneDoc(doc)
			delete(paramsOf(broken), key)
			if is := reg.ValidateParamSet(file, broken); len(is) == 0 {
				t.Errorf("%s without %s accepted", s.id, key)
			}
		}
	}
}

func TestP1S02ParamSetWrongUnit(t *testing.T) {
	reg := repoRegistry(t)
	file, doc := paramExample(t, "account", "ACCOUNT-AUTH-RATE-V1")
	cases := map[string]func(p map[string]any){
		"seconds type on a _ms key": func(p map[string]any) {
			p["account.fail_window_ms"].(map[string]any)["type"] = "_s"
		},
		"key renamed to another unit": func(p map[string]any) {
			p["account.fail_window_s"] = p["account.fail_window_ms"]
			delete(p, "account.fail_window_ms")
		},
		"fractional count": func(p map[string]any) {
			p["device.burst_count"].(map[string]any)["value"] = yamlx.Decimal("2.5")
		},
		"unknown penalty key": func(p map[string]any) {
			p["ip.ban_ms"] = map[string]any{"type": "_ms", "value": int64(1000)}
		},
	}
	for name, mutate := range cases {
		broken := cloneDoc(doc)
		mutate(paramsOf(broken))
		if is := reg.ValidateParamSet(file, broken); len(is) == 0 {
			t.Errorf("%s accepted", name)
		}
	}
	wfile, wdoc := paramExample(t, "world", "WORLD-RUNTIME-V1")
	broken := cloneDoc(wdoc)
	paramsOf(broken)["world_runtime.aoi_enter_radius_m"].(map[string]any)["value"] = yamlx.Decimal("40.3")
	if is := reg.ValidateParamSet(wfile, broken); len(is) == 0 {
		t.Error("aoi radius off the 0.5 m grid accepted")
	}
}

func TestP1S02AuthRateEveryDimension(t *testing.T) {
	reg := repoRegistry(t)
	file, doc := paramExample(t, "account", "ACCOUNT-AUTH-RATE-V1")
	for _, dim := range []string{"account.", "device.", "ip."} {
		broken := cloneDoc(doc)
		for k := range paramsOf(broken) {
			if strings.HasPrefix(k, dim) {
				delete(paramsOf(broken), k)
			}
		}
		if is := reg.ValidateParamSet(file, broken); len(is) == 0 {
			t.Errorf("ACCOUNT-AUTH-RATE-V1 without the %s dimension accepted", strings.TrimSuffix(dim, "."))
		}
	}
}

func TestP1S02ParamSetWrongDomain(t *testing.T) {
	// ISS-039: world_runtime and net live in CFG-WORLD.
	reg := repoRegistry(t)
	_, doc := paramExample(t, "world", "WORLD-NET-V1")
	is := reg.ValidateParamSet("account/params/WORLD-NET-V1.yaml", doc)
	if !strings.Contains(issuesText(is), "world") {
		t.Fatalf("WORLD-NET-V1 under account/params accepted:\n%s", issuesText(is))
	}
}

func TestP1S02ParamSetSchemaLint(t *testing.T) {
	cases := map[string]string{
		"suffix and type disagree": "foo.wait_ms: {$ref: ../../_common/param_entry.schema.yaml#/$defs/count}",
		"no suffix and no x-unit":  "foo.rate: {$ref: ../../_common/param_entry.schema.yaml#/$defs/count}",
		"not a param entry":        "foo.wait_ms: {type: object}",
	}
	for name, prop := range cases {
		dir := t.TempDir()
		copyDir(t, filepath.Join(repoSchemaDir, "_common"), filepath.Join(dir, "_common"))
		body := "type: object\nproperties:\n  params:\n    type: object\n    additionalProperties: false\n    properties:\n      " + prop + "\n"
		if err := os.MkdirAll(filepath.Join(dir, "fx", "params"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "fx", "params", "FX-LINT-V1.schema.yaml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(dir); err == nil {
			t.Errorf("%s: parameter-set schema accepted", name)
		}
	}
}

func copyDir(t *testing.T, from, to string) {
	t.Helper()
	if err := os.MkdirAll(to, 0o755); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(from)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(from, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(to, e.Name()), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// rowCase validates the example of table with row 0 changed by mutate.
func rowCase(t *testing.T, reg *Registry, table string, mutate func(r map[string]any)) []Issue {
	t.Helper()
	tb, ok := reg.Table(table)
	if !ok {
		t.Fatalf("no table %s", table)
	}
	file, doc := exampleFor(t, table)
	broken := cloneDoc(doc.(map[string]any))
	mutate(broken["rows"].([]any)[0].(map[string]any))
	return tb.ValidateDoc(file, broken)
}

func set(k string, v any) func(map[string]any) { return func(r map[string]any) { r[k] = v } }

func TestP1S02NewFields(t *testing.T) {
	reg := repoRegistry(t)
	ok := []struct {
		table string
		mut   func(map[string]any)
	}{
		{"skill/skills", set("behavior_id", "skill.qmj_s1")},
		{"skill/skills", set("behavior_id", nil)},
		{"skill/skills", set("hit_count", int64(3))},
		{"skill/skills", set("budget_class", "HEAVY_BURST")},
		{"skill/status", set("icon_id", "SKL_STUN_DEFAULT_ICON_V001")},
		{"skill/manuals", set("icon_id", "SKL_QMJSHA_DEFAULT_ICON_V001")},
	}
	for _, c := range ok {
		if is := rowCase(t, reg, c.table, c.mut); len(is) != 0 {
			t.Errorf("%s: valid new field rejected:\n%s", c.table, issuesText(is))
		}
	}
}

func TestP1S02RejectsWrongValues(t *testing.T) {
	reg := repoRegistry(t)
	bad := []struct {
		name, table string
		mut         func(map[string]any)
	}{
		{"behavior_id not a registry key", "skill/skills", set("behavior_id", "Dash Skill")},
		{"hit_count zero", "skill/skills", set("hit_count", int64(0))},
		{"budget_class unknown", "skill/skills", set("budget_class", "ULTIMATE")},
		{"status icon outside SKL", "skill/status", set("icon_id", "EQP_STUN_DEFAULT_ICON_V001")},
		{"manual icon not an icon", "skill/manuals", set("icon_id", "SKL_QMJSHA_DEFAULT_VFX_V001")},
		{"anti-cheat command class undefined", "govern/anti_cheat_rules", func(r map[string]any) {
			r["rate_buckets"].([]any)[0].(map[string]any)["command_class"] = "TELEPORT"
		}},
		{"anti-cheat bucket action is a punishment", "govern/anti_cheat_rules", func(r map[string]any) {
			r["rate_buckets"].([]any)[0].(map[string]any)["action"] = "BAN"
		}},
		{"anti-cheat slack in seconds", "govern/anti_cheat_rules", func(r map[string]any) {
			r["dash_slack_s"] = r["dash_slack_m"]
			delete(r, "dash_slack_m")
		}},
		{"monster aggro off the 0.5 m grid", "monster/monster_templates", set("aggro_m", yamlx.Decimal("3.3"))},
		{"monster move speed fractional", "monster/monster_templates", set("move_speed_mm_s", yamlx.Decimal("1500.5"))},
		{"skill windup in seconds", "skill/skills", func(r map[string]any) {
			r["windup_s"] = r["windup_ms"]
			delete(r, "windup_ms")
		}},
		{"map without navmesh version", "world/maps", func(r map[string]any) { delete(r, "navmesh_version") }},
		{"respawn rule without protection", "pk/respawn_rules", func(r map[string]any) { delete(r, "protection_ms_ref") }},
	}
	for _, c := range bad {
		if is := rowCase(t, reg, c.table, c.mut); len(is) == 0 {
			t.Errorf("%s accepted", c.name)
		}
	}
}
