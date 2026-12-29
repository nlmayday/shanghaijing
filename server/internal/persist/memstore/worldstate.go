package memstore

import (
	"cmp"
	"context"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/domain/announce"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// WorldState implements port.StateStore in memory, with the same rule as
// persist.WorldStateStore: an older snapshot never overwrites a newer one.
type WorldState Store

func cloneState(st port.CharacterState) port.CharacterState {
	st.Cooldowns, st.Statuses, st.Shields = slices.Clone(st.Cooldowns), slices.Clone(st.Statuses), slices.Clone(st.Shields)
	return st
}

// Load implements port.StateStore.
func (m *WorldState) Load(_ context.Context, c port.CharacterID) (port.CharacterState, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.states[c]
	if !ok {
		return port.CharacterState{}, false, nil
	}
	return cloneState(st), true, nil
}

// Save implements port.StateStore.
func (m *WorldState) Save(_ context.Context, st port.CharacterState) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if old, ok := m.states[st.Character]; ok && old.SnapshotUnixMs >= st.SnapshotUnixMs {
		return false, nil
	}
	m.states[st.Character] = cloneState(st)
	return true, nil
}

// Announcements implements announce.Store in memory.
type Announcements Store

// ListAnnouncements implements announce.Store.
func (m *Announcements) ListAnnouncements(context.Context) ([]announce.Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]announce.Record, 0, len(m.notices))
	for _, r := range m.notices {
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b announce.Record) int { return cmp.Compare(a.ID, b.ID) })
	return out, nil
}

// InsertAnnouncement implements announce.Store.
func (m *Announcements) InsertAnnouncement(_ context.Context, r announce.Record) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.notices[r.ID] = r
	return nil
}

// UpdateAnnouncement implements announce.Store.
func (m *Announcements) UpdateAnnouncement(_ context.Context, r announce.Record, prev int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if old, ok := m.notices[r.ID]; !ok || old.Version != prev {
		return announce.ErrVersionConflict
	}
	m.notices[r.ID] = r
	return nil
}
