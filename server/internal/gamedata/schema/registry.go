// Package schema loads the machine schemas under data/schema (data/README.md;
// P0-D04) and validates configuration table files against them.
//
// Schemas are JSON Schema 2020-12 written in YAML. On top of JSON Schema the
// package enforces the repository rules a schema cannot express alone:
// suffix types (every `_ms`, `_bps`, `_m`… field must use the common type),
// formula fields declare rounding, no seconds and milliseconds field for the
// same meaning, unique ids and `x-unique` business keys, and tables marked
// `x-param-only` hold no numeric literals (CFG-CHK-016).
package schema

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

// baseURL roots the schema resources so relative $refs resolve.
const baseURL = "https://shj.invalid/schema/"

const (
	commonDir   = "_common"
	documentDir = "testcase" // non-table documents (P0-S08)
	mapsDir     = "maps"     // map source document (P1-S05)
	examplesDir = "examples"
	schemaExt   = ".schema.yaml"
	// MapDocument names the map source schema data/schema/maps/map.schema.yaml
	// (data/maps/README.md, P1-S05) for ValidateDocument.
	MapDocument = "maps/map"
	// ParamSetDocument names the parameter-set file schema for ValidateDocument.
	ParamSetDocument = commonDir + "/param_set"
	paramSetSchema   = ParamSetDocument + schemaExt
)

// Registry holds every compiled table schema and document schema.
type Registry struct {
	tables    map[string]*Table
	documents map[string]*jsonschema.Schema
	paramSets map[string]*ParamSetSchema
}

// Table is the schema of one configuration table.
type Table struct {
	Name      string // full name, e.g. "realm/realm_nodes" or "combat/builds/build_band"
	schema    *jsonschema.Schema
	raw       map[string]any
	metaKeys  []string
	required  []string
	unique    []string
	primary   string // x-primary: the table's own string key, equal to id
	paramOnly bool
}

// Load compiles every *.schema.yaml under dir. Any schema that fails to
// compile or breaks a repository rule makes the whole load fail.
func Load(dir string) (*Registry, error) {
	files, err := schemaFiles(dir)
	if err != nil {
		return nil, err
	}
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	raws := make(map[string]map[string]any, len(files))
	for _, rel := range files {
		raw, err := readSchema(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			return nil, fmt.Errorf("schema %s: %w", rel, err)
		}
		if id, ok := raw["$id"].(string); ok && !strings.Contains(id, "://") {
			delete(raw, "$id") // resources live at their file URL; a relative $id would move them
		}
		raws[rel] = raw
		if err := c.AddResource(baseURL+rel, raw); err != nil {
			return nil, fmt.Errorf("schema %s: %w", rel, err)
		}
	}
	reg := &Registry{tables: map[string]*Table{}, documents: map[string]*jsonschema.Schema{}, paramSets: map[string]*ParamSetSchema{}}
	meta, err := metaInfo(raws)
	if err != nil {
		return nil, err
	}
	var problems []string
	for _, rel := range files {
		if strings.HasPrefix(rel, commonDir+"/") && rel != paramSetSchema {
			continue
		}
		if isParamSetSchemaFile(rel) {
			problems = append(problems, reg.addParamSet(c, rel, raws[rel])...)
			continue
		}
		sch, err := c.Compile(baseURL + rel)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", rel, err))
			continue
		}
		name := strings.TrimSuffix(rel, schemaExt)
		if strings.HasPrefix(rel, documentDir+"/") || strings.HasPrefix(rel, mapsDir+"/") || rel == paramSetSchema {
			reg.documents[name] = sch
			continue
		}
		for _, p := range lintSchema(raws[rel]) {
			problems = append(problems, fmt.Sprintf("%s: %s", rel, p))
		}
		reg.tables[name] = newTable(name, sch, raws[rel], meta)
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("data/schema: %d problem(s):\n%s", len(problems), strings.Join(problems, "\n"))
	}
	return reg, nil
}

type metaSchema struct{ keys, required []string }

func metaInfo(raws map[string]map[string]any) (metaSchema, error) {
	raw, ok := raws[commonDir+"/meta"+schemaExt]
	if !ok {
		return metaSchema{}, fmt.Errorf("data/schema: missing %s/meta%s", commonDir, schemaExt)
	}
	props, _ := raw["properties"].(map[string]any)
	return metaSchema{keys: sortedKeys(props), required: stringList(raw["required"])}, nil
}

func newTable(name string, sch *jsonschema.Schema, raw map[string]any, meta metaSchema) *Table {
	paramOnly, _ := raw["x-param-only"].(bool)
	primary, _ := raw["x-primary"].(string)
	return &Table{
		Name:      name,
		schema:    sch,
		raw:       raw,
		metaKeys:  meta.keys,
		required:  append(append([]string{}, meta.required...), stringList(raw["required"])...),
		unique:    stringList(raw["x-unique"]),
		primary:   primary,
		paramOnly: paramOnly,
	}
}

// Table returns the schema of a table by full name.
func (r *Registry) Table(name string) (*Table, bool) {
	t, ok := r.tables[name]
	return t, ok
}

// TableNames lists every table, sorted.
func (r *Registry) TableNames() []string {
	return sortedKeys(r.tables)
}

// RequiredFields lists the required top-level fields of a row: the 12
// metadata keys and the table's own.
func (t *Table) RequiredFields() []string {
	return append([]string{}, t.required...)
}

// ParamOnly reports whether the table may hold parameter references only.
func (t *Table) ParamOnly() bool { return t.paramOnly }

func schemaFiles(dir string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == examplesDir || (strings.HasPrefix(d.Name(), ".") && p != dir) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), schemaExt) {
			rel, err := filepath.Rel(dir, p)
			if err != nil {
				return err
			}
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scan %s: %w", dir, err)
	}
	sort.Strings(files)
	return files, nil
}

func readSchema(path string) (map[string]any, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	v, err := yamlx.Parse(src)
	if err != nil {
		return nil, err
	}
	m, ok := toJSON(v).(map[string]any)
	if !ok {
		return nil, fmt.Errorf("schema is not a mapping")
	}
	return m, nil
}

// toJSON turns yamlx values into what the JSON Schema validator expects:
// numbers become json.Number, everything else stays.
func toJSON(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = toJSON(e)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = toJSON(e)
		}
		return out
	case int64:
		return json.Number(fmt.Sprint(x))
	case yamlx.Decimal:
		return json.Number(string(x))
	default:
		return v
	}
}

func stringList(v any) []string {
	items, _ := v.([]any)
	out := make([]string, 0, len(items))
	for _, it := range items {
		if s, ok := it.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
