package schema

import (
	"fmt"
	"slices"
)

// WhenViolation is a field that breaks its x-when declaration.
type WhenViolation struct {
	Path    string
	Message string
}

// WhenViolations checks the type-conditional fields of a row (06_data/04§10
// last paragraph): a property declared `x-when: {<discriminator>: [values]}`
// is required when the discriminator has one of the values and must be
// absent otherwise. Nested objects and list items are checked against their
// own properties.
func (t *Table) WhenViolations(row map[string]any) []WhenViolation {
	return whenWalk(t.raw, row, "")
}

func whenWalk(sch, obj map[string]any, at string) []WhenViolation {
	props, _ := sch["properties"].(map[string]any)
	var out []WhenViolation
	for _, name := range sortedKeys(props) {
		pm, _ := props[name].(map[string]any)
		if w, ok := pm["x-when"].(map[string]any); ok {
			out = append(out, whenField(w, obj, name, at)...)
		}
		switch v := obj[name].(type) {
		case map[string]any:
			out = append(out, whenWalk(pm, v, at+"/"+name)...)
		case []any:
			items, _ := pm["items"].(map[string]any)
			for i, e := range v {
				if em, ok := e.(map[string]any); ok && items != nil {
					out = append(out, whenWalk(items, em, fmt.Sprintf("%s/%s/%d", at, name, i))...)
				}
			}
		}
	}
	return out
}

func whenField(w, obj map[string]any, name, at string) []WhenViolation {
	var out []WhenViolation
	present := obj[name] != nil
	for _, disc := range sortedKeys(w) {
		vals, _ := w[disc].([]any)
		cur := obj[disc]
		allowed := slices.Contains(vals, cur)
		switch {
		case allowed && !present:
			out = append(out, WhenViolation{Path: at + "/" + name, Message: fmt.Sprintf("%s is required when %s is %v", name, disc, cur)})
		case !allowed && present:
			out = append(out, WhenViolation{Path: at + "/" + name, Message: fmt.Sprintf("%s is only for %s in %v; this row has %v", name, disc, vals, cur)})
		}
	}
	return out
}

// TypedValues lists the string values in a row whose schema refers to one of
// the common defs (e.g. key, resource_id), with their path and field name.
func (t *Table) TypedValues(row map[string]any, defs ...string) []Ref {
	var out []Ref
	walkTyped(t.raw, row, "", "", defs, &out)
	return out
}

func walkTyped(sch map[string]any, v any, at, field string, defs []string, out *[]Ref) {
	if sch == nil {
		return
	}
	switch x := v.(type) {
	case string:
		for _, d := range defs {
			if anyDef(sch, d) {
				*out = append(*out, Ref{Path: at, Field: field, Kind: RefKind(d), Value: x})
				return
			}
		}
	case []any:
		items, _ := sch["items"].(map[string]any)
		if items == nil && anyDef(sch, "object_ids") {
			return
		}
		for i, e := range x {
			walkTyped(items, e, fmt.Sprintf("%s/%d", at, i), field, defs, out)
		}
	case map[string]any:
		props, _ := sch["properties"].(map[string]any)
		addl, _ := sch["additionalProperties"].(map[string]any)
		for _, k := range sortedKeys(x) {
			sub, ok := props[k].(map[string]any)
			name := k
			if !ok {
				sub, name = addl, field
			}
			walkTyped(sub, x[k], at+"/"+k, name, defs, out)
		}
	}
}
