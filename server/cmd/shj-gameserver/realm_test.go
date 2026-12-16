package main

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/realm"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

func formalPrepared(t *testing.T, env account.Environment) *prepared {
	t.Helper()
	data := filepath.Join("..", "..", "..", "data")
	s := settings{configDir: filepath.Join(data, "config"), schemaDir: filepath.Join(data, "schema"), env: env}
	snap, err := loadConfig(s)
	if err != nil {
		t.Fatal(err)
	}
	return &prepared{s: s, snap: snap}
}

// P2-B09: the formal configuration registers REALM_BREAKTHROUGH; the
// temporary switch is open in dev and closed in production.
func TestRealmRegisteredAndSwitchByEnvironment(t *testing.T) {
	p := formalPrepared(t, account.EnvDev)
	rules, err := bindGrowth(p)
	if err != nil {
		t.Fatal(err)
	}
	if !rules.Open(4) {
		t.Error("dev: the breakthrough from node 4 is closed")
	}
	reg := tx.NewRegistry()
	if err := registerRealm(reg, rules, p, accountdb.New(nil)); err != nil {
		t.Fatal(err)
	}
	if _, ok := reg.Lookup(pb.AssetOperation_ASSET_OPERATION_REALM_BREAKTHROUGH); !ok {
		t.Error("REALM_BREAKTHROUGH not registered")
	}
	prod, err := bindGrowth(formalPrepared(t, account.EnvProduction))
	if err != nil {
		t.Fatal(err)
	}
	if prod.Open(4) {
		t.Error("production: the temporary breakthrough is open")
	}
}

type fakeState struct {
	st  realm.State
	err error
}

func (f fakeState) State(context.Context, int64) (realm.State, error) { return f.st, f.err }

// The world's growth reader carries the state through unchanged.
func TestProgressReaderAdapter(t *testing.T) {
	r := progressReader{rd: fakeState{st: realm.State{Node: 4, Cultivation: 3500, Required: 3500, Ready: true, Enabled: true,
		Full: true, NameKey: "loc.realm.node_04.name", Version: 9}}}
	p, err := r.Progress(context.Background(), 11)
	want := port.Progress{Version: 9, Node: build.Node(4), Cultivation: 3500, Required: 3500, Ready: true, Enabled: true,
		Full: true, NameKey: "loc.realm.node_04.name"}
	if err != nil || p != want {
		t.Fatalf("progress %+v %v", p, err)
	}
	boom := errors.New("db down")
	if _, err := (progressReader{rd: fakeState{err: boom}}).Progress(context.Background(), 11); !errors.Is(err, boom) {
		t.Fatalf("error %v", err)
	}
}
