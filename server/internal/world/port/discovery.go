package port

import "context"

// MapDiscoveries is the per-character permanent record of the maps a
// character has entered (02_requirements/09 §7 地图迷雾按角色永久记录;
// 15 §11 the world map shows the discovered regions; ISS-321: a map is
// discovered once the character entered it). The world derives the
// discovered regions from it through world/maps.region_id and sends them
// in every WorldSnapshot.
//
// Declared here, implemented by persist/discoverydb, wired in
// cmd/shj-gameserver. The world calls it outside every map loop (before a
// join, and on its own goroutine after an arrival); calls may block until
// the database answers or ctx ends. Discovery is not an asset: no request
// ID and no ledger.
type MapDiscoveries interface {
	// DiscoveredMaps lists the maps character c has entered, any order.
	DiscoveredMaps(ctx context.Context, c CharacterID) ([]MapID, error)
	// DiscoverMap records that c entered m; a map already recorded writes
	// nothing and is no error (insert-if-absent).
	DiscoverMap(ctx context.Context, c CharacterID, m MapID) error
}
