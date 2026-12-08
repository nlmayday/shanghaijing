package status_test

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
)

var formal struct {
	once   sync.Once
	snap   *gamedata.Snapshot
	params combat.Params
	err    error
}

// load binds the formal configuration once.
func load(tb testing.TB) (*gamedata.Snapshot, combat.Params) {
	tb.Helper()
	f := &formal
	f.once.Do(func() {
		data := filepath.Join("..", "..", "..", "..", "..", "data")
		reg, err := schema.Load(filepath.Join(data, "schema"))
		if err != nil {
			f.err = err
			return
		}
		snap, err := (&gamedata.Loader{Schemas: reg, Clock: clock.NewFake(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC))}).Load(filepath.Join(data, "config"))
		if err != nil {
			f.err = err
			return
		}
		b := bind.Bind(snap)
		if err := b.Err(bind.Combat); err != nil {
			f.err = err
			return
		}
		f.snap, f.params = snap, b.Combat.Params
	})
	if f.err != nil {
		tb.Fatal(f.err)
	}
	return f.snap, f.params
}

// params is the formal status dictionary.
func params(tb testing.TB) combat.Params {
	tb.Helper()
	_, p := load(tb)
	return p
}

// withRow is p with one more dictionary row (a KEEP row the formal data
// does not have yet: DEC-2026-072 makes every first-release status REMOVE).
func withRow(p combat.Params, d combat.StatusDef) combat.Params {
	out := p
	out.Control.Statuses = append(append([]combat.StatusDef(nil), p.Control.Statuses...), d)
	return out
}

func str(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

func i64(v any) int64 {
	switch x := v.(type) {
	case int:
		return int64(x)
	case int64:
		return x
	case float64:
		return int64(x)
	}
	return 0
}
