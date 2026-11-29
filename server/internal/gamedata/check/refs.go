package check

import (
	"fmt"
	"sort"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
)

const chk001 = "CFG-CHK-001"

// index maps table -> key field -> value -> present.
type index map[string]map[string]map[string]bool

func (ix index) has(table, key, v string) bool { return ix[table][key][v] }

func (c *Context) buildIndex() index {
	ix := index{}
	for _, name := range c.Snap.Tables() {
		m := map[string]map[string]bool{}
		for _, r := range c.Snap.TableRows(name) {
			for k, v := range r.Data {
				s, ok := v.(string)
				if !ok {
					continue
				}
				if m[k] == nil {
					m[k] = map[string]bool{}
				}
				m[k][s] = true
			}
		}
		ix[name] = m
	}
	return ix
}

// checkRefs is CFG-CHK-001 (data/README.md §6): object references by id or
// x-target-key, parameter references outside param-only tables (those are
// CFG-CHK-016) and column references. A reference into a table that has a
// schema but no data yet warns in development (its domain is entered in a
// later phase) and blocks at publication. ID uniqueness is checked while
// loading and joins this line from the build issues.
func checkRefs(c *Context) []Finding {
	ix := c.buildIndex()
	var out []Finding
	empty := map[string]bool{} // table|field|target already warned
	for _, name := range c.Snap.Tables() {
		tb, ok := c.Schemas.Table(name)
		if !ok {
			continue
		}
		for _, r := range c.Snap.TableRows(name) {
			for _, ref := range tb.Refs(r.Data) {
				switch ref.Kind {
				case schema.RefObject:
					out = append(out, c.objectRef(ix, empty, name, r, ref)...)
				case schema.RefColumn:
					out = append(out, c.columnRef(r, ref)...)
				}
			}
		}
	}
	out = append(out, c.paramRefs(chk001, false)...)
	out = append(out, c.questCycles()...)
	return out
}

func (c *Context) objectRef(ix index, warned map[string]bool, table string, r gamedata.Row, ref schema.Ref) []Finding {
	if _, ok := c.Schemas.Table(ref.Target); !ok {
		return nil // target without a schema (monster/behaviors): see Pending
	}
	key := ref.TargetKey
	if key == "" {
		key = "id"
	}
	if !c.loaded(ref.Target) {
		k := table + "|" + ref.Field + "|" + ref.Target
		if warned[k] {
			return nil
		}
		warned[k] = true
		f := fail(chk001, r, ref.Path, "references %s, which has no data yet (checked when that domain is entered)", ref.Target)
		f.Row, f.Blocking = "", c.Release
		return []Finding{f}
	}
	if ix.has(ref.Target, key, ref.Value) {
		return nil
	}
	if other := ix.ownerOf(ref.Value, ref.Target); other != "" {
		return []Finding{fail(chk001, r, ref.Path, "type mismatch: %q is a %s object, field wants %s", ref.Value, other, ref.Target)}
	}
	return []Finding{fail(chk001, r, ref.Path, "%q not found in %s (by %s)", ref.Value, ref.Target, key)}
}

func (ix index) ownerOf(v, except string) string {
	var names []string
	for name := range ix {
		if name != except && ix[name]["id"][v] {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		return ""
	}
	return strings.Join(names, ", ")
}

// columnRef checks col:<domain>/<table>/<field>: the table has a schema, the
// field is one of its columns, and for xxx_ref fields the suffix types agree.
func (c *Context) columnRef(r gamedata.Row, ref schema.Ref) []Finding {
	body := strings.TrimPrefix(ref.Value, schema.ColumnPrefix)
	i := strings.LastIndex(body, "/")
	if i < 0 {
		return []Finding{fail(chk001, r, ref.Path, "%q is not col:<domain>/<table>/<field>", ref.Value)}
	}
	table, field := body[:i], body[i+1:]
	tb, ok := c.Schemas.Table(table)
	if !ok {
		return []Finding{fail(chk001, r, ref.Path, "column reference %q: no table %s", ref.Value, table)}
	}
	if !tb.HasColumn(field) {
		return []Finding{fail(chk001, r, ref.Path, "column reference %q: %s has no field %s", ref.Value, table, field)}
	}
	// Only xxx_ref fields name the referenced quantity; a plain field holding a
	// column reference (salvage_rules.slot_weight) is typed by its target.
	want, got := schema.SuffixType(ref.Field), schema.SuffixType(field)
	if strings.HasSuffix(ref.Field, "_ref") && want != "" && got != "" && !sameType(want, got) {
		return []Finding{fail(chk001, r, ref.Path, "column reference %q: type %s, field wants %s", ref.Value, got, want)}
	}
	return nil
}

func sameType(a, b string) bool {
	norm := func(s string) string {
		switch s {
		case "_ttl":
			return "_ms"
		case "_ratio_fp":
			return "_fp"
		case "_mm_per_s":
			return "_mm_s"
		}
		return s
	}
	return norm(a) == norm(b)
}

// paramRefs resolves every parameter reference (data/README.md §6 step 2):
// the set exists and is not deprecated, the key exists, and the parameter
// type matches the field's suffix type. paramOnly selects the param-only
// tables (CFG-CHK-016) or the others (CFG-CHK-001).
func (c *Context) paramRefs(id string, paramOnly bool) []Finding {
	var out []Finding
	for _, u := range c.Snap.ParamUses() {
		tb, ok := c.Schemas.Table(u.Table)
		if !ok || tb.ParamOnly() != paramOnly {
			continue
		}
		r := gamedata.Row{File: u.File, Data: map[string]any{"id": u.Row}}
		if msg := c.paramProblem(u); msg != "" {
			out = append(out, fail(id, r, u.Path, "%s: %s", u.Ref, msg))
		}
	}
	return out
}

func (c *Context) paramProblem(u gamedata.ParamUse) string {
	set, key, err := gamedata.SplitParamRef(u.Ref)
	if err != nil {
		return err.Error()
	}
	ps, ok := c.Snap.ParamSet(set)
	if !ok {
		return fmt.Sprintf("parameter set %s not found", set)
	}
	if ps.Status == "deprecated" {
		return fmt.Sprintf("parameter set %s is deprecated", set)
	}
	p, ok := ps.Params[key]
	if !ok {
		return fmt.Sprintf("parameter %s not in %s", key, set)
	}
	if want := schema.SuffixType(u.Field); want != "" && !sameType(want, p.Type) {
		return fmt.Sprintf("parameter type %s, field %s wants %s", p.Type, u.Field, want)
	}
	return ""
}
