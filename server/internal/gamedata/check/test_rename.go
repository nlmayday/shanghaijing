package check

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
)

const (
	testRenameTable = "liveops/test_character_rename"
	namesTable      = "account/names"
)

// checkTestRename is CFG-X-TEST-RENAME (GM test character rename, 总指挥
// 2026-12-08):
//   - name_prefix starts with one of readable_prefixes, so a renamed
//     character is never selected again;
//   - name_prefix and name_char_pool are Han characters only (a digit would
//     fail account/names with CHARACTER_NAME_LATIN_DIGIT) and the pool has
//     no repeats;
//   - prefix plus name_suffix_chars_count is within account/names
//     name_min_chars..name_max_chars.
func checkTestRename(c *Context) []Finding {
	var out []Finding
	names := c.rows(namesTable)
	for _, r := range c.rows(testRenameTable) {
		out = append(out, testRenameRow(r)...)
		for _, n := range names {
			out = append(out, testRenameLength(r, n)...)
		}
	}
	return out
}

func testRenameRow(r gamedata.Row) []Finding {
	var out []Finding
	prefix := str(r.Data, "name_prefix")
	readable := false
	for _, p := range list(r.Data, "readable_prefixes") {
		if s, ok := p.(string); ok && s != "" && strings.HasPrefix(prefix, s) {
			readable = true
		}
	}
	if !readable {
		out = append(out, fail(ExtraTestRename, r, "/name_prefix", "name_prefix %q does not start with any of readable_prefixes", prefix))
	}
	if !allHan(prefix) {
		out = append(out, fail(ExtraTestRename, r, "/name_prefix", "name_prefix %q must be Han characters only", prefix))
	}
	pool := str(r.Data, "name_char_pool")
	if !allHan(pool) {
		out = append(out, fail(ExtraTestRename, r, "/name_char_pool", "name_char_pool must be Han characters only"))
	}
	seen := map[rune]bool{}
	for _, ch := range pool {
		if seen[ch] {
			out = append(out, fail(ExtraTestRename, r, "/name_char_pool", "name_char_pool repeats %q", ch))
		}
		seen[ch] = true
	}
	return out
}

func testRenameLength(r, names gamedata.Row) []Finding {
	suffix, ok := r.Data["name_suffix_chars_count"].(int64)
	minC, okMin := names.Data["name_min_chars"].(int64)
	maxC, okMax := names.Data["name_max_chars"].(int64)
	if !ok || !okMin || !okMax {
		return nil
	}
	n := int64(utf8.RuneCountInString(str(r.Data, "name_prefix"))) + suffix
	switch {
	case n < minC:
		return []Finding{fail(ExtraTestRename, r, "/name_suffix_chars_count", "new names have %d characters, below account/names name_min_chars %d", n, minC)}
	case n > maxC:
		return []Finding{fail(ExtraTestRename, r, "/name_suffix_chars_count", "new names have %d characters, above account/names name_max_chars %d", n, maxC)}
	}
	return nil
}

func allHan(s string) bool {
	if s == "" {
		return false
	}
	for _, ch := range s {
		if !unicode.Is(unicode.Han, ch) {
			return false
		}
	}
	return true
}
