package schema

import (
	"fmt"
	"sort"
	"strings"
)

// suffixRule lists the common types a field with this suffix may use
// (data/schema/_common/types.schema.yaml header). Longer suffixes first.
type suffixRule struct {
	suffix    string
	defs      []string
	enumOK    bool // an inline enum/const is also accepted
	intOK     bool // an inline integer (numeric business key such as node_id) is accepted
	itemsOnly bool // the defs apply to array items (…_ids)
}

var suffixRules = []suffixRule{
	{suffix: "_mm_per_s", defs: []string{"mm_s"}}, // speed in mm/s (DEC-2026-107: skills.projectile_speed_mm_per_s)
	{suffix: "_per_s", defs: []string{"per_s"}},   // rate, times per second (DEC-2026-107)
	{suffix: "_bytes", defs: []string{"bytes"}},   // DEC-2026-107
	{suffix: "_hz", defs: []string{"hz"}},         // DEC-2026-107
	{suffix: "_ratio_fp", defs: []string{"fp"}},
	{suffix: "_mm_s", defs: []string{"mm_s"}},
	{suffix: "_ids", defs: []string{"object_id", "code_id", "resource_id", "quality_id", "object_ids", "code_ids"}, enumOK: true, itemsOnly: true},
	{suffix: "_ttl", defs: []string{"ttl", "ms"}},
	{suffix: "_ms", defs: []string{"ms"}},
	{suffix: "_min", defs: []string{"min"}},
	{suffix: "_bps", defs: []string{"bps", "bps_wide", "bps_signed"}},
	{suffix: "_weight", defs: []string{"weight"}},
	{suffix: "_count", defs: []string{"count"}},
	{suffix: "_amount", defs: []string{"amount"}, enumOK: true}, // document constants such as forfeit_amount=ALL
	{suffix: "_fp", defs: []string{"fp"}},
	{suffix: "_key", defs: []string{"key"}},
	{suffix: "_ref", defs: []string{"param_ref", "col_ref", "object_ref", "object_id", "code_id", "state_machine_ref"}, enumOK: true},
	{suffix: "_id", defs: []string{"object_id", "code_id", "resource_id", "quality_id", "budget_code"}, enumOK: true, intOK: true},
	{suffix: "_s", defs: []string{"s"}},
	{suffix: "_h", defs: []string{"h"}},
	{suffix: "_d", defs: []string{"d"}},
	{suffix: "_m", defs: []string{"m", "m_continuous"}},
}

// timeSuffixes name the same quantity in different units; one base name may
// carry only one of them (06_data/04§4).
var timeSuffixes = []string{"_ttl", "_ms", "_min", "_s", "_h", "_d"}

// lintSchema returns the repository-rule violations of one table schema.
func lintSchema(raw map[string]any) []string {
	var out []string
	walkSchema(raw, "", func(path string, props map[string]any) {
		out = append(out, lintProperties(path, props)...)
	})
	sort.Strings(out)
	return out
}

// walkSchema calls visit for every "properties" map in the schema tree.
func walkSchema(node any, path string, visit func(string, map[string]any)) {
	m, ok := node.(map[string]any)
	if !ok {
		return
	}
	if props, ok := m["properties"].(map[string]any); ok {
		visit(path, props)
		for name, p := range props {
			walkSchema(p, joinPath(path, name), visit)
		}
	}
	for _, key := range []string{"items", "additionalProperties"} {
		walkSchema(m[key], joinPath(path, key), visit)
	}
	for _, key := range []string{"oneOf", "anyOf", "allOf"} {
		if alts, ok := m[key].([]any); ok {
			for i, a := range alts {
				walkSchema(a, joinPath(path, fmt.Sprintf("%s[%d]", key, i)), visit)
			}
		}
	}
}

