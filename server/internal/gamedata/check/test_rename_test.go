package check

import "testing"

// CFG-X-TEST-RENAME (总指挥 2026-12-08): the GM test character rename settings
// produce readable names that pass account/names and are never selected
// for renaming again.

const renameTable = "liveops/test_character_rename"

func renameFixture(t *testing.T) *fixture {
	return newFixture(t).use(renameTable, "account/names")
}

func TestTestRenameExamplePasses(t *testing.T) {
	mustPass(t, renameFixture(t).run(ExtraTestRename))
}

func TestTestRenameRejected(t *testing.T) {
	cases := map[string]struct {
		mutate func(r map[string]any)
		want   string
	}{
		"prefix not readable": {func(r map[string]any) { r["name_prefix"] = "演员" }, "readable_prefixes"},
		"digit in the pool":   {func(r map[string]any) { r["name_char_pool"] = "甲乙丙丁7" }, "name_char_pool"},
		"latin in the prefix": {func(r map[string]any) {
			r["name_prefix"] = "QA"
			r["readable_prefixes"] = []any{"QA"}
		}, "name_prefix"},
		"repeated pool character": {func(r map[string]any) { r["name_char_pool"] = "甲乙丙甲" }, "name_char_pool"},
		"name too long":           {func(r map[string]any) { r["name_suffix_chars_count"] = int64(6); r["name_prefix"] = "测试测试" }, "name_max_chars"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := renameFixture(t)
			c.mutate(f.row(renameTable, 0))
			mustFail(t, f.run(ExtraTestRename), ExtraTestRename, c.want)
		})
	}
}

// A too-short name is measured against account/names too.
func TestTestRenameTooShort(t *testing.T) {
	f := renameFixture(t)
	f.row("account/names", 0)["name_min_chars"] = int64(8)
	mustFail(t, f.run(ExtraTestRename), ExtraTestRename, "name_min_chars")
}

func TestTestRenameNoTablePasses(t *testing.T) {
	mustPass(t, newFixture(t).run(ExtraTestRename))
}
