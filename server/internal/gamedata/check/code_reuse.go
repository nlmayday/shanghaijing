package check

import (
	"fmt"
	"slices"
	"strings"
)

// CFG-X-CODE-REUSE (ISS-401, 总指挥 2026-12-30): a table schema whose code
// list has no design values reuses existing enums wherever one fits. The
// schema names, per field, where each reused code comes from
// (x-code-sources: code -> "<table>#<field>" of another schema enum, or
// "proto:<Enum>" for a protocol enum, verified by a formal test against the
// generated code) and which codes are newly made (x-new-codes). Every value of
// the field's enum is one or the other; a reused code must be in its source
// enum; a new code must not already be a value of some other table's enum.

const protoSource = "proto:"

// codeReuse checks one field's enum against its sources and new codes.
// lookup reads another table's enum; elsewhere finds a code in any other
// table's enum.
func codeReuse(table, field string, enum []string, sources map[string]string, newCodes []string,
	lookup func(table, field string) ([]string, bool), elsewhere func(code string) (string, bool)) []string {
	var errs []string
	add := func(format string, args ...any) {
		errs = append(errs, fmt.Sprintf("%s.%s: ", table, field)+fmt.Sprintf(format, args...))
	}
	for _, code := range sortedKeys(sources) {
		src := sources[code]
		if !slices.Contains(enum, code) {
			add("x-code-sources names %s, which is not in the enum", code)
		}
		if strings.HasPrefix(src, protoSource) {
			continue
		}
		tf := strings.SplitN(src, "#", 2)
		if len(tf) != 2 {
			add("source %q of %s is not <table>#<field> or proto:<Enum>", src, code)
			continue
		}
		vals, ok := lookup(tf[0], tf[1])
		switch {
		case !ok:
			add("source %s of %s has no enum", src, code)
		case !slices.Contains(vals, code):
			add("source %s does not hold %s", src, code)
		}
	}
	for _, code := range newCodes {
		if !slices.Contains(enum, code) {
			add("x-new-codes names %s, which is not in the enum", code)
		}
		if _, ok := sources[code]; ok {
			add("%s is both reused and new", code)
		}
		if where, ok := elsewhere(code); ok {
			add("new code %s already exists in %s: reuse it", code, where)
		}
	}
	for _, code := range enum {
		if _, ok := sources[code]; !ok && !slices.Contains(newCodes, code) {
			add("%s has no source in x-code-sources and is not in x-new-codes", code)
		}
	}
	return errs
}

func checkCodeReuse(c *Context) []Finding {
	var out []Finding
	for _, name := range c.Schemas.TableNames() {
		tb, _ := c.Schemas.Table(name)
		srcs, _ := tb.Extension("x-code-sources").(map[string]any)
		news, _ := tb.Extension("x-new-codes").(map[string]any)
		if srcs == nil && news == nil {
			continue
		}
		lookup := func(table, field string) ([]string, bool) {
			t, ok := c.Schemas.Table(table)
			if !ok {
				return nil, false
			}
			return t.Enum(field)
		}
		elsewhere := func(code string) (string, bool) { return c.enumHolding(name, code) }
		fields := sortedKeys(srcs)
		for _, f := range sortedKeys(news) {
			if !slices.Contains(fields, f) {
				fields = append(fields, f)
			}
		}
		for _, field := range fields {
			enum, ok := tb.Enum(field)
			if !ok {
				out = append(out, failTable(ExtraCodeReuse, name, "%s: field %s has no enum", name, field))
				continue
			}
			m := map[string]string{}
			if fm, ok := srcs[field].(map[string]any); ok {
				for k, v := range fm {
					m[k], _ = v.(string)
				}
			}
			for _, e := range codeReuse(name, field, enum, m, strs(list(news, field)), lookup, elsewhere) {
				out = append(out, failTable(ExtraCodeReuse, name, "%s", e))
			}
		}
	}
	return out
}

// enumHolding finds code in the enum of a table other than own.
func (c *Context) enumHolding(own, code string) (string, bool) {
	for _, name := range c.Schemas.TableNames() {
		if name == own {
			continue
		}
		tb, _ := c.Schemas.Table(name)
		where := ""
		tb.AllEnums(func(field string, values []string) {
			if where == "" && slices.Contains(values, code) {
				where = name + "#" + field
			}
		})
		if where != "" {
			return where, true
		}
	}
	return "", false
}
