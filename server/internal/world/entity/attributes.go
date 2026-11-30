package entity

import "github.com/nlmayday/shanghaijing/server/internal/rules/attr"

// Attributes is an entity's attribute sources and the bookkeeping of its
// cached panel (P1-A08, architecture §3). Changing a provider only marks
// the panel stale; world/attrs recomputes it once, from all providers.
type Attributes struct {
	providers []attr.SourceProvider
	anchors   attr.NodeAnchors
	base      attr.Snapshot
	hasBase   bool
	dirty     bool
	version   uint64
	// Panel is the permanent layer with its source details (character
	// page, test range, audit); empty for entities built on a base panel.
	Panel attr.Panel
}

// Put adds p, replacing the provider with the same key.
func (a *Attributes) Put(p attr.SourceProvider) {
	k := p.ProviderKey()
	for i, x := range a.providers {
		if x.ProviderKey() == k {
			a.providers[i] = p
			a.dirty = true
			return
		}
	}
	a.providers = append(a.providers, p)
	a.dirty = true
}

// Drop removes the provider with key k and reports whether it was there.
func (a *Attributes) Drop(k attr.ProviderKey) bool {
	for i, x := range a.providers {
		if x.ProviderKey() == k {
			a.providers = append(a.providers[:i], a.providers[i+1:]...)
			a.dirty = true
			return true
		}
	}
	return false
}

// SetAnchors sets the node anchors the caps read (breakthrough).
func (a *Attributes) SetAnchors(an attr.NodeAnchors) {
	a.anchors = an
	a.dirty = true
}

// SetBase makes s the panel the providers add combat sources to
// (monsters: the monster model panel).
func (a *Attributes) SetBase(s attr.Snapshot) {
	a.base, a.hasBase = s, true
	a.dirty = true
}

// Dirty reports whether the panel must be recomputed.
func (a *Attributes) Dirty() bool { return a.dirty }

// Providers are the current providers (owned by the entity; read only).
func (a *Attributes) Providers() []attr.SourceProvider { return a.providers }

// Anchors are the node anchors.
func (a *Attributes) Anchors() attr.NodeAnchors { return a.anchors }

// Base is the base panel, if any.
func (a *Attributes) Base() (attr.Snapshot, bool) { return a.base, a.hasBase }

// Version is the panel version of the latest recomputation.
func (a *Attributes) Version() uint64 { return a.version }

// Settle records a recomputation at version v.
func (a *Attributes) Settle(v uint64, permanent attr.Panel) {
	a.version, a.Panel, a.dirty = v, permanent, false
}
