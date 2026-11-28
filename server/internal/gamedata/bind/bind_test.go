package bind

import (
	"errors"
	"sort"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
)

// fakeSource is an in-memory Source: tables by name and parameter sets by ID.
type fakeSource struct {
	hash   string
	tables map[string][]map[string]any
	params map[string]gamedata.ParamSet
}

func (f *fakeSource) Hash() string { return f.hash }
func (f *fakeSource) Tables() []string {
	out := make([]string, 0, len(f.tables))
	for n := range f.tables {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}
func (f *fakeSource) ActiveRows(t string) []map[string]any { return f.tables[t] }
func (f *fakeSource) ParamSet(id string) (gamedata.ParamSet, bool) {
	ps, ok := f.params[id]
	return ps, ok
}

func emptySource() *fakeSource {
	return &fakeSource{hash: strings.Repeat("a", 64), tables: map[string][]map[string]any{}, params: map[string]gamedata.ParamSet{}}
}

func TestPackagesAreTheTenFormulaPackages(t *testing.T) {
	want := []Package{Attr, Combat, Skill, Loot, PK, Realm, Item, Forge, Soul, Econ}
	got := Packages()
	if len(got) != len(want) {
		t.Fatalf("Packages() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Packages()[%d] = %s, want %s", i, got[i], want[i])
		}
	}
}

// A missing table fails the binding of every package that needs it and the
// error names the table (P0-D11 测试先行第 1 条, the failing half).
func TestMissingTableNamesTheTable(t *testing.T) {
	b := Bind(emptySource())
	for _, p := range Packages() {
		err := b.Err(p)
		var mt *MissingTableError
		if !errors.As(err, &mt) {
			t.Fatalf("%s: err = %v, want MissingTableError", p, err)
		}
		if mt.Package != p || mt.Table == "" || !strings.Contains(err.Error(), mt.Table) {
			t.Fatalf("%s: error %q does not name the table (%+v)", p, err, mt)
		}
		if mt.Task == "" {
			t.Fatalf("%s: missing table %s has no entry task", p, mt.Table)
		}
	}
}

func TestMissingTableIsTheFirstAbsentOne(t *testing.T) {
	src := emptySource()
	for _, tb := range RequiredTables(Combat) {
		src.tables[tb.Table] = []map[string]any{{"id": "x"}}
	}
	missing := RequiredTables(Combat)[len(RequiredTables(Combat))-1]
	delete(src.tables, missing.Table)
	var mt *MissingTableError
	if err := Bind(src).Err(Combat); !errors.As(err, &mt) || mt.Table != missing.Table {
		t.Fatalf("err = %v, want missing %s", err, missing.Table)
	}
}

func TestBundleCarriesHash(t *testing.T) {
	src := emptySource()
	if got := Bind(src).ConfigHash; got != src.hash {
		t.Fatalf("ConfigHash = %q, want %q", got, src.hash)
	}
}

func TestResolveParamRef(t *testing.T) {
	src := emptySource()
	src.params["COMBAT-COMBAT-RULES-V1"] = gamedata.ParamSet{ID: "COMBAT-COMBAT-RULES-V1", Status: "active", Params: map[string]gamedata.Param{
		"crit_cap": {Type: "_bps", Value: int64(7500)},
		"steps":    {Type: "_bps", Value: []any{int64(10000), int64(5000)}},
	}}
	r := Resolver{Src: src}
	v, err := r.Int("param:COMBAT-COMBAT-RULES-V1/crit_cap")
	if err != nil || v != 7500 {
		t.Fatalf("Int = %d, %v", v, err)
	}
	list, err := r.Ints("param:COMBAT-COMBAT-RULES-V1/steps")
	if err != nil || len(list) != 2 || list[1] != 5000 {
		t.Fatalf("Ints = %v, %v", list, err)
	}
	for _, bad := range []string{"param:COMBAT-COMBAT-RULES-V1/nope", "param:NOPE-V1/crit_cap", "crit_cap", "param:COMBAT-COMBAT-RULES-V1/steps"} {
		if _, err := r.Int(bad); err == nil {
			t.Errorf("Int(%q) accepted", bad)
		}
	}
}

func TestCritBaseMultiplier(t *testing.T) {
	src := emptySource()
	var mt *MissingTableError
	if _, err := CritBaseMultiplier(src); !errors.As(err, &mt) || mt.Table != "combat/combat_rules" {
		t.Fatalf("no table: %v", err)
	}
	src.tables["combat/combat_rules"] = []map[string]any{{"id": "default", "crit": map[string]any{"damage_multiplier_ref": "param:COMBAT-COMBAT-RULES-V1/crit_damage"}}}
	src.params["COMBAT-COMBAT-RULES-V1"] = gamedata.ParamSet{ID: "COMBAT-COMBAT-RULES-V1", Status: "active", Params: map[string]gamedata.Param{"crit_damage": {Type: "_bps", Value: int64(15000)}}}
	if v, err := CritBaseMultiplier(src); err != nil || v != 15000 {
		t.Fatalf("CritBaseMultiplier = %d, %v", v, err)
	}
	src.tables["combat/combat_rules"] = []map[string]any{{"id": "default"}}
	if _, err := CritBaseMultiplier(src); err == nil {
		t.Fatal("missing crit.damage_multiplier_ref accepted")
	}
}

// With every table present and no field mapping yet, the package reports
// ErrNotBound rather than pretending to bind.
func TestAllTablesPresentButNotMapped(t *testing.T) {
	src := emptySource()
	for _, p := range Packages() {
		for _, rt := range RequiredTables(p) {
			src.tables[rt.Table] = []map[string]any{{"id": "x"}}
		}
	}
	b := Bind(src)
	for _, p := range Packages() {
		if mapped(p) {
			// mapped: placeholder rows fail on their fields instead
			if err := b.Err(p); err == nil || errors.Is(err, ErrNotBound) {
				t.Fatalf("%s on placeholder rows: %v, want a field error", p, err)
			}
			continue
		}
		if err := b.Err(p); !errors.Is(err, ErrNotBound) {
			t.Fatalf("%s: %v, want ErrNotBound", p, err)
		}
		if b.FormulaVersion(p) != "" {
			t.Fatalf("%s: unbound package has a formula version", p)
		}
	}
	if b.Err("nope") == nil || b.FormulaVersion("nope") != "" {
		t.Fatal("unknown package accepted")
	}
}

func TestResolveRejectsDeprecatedSet(t *testing.T) {
	src := emptySource()
	src.params["OLD-V1"] = gamedata.ParamSet{ID: "OLD-V1", Status: "deprecated", Params: map[string]gamedata.Param{"x": {Type: "_count", Value: int64(1)}}}
	if _, err := (Resolver{Src: src}).Int("param:OLD-V1/x"); err == nil {
		t.Fatal("deprecated parameter set accepted")
	}
}
