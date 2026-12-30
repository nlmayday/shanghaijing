package quest

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/check"
)

// The stage scope list's objective_types (CFG-X-OBJECTIVE-TYPE, P2-D08) is the
// data-side copy of implemented: they must name the same types, or the check
// would pass a quest the binder refuses (or refuse one it accepts).
func TestImplementedAgreesWithStageScopeObjectiveTypes(t *testing.T) {
	scope, err := check.LoadScope(filepath.Join("..", "..", "..", "..", "data", "schema"))
	if err != nil || scope == nil {
		t.Fatalf("stage scope list: %v", err)
	}
	got := slices.Clone(scope.ObjectiveTypes)
	want := slices.Clone(implemented)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("stage_scope.yaml objective_types %v != quest.implemented %v", got, want)
	}
}
