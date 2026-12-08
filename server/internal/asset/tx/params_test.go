package tx_test

import (
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

func formalSnapshot(t *testing.T) *gamedata.Snapshot {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("no caller")
	}
	data := filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "data")
	reg, err := schema.Load(filepath.Join(data, "schema"))
	if err != nil {
		t.Fatal(err)
	}
	l := &gamedata.Loader{Schemas: reg, Clock: clock.NewFake(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC))}
	snap, err := l.Load(filepath.Join(data, "config"))
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

// P2-B04：两项必填运行配置来自 data/config ASSET-TX-V1：提交超时 5000 毫秒
// （05_technology/01§4.1），结果保留 7 天（DEC-2026-168①，ISS-245）；其余为占位工程参数.
func TestBindParamsFromFormalConfig(t *testing.T) {
	p, err := tx.BindParams(formalSnapshot(t))
	if err != nil {
		t.Fatal(err)
	}
	want := tx.Params{
		Config:          tx.Config{CommitTimeout: 5 * time.Second, ResultRetention: 7 * 24 * time.Hour},
		Workers:         8,
		QueueCap:        1024,
		UnknownAttempts: 3,
		UnknownBackoff:  500 * time.Millisecond,
		CleanupInterval: 10 * time.Minute,
		CleanupBatch:    1000,
	}
	if p != want {
		t.Errorf("params %+v, want %+v", p, want)
	}
}

func TestParamsValidate(t *testing.T) {
	good := tx.Params{Config: tx.Config{CommitTimeout: time.Second, ResultRetention: time.Hour}, Workers: 1, QueueCap: 1,
		UnknownBackoff: time.Millisecond, CleanupInterval: time.Minute, CleanupBatch: 1}
	if err := good.Validate(); err != nil {
		t.Fatalf("good params refused: %v", err)
	}
	for name, mutate := range map[string]func(*tx.Params){
		"no commit timeout":        func(p *tx.Params) { p.Config.CommitTimeout = 0 },
		"retention below timeout":  func(p *tx.Params) { p.Config.ResultRetention = time.Millisecond },
		"no workers":               func(p *tx.Params) { p.Workers = 0 },
		"no queue":                 func(p *tx.Params) { p.QueueCap = 0 },
		"negative unknown queries": func(p *tx.Params) { p.UnknownAttempts = -1 },
		"no backoff":               func(p *tx.Params) { p.UnknownBackoff = 0 },
		"no cleanup interval":      func(p *tx.Params) { p.CleanupInterval = 0 },
		"no cleanup batch":         func(p *tx.Params) { p.CleanupBatch = 0 },
	} {
		p := good
		mutate(&p)
		if err := p.Validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
