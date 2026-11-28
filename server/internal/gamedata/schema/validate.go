package schema

import (
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

var printer = message.NewPrinter(language.English)

// Check names used in Issue.Check.
const (
	CheckSchema    = "SCHEMA"      // JSON Schema or file envelope
	CheckUnique    = "CFG-CHK-001" // duplicate id or business key
	CheckParamOnly = "CFG-CHK-016" // numeric literal in a param-only table
)

// Issue is one problem found in a configuration file.
type Issue struct {
	Check   string
	File    string
	Row     string // row id, when known
	Path    string // JSON pointer inside the row or file
	Message string
}

func (i Issue) String() string {
	loc := i.File
	if i.Row != "" {
		loc += " [" + i.Row + "]"
	}
	if i.Path != "" {
		loc += " " + i.Path
	}
	return fmt.Sprintf("%s: %s: %s", i.Check, loc, i.Message)
}

var envelopeKeys = map[string]bool{"table": true, "sources": true, "defaults": true, "rows": true}

// ValidateDoc checks one parsed table file (data/README.md §3, §4).
func (t *Table) ValidateDoc(file string, doc any) []Issue {
	issue := func(row, p, msg string) Issue {
		return Issue{Check: CheckSchema, File: file, Row: row, Path: p, Message: msg}
	}
	m, ok := doc.(map[string]any)
	if !ok {
		return []Issue{issue("", "", "file must be a mapping with table, sources and rows")}
	}
	var out []Issue
	for _, k := range sortedKeys(m) {
		if !envelopeKeys[k] {
			out = append(out, issue("", "/"+k, "unknown top-level key"))
		}
	}
	want := path.Base(t.Name)
	inSplitDir := path.Base(path.Dir(file)) == want // a table split into <table>/*.yaml
	if m["table"] != want || (strings.TrimSuffix(path.Base(file), ".yaml") != want && !inSplitDir) {
		out = append(out, issue("", "/table", fmt.Sprintf("table must be %q and the file named %s.yaml (or in a %s/ directory)", want, want, want)))
	}
	if src := stringList(m["sources"]); len(src) == 0 {
		out = append(out, issue("", "/sources", "sources must list the document sections the values come from"))
	}
	defaults, _ := m["defaults"].(map[string]any)
	for _, k := range sortedKeys(defaults) {
		if !contains(t.metaKeys, k) {
			out = append(out, issue("", "/defaults/"+k, "defaults may hold metadata keys only"))
		}
	}
	rows, ok := m["rows"].([]any)
	if !ok {
		return append(out, issue("", "/rows", "rows must be a list"))
	}
	merged := make([]map[string]any, 0, len(rows))
	for i, r := range rows {
		row, ok := r.(map[string]any)
		if !ok {
			out = append(out, issue("", fmt.Sprintf("/rows/%d", i), "row must be a mapping"))
			continue
		}
		full := withDefaults(row, defaults)
		merged = append(merged, full)
		out = append(out, t.validateRow(file, full)...)
	}
	return append(out, t.uniqueness(file, merged)...)
}

func withDefaults(row, defaults map[string]any) map[string]any {
	out := make(map[string]any, len(row)+len(defaults))
	for k, v := range defaults {
		out[k] = v
	}
	for k, v := range row {
		out[k] = v
	}
	return out
}

func (t *Table) validateRow(file string, row map[string]any) []Issue {
	id, _ := row["id"].(string)
	var out []Issue
	if err := t.schema.Validate(toJSON(row)); err != nil {
		out = append(out, schemaIssues(file, id, err)...)
	}
	if t.primary != "" {
		if v, ok := row[t.primary]; ok && v != row["id"] {
			out = append(out, Issue{Check: CheckSchema, File: file, Row: id, Path: "/" + t.primary, Message: t.primary + " must equal id (data/README.md §4)"})
		}
	}
	for _, p := range sameQuantityTwice(row, "") {
		out = append(out, Issue{Check: CheckSchema, File: file, Row: id, Path: p, Message: "seconds and milliseconds (or other units) given for the same quantity"})
	}
	if t.paramOnly {
		for _, p := range t.numericLiterals(row) {
			out = append(out, Issue{Check: CheckParamOnly, File: file, Row: id, Path: p, Message: "param-only table: write a param: reference, not a number"})
		}
	}
	return out
}

func schemaIssues(file, id string, err error) []Issue {
	var ve *jsonschema.ValidationError
	if !errors.As(err, &ve) {
		return []Issue{{Check: CheckSchema, File: file, Row: id, Message: err.Error()}}
	}
	var out []Issue
	var walk func(e *jsonschema.ValidationError)
	walk = func(e *jsonschema.ValidationError) {
		if len(e.Causes) == 0 {
			p := "/" + strings.Join(e.InstanceLocation, "/")
			out = append(out, Issue{Check: CheckSchema, File: file, Row: id, Path: p, Message: e.ErrorKind.LocalizedString(printer)})
		}
		for _, c := range e.Causes {
			walk(c)
		}
	}
	walk(ve)
	if len(out) == 0 {
		out = append(out, Issue{Check: CheckSchema, File: file, Row: id, Message: ve.Error()})
	}
	return out
}

// sameQuantityTwice finds maps holding e.g. both window_s and window_ms.
func sameQuantityTwice(v any, at string) []string {
	var out []string
	switch x := v.(type) {
	case map[string]any:
		bases := map[string]bool{}
		for _, k := range sortedKeys(x) {
			for _, suf := range timeSuffixes {
				if base, ok := strings.CutSuffix(k, suf); ok && base != "" {
					if bases[base] {
						out = append(out, at+"/"+k)
					}
					bases[base] = true
					break
				}
			}
			out = append(out, sameQuantityTwice(x[k], at+"/"+k)...)
		}
	case []any:
		for i, e := range x {
			out = append(out, sameQuantityTwice(e, fmt.Sprintf("%s/%d", at, i))...)
		}
	}
	return out
}

// numericLiterals lists the paths of numbers outside the metadata whose
// schema is not a fixed constant (CFG-CHK-016; data/README.md §6 step 5).
func (t *Table) numericLiterals(row map[string]any) []string {
	var out []string
	props, _ := t.raw["properties"].(map[string]any)
	for _, k := range sortedKeys(row) {
		if contains(t.metaKeys, k) {
			continue
		}
		sch, _ := props[k].(map[string]any)
		out = append(out, literals(row[k], sch, "/"+k)...)
	}
	return out
}

func literals(v any, sch map[string]any, at string) []string {
	switch x := v.(type) {
	case int64, yamlx.Decimal:
		if hasEnum(sch) {
			return nil
		}
		return []string{at}
	case map[string]any:
		var out []string
		props, _ := sch["properties"].(map[string]any)
		addl, _ := sch["additionalProperties"].(map[string]any)
		for _, k := range sortedKeys(x) {
			sub, ok := props[k].(map[string]any)
			if !ok {
				sub = addl
			}
			out = append(out, literals(x[k], sub, at+"/"+k)...)
		}
		return out
	case []any:
		items, _ := sch["items"].(map[string]any)
		var out []string
		for i, e := range x {
			out = append(out, literals(e, items, fmt.Sprintf("%s/%d", at, i))...)
		}
		return out
	}
	return nil
}

func (t *Table) uniqueness(file string, rows []map[string]any) []Issue {
	var out []Issue
	for _, key := range append([]string{"id"}, t.unique...) {
		seen := map[string]bool{}
		for _, r := range rows {
			v, ok := r[key]
			if !ok {
				continue
			}
			s := fmt.Sprint(v)
			if seen[s] {
				id, _ := r["id"].(string)
				out = append(out, Issue{Check: CheckUnique, File: file, Row: id, Path: "/" + key, Message: fmt.Sprintf("%s %s is not unique in the table", key, s)})
			}
			seen[s] = true
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Row < out[j].Row })
	return out
}

// Rows returns the rows of a parsed table file with the defaults block
// applied. Rows that are not mappings are skipped (ValidateDoc reports them).
func (t *Table) Rows(doc any) []map[string]any {
	m, _ := doc.(map[string]any)
	defaults, _ := m["defaults"].(map[string]any)
	rows, _ := m["rows"].([]any)
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		if row, ok := r.(map[string]any); ok {
			out = append(out, withDefaults(row, defaults))
		}
	}
	return out
}

// Uniqueness checks id and x-unique keys across rows gathered from several
// files of one table.
func (t *Table) Uniqueness(table string, rows []map[string]any) []Issue {
	return t.uniqueness(table, rows)
}

// ValidateDocument checks a non-table document (testcase, loadout) against
// the schema data/schema/<name>.schema.yaml.
func (r *Registry) ValidateDocument(name, file string, doc any) []Issue {
	sch, ok := r.documents[name]
	if !ok {
		return []Issue{{Check: CheckSchema, File: file, Message: "no document schema " + name}}
	}
	if err := sch.Validate(toJSON(doc)); err != nil {
		return schemaIssues(file, "", err)
	}
	return nil
}
