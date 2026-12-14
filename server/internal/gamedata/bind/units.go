package bind

import (
	"fmt"
	"sort"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
)

// Unit scales of the duration suffixes (data/README.md §5).
const (
	msPerSecond = 1000
	msPerMinute = 60 * msPerSecond
	msPerHour   = 60 * msPerMinute
	msPerDay    = 24 * msPerHour
)

var durationScale = map[string]int64{
	"_ms": 1, "_ttl": 1, "_s": msPerSecond, "_min": msPerMinute, "_h": msPerHour, "_d": msPerDay,
}

// Param returns the typed parameter behind ref.
func (r Resolver) Param(ref string) (gamedata.Param, error) {
	m := paramRef.FindStringSubmatch(ref)
	if m == nil {
		return gamedata.Param{}, fmt.Errorf("not a parameter reference: %q", ref)
	}
	if _, err := r.Value(ref); err != nil {
		return gamedata.Param{}, err
	}
	ps, _ := r.Src.ParamSet(m[1])
	return ps.Params[m[2]], nil
}

// Metres resolves a _m parameter to millimetres (data/README.md §5).
func (r Resolver) Metres(ref string) (int64, error) { return r.metres(ref) }

// Millis resolves a duration parameter of any duration suffix to
// milliseconds.
func (r Resolver) Millis(ref string) (int64, error) {
	p, err := r.Param(ref)
	if err != nil {
		return 0, err
	}
	scale, ok := durationScale[p.Type]
	if !ok {
		return 0, fmt.Errorf("%s: type %s is not a duration", ref, p.Type)
	}
	n, ok := p.Value.(int64)
	if !ok {
		return 0, fmt.Errorf("%s: want an integer, got %T", ref, p.Value)
	}
	return n * scale, nil
}

func (r *rowReader) millisRef(ref string) int64 {
	v, err := r.res.Millis(ref)
	if err != nil {
		r.fail(err)
	}
	return v
}

// intOf reads an integer field of a row (null and absent read as 0).
func intOf(row map[string]any, key string) int64 {
	n, _ := row[key].(int64)
	return n
}

// field returns the first present key of a row: the DEC-2026-081 name first,
// the earlier name while the data line's rename is in flight.
func field(row map[string]any, keys ...string) any {
	for _, k := range keys {
		if v, ok := row[k]; ok {
			return v
		}
	}
	return nil
}

func intField(row map[string]any, keys ...string) int64 {
	n, _ := field(row, keys...).(int64)
	return n
}

// rowsByInt returns the active rows of table sorted by an integer field.
func rowsByInt(src Source, table, key string) []map[string]any {
	rows := append([]map[string]any(nil), src.ActiveRows(table)...)
	sort.SliceStable(rows, func(i, j int) bool { return intOf(rows[i], key) < intOf(rows[j], key) })
	return rows
}

// tableVersion names a formula version from a table's content version when
// the table has no formula_version field: "<table>.v<content_version>".
func tableVersion(src Source, table string) string {
	rows := src.ActiveRows(table)
	if len(rows) == 0 {
		return ""
	}
	return fmt.Sprintf("%s.v%d", table, intOf(rows[0], "content_version"))
}

// rowWhere returns the first active row of table whose field equals value.
func rowWhere(src Source, table, field, value string) (map[string]any, error) {
	for _, row := range src.ActiveRows(table) {
		if asString(row[field]) == value {
			return row, nil
		}
	}
	return nil, fmt.Errorf("%s: no active row with %s = %s", table, field, value)
}

// paramKeyRef builds a reference to another key of the set a reference
// points into (parameters the row has no field for, ISS-101).
func (r *rowReader) sibling(ref, key string) string {
	m := paramRef.FindStringSubmatch(ref)
	if m == nil {
		r.fail(fmt.Errorf("%q: not a parameter reference", ref))
		return ""
	}
	return "param:" + m[1] + "/" + key
}
