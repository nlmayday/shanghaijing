package attrs

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Equipment is the provider of one worn piece (architecture §3: one per
// worn instance; P2-B07). Its sources are derived from the piece's stored
// generation input by rules/item every time the panel is aggregated (rule
// I1): base stats (table × Q × R, rounded once) and the plain affixes; no
// enhancement in P2 (bonus 0); sets, uniques and special passives are not
// counted in P2. Its key is the equip slot, so a new piece in a slot
// replaces the old one's provider.
type Equipment struct {
	Params item.Params
	Piece  port.GearPiece
}

var _ attr.SourceProvider = Equipment{}

// ProviderKey implements attr.SourceProvider.
func (q Equipment) ProviderKey() attr.ProviderKey {
	return attr.ProviderKey{Kind: attr.ProviderEquipment, ID: q.Piece.EquipSlot}
}

// AppendSources implements attr.SourceProvider.
func (q Equipment) AppendSources(dst []attr.Source) ([]attr.Source, error) {
	src, err := item.InstanceSources(q.Params, q.Piece.Input, 0)
	if err != nil {
		return dst, fmt.Errorf("attrs: equipment %s in %s: %w", q.Piece.InstanceID, q.Piece.EquipSlot, err)
	}
	return append(dst, src...), nil
}

// PutGear makes g's pieces e's equipment providers: every equipment
// provider e had is dropped and one per worn piece is put, which marks the
// panel stale for a whole recomputation (rule A1). It does not judge
// versions: the caller applies only a newer Gear.
func PutGear(e *entity.Entity, p item.Params, g port.Gear) {
	var old []attr.ProviderKey
	for _, pr := range e.Attrs.Providers() {
		if k := pr.ProviderKey(); k.Kind == attr.ProviderEquipment {
			old = append(old, k)
		}
	}
	for _, k := range old {
		e.Attrs.Drop(k)
	}
	for _, pc := range g.Pieces {
		e.Attrs.Put(Equipment{Params: p, Piece: pc})
	}
	if len(old) > 0 || len(g.Pieces) > 0 {
		return
	}
	// Nothing worn before or now: still recompute once, so the change is
	// acknowledged with a panel (P2-B07 ③).
	e.Attrs.SetAnchors(e.Attrs.Anchors())
}

// Preview aggregates the combat layer e would have with providers put in
// place of the ones with the same keys, the same way Refresh does, without
// touching e (item comparison, CORE-004). Not for the tick path.
func (a *Aggregator) Preview(e *entity.Entity, put ...attr.SourceProvider) (attr.Snapshot, error) {
	ps := slices.Clone(e.Attrs.Providers())
	for _, p := range put {
		k := p.ProviderKey()
		i := slices.IndexFunc(ps, func(x attr.SourceProvider) bool { return x.ProviderKey() == k })
		if i >= 0 {
			ps[i] = p
		} else {
			ps = append(ps, p)
		}
	}
	src, err := attr.Collect(ps)
	if err != nil {
		return attr.Snapshot{}, fmt.Errorf("attrs: preview of %d: %w", e.ID, err)
	}
	ctx := attr.Context{PanelVersion: e.Attrs.Version(), Anchors: e.Attrs.Anchors()}
	if base, ok := e.Attrs.Base(); ok {
		return attr.WithCombatSources(a.p, base, src, ctx)
	}
	comb, err := attr.Aggregate(a.p, attr.LayerCombat, src, ctx)
	if err != nil {
		return attr.Snapshot{}, fmt.Errorf("attrs: preview of %d: %w", e.ID, err)
	}
	return comb.Snapshot, nil
}
