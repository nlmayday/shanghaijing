package bind

import (
	"fmt"
	"regexp"
)

// paramRef is the parameter reference grammar of data/README.md §6.
var paramRef = regexp.MustCompile(`^param:([A-Z][A-Z0-9]*(?:-[A-Z0-9]+)*-V[1-9][0-9]*)/([a-z][a-z0-9_]*(?:\.[a-z][a-z0-9_]*)*)$`)

// Resolver reads the values behind parameter references.
type Resolver struct{ Src Source }

// Value returns the raw value behind ref (scalar, list or map).
func (r Resolver) Value(ref string) (any, error) {
	m := paramRef.FindStringSubmatch(ref)
	if m == nil {
		return nil, fmt.Errorf("not a parameter reference: %q", ref)
	}
	ps, ok := r.Src.ParamSet(m[1])
	if !ok {
		return nil, fmt.Errorf("%s: parameter set %s not loaded", ref, m[1])
	}
	if ps.Status == "deprecated" {
		return nil, fmt.Errorf("%s: parameter set %s is deprecated", ref, m[1])
	}
	p, ok := ps.Params[m[2]]
	if !ok {
		return nil, fmt.Errorf("%s: parameter %s not in %s", ref, m[2], m[1])
	}
	return p.Value, nil
}

// Int resolves a scalar integer parameter.
func (r Resolver) Int(ref string) (int64, error) {
	v, err := r.Value(ref)
	if err != nil {
		return 0, err
	}
	n, ok := v.(int64)
	if !ok {
		return 0, fmt.Errorf("%s: want an integer, got %T", ref, v)
	}
	return n, nil
}

// Ints resolves a list-of-integers parameter.
func (r Resolver) Ints(ref string) ([]int64, error) {
	v, err := r.Value(ref)
	if err != nil {
		return nil, err
	}
	items, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("%s: want a list, got %T", ref, v)
	}
	out := make([]int64, len(items))
	for i, it := range items {
		n, ok := it.(int64)
		if !ok {
			return nil, fmt.Errorf("%s[%d]: want an integer, got %T", ref, i, it)
		}
		out[i] = n
	}
	return out, nil
}
