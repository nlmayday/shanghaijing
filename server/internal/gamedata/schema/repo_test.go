package schema

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
)

// P0-D04: the real data/schema tree loads, every table has an example that
// passes, and dropping any required field of the example is rejected.

func repoRegistry(t *testing.T) *Registry {
	t.Helper()
	reg, err := Load(repoSchemaDir)
	if err != nil {
		t.Fatalf("Load(data/schema): %v", err)
	}
	return reg
}

func exampleFor(t *testing.T, table string) (string, any) {
	t.Helper()
	dir, name := filepath.Split(table)
	path := filepath.Join(repoSchemaDir, dir, "examples", name+".yaml")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("table %s has no example: %v", table, err)
	}
	doc, err := yamlx.Parse(src)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return name + ".yaml", doc
}

func TestRepoExamplesValid(t *testing.T) {
	reg := repoRegistry(t)
	names := reg.TableNames()
	if len(names) == 0 {
		t.Fatal("data/schema has no tables")
	}
	for _, name := range names {
		tb, _ := reg.Table(name)
		file, doc := exampleFor(t, name)
		if is := tb.ValidateDoc(file, doc); len(is) != 0 {
			t.Errorf("example of %s rejected:\n%s", name, issuesText(is))
		}
	}
}

func TestRepoExamplesMissingRequired(t *testing.T) {
	reg := repoRegistry(t)
	for _, name := range reg.TableNames() {
		tb, _ := reg.Table(name)
		file, doc := exampleFor(t, name)
		envelope := doc.(map[string]any)
		rows, _ := envelope["rows"].([]any)
		if len(rows) == 0 {
			t.Errorf("example of %s has no rows", name)
			continue
		}
		for _, field := range tb.RequiredFields() {
			broken := cloneDoc(envelope)
			delete(broken["rows"].([]any)[0].(map[string]any), field)
			delete(broken, "defaults") // defaults would put metadata keys back
			if !rowHasAll(broken["rows"].([]any)[0].(map[string]any), envelope, field) {
				continue
			}
			if is := tb.ValidateDoc(file, broken); len(is) == 0 {
				t.Errorf("%s: example without %s accepted", name, field)
			}
		}
	}
}

// rowHasAll fills the metadata keys a removed defaults block supplied, so the
// only missing key is field.
func rowHasAll(row map[string]any, envelope map[string]any, field string) bool {
	defaults, _ := envelope["defaults"].(map[string]any)
	keys := make([]string, 0, len(defaults))
	for k := range defaults {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if _, ok := row[k]; !ok && k != field {
			row[k] = defaults[k]
		}
	}
	return true
}

func cloneDoc(v map[string]any) map[string]any {
	return clone(v).(map[string]any)
}

func clone(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = clone(e)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = clone(e)
		}
		return out
	default:
		return v
	}
}

func TestRepoTestcaseDocuments(t *testing.T) {
	reg := repoRegistry(t)
	for _, kind := range []string{"testcase", "loadout"} {
		src, err := os.ReadFile(filepath.Join(repoSchemaDir, "testcase", "examples", kind+".example.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		doc, err := yamlx.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		if is := reg.ValidateDocument("testcase/"+kind, kind+".example.yaml", doc); len(is) != 0 {
			t.Errorf("%s example rejected:\n%s", kind, issuesText(is))
		}
		broken := cloneDoc(doc.(map[string]any))
		delete(broken, "kind")
		if is := reg.ValidateDocument("testcase/"+kind, kind+".example.yaml", broken); len(is) == 0 {
			t.Errorf("%s without kind accepted", kind)
		}
	}
}

func TestRepoDomainsCovered(t *testing.T) {
	// P0-D04 scope: thirteen domains each have at least one table schema.
	reg := repoRegistry(t)
	have := map[string]bool{}
	for _, n := range reg.TableNames() {
		have[strings.SplitN(n, "/", 2)[0]] = true
	}
	for _, d := range []string{"realm", "class", "skill", "combat", "item", "affix", "set", "prod", "soul", "monster", "loot", "pk", "eco"} {
		if !have[d] {
			t.Errorf("domain %s has no table schema", d)
		}
	}
}

func TestRepoAllDomainsCovered(t *testing.T) {
	// P0-D07: all 26 domains of data/README.md §1 have at least one table schema.
	reg := repoRegistry(t)
	have := map[string]bool{}
	for _, n := range reg.TableNames() {
		have[strings.SplitN(n, "/", 2)[0]] = true
	}
	for _, d := range []string{"realm", "class", "skill", "combat", "item", "affix", "set", "prod", "soul", "monster", "loot",
		"world", "pk", "quest", "npc", "eco", "social", "activity", "commerce", "account", "achieve", "govern", "ux",
		"liveops", "cross", "compliance"} {
		if !have[d] {
			t.Errorf("domain %s has no table schema", d)
		}
	}
}

func TestPrimaryKeyEqualsID(t *testing.T) {
	// data/README.md §4: a table's own string key (x-primary) must equal id.
	reg := repoRegistry(t)
	tb, _ := reg.Table("realm/realms")
	file, doc := exampleFor(t, "realm/realms")
	broken := cloneDoc(doc.(map[string]any))
	broken["rows"].([]any)[0].(map[string]any)["realm_id"] = "something_else"
	if is := tb.ValidateDoc(file, broken); !strings.Contains(issuesText(is), "realm_id") {
		t.Fatalf("realm_id different from id accepted:\n%s", issuesText(is))
	}
}
