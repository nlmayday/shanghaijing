// Package settings is the account-synced settings and the per-character
// hotbar layout (P2-B16; 02_requirements/15§12.1, 总指挥 2026-12-15 合同变更).
//
// Settings: one registry (data/config/ux/settings, scope ACCOUNT only;
// DEVICE keys never reach the server and are SETTINGS_KEY_UNKNOWN here),
// validated by type and range; never_off keys refuse their "off" value;
// defaults are filled into every view (DEC-2026-164); writes go through
// SETTINGS_WRITE (account scope, account lock, optional expected version
// "settings"); accessibility keys emit accessibility.setting.changed.
//
// Hotbar: HOTBAR_WRITE (character scope) replaces the character's layout;
// bars and slots per bar come from ux/hotbar; a skill must exist and
// belong to the character's class, an item template must exist; the
// expected version "hotbar" (0 when never written) is always checked.
//
// Both stores keep a structure version per row; rows written under an
// older version are migrated on read and rewritten on the next write.
package settings

import (
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Configuration tables.
const (
	SettingsTable  = "ux/settings"
	HotbarTable    = "ux/hotbar"
	QualitiesTable = "item/qualities"
	SkillsTable    = "skill/skills"
	TemplatesTable = "item/item_templates"
)

// Value types of ux/settings.
const (
	TypeBool    = "BOOL"
	TypeInt     = "INT"
	TypeQuality = "QUALITY_ID"
	TypeEnum    = "ENUM"
)

// OffValue is the ENUM value a never_off key refuses (CFG-X-SETTINGS).
const OffValue = "off"

// Def is one account setting of the registry.
type Def struct {
	Key           string
	Type          string
	Default       *pb.SettingValue
	Lo, Hi        int64
	Enum          []string
	NeverOff      bool
	Accessibility bool
}

// Rules is the bound configuration.
type Rules struct {
	Defs        map[string]Def
	Order       []string // registry order, for the view
	Qualities   map[string]bool
	Bars        int
	SlotsPerBar int
	// SkillClass maps a skill to its class_owner ("" for no class).
	SkillClass map[string]string
	Templates  map[string]bool
}

// BindRules reads the settings registry, the hotbar size and the ID sets
// the layout is checked against.
func BindRules(src bind.Source) (Rules, error) {
	r := Rules{Defs: map[string]Def{}, Qualities: map[string]bool{}, SkillClass: map[string]string{}, Templates: map[string]bool{}}
	for _, row := range src.ActiveRows(QualitiesTable) {
		if id, _ := row["quality_id"].(string); id != "" {
			r.Qualities[id] = true
		}
	}
	for _, row := range src.ActiveRows(SkillsTable) {
		id, _ := row["skill_id"].(string)
		class, _ := row["class_owner"].(string)
		if id != "" {
			r.SkillClass[id] = class
		}
	}
	for _, row := range src.ActiveRows(TemplatesTable) {
		if id, _ := row["template_id"].(string); id != "" {
			r.Templates[id] = true
		}
	}
	var errs []error
	for _, row := range src.ActiveRows(SettingsTable) {
		if scope, _ := row["scope"].(string); scope != "ACCOUNT" {
			continue
		}
		d, err := bindDef(row)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		r.Defs[d.Key] = d
		r.Order = append(r.Order, d.Key)
	}
	if err := r.bindHotbar(src); err != nil {
		errs = append(errs, err)
	}
	if len(errs) > 0 {
		return Rules{}, errors.Join(errs...)
	}
	return r, nil
}

func (r *Rules) bindHotbar(src bind.Source) error {
	rows := src.ActiveRows(HotbarTable)
	if len(rows) != 1 {
		return fmt.Errorf("settings: %s has %d active rows, want 1", HotbarTable, len(rows))
	}
	bars, err := intOf(rows[0], "bars_count")
	if err != nil {
		return err
	}
	slots, err := intOf(rows[0], "slots_per_bar_count")
	if err != nil {
		return err
	}
	if bars < 1 || slots < 1 {
		return fmt.Errorf("settings: hotbar %d×%d", bars, slots)
	}
	r.Bars, r.SlotsPerBar = int(bars), int(slots)
	return nil
}

func bindDef(row map[string]any) (Def, error) {
	d := Def{}
	d.Key, _ = row["setting_name"].(string)
	d.Type, _ = row["value_type"].(string)
	d.NeverOff, _ = row["never_off"].(bool)
	d.Accessibility, _ = row["accessibility"].(bool)
	switch d.Type {
	case TypeBool:
		b, ok := row["default"].(bool)
		if !ok {
			return Def{}, fmt.Errorf("settings: %s default is %T", d.Key, row["default"])
		}
		d.Default = &pb.SettingValue{Key: d.Key, Value: &pb.SettingValue_BoolValue{BoolValue: b}}
	case TypeInt:
		n, err := intOf(row, "default")
		if err != nil {
			return Def{}, err
		}
		if d.Lo, err = intOf(row, "range_lo"); err != nil {
			return Def{}, err
		}
		if d.Hi, err = intOf(row, "range_hi"); err != nil {
			return Def{}, err
		}
		d.Default = &pb.SettingValue{Key: d.Key, Value: &pb.SettingValue_IntValue{IntValue: n}}
	case TypeQuality, TypeEnum:
		s, ok := row["default"].(string)
		if !ok {
			return Def{}, fmt.Errorf("settings: %s default is %T", d.Key, row["default"])
		}
		d.Enum = asList(row["enum_values"])
		d.Default = &pb.SettingValue{Key: d.Key, Value: &pb.SettingValue_StringValue{StringValue: s}}
	default:
		return Def{}, fmt.Errorf("settings: %s value type %q", d.Key, d.Type)
	}
	return d, nil
}

func asList(v any) []string {
	raw, _ := v.([]any)
	out := make([]string, 0, len(raw))
	for _, x := range raw {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func intOf(row map[string]any, k string) (int64, error) {
	switch v := row[k].(type) {
	case int64:
		return v, nil
	case int:
		return int64(v), nil
	case uint64:
		return int64(v), nil
	}
	return 0, fmt.Errorf("settings: field %s is %T, want integer", k, row[k])
}
