package gmapi

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/commitpool"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Paths outside the pool (the ground pickup, LOOT_PICKUP) are listed in
// operations by their name, sorted with the operations; they do not count
// in the pool's top-level stages.
func TestAssetMetricsListsPaths(t *testing.T) {
	l := commitpool.Latency{All: commitpool.StageLatency{Total: commitpool.Histogram{Count: 2}},
		ByOperation: map[pb.AssetOperation]commitpool.StageLatency{
			pb.AssetOperation_ASSET_OPERATION_ITEM_EQUIP: {Total: commitpool.Histogram{Count: 2}}},
		Paths: map[string]commitpool.StageLatency{"LOOT_PICKUP": {Queue: commitpool.Histogram{Count: 5},
			Commit: commitpool.Histogram{Count: 4}, Total: commitpool.Histogram{Count: 5}}}}
	f := newFixture(t, func(c *DebugConfig) { c.Assets = fakeAssetLatency(l) })
	rec := getAssets(f, http.MethodGet, testGMKey)
	var out assetMetricsReply
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Stages.Total.Count != 2 {
		t.Errorf("top-level total %d", out.Stages.Total.Count)
	}
	if len(out.Operations) != 2 || out.Operations[0].Operation != "ITEM_EQUIP" ||
		out.Operations[1].Operation != "LOOT_PICKUP" || out.Operations[1].Stages.Queue.Count != 5 ||
		out.Operations[1].Stages.Commit.Count != 4 {
		t.Errorf("operations %+v", out.Operations)
	}
}
