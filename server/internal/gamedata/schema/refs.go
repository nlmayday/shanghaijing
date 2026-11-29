package schema

import (
	"fmt"
	"sort"
	"strings"
)

// RefKind classifies a reference found in a row (data/README.md §6).
type RefKind string

// Reference kinds.
const (
	RefObject       RefKind = "object" // _id/_ids or an object _ref with x-target
	RefParam        RefKind = "param"  // param:<set>/<key>
	RefColumn       RefKind = "column" // col:<domain>/<table>/<field>
	RefStateMachine RefKind = "state"  // state_machine_ref, resolved against the state-machine list
	// RefMap is a map point or area ID (x-map-ref: <object kind>), resolved
	// in the map source of the row's map_id (data/maps/README.md §6).
	RefMap RefKind = "map"
)

// Prefixes of parameter and column references.
const (
	ParamPrefix  = "param:"
	ColumnPrefix = "col:"
)

// Ref is one reference value inside a row.
type Ref struct {
	Path      string // JSON pointer inside the row
	Field     string // name of the property holding it (for list items and map values: the list or map)
	Kind      RefKind
	Target    string // x-target (object references)
	TargetKey string // x-target-key: resolve by this field instead of id
	Value     string
}

// Refs lists every reference in a row, sorted by path. Object references
// come from x-target; parameter and column references are strings with the
// param: and col: prefixes (the schema patterns guarantee their syntax);
// state-machine references are fields typed state_machine_ref.
func (t *Table) Refs(row map[string]any) []Ref {
	var out []Ref
	walkRefs(t.raw, row, "", "", &out)
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func walkRefs(sch map[string]any, v any, at, field string, out *[]Ref) {
	switch x := v.(type) {
	case string:
		*out = append(*out, stringRef(sch, x, at, field)...)
	case []any:
		items, _ := sch["items"].(map[string]any)
		target, key := targetOf(sch)
		mapKind := mapKindOf(sch)
		for i, e := range x {
			p := fmt.Sprintf("%s/%d", at, i)
			if s, ok := e.(string); ok && mapKind != "" {
				*out = append(*out, Ref{Path: p, Field: field, Kind: RefMap, Target: mapKind, Value: s})
				continue
			}
			if s, ok := e.(string); ok && target != "" && !hasPrefix(s) {
				*out = append(*out, Ref{Path: p, Field: field, Kind: RefObject, Target: target, TargetKey: key, Value: s})
				continue
			}
			walkRefs(items, e, p, field, out)
		}
	case map[string]any:
		props, _ := sch["properties"].(map[string]any)
		addl, _ := sch["additionalProperties"].(map[string]any)
		for _, k := range sortedKeys(x) {
			sub, ok := props[k].(map[string]any)
			name := k
			if !ok {
				sub, name = addl, field
				if name == "" {
					name = k
				}
			}
			walkRefs(sub, x[k], at+"/"+k, name, out)
		}
	}
}

func stringRef(sch map[string]any, s, at, field string) []Ref {
	switch {
	case strings.HasPrefix(s, ParamPrefix):
		return []Ref{{Path: at, Field: field, Kind: RefParam, Value: s}}
	case strings.HasPrefix(s, ColumnPrefix):
		return []Ref{{Path: at, Field: field, Kind: RefColumn, Value: s}}
	}
	if sch == nil {
		return nil
	}
	if kind := mapKindOf(sch); kind != "" {
		return []Ref{{Path: at, Field: field, Kind: RefMap, Target: kind, Value: s}}
	}
	if target, key := targetOf(sch); target != "" {
		return []Ref{{Path: at, Field: field, Kind: RefObject, Target: target, TargetKey: key, Value: s}}
	}
	if anyDef(sch, "state_machine_ref") || field == "state_machine_ref" {
		return []Ref{{Path: at, Field: field, Kind: RefStateMachine, Value: s}}
	}
	return nil
}

func hasPrefix(s string) bool {
	return strings.HasPrefix(s, ParamPrefix) || strings.HasPrefix(s, ColumnPrefix)
}

func targetOf(sch map[string]any) (string, string) {
	if sch == nil {
		return "", ""
	}
	target, _ := sch["x-target"].(string)
	key, _ := sch["x-target-key"].(string)
	return target, key
}

// mapKindOf returns the x-map-ref object kind of a field schema, or "".
func mapKindOf(sch map[string]any) string {
	if sch == nil {
		return ""
	}
	k, _ := sch["x-map-ref"].(string)
	return k
}

// anyDef reports whether sch or one of its oneOf/anyOf alternatives refers
// to the common def.
func anyDef(sch map[string]any, def string) bool {
	if refDef(sch) == def {
		return true
	}
	for _, k := range []string{"oneOf", "anyOf"} {
		alts, _ := sch[k].([]any)
		for _, a := range alts {
			if am, ok := a.(map[string]any); ok && refDef(am) == def {
				return true
			}
		}
	}
	return false
}

// SuffixType returns the suffix type (data/README.md §5) a field carries,
// ignoring a trailing _ref: window_ms_ref → _ms, cap_ref → "".
func SuffixType(name string) string {
	base := strings.TrimSuffix(name, "_ref")
	for _, r := range suffixRules {
		if r.suffix == "_ref" {
			continue
		}
		if strings.HasSuffix(base, r.suffix) && base != r.suffix[1:] {
			return r.suffix
		}
	}
	return ""
}

// HasColumn reports whether a row of the table may carry the top-level field
// (metadata keys included).
func (t *Table) HasColumn(name string) bool {
	if contains(t.metaKeys, name) {
		return true
	}
	props, _ := t.raw["properties"].(map[string]any)
	_, ok := props[name]
	return ok
}

// ColumnType returns the suffix type of a top-level column, or "".
func (t *Table) ColumnType(name string) string { return SuffixType(name) }

// NumericLiterals lists the paths of numeric literals in a row of a
// param-only table (CFG-CHK-016); nil for other tables.
func (t *Table) NumericLiterals(row map[string]any) []string {
	if !t.paramOnly {
		return nil
	}
	return t.numericLiterals(row)
}
