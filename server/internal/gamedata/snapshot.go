// Package gamedata loads data/config into read-only snapshots (P0-D05;
// 06_data/04§1, §13, §14; data/README.md). A load parses and validates every
// file, runs the registered validators, and only then builds a snapshot; any
// failure rejects the whole load. Store swaps snapshots atomically and keeps
// the previous one for rollback.
package gamedata

import (
	"sort"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
)

// Snapshot is one immutable, fully validated view of data/config. Its
// accessors return copies, so callers cannot change it.
type Snapshot struct {
	identity  Identity
	tables    map[string]*tableData
	paramSets map[string]ParamSet
	paramUses []ParamUse
	drafts    int
}

// Identity is the snapshot identity of data/README.md §7.
type Identity struct {
	ConfigVersion string   `json:"config_version"`
	ConfigHash    string   `json:"config_hash"`
	EffectiveAt   string   `json:"effective_at"`
	ChangeID      string   `json:"change_id"`
	ValidationID  string   `json:"validation_id"`
	ApprovalIDs   []string `json:"approval_ids"`
	// ChangeLevels lists the change levels C0–C4 of the release (DEC-2026-081).
	ChangeLevels []string `json:"change_levels"`
	// Release is true when data/config/release.yaml was present.
	Release bool `json:"release"`
}

type tableData struct {
	hash     string
	files    []string // config-relative paths, in merge order
	rows     []map[string]any
	rowFiles []string // file of each row
}

// ParamSet is one parameter set file (data/README.md §6).
type ParamSet struct {
	ID      string
	File    string
	Status  string
	Sources []string
	Params  map[string]Param
}

// Param is one parameter: its suffix type and value (scalar, list or map).
type Param struct {
	Type  string
	Value any
}

// Identity returns the snapshot identity.
func (s *Snapshot) Identity() Identity {
	id := s.identity
	id.ApprovalIDs = append([]string(nil), s.identity.ApprovalIDs...)
	return id
}

// Hash is config_hash: 64 lowercase hex digits.
func (s *Snapshot) Hash() string { return s.identity.ConfigHash }

// Version is config_version.
func (s *Snapshot) Version() string { return s.identity.ConfigVersion }

// EffectiveAt is the RFC 3339 UTC effective time.
func (s *Snapshot) EffectiveAt() string { return s.identity.EffectiveAt }

// Tables lists the loaded table names, sorted.
func (s *Snapshot) Tables() []string {
	names := make([]string, 0, len(s.tables))
	for n := range s.tables {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// TableHash returns the hash of one table, or "" if it is not loaded.
func (s *Snapshot) TableHash(table string) string {
	if t, ok := s.tables[table]; ok {
		return t.hash
	}
	return ""
}

// TableFiles lists the config-relative files a table came from.
func (s *Snapshot) TableFiles(table string) []string {
	if t, ok := s.tables[table]; ok {
		return append([]string(nil), t.files...)
	}
	return nil
}

// Rows returns a deep copy of a table's rows, defaults applied, drafts
// included (they take part in reference checks; data/README.md §4).
func (s *Snapshot) Rows(table string) []map[string]any {
	t, ok := s.tables[table]
	if !ok {
		return nil
	}
	out := make([]map[string]any, len(t.rows))
	for i, r := range t.rows {
		out[i] = deepCopy(r).(map[string]any)
	}
	return out
}

// ActiveRows is Rows without draft, disabled and deprecated objects: the
// runtime set (data/README.md §4).
func (s *Snapshot) ActiveRows(table string) []map[string]any {
	all := s.Rows(table)
	out := all[:0]
	for _, r := range all {
		if r["status"] == "active" {
			out = append(out, r)
		}
	}
	return out
}

// DraftCount is the number of draft objects across all tables.
func (s *Snapshot) DraftCount() int { return s.drafts }

// ParamSet returns a deep copy of a parameter set.
func (s *Snapshot) ParamSet(id string) (ParamSet, bool) {
	ps, ok := s.paramSets[id]
	if !ok {
		return ParamSet{}, false
	}
	cp := ps
	cp.Sources = append([]string(nil), ps.Sources...)
	cp.Params = make(map[string]Param, len(ps.Params))
	for k, p := range ps.Params {
		cp.Params[k] = Param{Type: p.Type, Value: deepCopy(p.Value)}
	}
	return cp, true
}

// ParamSetIDs lists the loaded parameter sets, sorted.
func (s *Snapshot) ParamSetIDs() []string {
	ids := make([]string, 0, len(s.paramSets))
	for id := range s.paramSets {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func deepCopy(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = deepCopy(e)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = deepCopy(e)
		}
		return out
	case string, bool, int64, yamlx.Decimal, nil:
		return x
	default:
		return x
	}
}
