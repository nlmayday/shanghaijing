package attr

// StatIndex is a stat's ordinal in AllStats(). The combat hot path reads
// panels as fixed-length arrays indexed by it (docs/architecture/
// combat-and-items.md §3, performance note). Appending a stat to the
// dictionary appends an ordinal; existing ordinals never move.
type StatIndex uint8

// NumStats is the number of stats in the dictionary (02_requirements/05 §2.1).
const NumStats = 31

var statIndex = func() map[StatID]StatIndex {
	m := make(map[StatID]StatIndex, NumStats)
	for i, s := range AllStats() {
		m[s] = StatIndex(i)
	}
	return m
}()

// Index returns the stat's ordinal, or false for an unknown stat.
func (s StatID) Index() (StatIndex, bool) {
	i, ok := statIndex[s]
	return i, ok
}

// ID returns the stat for an ordinal, or "" when out of range.
func (i StatIndex) ID() StatID {
	stats := AllStats()
	if int(i) >= len(stats) {
		return ""
	}
	return stats[i]
}

// Snapshot is the hot-path view of a panel: effective values by stat ordinal.
// Conditional sources (rule A4) are kept aside and folded in at settlement by
// ApplyConditions with the tags that hold at that moment.
type Snapshot struct {
	PanelVersion uint64
	Layer        Layer
	Values       [NumStats]int64
	Conditional  []Source
	// MoveSpeedCap is the resolved MOVE_SPEED cap of the layer
	// (cap.move_speed.*), 0 when the panel carries no cap table. The
	// effective move speed is capped by it after the bonus (DEC-2026-129①).
	MoveSpeedCap int64
	state        *aggState // set by Aggregate; read by ApplyConditions
}

// Get returns the effective value of a stat.
func (s Snapshot) Get(stat StatID) (int64, bool) {
	i, ok := stat.Index()
	if !ok {
		return 0, false
	}
	return s.Values[i], true
}

// Aggregated is the output of one aggregation: the detailed panel (character
// page, test range, audit) and the snapshot (settlement), same version.
type Aggregated struct {
	Panel    Panel
	Snapshot Snapshot
}

// ProviderKind names the source providers of architecture §3.
type ProviderKind string

const (
	ProviderRealm       ProviderKind = "realm"       // realm node and class bare stats
	ProviderEquipment   ProviderKind = "equipment"   // one worn equipment instance
	ProviderEnhancement ProviderKind = "enhancement" // enhancement increments
	ProviderSetBonus    ProviderKind = "set_bonus"   // set piece-count effects
	ProviderSoul        ProviderKind = "soul"        // equipped soul passives and affinity tier
	ProviderEffect      ProviderKind = "effect"      // buffs and debuffs on the entity
	ProviderScene       ProviderKind = "scene"       // scene modifiers, conditional
)

// AllProviderKinds lists every provider kind.
func AllProviderKinds() []ProviderKind {
	return []ProviderKind{
		ProviderRealm, ProviderEquipment, ProviderEnhancement, ProviderSetBonus,
		ProviderSoul, ProviderEffect, ProviderScene,
	}
}

// ProviderKey identifies one provider on an entity, e.g. the equipment in a
// slot. The kernel replaces a provider by key and marks the panel dirty.
type ProviderKey struct {
	Kind ProviderKind
	ID   string
}

// SourceProvider yields attribute sources. Providers never add to a panel;
// the kernel collects all providers and re-aggregates (rule A1). B-line
// packages supply providers for realm, equipment, enhancement, sets and
// souls; the A-line kernel supplies effect and scene providers.
type SourceProvider interface {
	ProviderKey() ProviderKey
	// AppendSources appends this provider's sources to dst and returns it.
	AppendSources(dst []Source) ([]Source, error)
}
