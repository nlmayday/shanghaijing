package schema

// Enum returns the enum of the first property named field found in the
// table schema, at the top level or nested (properties, items, allOf/then,
// additionalProperties), the property's own enum or its items' enum (ISS-401:
// code lists reuse existing enums and the check reads them by field name).
func (t *Table) Enum(field string) ([]string, bool) {
	return findEnum(t.raw, field)
}

// Extension returns the table schema's raw value of an x- key, nil when absent.
func (t *Table) Extension(key string) any { return t.raw[key] }

// AllEnums calls fn for every enum property of the table: the property name
// and its values.
func (t *Table) AllEnums(fn func(field string, values []string)) {
	walkEnums(t.raw, fn)
}

func findEnum(node any, field string) ([]string, bool) {
	var out []string
	found := false
	walkEnums(node, func(f string, v []string) {
		if !found && f == field {
			out, found = v, true
		}
	})
	return out, found
}

func walkEnums(node any, fn func(string, []string)) {
	switch n := node.(type) {
	case map[string]any:
		if props, ok := n["properties"].(map[string]any); ok {
			for _, name := range sortedKeys(props) {
				p, _ := props[name].(map[string]any)
				if v := enumOf(p); v != nil {
					fn(name, v)
				} else if items, ok := p["items"].(map[string]any); ok {
					if v := enumOf(items); v != nil {
						fn(name, v)
					}
				}
			}
		}
		for _, k := range sortedKeys(n) {
			if k == "enum" {
				continue
			}
			walkEnums(n[k], fn)
		}
	case []any:
		for _, e := range n {
			walkEnums(e, fn)
		}
	}
}

func enumOf(p map[string]any) []string {
	raw, ok := p["enum"].([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, e := range raw {
		if s, ok := e.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
