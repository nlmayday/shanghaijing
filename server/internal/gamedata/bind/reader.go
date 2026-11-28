package bind

import (
	"errors"
	"fmt"
	"strings"
)

// oneRow returns the single active row of a rules table.
func oneRow(src Source, table string) (map[string]any, error) {
	rows := src.ActiveRows(table)
	if len(rows) != 1 {
		return nil, fmt.Errorf("%s: want one active row, have %d", table, len(rows))
	}
	return rows[0], nil
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

// rowReader reads fields and parameter references of one row, collecting the
// first error so a binder reads straight through and checks once.
type rowReader struct {
	res Resolver
	row map[string]any
	err error
}

func (r *rowReader) fail(err error) {
	if r.err == nil {
		r.err = err
	}
}

// at walks nested mappings of the row.
func (r *rowReader) at(path ...string) any {
	var cur any = r.row
	for _, k := range path {
		m := asMap(cur)
		if m == nil {
			r.fail(fmt.Errorf("%s: not a mapping", strings.Join(path, ".")))
			return nil
		}
		cur = m[k]
	}
	return cur
}

func (r *rowReader) str(path ...string) string {
	s := asString(r.at(path...))
	if s == "" {
		r.fail(fmt.Errorf("%s: missing", strings.Join(path, ".")))
	}
	return s
}

func (r *rowReader) list(path ...string) []any { return asList(r.at(path...)) }

func (r *rowReader) refStr(path ...string) string { return r.str(path...) }

// ref resolves the integer parameter a row field refers to.
func (r *rowReader) ref(path ...string) int64 { return r.intRef(r.refStr(path...)) }

func (r *rowReader) intRef(ref string) int64 {
	v, err := r.res.Int(ref)
	if err != nil {
		r.fail(err)
	}
	return v
}

func (r *rowReader) value(ref string) any {
	v, err := r.res.Value(ref)
	if err != nil {
		r.fail(err)
	}
	return v
}

// mapEntry reads one key of a map-valued parameter.
func (r *rowReader) mapEntry(ref, key string) int64 {
	v, ok := asMap(r.value(ref))[key].(int64)
	if !ok {
		r.fail(fmt.Errorf("%s: no integer entry %q", ref, key))
	}
	return v
}

// setOf returns the parameter set ID a row reference points into.
func (r *rowReader) setOf(path ...string) string {
	m := paramRef.FindStringSubmatch(r.refStr(path...))
	if m == nil {
		r.fail(errors.New(strings.Join(path, ".") + ": not a parameter reference"))
		return ""
	}
	return m[1]
}

// param reads a parameter by key from a set (parameters the row has no field for).
func (r *rowReader) param(set, key string) int64 { return r.intRef("param:" + set + "/" + key) }
