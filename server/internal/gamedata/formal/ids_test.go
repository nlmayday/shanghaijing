package formal

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// idHyphen matches a lower-case ID that still has a hyphen between words.
var idHyphen = regexp.MustCompile(`[a-z][a-z0-9_.]*(?:-[a-z0-9_.]+)+`)

// TestIDsLowerUnderscore is DEC-2026-081: row IDs in data/config use
// underscores between words. The only lower-case names that keep hyphens are
// the meta ids of parameter sets, which equal the lower-cased set ID.
func TestIDsLowerUnderscore(t *testing.T) {
	root := filepath.Join(repoData, "config")
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".yaml") {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		inParams := strings.Contains(filepath.ToSlash(p), "/params/")
		for i, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "#") {
				continue
			}
			if inParams && strings.HasPrefix(strings.TrimSpace(line), "id: ") {
				continue
			}
			if m := idHyphen.FindString(line); m != "" {
				t.Errorf("%s:%d: %q has a hyphen; write underscores (DEC-2026-081)", p, i+1, m)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
