package schema

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// paramSetsDir is the directory of parameter-set schemas inside a domain.
const paramSetsDir = "params"

// paramEntryFile holds the per-type parameter entry definitions.
const paramEntryFile = "param_entry.schema.yaml"

var paramSetIDPattern = regexp.MustCompile(`^[A-Z][A-Z0-9]*(-[A-Z0-9]+)*-V[1-9][0-9]*$`)

// paramDefs lists the entry definitions of _common/param_entry.schema.yaml,
// one per suffix type (data/README.md §5, §6).
var paramDefs = map[string]bool{
	"ms": true, "ttl": true, "s": true, "h": true, "d": true, "min": true, "m": true, "mm_s": true,
	"bps": true, "weight": true, "count": true, "amount": true, "fp": true, "ratio_fp": true, "key": true,
	"per_s": true, "hz": true, "bytes": true, // DEC-2026-107
	"id":       true, // stable object reference (_id), ISS-154
	"code_ids": true, // list of machine codes (_ids), QUEST-LIMITS-V1 hud_pin_priority_type_ids (ISS-325①)
}

// ParamSetSchema is the schema of one parameter set,
// data/schema/<domain>/params/<ID>.schema.yaml (data/README.md §6).
type ParamSetSchema struct {
	ID     string
	Domain string
	Keys   []string // declared parameter keys, sorted
	schema *jsonschema.Schema
}

// isParamSetSchemaFile reports whether rel is <domain>/params/<ID>.schema.yaml.
func isParamSetSchemaFile(rel string) bool {
	parts := strings.Split(rel, "/")
	return len(parts) == 3 && parts[1] == paramSetsDir
}

// addParamSet compiles one parameter-set schema and lints its keys.
func (r *Registry) addParamSet(c *jsonschema.Compiler, rel string, raw map[string]any) []string {
	id := strings.TrimSuffix(path.Base(rel), schemaExt)
	domain := strings.SplitN(rel, "/", 2)[0]
	if !paramSetIDPattern.MatchString(id) {
		return []string{fmt.Sprintf("%s: %s is not a parameter-set ID", rel, id)}
	}
	if prev, dup := r.paramSets[id]; dup {
		return []string{fmt.Sprintf("%s: parameter set %s also has a schema in %s", rel, id, prev.Domain)}
	}
	keys, problems := lintParamSet(raw)
	for i, p := range problems {
		problems[i] = rel + ": " + p
	}
	sch, err := c.Compile(baseURL + rel)
	if err != nil {
		problems = append(problems, fmt.Sprintf("%s: %v", rel, err))
	}
	if len(problems) > 0 {
		return problems
	}
	r.paramSets[id] = &ParamSetSchema{ID: id, Domain: domain, Keys: keys, schema: sch}
	return nil
}

// lintParamSet checks that params is a closed object whose every key uses a
// parameter entry definition agreeing with the key's suffix, and that keys
// without a suffix declare x-unit (06_data/04§4).
func lintParamSet(raw map[string]any) ([]string, []string) {
	props, _ := raw["properties"].(map[string]any)
	params, _ := props["params"].(map[string]any)
	if params == nil || params["additionalProperties"] != false {
		return nil, []string{"properties.params must be an object schema with additionalProperties: false"}
	}
	entries, _ := params["properties"].(map[string]any)
	if len(entries) == 0 {
		return nil, []string{"properties.params declares no keys"}
	}
	keys := sortedKeys(entries)
	var out []string
	for _, k := range keys {
		e, _ := entries[k].(map[string]any)
		if msg := lintParamEntry(k, e); msg != "" {
			out = append(out, fmt.Sprintf("params.%s: %s", k, msg))
		}
	}
	return keys, out
}

func lintParamEntry(key string, e map[string]any) string {
	ref, _ := e["$ref"].(string)
	file, def, ok := strings.Cut(ref, "#/$defs/")
	if !ok || !strings.HasSuffix(file, paramEntryFile) || !paramDefs[def] {
		return "must $ref _common/" + paramEntryFile + "#/$defs/<type>"
	}
	last := key[strings.LastIndex(key, ".")+1:]
	for _, rule := range suffixRules {
		if !strings.HasSuffix(last, rule.suffix) || last == rule.suffix[1:] {
			continue
		}
		if def == rule.suffix[1:] || contains(rule.defs, def) {
			return ""
		}
		return fmt.Sprintf("a %s key must use the %s entry, not %s", rule.suffix, rule.suffix[1:], def)
	}
	if _, has := e["x-unit"]; !has {
		return "a key without a unit suffix must declare x-unit"
	}
	return ""
}

// ParamSet returns the schema of a parameter set by ID.
func (r *Registry) ParamSet(id string) (*ParamSetSchema, bool) {
	ps, ok := r.paramSets[id]
	return ps, ok
}

// ParamSetIDs lists the parameter sets that have a schema, sorted.
func (r *Registry) ParamSetIDs() []string {
	return sortedKeys(r.paramSets)
}

// ValidateParamSet checks a parameter-set file (already valid against the
// common param_set schema) against its own schema, when it has one: the
// file must sit in the schema's domain and match it.
func (r *Registry) ValidateParamSet(file string, doc any) []Issue {
	m, _ := doc.(map[string]any)
	id, _ := m["param_set"].(string)
	ps, ok := r.paramSets[id]
	if !ok {
		return nil
	}
	if domain := strings.SplitN(file, "/", 2)[0]; domain != ps.Domain {
		return []Issue{{Check: CheckSchema, File: file, Message: fmt.Sprintf(
			"parameter set %s belongs to domain %s (data/schema/%s/params/), not %s", id, ps.Domain, ps.Domain, domain)}}
	}
	if err := ps.schema.Validate(toJSON(doc)); err != nil {
		return schemaIssues(file, "", err)
	}
	return nil
}
