package attr

import "testing"

// TestStatDictionaryComplete: 02_requirements/05 §2.1 lists 31 stats.
func TestStatDictionaryComplete(t *testing.T) {
	stats := AllStats()
	if len(stats) != 31 {
		t.Fatalf("got %d stats, want 31", len(stats))
	}
	seen := map[StatID]bool{}
	for _, s := range stats {
		if s == "" || seen[s] {
			t.Fatalf("empty or duplicate stat %q", s)
		}
		seen[s] = true
	}
}
