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
	// account/deletion (P2-B16, 15 §3.3): 7-day recycle, 3 per 30 days,
	// names kept 30 days; the sweep pacing is a placeholder.
	if dr, err := account.BindDeletionRules(snap); err != nil || dr != deletionRules {
		t.Errorf("deletion rules %+v %v, want %+v", dr, err, deletionRules)
	}
	// ACCOUNT-PASSWORD-V1 (ISS-150 ruling): OWASP Argon2id floor m=19 MiB,
	// t=2, p=1; names 4–20, passwords 8–64.
	pp, err := account.BindPasswordParams(snap)
	want := account.PasswordParams{
		Argon2: account.Argon2Params{MemoryKiB: 19 * 1024, Time: 2, Threads: 1, SaltBytes: 16, KeyBytes: 32},
		Policy: account.CredentialPolicy{NameMinChars: 4, NameMaxChars: 20, PasswordMinChars: 8, PasswordMaxChars: 64},
	}
	if err != nil || pp != want {
		t.Errorf("password params %+v %v, want %+v", pp, err, want)
	}
	cr, err := account.BindCharacterRules(snap, nil)
	if err != nil || !reflect.DeepEqual(cr, charRules) {
		t.Errorf("character rules %+v %v, want %+v", cr, err, charRules)
	}
}

// agreementVersion and agreementRules mirror data/config
// compliance/user_agreement (P2-B18).
const agreementVersion = 1

var agreementRules = account.AgreementRules{Version: agreementVersion, DocumentKey: "loc.agreement.v1.body"}

// P2-B18: the formal configuration holds the current registration
// agreement (compliance/user_agreement) and the server list
// (liveops/servers: one server, new, recommended, the current one).
func TestFormalPortalConfig(t *testing.T) {
	data := repoData(t)
	reg, err := schema.Load(filepath.Join(data, "schema"))
	if err != nil {
		t.Fatal(err)
	}
	l := &gamedata.Loader{Schemas: reg, Clock: clock.NewFake(time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC))}
	snap, err := l.Load(filepath.Join(data, "config"))
	if err != nil {
		t.Fatal(err)
	}
	if ar, err := account.BindAgreement(snap); err != nil || ar != agreementRules {
		t.Errorf("agreement %+v %v, want %+v", ar, err, agreementRules)
	}
	servers, err := account.BindServers(snap)
	want := []account.ServerEntry{{ID: "server_qingqiu", NameKey: "loc.server.qingqiu.name", Status: account.ServerNew,
		Recommended: true, SortOrder: 1, Current: true}}
	if err != nil || !reflect.DeepEqual(servers, want) {
		t.Errorf("servers %+v %v, want %+v", servers, err, want)
	}
}
