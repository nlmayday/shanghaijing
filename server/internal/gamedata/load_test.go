package gamedata

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

var repoData = filepath.Join("..", "..", "..", "data")

// fixture copies the loader fixture into a temp tree: schema (with the real
// _common) and config. It returns the config dir and the schema dir.
func fixture(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	copyTree(t, filepath.Join("testdata", "fixture"), root)
	copyTree(t, filepath.Join(repoData, "schema", "_common"), filepath.Join(root, "schema", "_common"))
	return filepath.Join(root, "config"), filepath.Join(root, "schema")
}

func copyTree(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		dst := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(dst, b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func loader(t *testing.T, schemaDir string) *Loader {
	t.Helper()
	reg, err := schema.Load(schemaDir)
	if err != nil {
		t.Fatal(err)
	}
	return &Loader{Schemas: reg, Clock: clock.NewFake(time.Date(2026, 11, 28, 4, 0, 0, 0, time.UTC))}
}

func TestLoadFixture(t *testing.T) {
	cfg, sch := fixture(t)
	snap, err := loader(t, sch).Load(cfg)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(snap.Hash()) != 64 {
		t.Fatalf("hash %q is not 64 hex digits", snap.Hash())
	}
	if want := "dev-" + snap.Hash()[:12]; snap.Version() != want {
		t.Fatalf("version %q, want %q", snap.Version(), want)
	}
	if snap.EffectiveAt() != "2026-11-28T04:00:00Z" {
		t.Fatalf("effective_at %q", snap.EffectiveAt())
	}
	if got := len(snap.Rows("fx/alpha")); got != 2 {
		t.Fatalf("fx/alpha has %d rows", got)
	}
	beta := snap.Rows("fx/beta")
	if len(beta) != 2 || beta[0]["id"] != "b1" || beta[1]["id"] != "b2" {
		t.Fatalf("split table fx/beta not merged in file order: %v", beta)
	}
	if beta[0]["status"] != "active" {
		t.Fatalf("defaults not applied: %v", beta[0])
	}
	if snap.DraftCount() != 1 {
		t.Fatalf("draft count %d, want 1", snap.DraftCount())
	}
	ps, ok := snap.ParamSet("FX-RATES-V1")
	if !ok || ps.Params["base_rate"].Type != "_bps" {
		t.Fatalf("param set not loaded: %+v", ps)
	}
	if snap.TableHash("fx/alpha") == "" || snap.TableHash("fx/beta") == "" {
		t.Fatal("table hashes missing")
	}
}

func TestHashStableAndByteSensitive(t *testing.T) {
	cfg, sch := fixture(t)
	l := loader(t, sch)
	a, err := l.Load(cfg)
	if err != nil {
		t.Fatal(err)
	}
	b, err := l.Load(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if a.Hash() != b.Hash() {
		t.Fatal("same files, different hash")
	}
	// Comments and key order do not change the hash (data/README.md §7).
	p := filepath.Join(cfg, "fx", "alpha.yaml")
	src, _ := os.ReadFile(p)
	os.WriteFile(p, append([]byte("# a new comment\n"), src...), 0o644)
	c, _ := l.Load(cfg)
	if c.Hash() != a.Hash() {
		t.Fatal("a comment changed the hash")
	}
	// One changed value byte does.
	os.WriteFile(p, []byte(strings.Replace(string(src), "power_fp: 12500", "power_fp: 12501", 1)), 0o644)
	d, err := l.Load(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if d.Hash() == a.Hash() || d.TableHash("fx/alpha") == a.TableHash("fx/alpha") {
		t.Fatal("a changed value kept the hash")
	}
	if d.TableHash("fx/beta") != a.TableHash("fx/beta") {
		t.Fatal("an untouched table changed hash")
	}
}

func TestInvalidTableFailsWholeLoad(t *testing.T) {
	cfg, sch := fixture(t)
	p := filepath.Join(cfg, "fx", "beta", "part2.yaml")
	src, _ := os.ReadFile(p)
	os.WriteFile(p, []byte(strings.Replace(string(src), "range_m: 3", "range_m: 3.2", 1)), 0o644)
	_, err := loader(t, sch).Load(cfg)
	if err == nil {
		t.Fatal("invalid table loaded")
	}
	msg := err.Error()
	for _, want := range []string{"part2.yaml", "b2", "range_m"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error does not name %s:\n%s", want, msg)
		}
	}
}

func TestConfigWithoutSchemaRejected(t *testing.T) {
	cfg, sch := fixture(t)
	os.WriteFile(filepath.Join(cfg, "fx", "gamma.yaml"), []byte("table: gamma\nsources: [x]\nrows: []\n"), 0o644)
	if _, err := loader(t, sch).Load(cfg); err == nil || !strings.Contains(err.Error(), "fx/gamma") {
		t.Fatalf("table without schema: %v", err)
	}
}

func TestBadParamSetRejected(t *testing.T) {
	cfg, sch := fixture(t)
	p := filepath.Join(cfg, "fx", "params", "FX-RATES-V1.yaml")
	src, _ := os.ReadFile(p)
	os.WriteFile(p, []byte(strings.Replace(string(src), "param_set: FX-RATES-V1", "param_set: FX-RATES-V2", 1)), 0o644)
	if _, err := loader(t, sch).Load(cfg); err == nil || !strings.Contains(err.Error(), "FX-RATES") {
		t.Fatalf("param set named differently from its file: %v", err)
	}
}

func TestValidatorsRunBeforeSnapshot(t *testing.T) {
	cfg, sch := fixture(t)
	l := loader(t, sch)
	l.Validators = []Validator{func(s *Snapshot) []schema.Issue {
		return []schema.Issue{{Check: "CFG-CHK-999", File: "fx/alpha.yaml", Message: "always fails"}}
	}}
	if _, err := l.Load(cfg); err == nil || !strings.Contains(err.Error(), "CFG-CHK-999") {
		t.Fatalf("validator failure ignored: %v", err)
	}
}

func TestSnapshotIsReadOnly(t *testing.T) {
	cfg, sch := fixture(t)
	snap, err := loader(t, sch).Load(cfg)
	if err != nil {
		t.Fatal(err)
	}
	rows := snap.Rows("fx/alpha")
	rows[0]["level"] = int64(99)
	rows[0]["rate_ref"] = "tampered"
	_ = append(rows, map[string]any{"id": "intruder"})
	again := snap.Rows("fx/alpha")
	if again[0]["level"] != int64(1) || again[0]["rate_ref"] == "tampered" || len(again) != 2 {
		t.Fatalf("snapshot changed through a returned value: %v", again)
	}
	ps, _ := snap.ParamSet("FX-RATES-V1")
	ps.Params["windows"].Value.([]any)[0] = int64(0)
	ps2, _ := snap.ParamSet("FX-RATES-V1")
	if ps2.Params["windows"].Value.([]any)[0] != int64(1000) {
		t.Fatal("param set changed through a returned value")
	}
}

func FuzzLoadCorruptYAML(f *testing.F) {
	f.Add([]byte("table: alpha\nsources: [x]\nrows:\n  - id: a1\n"))
	f.Add([]byte("table: [\n"))
	f.Add([]byte("rows: &x [*x]\n"))
	cfg0, sch0 := fixtureForFuzz(f)
	reg, err := schema.Load(sch0)
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		dir := t.TempDir()
		copyTreeFuzz(cfg0, dir)
		os.WriteFile(filepath.Join(dir, "fx", "alpha.yaml"), data, 0o644)
		l := &Loader{Schemas: reg, Clock: clock.NewFake(time.Unix(0, 0))}
		_, _ = l.Load(dir) // must not panic
	})
}
