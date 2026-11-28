package gamedata

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

func TestCanonicalJSON(t *testing.T) {
	// data/README.md §7 step 1.
	v := map[string]any{
		"b":    []any{int64(-3), yamlx.Decimal("12.5"), true, nil},
		"a":    "引号\"与\\反斜杠\n\u0001",
		"中":    map[string]any{"z": int64(0), "y": yamlx.Decimal("3")},
		"long": "plain",
	}
	got := string(canonicalJSON(v))
	want := `{"a":"引号\"与\\反斜杠\u000a\u0001","b":[-3,12.5,true,null],"long":"plain","中":{"y":3,"z":0}}`
	if got != want {
		t.Fatalf("canonical JSON\n got %s\nwant %s", got, want)
	}
}

func TestHashOfLines(t *testing.T) {
	// config_hash: lines "<path>\t<hash>\n" sorted by path, then SHA-256.
	h := hashLines(map[string]string{"b/x.yaml": "22", "a/y.yaml": "11"})
	if h != sha256Hex([]byte("a/y.yaml\t11\nb/x.yaml\t22\n")) {
		t.Fatalf("hashLines = %s", h)
	}
}

// BenchmarkLoadAll loads the formal data/config (P0-D05: at most 2 seconds).
func BenchmarkLoadAll(b *testing.B) {
	reg, err := schema.Load(filepath.Join(repoData, "schema"))
	if err != nil {
		b.Skipf("data/schema does not load yet: %v", err)
	}
	l := &Loader{Schemas: reg, Clock: clock.NewFake(time.Unix(0, 0))}
	for i := 0; i < b.N; i++ {
		if _, err := l.Load(filepath.Join(repoData, "config")); err != nil {
			b.Fatal(err)
		}
	}
}

// fixtureForFuzz mirrors fixture for a fuzz target.
func fixtureForFuzz(f *testing.F) (string, string) {
	root := f.TempDir()
	if err := copyTreeFuzz(filepath.Join("testdata", "fixture"), root); err != nil {
		f.Fatal(err)
	}
	if err := copyTreeFuzz(filepath.Join(repoData, "schema", "_common"), filepath.Join(root, "schema", "_common")); err != nil {
		f.Fatal(err)
	}
	return filepath.Join(root, "config"), filepath.Join(root, "schema")
}

func copyTreeFuzz(from, to string) error {
	return filepath.WalkDir(from, func(p string, d os.DirEntry, err error) error {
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
}
