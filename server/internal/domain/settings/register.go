package settings

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/settingsdb"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// EventAccessibilityChanged is emitted per changed accessibility key.
const EventAccessibilityChanged = "accessibility.setting.changed"

// Expected-version targets (asset.proto ExpectedVersion).
const (
	TargetSettings = "settings"
	TargetHotbar   = "hotbar"
)

// SchemaVersion is the current structure version of both stores.
const SchemaVersion = 1

// SettingMigration moves one stored setting from version from to from+1;
// keep false drops it.
type SettingMigration func(key string, raw json.RawMessage) (newKey string, newRaw json.RawMessage, keep bool)

// HotbarMigration moves a stored slots array from version from to from+1.
type HotbarMigration func(raw json.RawMessage) (json.RawMessage, error)

// Migrations are the structure versions and the steps between them. The
// zero value is the current version with no steps.
type Migrations struct {
	SettingsVersion int // 0: SchemaVersion
	Settings        map[int]SettingMigration
	HotbarVersion   int // 0: SchemaVersion
	Hotbar          map[int]HotbarMigration
}

// Deps are what the handlers need.
type Deps struct {
	Rules      Rules
	Migrations Migrations
}

var (
	settingsCodes = []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, pb.ErrorCode_ERROR_CODE_SETTINGS_KEY_UNKNOWN,
		pb.ErrorCode_ERROR_CODE_SETTINGS_VALUE_INVALID, pb.ErrorCode_ERROR_CODE_ASSET_STALE_VERSION}
	hotbarCodes = []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, pb.ErrorCode_ERROR_CODE_SETTINGS_HOTBAR_SLOT_INVALID,
		pb.ErrorCode_ERROR_CODE_SETTINGS_HOTBAR_ENTRY_INVALID, pb.ErrorCode_ERROR_CODE_ASSET_STALE_VERSION}
)

// Register adds SETTINGS_WRITE and HOTBAR_WRITE.
func Register(reg *tx.Registry, d Deps) error {
	if len(d.Rules.Defs) == 0 || d.Rules.Bars < 1 || d.Rules.SlotsPerBar < 1 {
		return errors.New("settings: Register needs the bound rules")
	}
	if err := reg.Register(tx.Handler{Operation: pb.AssetOperation_ASSET_OPERATION_SETTINGS_WRITE, Scope: tx.ScopeAccount,
		Locks: func(c tx.Command) ([]tx.LockKey, error) {
			return []tx.LockKey{{Type: tx.ResAccount, ID: c.Account}}, nil
		},
		Events: []string{EventAccessibilityChanged}, Codes: settingsCodes, Run: d.writeSettings}); err != nil {
		return err
	}
	return reg.Register(tx.Handler{Operation: pb.AssetOperation_ASSET_OPERATION_HOTBAR_WRITE, Scope: tx.ScopeCharacter,
		Locks: func(c tx.Command) ([]tx.LockKey, error) {
			return []tx.LockKey{{Type: tx.ResCharacter, ID: c.Actor}}, nil
		},
		NoEvents: true, Codes: hotbarCodes, Run: d.writeHotbar})
}

// expected is the client's expected version of target; ok is false when
// the command states none.
func expected(c *pb.AssetCommand, target string) (int64, bool) {
	for _, e := range c.GetExpectedVersions() {
		if e.GetTargetId() == target {
			return int64(e.GetVersion()), true
		}
	}
	return 0, false
}

// checkWrite validates a settings write before any read: every key
// appears once, values fit their definitions, reset keys are registered.
func (r Rules) checkWrite(w *pb.SettingsWrite) pb.ErrorCode {
	seen := map[string]bool{}
	for _, v := range w.GetValues() {
		if seen[v.GetKey()] {
			return pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT
		}
		seen[v.GetKey()] = true
		if code := r.validate(v); code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
			return code
		}
	}
	for _, k := range w.GetResetKeys() {
		if seen[k] {
			return pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT
		}
		seen[k] = true
		if _, ok := r.Defs[k]; !ok {
			return pb.ErrorCode_ERROR_CODE_SETTINGS_KEY_UNKNOWN
		}
	}
	return pb.ErrorCode_ERROR_CODE_UNSPECIFIED
}

func (d Deps) writeSettings(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	body := w.Cmd.Body.GetSettingsWrite()
	if body == nil {
		return tx.FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), nil
	}
	if code := d.Rules.checkWrite(body); code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return tx.Reject(code), nil
	}
	row, err := settingsdb.LockSettings(ctx, w.Tx, w.Cmd.Account)
	if err != nil {
		return tx.Outcome{}, err
	}
	cur, err := d.load(row)
	if err != nil {
		return tx.Outcome{}, err
	}
	if want, ok := expected(w.Cmd.Body, TargetSettings); ok && want != cur.version {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_ASSET_STALE_VERSION), nil
	}
	next := stored{version: cur.version + 1, values: map[string]*pb.SettingValue{}}
	for k, v := range cur.values {
		next.values[k] = v
	}
	for _, v := range body.GetValues() {
		next.values[v.GetKey()] = v
	}
	for _, k := range body.GetResetKeys() {
		delete(next.values, k)
	}
	if err := settingsdb.SaveSettings(ctx, w.Tx, w.Cmd.Account, d.record(next), w.Now); err != nil {
		return tx.Outcome{}, err
	}
	d.announce(w, cur, next)
	return tx.Success(&pb.AssetViewSync{Settings: d.view(next)}), nil
}

// record is the stored form of s at the current structure version.
func (d Deps) record(s stored) settingsdb.Settings {
	ver := d.Migrations.settingsVersion()
	out := settingsdb.Settings{Version: s.version, SchemaVersion: ver}
	keys := make([]string, 0, len(s.values))
	for k := range s.values {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		out.Values = append(out.Values, settingsdb.Value{Key: k, Raw: encode(s.values[k]), SchemaVersion: ver})
	}
	return out
}

// announce queues accessibility.setting.changed for each accessibility
// key whose effective value changed.
func (d Deps) announce(w *tx.Work, before, after stored) {
	effective := func(s stored, k string) string {
		if v, ok := s.values[k]; ok {
			return text(v)
		}
		return text(d.Rules.Defs[k].Default)
	}
	for _, k := range d.Rules.Order {
		if !d.Rules.Defs[k].Accessibility {
			continue
		}
		b, a := effective(before, k), effective(after, k)
		if a == b {
			continue
		}
		w.Emit(telemetry.Event{Name: EventAccessibilityChanged, Class: telemetry.ClassDomain, OccurredUnixMs: w.Now.UnixMilli(),
			Account: w.Cmd.Account, Fields: []telemetry.Field{telemetry.String("setting", k), telemetry.String("before", b),
				telemetry.String("after", a)}})
	}
}
