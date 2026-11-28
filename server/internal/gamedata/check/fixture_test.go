package check

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

// Fixtures start from the per-table examples under data/schema/<domain>/
// examples (valid against the real schemas) and change rows in code, so each
// test states only what it breaks.

var repoSchema = filepath.Join("..", "..", "..", "..", "data", "schema")

var (
	regOnce sync.Once
	regVal  *schema.Registry
	tgtVal  Targets
	smVal   []string
	regErr  error
)

func repo(t *testing.T) (*schema.Registry, Targets, []string) {
	t.Helper()
	regOnce.Do(func() {
		regVal, regErr = schema.Load(repoSchema)
		if regErr == nil {
			tgtVal, smVal, regErr = LoadSupport(repoSchema)
		}
	})
	if regErr != nil {
		t.Fatal(regErr)
	}
	return regVal, tgtVal, smVal
}

type fixture struct {
	t       *testing.T
	docs    map[string]map[string]any // table -> document
	params  map[string]map[string]any // config-relative path -> document
	release map[string]any
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	return &fixture{t: t, docs: map[string]map[string]any{}, params: map[string]map[string]any{}}
}

func exampleDoc(t *testing.T, table string) map[string]any {
	t.Helper()
	dir, name := filepath.Split(table)
	src, err := os.ReadFile(filepath.Join(repoSchema, dir, "examples", name+".yaml"))
	if err != nil {
		t.Fatalf("example of %s: %v", table, err)
	}
	doc, err := yamlx.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	return doc.(map[string]any)
}

// doc returns the table's document, loading the example the first time.
func (f *fixture) doc(table string) map[string]any {
	if d, ok := f.docs[table]; ok {
		return d
	}
	d := exampleDoc(f.t, table)
	f.docs[table] = d
	return d
}

// use loads the example of each table unchanged.
func (f *fixture) use(tables ...string) *fixture {
	for _, tb := range tables {
		f.doc(tb)
	}
	return f
}

// rows returns the live row maps of a table.
func (f *fixture) rows(table string) []map[string]any {
	var out []map[string]any
	for _, r := range f.doc(table)["rows"].([]any) {
		out = append(out, r.(map[string]any))
	}
	return out
}

func (f *fixture) row(table string, i int) map[string]any { return f.rows(table)[i] }

func (f *fixture) setRows(table string, rows []map[string]any) {
	d := f.doc(table)
	l := make([]any, len(rows))
	for i, r := range rows {
		l[i] = r
	}
	d["rows"] = l
}

// gen replaces the rows with n copies of example row 0 named <prefix><i>;
// a key whose value equalled the example id (the table's own key) follows.
func (f *fixture) gen(table, prefix string, n int, mutate func(i int, r map[string]any)) {
	base := f.rows(table)[0]
	oldID := base["id"]
	rows := make([]map[string]any, n)
	for i := range rows {
		r := deep(base).(map[string]any)
		id := fmt.Sprintf("%s%d", prefix, i)
		for k, v := range r {
			if v == oldID {
				r[k] = id
			}
		}
		if mutate != nil {
			mutate(i, r)
		}
		rows[i] = r
	}
	f.setRows(table, rows)
}

func (f *fixture) paramSet(domain, id string, params map[string]any) {
	meta := map[string]any{
		"id": strings.ToLower(id), "schema_version": int64(1), "content_version": int64(1), "status": "active",
		"display_name_key": "loc.fx.param.name", "owner_role": "system_design", "effective_at": "2026-11-27T00:00:00Z",
		"expires_at": nil, "environment_scope": []any{"test"}, "server_scope": []any{"all"}, "tags": []any{},
		"change_id": "CHG-FIXTURE-1",
	}
	f.params[domain+"/params/"+id+".yaml"] = map[string]any{"param_set": id, "sources": []any{"06_data/04§6"}, "meta": meta, "params": params}
}

func deep(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = deep(e)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = deep(e)
		}
		return out
	}
	return v
}

func (f *fixture) write() string {
	f.t.Helper()
	dir := f.t.TempDir()
	put := func(rel string, doc any) {
		b, err := json.MarshalIndent(plain(doc), "", " ")
		if err != nil {
			f.t.Fatal(err)
		}
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			f.t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			f.t.Fatal(err)
		}
	}
	for table, d := range f.docs {
		put(table+".yaml", d)
	}
	for rel, d := range f.params {
		put(rel, d)
	}
	if f.release != nil {
		put("release.yaml", f.release)
	}
	return dir
}

// build loads the fixture without validators.
func (f *fixture) build() (*gamedata.Snapshot, []schema.Issue) {
	f.t.Helper()
	reg, _, _ := repo(f.t)
	l := &gamedata.Loader{Schemas: reg, Clock: clock.NewFake(time.Date(2026, 11, 28, 4, 0, 0, 0, time.UTC))}
	snap, issues, err := l.Build(f.write())
	if err != nil {
		f.t.Fatal(err)
	}
	return snap, issues
}

func (f *fixture) context() *Context {
	f.t.Helper()
	reg, tg, sm := repo(f.t)
	snap, _ := f.build()
	return &Context{Snap: snap, Schemas: reg, Targets: tg, StateMachines: sm}
}

// report runs the default registry with the build issues merged.
func (f *fixture) report() Report {
	f.t.Helper()
	reg, tg, sm := repo(f.t)
	snap, issues := f.build()
	return Default().Run(&Context{Snap: snap, Schemas: reg, Targets: tg, StateMachines: sm}, issues)
}

// run runs one registered check directly.
func (f *fixture) run(id string) []Finding {
	f.t.Helper()
	c, ok := Default().Get(id)
	if !ok {
		f.t.Fatalf("%s not registered", id)
	}
	if c.Run == nil {
		f.t.Fatalf("%s has no Run", id)
	}
	return c.Run(f.context())
}

func line(rep Report, id string) Result {
	for _, r := range rep.Results {
		if r.ID == id {
			return r
		}
	}
	return Result{}
}

func findingsText(fs []Finding) string {
	var b strings.Builder
	for _, f := range fs {
		b.WriteString(f.String() + "\n")
	}
	return b.String()
}

func mustPass(t *testing.T, fs []Finding) {
	t.Helper()
	for _, f := range fs {
		if f.Blocking {
			t.Fatalf("unexpected blocking findings:\n%s", findingsText(fs))
		}
	}
}

// mustFail asserts a finding of check id whose text contains every want.
func mustFail(t *testing.T, fs []Finding, id string, want ...string) {
	t.Helper()
	for _, f := range fs {
		s := f.String()
		if f.Check != id || !strings.Contains(s, id) {
			continue
		}
		all := true
		for _, w := range want {
			if !strings.Contains(s, w) {
				all = false
			}
		}
		if all {
			return
		}
	}
	t.Fatalf("no %s finding containing %q in:\n%s", id, want, findingsText(fs))
}
