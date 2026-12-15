package settings

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/settingsdb"
)

// validate checks one value against its definition: the registry knows
// the key, the value has the key's type and range, a never_off key is not
// "off".
func (r Rules) validate(v *pb.SettingValue) pb.ErrorCode {
	d, ok := r.Defs[v.GetKey()]
	if !ok {
		return pb.ErrorCode_ERROR_CODE_SETTINGS_KEY_UNKNOWN
	}
	if !d.accepts(v, r.Qualities) {
		return pb.ErrorCode_ERROR_CODE_SETTINGS_VALUE_INVALID
	}
	return pb.ErrorCode_ERROR_CODE_UNSPECIFIED
}

func (d Def) accepts(v *pb.SettingValue, qualities map[string]bool) bool {
	switch x := v.GetValue().(type) {
	case *pb.SettingValue_BoolValue:
		return d.Type == TypeBool && (x.BoolValue || !d.NeverOff)
	case *pb.SettingValue_IntValue:
		return d.Type == TypeInt && x.IntValue >= d.Lo && x.IntValue <= d.Hi && (x.IntValue != 0 || !d.NeverOff)
	case *pb.SettingValue_StringValue:
		switch d.Type {
		case TypeQuality:
			return qualities[x.StringValue]
		case TypeEnum:
			return slices.Contains(d.Enum, x.StringValue) && (x.StringValue != OffValue || !d.NeverOff)
		}
	}
	return false
}

// encode is the stored JSON scalar of a value.
func encode(v *pb.SettingValue) json.RawMessage {
	var out any
	switch x := v.GetValue().(type) {
	case *pb.SettingValue_BoolValue:
		out = x.BoolValue
	case *pb.SettingValue_IntValue:
		out = x.IntValue
	case *pb.SettingValue_StringValue:
		out = x.StringValue
	}
	b, _ := json.Marshal(out) // scalars always marshal
	return b
}

// decode reads a stored scalar as the key's type; ok is false when the
// stored value no longer fits (the default is shown instead).
func (r Rules) decode(key string, raw json.RawMessage) (*pb.SettingValue, bool) {
	d, known := r.Defs[key]
	if !known {
		return nil, false
	}
	v := &pb.SettingValue{Key: key}
	switch d.Type {
	case TypeBool:
		var b bool
		if json.Unmarshal(raw, &b) != nil {
			return nil, false
		}
		v.Value = &pb.SettingValue_BoolValue{BoolValue: b}
	case TypeInt:
		var n int64
		if json.Unmarshal(raw, &n) != nil {
			return nil, false
		}
		v.Value = &pb.SettingValue_IntValue{IntValue: n}
	default:
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return nil, false
		}
		v.Value = &pb.SettingValue_StringValue{StringValue: s}
	}
	return v, d.accepts(v, r.Qualities)
}

// text is a value's text for telemetry.
func text(v *pb.SettingValue) string {
	switch x := v.GetValue().(type) {
	case *pb.SettingValue_BoolValue:
		return strconv.FormatBool(x.BoolValue)
	case *pb.SettingValue_IntValue:
		return strconv.FormatInt(x.IntValue, 10)
	case *pb.SettingValue_StringValue:
		return x.StringValue
	}
	return ""
}

// stored is an account's settings after migration: the registered keys
// whose stored value still fits.
type stored struct {
	version int64
	values  map[string]*pb.SettingValue
}

// load migrates the stored rows to the current structure version and
// decodes them.
func (d Deps) load(s settingsdb.Settings) (stored, error) {
	cur := d.Migrations.settingsVersion()
	out := stored{version: s.Version, values: map[string]*pb.SettingValue{}}
	for _, row := range s.Values {
		key, raw := row.Key, row.Raw
		for from := row.SchemaVersion; from < cur; from++ {
			step, ok := d.Migrations.Settings[from]
			if !ok {
				return stored{}, fmt.Errorf("settings: no migration from version %d", from)
			}
			var keep bool
			if key, raw, keep = step(key, raw); !keep {
				break
			}
		}
		if row.SchemaVersion > cur {
			return stored{}, fmt.Errorf("settings: %s stored at version %d, newer than %d", row.Key, row.SchemaVersion, cur)
		}
		if v, ok := d.Rules.decode(key, raw); ok {
			out.values[key] = v
		}
	}
	return out, nil
}

func (m Migrations) settingsVersion() int {
	if m.SettingsVersion == 0 {
		return SchemaVersion
	}
	return m.SettingsVersion
}

func (m Migrations) hotbarVersion() int {
	if m.HotbarVersion == 0 {
		return SchemaVersion
	}
	return m.HotbarVersion
}

// view is the settings view: every registered key in registry order, the
// stored value or the default.
func (d Deps) view(s stored) *pb.SettingsView {
	out := &pb.SettingsView{Version: uint64(s.version)}
	for _, k := range d.Rules.Order {
		v, ok := s.values[k]
		if !ok {
			v = d.Rules.Defs[k].Default
		}
		out.Values = append(out.Values, &pb.SettingValue{Key: k, Value: v.GetValue()})
	}
	return out
}