func lintProperties(path string, props map[string]any) []string {
	var out []string
	bases := map[string]string{}
	for _, name := range sortedKeys(props) {
		sch, _ := props[name].(map[string]any)
		if msg := lintField(name, sch); msg != "" {
			out = append(out, fmt.Sprintf("%s: %s", joinPath(path, name), msg))
		}
		for _, suf := range timeSuffixes {
			if strings.HasSuffix(name, "_per_s") {
				break // a rate, not a duration
			}
			if base, ok := strings.CutSuffix(name, suf); ok && base != "" {
				if other, dup := bases[base]; dup {
					out = append(out, fmt.Sprintf("%s: %s and %s give the same quantity in two units", path, other, name))
				}
				bases[base] = name
				break
			}
		}
	}
	return out
}

func lintField(name string, sch map[string]any) string {
	if strings.Contains(name, "formula") && !strings.HasSuffix(name, "formula_version") {
		if !usesDef(sch, []string{"formula"}, false) {
			return "a formula field must use types#/$defs/formula (formula ID and rounding)"
		}
		return ""
	}
	for _, r := range suffixRules {
		if !strings.HasSuffix(name, r.suffix) || name == r.suffix[1:] {
			continue
		}
		if matchesRule(r, sch) {
			return ""
		}
		return fmt.Sprintf("a %s field must use one of types#/$defs/{%s}", r.suffix, strings.Join(r.defs, ","))
	}
	return ""
}

// matchesRule reports whether a field schema satisfies a suffix rule: the
// common type itself (or a column reference, data/README.md §6, which
// resolves to a value of the same type), an allowed inline enum or integer,
// a list whose items satisfy the rule, or a group whose members satisfy it
// (members with a suffix of their own are checked under their own name).
func matchesRule(r suffixRule, sch map[string]any) bool {
	if sch == nil {
		return false
	}
	if (r.enumOK && hasEnum(sch)) || (r.intOK && sch["type"] == "integer") {
		return true
	}
	if usesDef(sch, append([]string{"col_ref"}, r.defs...), r.itemsOnly) {
		return true
	}
	if items, ok := sch["items"].(map[string]any); ok && sch["type"] == "array" {
		return matchesRule(r, items)
	}
	props, ok := sch["properties"].(map[string]any)
	if !ok || len(props) == 0 {
		return false
	}
	for name, p := range props {
		pm, _ := p.(map[string]any)
		if !hasOwnSuffix(name) && !matchesRule(r, pm) {
			return false
		}
	}
	return true
}

func hasOwnSuffix(name string) bool {
	if strings.Contains(name, "formula") {
		return true
	}
	for _, r := range suffixRules {
		if strings.HasSuffix(name, r.suffix) && name != r.suffix[1:] {
			return true
		}
	}
	return false
}

// usesDef reports whether sch (or every oneOf/anyOf alternative, or its
// items for array fields) refers to one of the common defs.
func usesDef(sch map[string]any, defs []string, itemsToo bool) bool {
	if sch == nil {
		return false
	}
	if refDef(sch) != "" && contains(defs, refDef(sch)) {
		return true
	}
	if itemsToo {
		if items, ok := sch["items"].(map[string]any); ok && (usesDef(items, defs, false) || hasEnum(items)) {
			return true
		}
	}
	for _, key := range []string{"oneOf", "anyOf"} {
		alts, ok := sch[key].([]any)
		if !ok || len(alts) == 0 {
			continue
		}
		all := true
		for _, a := range alts {
			am, _ := a.(map[string]any)
			if !usesDef(am, defs, itemsToo) && !hasEnum(am) && am["type"] != "null" {
				all = false
			}
		}
		if all {
			return true
		}
	}
	return false
}

func refDef(sch map[string]any) string {
	ref, _ := sch["$ref"].(string)
	_, def, ok := strings.Cut(ref, "#/$defs/")
	if !ok || !strings.Contains(ref, "types.schema.yaml") {
		return ""
	}
	return def
}

func hasEnum(sch map[string]any) bool {
	if sch == nil {
		return false
	}
	_, e := sch["enum"]
	_, c := sch["const"]
	return e || c
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func joinPath(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}
