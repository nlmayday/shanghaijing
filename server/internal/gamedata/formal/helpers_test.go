// Package formal holds the data tests of the formal data/config (P0-D08–D10):
// every test loads the repository data/schema and data/config through
// gamedata.Loader and checks the snapshot against the design tables and the
// expectation files of the A and B lines (server/internal/rules/*/testdata).
package formal

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

var (
	repoData  = filepath.Join("..", "..", "..", "..", "data")
	rulesDir  = filepath.Join("..", "..", "rules")
	loadOnce  sync.Once
	loadSnap  *gamedata.Snapshot
	loadError error
)

// snap loads the formal configuration once per test binary.
func snap(t *testing.T) *gamedata.Snapshot {
	t.Helper()
	loadOnce.Do(func() {
		reg, err := schema.Load(filepath.Join(repoData, "schema"))
		if err != nil {
			loadError = fmt.Errorf("schema: %w", err)
			return
		}
		l := &gamedata.Loader{Schemas: reg, Clock: clock.NewFake(time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC))}
		loadSnap, loadError = l.Load(filepath.Join(repoData, "config"))
	})
	if loadError != nil {
		t.Fatalf("formal data/config does not load: %v", loadError)
	}
	return loadSnap
}

// table returns a table's rows (drafts included) and fails when it is empty.
func table(t *testing.T, name string) []map[string]any {
	t.Helper()
	rows := snap(t).Rows(name)
	if len(rows) == 0 {
		t.Fatalf("table %s has no rows", name)
	}
	return rows
}

// byKey indexes rows by a string field.
func byKey(t *testing.T, rows []map[string]any, key string) map[string]map[string]any {
	t.Helper()
	out := make(map[string]map[string]any, len(rows))
	for _, r := range rows {
		k := str(r[key])
		if _, dup := out[k]; dup {
			t.Fatalf("%s %q twice", key, k)
		}
		out[k] = r
	}
	return out
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

// num reads an integer value (int64 or an integral decimal).
func ival(t *testing.T, v any) int64 {
	t.Helper()
	switch x := v.(type) {
	case int64:
		return x
	case yamlx.Decimal:
		if n, err := strconv.ParseInt(string(x), 10, 64); err == nil {
			return n
		}
	}
	t.Fatalf("not an integer: %#v", v)
	return 0
}

// milli reads a metre value (integer or decimal) as millimetres.
func milli(t *testing.T, v any) int64 {
	t.Helper()
	switch x := v.(type) {
	case int64:
		return x * 1000
	case yamlx.Decimal:
		f, err := strconv.ParseFloat(string(x), 64)
		if err != nil {
			t.Fatalf("bad decimal %q", x)
		}
		return int64(f*1000 + 0.5)
	}
	t.Fatalf("not a number: %#v", v)
	return 0
}

func list(v any) []any {
	l, _ := v.([]any)
	return l
}

func obj(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func strs(v any) []string {
	var out []string
	for _, e := range list(v) {
		out = append(out, str(e))
	}
	return out
}

// param resolves a param:<set>/<key> reference to its value.
func param(t *testing.T, ref any) any {
	t.Helper()
	s := str(ref)
	rest, ok := strings.CutPrefix(s, "param:")
	if !ok {
		t.Fatalf("not a param reference: %#v", ref)
	}
	set, key, ok := strings.Cut(rest, "/")
	if !ok {
		t.Fatalf("bad param reference %q", s)
	}
	ps, ok := snap(t).ParamSet(set)
	if !ok {
		t.Fatalf("%s: param set %s missing", s, set)
	}
	p, ok := ps.Params[key]
	if !ok {
		t.Fatalf("%s: key %s missing in %s", s, key, set)
	}
	return p.Value
}

func paramNum(t *testing.T, ref any) int64 {
	t.Helper()
	return ival(t, param(t, ref))
}

// textRows reads a whitespace table from rules/<pkg>/testdata, skipping
// comments and blank lines.
func textRows(t *testing.T, pkg, file string) [][]string {
	t.Helper()
	f, err := os.Open(filepath.Join(rulesDir, pkg, "testdata", file))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out [][]string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, strings.Fields(line))
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// keyValues reads a "key value" testdata file.
func keyValues(t *testing.T, pkg, file string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, f := range textRows(t, pkg, file) {
		if len(f) >= 2 {
			out[f[0]] = f[1]
		}
	}
	return out
}

func atoi(t *testing.T, s string) int64 {
	t.Helper()
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		t.Fatalf("bad integer %q", s)
	}
	return n
}

// jsonFile decodes rules/<pkg>/testdata/<file> into v.
func jsonFile(t *testing.T, pkg, file string, v any) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(rulesDir, pkg, "testdata", file))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("%s/%s: %v", pkg, file, err)
	}
}

func sortedSet(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
