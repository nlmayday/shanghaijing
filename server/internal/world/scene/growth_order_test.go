package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// The client records the panel from before a node change when
// RealmNodeChanged arrives and compares it with the next AttributesSync
// (C16 step 9, d9ac9ea1). So within one tick RealmNodeChanged comes before
// the node's AttributesSync; reversed, "before" would already be the new
// panel and the node-up notice would list no changes.
func TestGrowthNodeChangedPrecedesAttributesSync(t *testing.T) {
	g := newGrowthRig(t)
	p2 := port.Progress{Version: 4, Node: 2, Cultivation: 40, Required: 1500, NameKey: "loc.realm.node_02.name"}
	g.sc.ProgressLoaded(g.now(), 9, p2, scene.GrowthCause{Cultivation: 1040, RootEventID: "drop:7",
		SourceClass: pb.SourceClass_SOURCE_CLASS_NATURAL}, nil)
	node, sync := -1, -1
	i := 0
	for _, env := range g.tick() {
		for _, ev := range env.GetWorldTickUpdate().GetEvents() {
			if ev.GetRealmNodeChanged() != nil && node < 0 {
				node = i
			}
			if ev.GetAttributesSync() != nil && sync < 0 {
				sync = i
			}
			i++
		}
	}
	if node < 0 || sync < 0 || node > sync {
		t.Fatalf("RealmNodeChanged at %d, AttributesSync at %d: the node event must come first", node, sync)
	}
}
