package schema

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
)

// repoSchemaDir is data/schema of this checkout.
var repoSchemaDir = filepath.Join("..", "..", "..", "..", "data", "schema")

// fixtureDir builds a schema tree: the real _common plus the given files
// under fx/ (name -> content).
func fixtureDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	common := filepath.Join(dir, "_common")
	if err := os.MkdirAll(common, 0o755); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(repoSchemaDir, "_common"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(repoSchemaDir, "_common", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		writeTo(t, filepath.Join(common, e.Name()), string(b))
	}
	for name, content := range files {
		writeTo(t, filepath.Join(dir, "fx", name), content)
	}
	return dir
}

func writeTo(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func fixtureRegistry(t *testing.T) *Registry {
	t.Helper()
	dir := fixtureDir(t, map[string]string{
		"fixture.schema.yaml":   readFixture(t, "tables/fixture.schema.yaml"),
		"paramonly.schema.yaml": readFixture(t, "tables/paramonly.schema.yaml"),
	})
	reg, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return reg
}

// parseDoc parses a table file and applies edit to its first row.
func parseDoc(t *testing.T, src string, edit func(row map[string]any)) any {
	t.Helper()
	doc, err := yamlx.Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(doc.(map[string]any)["rows"].([]any)[0].(map[string]any))
	}
	return doc
}

func issuesText(is []Issue) string {
	var b strings.Builder
	for _, i := range is {
		b.WriteString(i.String())
		b.WriteString("\n")
	}
	return b.String()
}

func validate(t *testing.T, reg *Registry, table, src string, edit func(map[string]any)) []Issue {
	t.Helper()
	tb, ok := reg.Table(table)
	if !ok {
		t.Fatalf("no table %s", table)
	}
	name := table[strings.LastIndex(table, "/")+1:] + ".yaml"
	return tb.ValidateDoc(name, parseDoc(t, src, edit))
}

func TestFixtureValid(t *testing.T) {
	reg := fixtureRegistry(t)
	if is := validate(t, reg, "fx/fixture", readFixture(t, "tables/fixture.yaml"), nil); len(is) != 0 {
		t.Fatalf("valid fixture rejected:\n%s", issuesText(is))
	}
	if is := validate(t, reg, "fx/paramonly", readFixture(t, "tables/paramonly.yaml"), nil); len(is) != 0 {
		t.Fatalf("valid param-only fixture rejected:\n%s", issuesText(is))
	}
}

