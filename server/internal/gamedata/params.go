package gamedata

import (
	"fmt"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
)

// Row is one configuration object with the file it came from.
type Row struct {
	File string
	Data map[string]any
}

// ParamUse is one parameter reference in a table row with its resolved
// value (data/README.md §6 step 4): runtime code reads Value, reports show
// Ref. Resolved is false when the reference does not resolve; CFG-CHK-001 and
// CFG-CHK-016 report why.
type ParamUse struct {
	Table    string
	File     string
	Row      string
	Path     string
	Field    string
	Ref      string
	Type     string // the parameter's suffix type
	Value    any
	Resolved bool
}

// TableRows returns deep copies of a table's rows, each with its file.
func (s *Snapshot) TableRows(table string) []Row {
	t, ok := s.tables[table]
	if !ok {
		return nil
	}
	out := make([]Row, len(t.rows))
	for i, r := range t.rows {
		out[i] = Row{File: t.rowFiles[i], Data: deepCopy(r).(map[string]any)}
	}
	return out
}

// WithIdentity returns a copy of the snapshot carrying id (shj-cfg stamps
// validation_id this way). The tables are shared; both stay read-only.
func (s *Snapshot) WithIdentity(id Identity) *Snapshot {
	cp := *s
	cp.identity = id
	cp.identity.ApprovalIDs = append([]string(nil), id.ApprovalIDs...)
	return &cp
}

// ParamUses lists every parameter reference in the tables, in table, row and
// path order. Values are deep copies.
func (s *Snapshot) ParamUses() []ParamUse {
	out := make([]ParamUse, len(s.paramUses))
	for i, u := range s.paramUses {
		u.Value = deepCopy(u.Value)
		out[i] = u
	}
	return out
}

// ResolveParam resolves param:<set>/<key> (data/README.md §6).
func (s *Snapshot) ResolveParam(ref string) (Param, error) {
	set, key, err := SplitParamRef(ref)
	if err != nil {
		return Param{}, err
	}
	ps, ok := s.paramSets[set]
	if !ok {
		return Param{}, fmt.Errorf("parameter set %s not found", set)
	}
	p, ok := ps.Params[key]
	if !ok {
		return Param{}, fmt.Errorf("parameter %s not in set %s", key, set)
	}
	return Param{Type: p.Type, Value: deepCopy(p.Value)}, nil
}

// SplitParamRef splits param:<set>/<key>.
func SplitParamRef(ref string) (set, key string, err error) {
	body, ok := strings.CutPrefix(ref, schema.ParamPrefix)
	if !ok {
		return "", "", fmt.Errorf("%q is not a param: reference", ref)
	}
	set, key, ok = strings.Cut(body, "/")
	if !ok || set == "" || key == "" {
		return "", "", fmt.Errorf("%q is not param:<set>/<key>", ref)
	}
	return set, key, nil
}

func (l *Loader) paramUses(snap *Snapshot) []ParamUse {
	var out []ParamUse
	for _, name := range snap.Tables() {
		tb, ok := l.Schemas.Table(name)
		if !ok {
			continue
		}
		td := snap.tables[name]
		for i, row := range td.rows {
			id, _ := row["id"].(string)
			for _, r := range tb.Refs(row) {
				if r.Kind != schema.RefParam {
					continue
				}
				u := ParamUse{Table: name, File: td.rowFiles[i], Row: id, Path: r.Path, Field: r.Field, Ref: r.Value}
				if p, err := snap.ResolveParam(r.Value); err == nil {
					u.Type, u.Value, u.Resolved = p.Type, p.Value, true
				}
				out = append(out, u)
			}
		}
	}
	return out
}

// EmptyLootProfileID is the explicit empty loot placeholder of P1 (DEC-2026-135②):
// the monsters that use it drop nothing until P2 fills in their loot. The loot
// binding skips the profile and its monsters; CFG-CHK-005 warns on it in
// development and blocks it at publication.
const EmptyLootProfileID = "loot_profile_p1_none"
