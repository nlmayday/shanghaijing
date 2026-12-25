package attrs

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// Detail is the combat layer of one aggregation split over its sources
// (attr.Context.Attribute) and the provider each source came from: what
// the character window's AttributeDetailView is built from (P2-S07c,
// UI-CHAR-002, 02_requirements/05 §10.5). Panel.Stats is nil for an entity
// built on a base panel (no sources to split).
type Detail struct {
	Panel  attr.Panel
	Owners map[attr.SourceID]attr.SourceProvider
}

// Detail aggregates e's settled panel again with the attribution: the same
// providers, anchors and version as the latest recomputation, so the same
// values (aggregation is deterministic). It answers an AttributeDetailRequest
// on an entity whose panel is not stale; it is never on the tick path and
// changes nothing on e.
func (a *Aggregator) Detail(e *entity.Entity) (Detail, error) {
	if _, ok := e.Attrs.Base(); ok {
		return Detail{}, nil
	}
	src, owners, err := collect(e.Attrs.Providers(), true)
	if err != nil {
		return Detail{}, fmt.Errorf("attrs: entity %d detail: %w", e.ID, err)
	}
	ctx := attr.Context{PanelVersion: e.Stats.PanelVersion, Anchors: e.Attrs.Anchors(), Attribute: true}
	agg, err := attr.Aggregate(a.p, attr.LayerCombat, src, ctx)
	if err != nil {
		return Detail{}, fmt.Errorf("attrs: entity %d detail: %w", e.ID, err)
	}
	return Detail{Panel: agg.Panel, Owners: ownersOf(src, owners)}, nil
}

// collect gathers the providers' sources, with their owners when owned.
func collect(ps []attr.SourceProvider, owned bool) ([]attr.Source, []attr.SourceProvider, error) {
	if owned {
		return attr.CollectOwned(ps)
	}
	src, err := attr.Collect(ps)
	return src, nil, err
}

// ownersOf maps each source ID to its provider (source IDs name the
// provider's slot or instance, so they do not repeat across providers).
func ownersOf(src []attr.Source, owners []attr.SourceProvider) map[attr.SourceID]attr.SourceProvider {
	out := make(map[attr.SourceID]attr.SourceProvider, len(src))
	for i, s := range src {
		if i < len(owners) {
			out[s.ID] = owners[i]
		}
	}
	return out
}
