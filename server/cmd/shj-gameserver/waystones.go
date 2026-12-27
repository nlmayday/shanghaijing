package main

import (
	"context"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/persist/landmarkdb"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// activeWaystones adapts landmarkdb's read of a character's activated
// waystones to the world's port.WaystoneReader (P2-S07h: waystone entities
// and the map view). Plain landmarks are not waystones and are not listed.
type activeWaystones struct{ q landmarkdb.Querier }

var _ port.WaystoneReader = activeWaystones{}

// ActivatedWaystones implements port.WaystoneReader, sorted by landmark ID.
func (a activeWaystones) ActivatedWaystones(ctx context.Context, c port.CharacterID) ([]string, error) {
	set, err := landmarkdb.Activated(ctx, a.q, int64(c))
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	slices.Sort(out)
	return out, nil
}