func TestSuffixTypes(t *testing.T) {
	reg := fixtureRegistry(t)
	cases := map[string]func(map[string]any){
		"_bps above 10000":   func(r map[string]any) { r["chance_bps"] = int64(10001) },
		"_bps negative":      func(r map[string]any) { r["chance_bps"] = int64(-1) },
		"_ms negative":       func(r map[string]any) { r["window_ms"] = int64(-5) },
		"_m not 0.5 grid":    func(r map[string]any) { r["range_m"] = yamlx.Decimal("2.3") },
		"_weight fractional": func(r map[string]any) { r["pick_weight"] = yamlx.Decimal("1.5") },
		"_count negative":    func(r map[string]any) { r["stack_count"] = int64(-1) },
		"_key not a key":     func(r map[string]any) { r["name_key"] = "中文名" },
		"param ref syntax":   func(r map[string]any) { r["rate_ref"] = "param:lowercase/x" },
		"unknown field":      func(r map[string]any) { r["surprise"] = int64(1) },
	}
	for name, edit := range cases {
		if is := validate(t, reg, "fx/fixture", readFixture(t, "tables/fixture.yaml"), edit); len(is) == 0 {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestSecondsAndMillisecondsTogether(t *testing.T) {
	reg := fixtureRegistry(t)
	is := validate(t, reg, "fx/fixture", readFixture(t, "tables/fixture.yaml"), func(r map[string]any) { r["window_s"] = int64(5) })
	if !strings.Contains(issuesText(is), "window") {
		t.Fatalf("window_s next to window_ms not reported:\n%s", issuesText(is))
	}
	dir := fixtureDir(t, map[string]string{"bad.schema.yaml": readFixture(t, "badschemas/seconds_and_ms.schema.yaml")})
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "delay") {
		t.Fatalf("schema with delay_s and delay_ms loaded: %v", err)
	}
}

func TestFormulaNeedsRounding(t *testing.T) {
	reg := fixtureRegistry(t)
	is := validate(t, reg, "fx/fixture", readFixture(t, "tables/fixture.yaml"), func(r map[string]any) {
		r["damage_formula"] = map[string]any{"formula": "combat.final_damage"}
	})
	if !strings.Contains(issuesText(is), "rounding") {
		t.Fatalf("formula without rounding accepted:\n%s", issuesText(is))
	}
	dir := fixtureDir(t, map[string]string{"bad.schema.yaml": readFixture(t, "badschemas/formula_plain.schema.yaml")})
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "heal_formula") {
		t.Fatalf("schema with a plain formula field loaded: %v", err)
	}
}

func TestColumnReferenceStandsInForSuffixType(t *testing.T) {
	// data/README.md §6: a field documented as reading another table's column
	// holds col:<域>/<表>/<字段>, whatever its suffix.
	dir := fixtureDir(t, map[string]string{"col.schema.yaml": "$schema: https://json-schema.org/draft/2020-12/schema\n" +
		"$ref: ../_common/meta.schema.yaml\ntype: object\nproperties:\n" +
		"  slot_weight: {$ref: ../_common/types.schema.yaml#/$defs/col_ref}\nunevaluatedProperties: false\n"})
	if _, err := Load(dir); err != nil {
		t.Fatalf("col_ref on a _weight field rejected: %v", err)
	}
}

func TestSuffixOnListsAndGroups(t *testing.T) {
	// 06_data/04 writes suffixed lists (daily_active_hours_h[]) and groups
	// (weights_bps{dps, ehp}, out_of_combat_ms{pve_ref, pvp_ref}): the suffix
	// applies to the items, or to the members that carry no suffix of their own.
	ok := "$schema: https://json-schema.org/draft/2020-12/schema\n$ref: ../_common/meta.schema.yaml\ntype: object\nproperties:\n" +
		"  daily_active_hours_h: {type: array, items: {$ref: ../_common/types.schema.yaml#/$defs/h}}\n" +
		"  weights_bps:\n    type: object\n    properties:\n      dps: {$ref: ../_common/types.schema.yaml#/$defs/bps}\n" +
		"  out_of_combat_ms:\n    type: object\n    properties:\n      pve_ref: {$ref: ../_common/types.schema.yaml#/$defs/param_ref}\n" +
		"unevaluatedProperties: false\n"
	if _, err := Load(fixtureDir(t, map[string]string{"ok.schema.yaml": ok})); err != nil {
		t.Fatalf("suffixed list and groups rejected: %v", err)
	}
	bad := strings.Replace(ok, "dps: {$ref: ../_common/types.schema.yaml#/$defs/bps}", "dps: {type: integer}", 1)
	if _, err := Load(fixtureDir(t, map[string]string{"bad.schema.yaml": bad})); err == nil || !strings.Contains(err.Error(), "weights_bps") {
		t.Fatalf("group member without the suffix type loaded: %v", err)
	}
}

func TestSuffixWithoutCommonType(t *testing.T) {
	dir := fixtureDir(t, map[string]string{"bad.schema.yaml": readFixture(t, "badschemas/suffix_untyped.schema.yaml")})
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "cooldown_ms") {
		t.Fatalf("schema with an untyped _ms field loaded: %v", err)
	}
}

