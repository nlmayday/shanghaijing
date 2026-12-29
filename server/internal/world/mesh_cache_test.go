package world

import (
	"sync"

	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata/nav"
)

// The test harnesses assemble a Runtime per test, often per subtest, from
// the same few baked maps (formalWorld, formalRegionMaps and the handoff
// fixture load each map once). Building the navigation meshes was about a
// third of the package's CPU under -race. A Mesh is a read-only function of
// its *mapdata.Map (the path search scratch lives in nav.Finder), so the
// tests build each map's mesh once and share it; nav.NewMesh itself is
// still what builds it, and the nav package tests it directly.
var meshCache struct {
	mu     sync.Mutex
	meshes map[*mapdata.Map]*nav.Mesh
}

func cachedMesh(m *mapdata.Map) *nav.Mesh {
	meshCache.mu.Lock()
	defer meshCache.mu.Unlock()
	if mesh, ok := meshCache.meshes[m]; ok {
		return mesh
	}
	if meshCache.meshes == nil {
		meshCache.meshes = map[*mapdata.Map]*nav.Mesh{}
	}
	mesh := nav.NewMesh(m)
	meshCache.meshes[m] = mesh
	return mesh
}

func init() { newMesh = cachedMesh }
