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
	at := &e.Attrs
	if !at.Dirty() {
		return false, nil
	}
	src, err := attr.Collect(at.Providers())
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
		snap, panel, err = a.layers(src, ctx)
		if err != nil {
			return false, fmt.Errorf("attrs: entity %d: %w", e.ID, err)
		}
	}
	e.Stats = snap
	e.Combat.HP = attr.FollowMax(e.Combat.HP, stat(snap, attr.StatHPMax))
	e.Combat.MP = attr.FollowMax(e.Combat.MP, stat(snap, attr.StatMPMax))
	at.Settle(ver, panel)
	return true, nil
}

// layers aggregates the permanent then the combat layer (rule A2).
func (a *Aggregator) layers(src []attr.Source, ctx attr.Context) (attr.Snapshot, attr.Panel, error) {
	a.calls += 2
	perm, err := attr.Aggregate(a.p, attr.LayerPermanent, src, ctx)
	if err != nil {
		return attr.Snapshot{}, attr.Panel{}, err
	}
	comb, err := attr.Aggregate(a.p, attr.LayerCombat, src, ctx)
	if err != nil {
		return attr.Snapshot{}, attr.Panel{}, err
	}
	return comb.Snapshot, perm.Panel, nil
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
