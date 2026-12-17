package mapsrc

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
)

// sourceHash is the map source hash of data/maps/README.md §4.2: SHA-256 of
// the canonical JSON of the parsed map.yaml.
func sourceHash(doc any) string { return gamedata.TreeHash(doc) }

// checkExpected verifies the expected bake files of a sample map, when
// present: canonical JSON plus one newline, the same map_id and source_hash
// as the source, and (for the bake) a content_hash matching its content.
func checkExpected(dir string, m *Map) []schema.Issue {
	var out []schema.Issue
	for _, name := range []string{ExpectedBake, ExpectedProb} {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if os.IsNotExist(err) {
			continue
		}
		file := relFile(m, name)
		if err != nil {
			out = append(out, expectedIssue(file, err.Error()))
			continue
		}
		for _, msg := range expectedProblems(raw, m, name == ExpectedBake) {
			out = append(out, expectedIssue(file, msg))
		}
	}
	return out
}

func expectedIssue(file, msg string) schema.Issue {
	return schema.Issue{Check: CheckExpected, File: file, Message: msg}
}

func expectedProblems(raw []byte, m *Map, bake bool) []string {
	doc, err := yamlx.Parse(raw)
	if err != nil {
		return []string{err.Error()}
	}
	tree, ok := doc.(map[string]any)
	if !ok {
		return []string{"not a JSON object"}
	}
	var out []string
	if string(raw) != string(gamedata.CanonicalJSON(tree))+"\n" {
		out = append(out, "not canonical JSON followed by one newline (data/maps/README.md §4.1)")
	}
	if tree["map_id"] != m.ID {
		out = append(out, fmt.Sprintf("map_id %v, source is %s", tree["map_id"], m.ID))
	}
	if tree["source_hash"] != m.SourceHash {
		out = append(out, fmt.Sprintf("source_hash %v is stale: map.yaml hashes to %s; regenerate the expected files", tree["source_hash"], m.SourceHash))
	}
	if bake {
		body := make(map[string]any, len(tree))
		for k, v := range tree {
			if k != "content_hash" {
				body[k] = v
			}
		}
		if want := gamedata.TreeHash(body); tree["content_hash"] != want {
			out = append(out, fmt.Sprintf("content_hash %v does not match the content (%s)", tree["content_hash"], want))
		}
	}
	return out
}

// MM converts a metre value (integer or decimal with at most three
// decimals) to whole millimetres without floating point.
func MM(v any) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x * 1000, true
	case yamlx.Decimal:
		s := string(x)
		neg := strings.HasPrefix(s, "-")
		whole, frac, _ := strings.Cut(strings.TrimPrefix(s, "-"), ".")
		if len(frac) > 3 {
			return 0, false
		}
		digits := whole + (frac + "000")[:3]
		if whole == "" || strings.Trim(digits, "0123456789") != "" {
			return 0, false
		}
		// base 10: a value under one metre ("0400") is not octal
		n, err := strconv.ParseInt(digits, 10, 64)
		if err != nil {
			return 0, false
		}
		if neg {
			n = -n
		}
		return n, true
	}
	return 0, false
}
