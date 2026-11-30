package telemetry

import (
	"fmt"
	"sort"
)

// FieldsFromMap converts loosely typed fields (the account package's
// events) to typed fields: string, bool, integer and float values; nil
// values are left out (optional fields). Keys are sorted.
func FieldsFromMap(m map[string]any) ([]Field, error) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]Field, 0, len(keys))
	for _, k := range keys {
		switch v := m[k].(type) {
		case nil:
		case string:
			out = append(out, String(k, v))
		case bool:
			out = append(out, Bool(k, v))
		case int:
			out = append(out, Int(k, int64(v)))
		case int32:
			out = append(out, Int(k, int64(v)))
		case int64:
			out = append(out, Int(k, v))
		case float64:
			out = append(out, Float(k, v))
		default:
			return nil, fmt.Errorf("telemetry: field %q: unsupported value type %T", k, v)
		}
	}
	return out, nil
}
