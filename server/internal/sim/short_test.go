package sim

import "testing"

// skipLongInShort skips a long simulation case under go test -short
// (总指挥 2026-12-25). make check-quick runs Go tests with -short unless the
// branch's own change touches this package, rules, or the combat, loot and
// economy config; make check-main (the full make check, no -short) runs
// every skipped case, so none of them loses coverage.
func skipLongInShort(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("长仿真用例：-short 下跳过，make check-main 与改动战斗、掉落、经济配置的分支跑（总指挥 2026-12-25）")
	}
}
