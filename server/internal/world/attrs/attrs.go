// Package attrs keeps entity panels current (P1-A08): an entity's
// attribute providers are aggregated by rules/attr only when one of them
// changed (architecture rule A1, whole recomputation, never += or -=),
// the result replaces the panel, and current HP and MP follow the new
// maximum through attr.FollowMax (rule A3). Monsters start from the
// monster model panel (rules/combat/matrix, 02_requirements/10 §2).
// Runs on the map loop only.
package attrs

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// Aggregator recomputes panels. Calls counts the attr.Aggregate and
// attr.WithCombatSources calls it made (P1-A08: zero while no source
// changes; one aggregation costs about 36 µs and 10 allocations).
type Aggregator struct {
	p     attr.Params
	calls uint64
}

// New returns an aggregator over validated attribute parameters.
func New(p attr.Params) (*Aggregator, error) {
	if err := p.Validate(); err != nil {
		return nil, fmt.Errorf("attrs: %w", err)
	}
	return &Aggregator{p: p}, nil
}

// Calls is the number of aggregation calls so far.
func (a *Aggregator) Calls() uint64 { return a.calls }

// Refresh recomputes e's panel when its sources changed and reports
// whether it did. The permanent layer goes to e.Attrs.Panel (character
// page), the combat layer to e.Stats (settlement and movement).
func (a *Aggregator) Refresh(e *entity.Entity) (bool, error) {
	return a.refresh(e, nil)
}

// RefreshDetail is Refresh that also fills d from the same aggregation:
// the combat layer split over its sources and the provider of each source
// (AttributeDetailView, UI-CHAR-002). d is left empty for an entity built
// on a base panel, or when nothing was recomputed.
func (a *Aggregator) RefreshDetail(e *entity.Entity, d *Detail) (bool, error) {
	return a.refresh(e, d)
}

func (a *Aggregator) refresh(e *entity.Entity, d *Detail) (bool, error) {
	at := &e.Attrs
	if !at.Dirty() {
		return false, nil
	}
	src, owners, err := collect(at.Providers(), d != nil)
	if err != nil {
		return false, fmt.Errorf("attrs: entity %d: %w", e.ID, err)
	}
	ver := at.Version() + 1
	ctx := attr.Context{PanelVersion: ver, Anchors: at.Anchors()}
	var snap attr.Snapshot
	var panel attr.Panel
	if base, ok := at.Base(); ok {
		a.calls++
		if snap, err = attr.WithCombatSources(a.p, base, src, ctx); err != nil {
			return false, fmt.Errorf("attrs: entity %d: %w", e.ID, err)
		}
		snap.PanelVersion = ver
	} else {
		var comb attr.Panel
		snap, panel, comb, err = a.layers(src, ctx, d != nil)
		if err != nil {
			return false, fmt.Errorf("attrs: entity %d: %w", e.ID, err)
		}
		if d != nil {
			*d = Detail{Panel: comb, Owners: ownersOf(src, owners)}
		}
	}
	e.Stats = snap
	e.Combat.HP = attr.FollowMax(e.Combat.HP, stat(snap, attr.StatHPMax))
	e.Combat.MP = attr.FollowMax(e.Combat.MP, stat(snap, attr.StatMPMax))
	at.Settle(ver, panel)
	return true, nil
}

// layers aggregates the permanent then the combat layer (rule A2); with
// attribute the combat layer's panel carries the per-source split.
func (a *Aggregator) layers(src []attr.Source, ctx attr.Context, attribute bool) (attr.Snapshot, attr.Panel, attr.Panel, error) {
	a.calls += 2
	perm, err := attr.Aggregate(a.p, attr.LayerPermanent, src, ctx)
	if err != nil {
		return attr.Snapshot{}, attr.Panel{}, attr.Panel{}, err
	}
	ctx.Attribute = attribute
	comb, err := attr.Aggregate(a.p, attr.LayerCombat, src, ctx)
	if err != nil {
		return attr.Snapshot{}, attr.Panel{}, attr.Panel{}, err
	}
	return comb.Snapshot, perm.Panel, comb.Panel, nil
}

// baseSourceID names the rows of a base panel (monster model, dummy) in a
// source panel.
const baseSourceID attr.SourceID = "base"

// Panel aggregates e's panel of layer with one audit row per source
// (02_requirements/05 §10.5) and returns the sources too: the same sources,
// anchors and version as e's settled panel, aggregated on demand for the
// test range's attribute page (TR-15, P1-A20), never on the tick path. An
// entity built on a base panel shows the base values as fixed permanent
// rows and adds its combat sources without caps, as WithCombatSources does
// for a bare panel.
func (a *Aggregator) Panel(e *entity.Entity, layer attr.Layer) (attr.Panel, []attr.Source, error) {
	src, err := attr.Collect(e.Attrs.Providers())
	if err != nil {
		return attr.Panel{}, nil, fmt.Errorf("attrs: entity %d: %w", e.ID, err)
	}
	p := a.p
	if base, ok := e.Attrs.Base(); ok {
		rows := make([]attr.Source, 0, attr.NumStats+len(src))
		for i, v := range base.Values {
			if v != 0 {
				rows = append(rows, attr.Source{ID: baseSourceID, Stat: attr.StatIndex(i).ID(), Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: v})
			}
		}
		src = append(rows, src...)
		p = attr.Params{FormulaVersion: a.p.FormulaVersion, CapVersion: a.p.CapVersion, AuthorisedMultipliers: a.p.AuthorisedMultipliers}
	}
	agg, err := attr.Aggregate(p, layer, src, attr.Context{PanelVersion: e.Stats.PanelVersion, Anchors: e.Attrs.Anchors()})
	if err != nil {
		return attr.Panel{}, nil, fmt.Errorf("attrs: entity %d panel: %w", e.ID, err)
	}
	return agg.Panel, src, nil
}

// Fill sets current HP and MP to their maxima (a fresh spawn).
func Fill(e *entity.Entity) {
	e.Combat.HP = stat(e.Stats, attr.StatHPMax)
	e.Combat.MP = stat(e.Stats, attr.StatMPMax)
}

func stat(s attr.Snapshot, id attr.StatID) int64 {
	v, _ := s.Get(id)
	return v
}
