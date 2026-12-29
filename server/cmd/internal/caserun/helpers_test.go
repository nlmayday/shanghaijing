package caserun_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/cmd/internal/contentreg"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

func registry(t *testing.T) *api.Registry {
	t.Helper()
	reg, err := contentreg.New()
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// retunedConfig copies data/config and data/schema to a temporary data
// directory and halves skill's coefficient_fp there (the value is read
// from the row, not written here). It returns the copied config root.
func retunedConfig(t *testing.T, root, skill string) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "data")
	for _, d := range []string{"config", "schema"} {
		copyTree(t, filepath.Join(root, "data", d), filepath.Join(dst, d))
	}
	p := filepath.Join(dst, "config", "skill", "skills.yaml")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(b), "\n")
	in, done := false, false
	for i, l := range lines {
		if strings.HasPrefix(l, "- id: ") {
			in = strings.TrimSpace(strings.TrimPrefix(l, "- id: ")) == skill
		}
		if in && strings.HasPrefix(l, "  coefficient_fp: ") {
			v, err := strconv.ParseInt(strings.Fields(strings.TrimPrefix(l, "  coefficient_fp: "))[0], 10, 64)
			if err != nil || v < 2 {
				t.Fatalf("%s coefficient_fp line %q", skill, l)
			}
			lines[i] = "  coefficient_fp: " + strconv.FormatInt(v/2, 10)
			done = true
			break
		}
	}
	if !done {
		t.Fatalf("no coefficient_fp row for %s", skill)
	}
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dst, "config")
}

func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		out := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(out, 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(out, b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}
