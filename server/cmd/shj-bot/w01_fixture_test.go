package main

import (
	"path/filepath"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/cmd/internal/worldload"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
)

// w01 is the real repository data the offline tests read: the w01 env
// (configuration plus the baked map) and the configuration snapshot, loaded
// once per test binary. Loading data/config and baking w01 took about 15 s
// each under -race and machine load, and five tests did it twice per call
// (loadEnv plus loadCh1Data). The env and the snapshot are read-only here
// (the snapshot hands out copies of its rows; the integration suites share
// one env the same way).
var w01 struct {
	once sync.Once
	e    *env
	snap *gamedata.Snapshot
	err  error
}

func w01Env(t *testing.T) (*env, *gamedata.Snapshot) {
	t.Helper()
	w01.once.Do(func() {
		dir := filepath.Join("..", "..", "..", "data")
		if w01.e, w01.err = loadEnv(dir, "w01"); w01.err != nil {
			return
		}
		w01.snap, w01.err = worldload.Config(filepath.Join(dir, "config"), filepath.Join(dir, "schema"))
	})
	if w01.err != nil {
		t.Fatal(w01.err)
	}
	return w01.e, w01.snap
}

// w01Ch1Data is a fresh chapter data bound from the real w01 configuration
// and map, as loadCh1Data binds it (loadCh1Data is worldload.Config plus
// bindCh1Data). Each call binds a new value, so a test may change it.
func w01Ch1Data(t *testing.T) *ch1Data {
	t.Helper()
	e, snap := w01Env(t)
	d, err := bindCh1Data(snap.TableRows, e.nv.m)
	if err != nil {
		t.Fatal(err)
	}
	return d
}