func TestMetadata(t *testing.T) {
	reg := fixtureRegistry(t)
	cases := map[string]func(map[string]any){
		"missing change_id": func(r map[string]any) { delete(r, "change_id") },
		"bad status":        func(r map[string]any) { r["status"] = "live" },
		"uppercase id":      func(r map[string]any) { r["id"] = "F1" },
		"null tags":         func(r map[string]any) { r["tags"] = nil },
	}
	src := readFixture(t, "tables/fixture.yaml")
	for name, edit := range cases {
		// Defaults would refill removed keys, so these edits go on a copy without defaults.
		if is := validate(t, reg, "fx/fixture", inlineDefaults(t, src), edit); len(is) == 0 {
			t.Errorf("%s: accepted", name)
		}
	}
	dup := validate(t, reg, "fx/fixture", src, func(r map[string]any) { r["id"] = "f2" })
	if !strings.Contains(issuesText(dup), "f2") {
		t.Fatalf("duplicate id not reported:\n%s", issuesText(dup))
	}
	dupNode := validate(t, reg, "fx/fixture", src, func(r map[string]any) { r["node_id"] = int64(2) })
	if !strings.Contains(issuesText(dupNode), "node_id") {
		t.Fatalf("duplicate x-unique node_id not reported:\n%s", issuesText(dupNode))
	}
}

func TestFileEnvelope(t *testing.T) {
	reg := fixtureRegistry(t)
	tb, _ := reg.Table("fx/fixture")
	src := readFixture(t, "tables/fixture.yaml")
	if is := tb.ValidateDoc("other.yaml", parseDoc(t, src, nil)); !strings.Contains(issuesText(is), "table") {
		t.Fatalf("file name not matching table accepted:\n%s", issuesText(is))
	}
	noSources := strings.Replace(src, "sources:\n  - 06_data/04§4\n", "", 1)
	if is := tb.ValidateDoc("fixture.yaml", parseDoc(t, noSources, nil)); !strings.Contains(issuesText(is), "sources") {
		t.Fatalf("missing sources accepted:\n%s", issuesText(is))
	}
	badDefaults := strings.Replace(src, "defaults:\n", "defaults:\n  node_id: 3\n", 1)
	if is := tb.ValidateDoc("fixture.yaml", parseDoc(t, badDefaults, nil)); !strings.Contains(issuesText(is), "defaults") {
		t.Fatalf("non-metadata default accepted:\n%s", issuesText(is))
	}
}

func TestParamOnlyTable(t *testing.T) {
	reg := fixtureRegistry(t)
	is := validate(t, reg, "fx/paramonly", readFixture(t, "tables/paramonly.yaml"), func(r map[string]any) {
		r["daily_budget_ref"] = int64(7200)
	})
	text := issuesText(is)
	if !strings.Contains(text, "CFG-CHK-016") || !strings.Contains(text, "daily_budget_ref") {
		t.Fatalf("number in a param-only table not reported as CFG-CHK-016:\n%s", text)
	}
}

// inlineDefaults moves the defaults block into every row.
func inlineDefaults(t *testing.T, src string) string {
	t.Helper()
	doc, err := yamlx.Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	m := doc.(map[string]any)
	defaults, _ := m["defaults"].(map[string]any)
	var b strings.Builder
	b.WriteString("table: " + m["table"].(string) + "\nsources: [06_data/04§4]\nrows:\n")
	for _, r := range m["rows"].([]any) {
		row := r.(map[string]any)
		first := true
		write := func(k string, v any) {
			prefix := "    "
			if first {
				prefix = "  - "
				first = false
			}
			b.WriteString(prefix + k + ": " + yamlScalar(v) + "\n")
		}
		for k, v := range row {
			write(k, v)
		}
		for k, v := range defaults {
			if _, ok := row[k]; !ok {
				write(k, v)
			}
		}
	}
	return b.String()
}

func yamlScalar(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		return `"` + x + `"`
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = yamlScalar(e)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case map[string]any:
		parts := make([]string, 0, len(x))
		for k, e := range x {
			parts = append(parts, k+": "+yamlScalar(e))
		}
		return "{" + strings.Join(parts, ", ") + "}"
	default:
		return fmt.Sprint(x)
	}
}
