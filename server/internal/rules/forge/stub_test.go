package forge

import "testing"

// Every production function is implemented (P0-B07–B09); this keeps the
// process vocabulary referenced.
func TestProcessTypes(t *testing.T) {
	types := []ProcessType{ProcessEnhance, ProcessInherit, ProcessReforge, ProcessCraft, ProcessSalvage, ProcessUpgrade}
	seen := map[ProcessType]bool{}
	for _, pt := range types {
		if pt == "" || seen[pt] {
			t.Fatalf("process type %q empty or duplicated", pt)
		}
		seen[pt] = true
	}
}
