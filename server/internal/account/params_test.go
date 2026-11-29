package account_test

import (
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

func repoData(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("no caller")
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "data")
}

// The formal data/config holds the parameter values the integration tests
// use (ACCOUNT-AUTH-RATE-V1, DEC-2026-106②; ACCOUNT-SESSION-V1,
// DEC-2026-108), and BindSessionParams reads them.
func TestFormalParams(t *testing.T) {
	data := repoData(t)
	reg, err := schema.Load(filepath.Join(data, "schema"))
	if err != nil {
		t.Fatal(err)
	}
	l := &gamedata.Loader{Schemas: reg, Clock: clock.NewFake(time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC))}
	snap, err := l.Load(filepath.Join(data, "config"))
	if err != nil {
		t.Fatal(err)
	}
	rate, err := bind.BindAuthRate(snap)
	if err != nil || rate != authRate {
		t.Errorf("auth rate %+v %v, want %+v", rate, err, authRate)
	}
	sp, err := account.BindSessionParams(snap)
	if err != nil || sp != sessionParams {
		t.Errorf("session params %+v %v, want %+v", sp, err, sessionParams)
	}
	cr, err := account.BindCharacterRules(snap, nil)
	if err != nil || !reflect.DeepEqual(cr, charRules) {
		t.Errorf("character rules %+v %v, want %+v", cr, err, charRules)
	}
}
