package settings_test

import (
	"encoding/json"
	"maps"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/domain/settings"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

const (
	kindSettings = pb.AssetViewKind_ASSET_VIEW_KIND_SETTINGS
	kindHotbar   = pb.AssetViewKind_ASSET_VIEW_KIND_HOTBAR
)

// The formal registry: account keys only, defaults from config
// (DEC-2026-164), the hotbar 2 bars × 10 slots (placeholder, ISS-310).
func TestFormalRules(t *testing.T) {
	r := formalRules(t)
	if len(r.Defs) != 9 || len(r.Order) != 9 || r.Order[0] != "click_move" {
		t.Errorf("defs %d order %v", len(r.Defs), r.Order)
	}
	if d := r.Defs["auto_attack"]; d.Type != settings.TypeBool || !d.Default.GetBoolValue() || d.NeverOff || d.Accessibility {
		t.Errorf("auto_attack %+v", d)
	}
	if d := r.Defs["auto_pickup_min_quality"]; d.Type != settings.TypeQuality || d.Default.GetStringValue() != "fan" {
		t.Errorf("min quality %+v", d)
	}
	if !r.Qualities["fan"] || !r.Qualities["ling"] || r.Qualities["nope"] {
		t.Errorf("qualities %v", r.Qualities)
	}
	if r.Bars != 2 || r.SlotsPerBar != 10 {
		t.Errorf("hotbar %d×%d", r.Bars, r.SlotsPerBar)
	}
	if r.SkillClass["qmj_a0"] != "qmj" || r.SkillClass["bcd_a0"] != "bcd" || r.SkillClass["soul_qiongqi"] != "" {
		t.Errorf("skill classes %v", r.SkillClass)
	}
	if _, ok := r.SkillClass["soul_qiongqi"]; !ok || !r.Templates["mat_ref_lq"] {
		t.Errorf("ids: soul skill listed %v, template %v", ok, r.Templates["mat_ref_lq"])
	}
}

// Written from one character, read from another of the account (another
// device): the same values and version; unwritten keys show their
// defaults; a replay answers the first result.
func TestSettingsCrossDevice(t *testing.T) {
	v := newEnv(t, settings.Deps{Rules: formalRules(t)})
	before := v.view(t, other, kindSettings).GetSettings()
	if before.GetVersion() != 0 || len(before.GetValues()) != 9 ||
		!proto.Equal(valueOf(before, "auto_pickup_min_quality"), strV("auto_pickup_min_quality", "fan")) {
		t.Fatalf("defaults %v", before)
	}
	w := &pb.SettingsWrite{Values: []*pb.SettingValue{boolV("auto_attack", false), strV("auto_pickup_min_quality", "ling")}}
	r := v.writeSettings(t, "s1", w, expect(settings.TargetSettings, 0))
	wantResult(t, "write", r, 0)
	if got := r.GetViews().GetSettings(); got.GetVersion() != 1 || !proto.Equal(valueOf(got, "auto_attack"), boolV("auto_attack", false)) {
		t.Errorf("result view %v", got)
	}
	a, b := v.view(t, char, kindSettings), v.view(t, other)
	if !proto.Equal(a.GetSettings(), b.GetSettings()) || b.GetSettings().GetVersion() != 1 ||
		!proto.Equal(valueOf(b.GetSettings(), "auto_pickup_min_quality"), strV("auto_pickup_min_quality", "ling")) ||
		!proto.Equal(valueOf(b.GetSettings(), "click_move"), boolV("click_move", true)) {
		t.Errorf("views differ or wrong:\n%v\n%v", a.GetSettings(), b.GetSettings())
	}
	if !containsKind(b, kindSettings) || !containsKind(b, kindHotbar) || !containsKind(b, pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS) {
		t.Errorf("kinds %v", b.GetKindsIncluded())
	}
	if containsKind(a, pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS) || a.GetHotbar() != nil {
		t.Errorf("a SETTINGS-only view carries %v", a.GetKindsIncluded())
	}
	if again := v.writeSettings(t, "s1", w, expect(settings.TargetSettings, 0)); !proto.Equal(again, r) {
		t.Errorf("replay %v, want %v", again, r)
	}
	wantResult(t, "reset", v.writeSettings(t, "s2", &pb.SettingsWrite{ResetKeys: []string{"auto_attack"}}, nil), 0)
	got := v.view(t, other, kindSettings).GetSettings()
	if got.GetVersion() != 2 || !proto.Equal(valueOf(got, "auto_attack"), boolV("auto_attack", true)) ||
		v.int(t, `SELECT count(*) FROM settings WHERE account_id = $1`, acct) != 1 {
		t.Errorf("after reset %v", got)
	}
}

// Keys must be registered account keys, values of their type and range;
// never_off keys refuse "off"; a stale expected version is refused.
func TestSettingsValidation(t *testing.T) {
	r := formalRules(t)
	r.Defs = maps.Clone(r.Defs)
	r.Defs["danger_warning"] = settings.Def{Key: "danger_warning", Type: settings.TypeBool,
		Default: boolV("danger_warning", true), NeverOff: true}
	r.Defs["warn_volume"] = settings.Def{Key: "warn_volume", Type: settings.TypeInt, Default: intV("warn_volume", 50),
		Lo: 10, Hi: 100, NeverOff: true}
	r.Defs["risk_mode"] = settings.Def{Key: "risk_mode", Type: settings.TypeEnum, Default: strV("risk_mode", "full"),
		Enum: []string{"full", "brief"}, NeverOff: true}
	r.Order = append(r.Order, "danger_warning", "warn_volume", "risk_mode")
	v := newEnv(t, settings.Deps{Rules: r})
	cases := []struct {
		name string
		w    *pb.SettingsWrite
		code pb.ErrorCode
	}{
		{"unknown key", &pb.SettingsWrite{Values: []*pb.SettingValue{boolV("nope", true)}}, pb.ErrorCode_ERROR_CODE_SETTINGS_KEY_UNKNOWN},
		{"device key", &pb.SettingsWrite{Values: []*pb.SettingValue{intV("camera_zoom", 3)}}, pb.ErrorCode_ERROR_CODE_SETTINGS_KEY_UNKNOWN},
		{"unknown reset key", &pb.SettingsWrite{ResetKeys: []string{"nope"}}, pb.ErrorCode_ERROR_CODE_SETTINGS_KEY_UNKNOWN},
		{"wrong type", &pb.SettingsWrite{Values: []*pb.SettingValue{intV("auto_attack", 1)}}, pb.ErrorCode_ERROR_CODE_SETTINGS_VALUE_INVALID},
		{"no value", &pb.SettingsWrite{Values: []*pb.SettingValue{{Key: "auto_attack"}}}, pb.ErrorCode_ERROR_CODE_SETTINGS_VALUE_INVALID},
		{"unknown quality", &pb.SettingsWrite{Values: []*pb.SettingValue{strV("auto_pickup_min_quality", "gold")}},
			pb.ErrorCode_ERROR_CODE_SETTINGS_VALUE_INVALID},
		{"never_off bool", &pb.SettingsWrite{Values: []*pb.SettingValue{boolV("danger_warning", false)}},
			pb.ErrorCode_ERROR_CODE_SETTINGS_VALUE_INVALID},
		{"int below range", &pb.SettingsWrite{Values: []*pb.SettingValue{intV("warn_volume", 0)}}, pb.ErrorCode_ERROR_CODE_SETTINGS_VALUE_INVALID},
		{"int above range", &pb.SettingsWrite{Values: []*pb.SettingValue{intV("warn_volume", 101)}}, pb.ErrorCode_ERROR_CODE_SETTINGS_VALUE_INVALID},
		{"never_off enum", &pb.SettingsWrite{Values: []*pb.SettingValue{strV("risk_mode", settings.OffValue)}},
			pb.ErrorCode_ERROR_CODE_SETTINGS_VALUE_INVALID},
		{"key twice", &pb.SettingsWrite{Values: []*pb.SettingValue{boolV("auto_attack", true)}, ResetKeys: []string{"auto_attack"}},
			pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT},
	}
	for i, c := range cases {
		wantResult(t, c.name, v.writeSettings(t, "bad"+string(rune('a'+i)), c.w, nil), c.code)
	}
	if n := v.int(t, `SELECT count(*) FROM account_settings`); n != 0 {
		t.Errorf("refusals wrote %d headers", n)
	}
	ok := &pb.SettingsWrite{Values: []*pb.SettingValue{boolV("danger_warning", true), intV("warn_volume", 10), strV("risk_mode", "brief")}}
	wantResult(t, "valid", v.writeSettings(t, "ok", ok, expect(settings.TargetSettings, 0)), 0)
	wantResult(t, "stale", v.writeSettings(t, "stale", &pb.SettingsWrite{Values: []*pb.SettingValue{boolV("auto_attack", true)}},
		expect(settings.TargetSettings, 0)), pb.ErrorCode_ERROR_CODE_ASSET_STALE_VERSION)
	wantResult(t, "current", v.writeSettings(t, "cur", &pb.SettingsWrite{Values: []*pb.SettingValue{boolV("auto_attack", true)}},
		expect(settings.TargetSettings, 1)), 0)
}

// accessibility.setting.changed only for accessibility keys whose value
// changed, with the text of before and after (06_data/03 §9).
func TestAccessibilityEvent(t *testing.T) {
	r := formalRules(t)
	r.Defs = maps.Clone(r.Defs)
	r.Defs["font_scale"] = settings.Def{Key: "font_scale", Type: settings.TypeInt, Default: intV("font_scale", 100),
		Lo: 80, Hi: 150, Accessibility: true}
	r.Order = append(r.Order, "font_scale")
	v := newEnv(t, settings.Deps{Rules: r})
	wantResult(t, "write", v.writeSettings(t, "a1", &pb.SettingsWrite{Values: []*pb.SettingValue{
		intV("font_scale", 120), boolV("auto_attack", true)}}, nil), 0)
	wantResult(t, "same value", v.writeSettings(t, "a2", &pb.SettingsWrite{Values: []*pb.SettingValue{intV("font_scale", 120)}}, nil), 0)
	evs := v.events.named(settings.EventAccessibilityChanged)
	if len(evs) != 1 || evs[0].Account != acct || len(v.events.refused) != 0 {
		t.Fatalf("events %+v refused %v", evs, v.events.refused)
	}
	got := map[string]string{}
	for _, f := range evs[0].Fields {
		got[f.Key] = f.Str
	}
	if got["setting"] != "font_scale" || got["before"] != "100" || got["after"] != "120" {
		t.Errorf("fields %v", got)
	}
}

// Rows written under an older structure version are migrated on read and
// rewritten at the current version on the next write.
func TestSettingsSchemaMigration(t *testing.T) {
	d := settings.Deps{Rules: formalRules(t), Migrations: settings.Migrations{SettingsVersion: 2,
		Settings: map[int]settings.SettingMigration{1: func(k string, raw json.RawMessage) (string, json.RawMessage, bool) {
			switch k {
			case "auto_fight":
				return "auto_attack", raw, true
			case "legacy_only":
				return "", nil, false
			}
			return k, raw, true
		}}}}
	v := newEnv(t, d)
	v.exec(t, `INSERT INTO account_settings (account_id, version, schema_version, updated_at) VALUES ($1, 4, 1, $2)`, acct, t0)
	v.exec(t, `INSERT INTO settings (account_id, key, value, schema_version, updated_at) VALUES
		($1, 'auto_fight', 'true', 1, $2), ($1, 'legacy_only', '1', 1, $2), ($1, 'click_move', 'false', 1, $2)`, acct, t0)
	got := v.view(t, char, kindSettings).GetSettings()
	if got.GetVersion() != 4 || len(got.GetValues()) != 9 || !proto.Equal(valueOf(got, "auto_attack"), boolV("auto_attack", true)) ||
		!proto.Equal(valueOf(got, "click_move"), boolV("click_move", false)) || valueOf(got, "legacy_only") != nil {
		t.Errorf("migrated view %v", got)
	}
	wantResult(t, "write", v.writeSettings(t, "m1", &pb.SettingsWrite{Values: []*pb.SettingValue{boolV("confirm_hostile", false)}},
		expect(settings.TargetSettings, 4)), 0)
	if n := v.int(t, `SELECT count(*) FROM settings WHERE schema_version <> 2 OR key IN ('auto_fight', 'legacy_only')`); n != 0 {
		t.Errorf("%d rows not rewritten", n)
	}
	if n := v.int(t, `SELECT schema_version FROM account_settings WHERE account_id = $1`, acct); n != 2 {
		t.Errorf("header schema %d", n)
	}
	if got := v.view(t, other, kindSettings).GetSettings(); !proto.Equal(valueOf(got, "auto_attack"), boolV("auto_attack", true)) ||
		got.GetVersion() != 5 {
		t.Errorf("after rewrite %v", got)
	}
}

func containsKind(v *pb.AssetViewSync, k pb.AssetViewKind) bool {
	for _, x := range v.GetKindsIncluded() {
		if x == k {
			return true
		}
	}
	return false
}
