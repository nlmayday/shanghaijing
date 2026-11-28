package checkbind

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/check"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

var repoData = filepath.Join("..", "..", "..", "..", "data")

func formal(t *testing.T) (*gamedata.Snapshot, *schema.Registry) {
	t.Helper()
	reg, err := schema.Load(filepath.Join(repoData, "schema"))
	if err != nil {
		t.Fatal(err)
	}
	l := &gamedata.Loader{Schemas: reg, Clock: clock.NewFake(time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC))}
	s, err := l.Load(filepath.Join(repoData, "config"))
	if err != nil {
		t.Fatal(err)
	}
	return s, reg
}

// The adapter hands gamedata/bind's bindings to the checks: the item and
// skill bindings run; forge (vendor price) and loot (luck rule) wait for
// data and say so instead of failing (P0-D11: 打开 CFG-CHK-003、007、015).
func TestBindersOnFormalConfig(t *testing.T) {
	snap, reg := formal(t)
	b := Binders()
	if _, err := b.Item(snap); err != nil {
		t.Fatalf("item: %v", err)
	}
	sk, err := b.Skill(snap)
	if err != nil || len(sk.Params.Skills) == 0 || len(sk.Exceptions) == 0 {
		t.Fatalf("skill: %v (%d skills, %d exceptions)", err, len(sk.Params.Skills), len(sk.Exceptions))
	}
	for name, err := range map[string]error{"forge": errOf(b.Forge(snap)), "loot": errOf(b.Loot(snap))} {
		var w *check.WaitError
		if err != nil && !errors.As(err, &w) {
			t.Errorf("%s: %v, want nil or a WaitError", name, err)
		}
	}
	targets, machines, err := check.LoadSupport(filepath.Join(repoData, "schema"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := &check.Context{Snap: snap, Schemas: reg, Targets: targets, StateMachines: machines, Binders: b}
	rep := check.Default().Run(ctx, nil)
	for _, l := range rep.Results {
		switch l.ID {
		case "CFG-CHK-007":
			if l.Status == check.StatusDisabled && strings.Contains(l.Reason, "P0-D11") {
				t.Errorf("CFG-CHK-007 still waits for the binding: %+v", l)
			}
		case check.ExtraSkillBudget:
			if l.Status != check.StatusActive {
				t.Errorf("skill budget check not active: %+v", l)
			}
			// Missing budget inputs (ISS-105) are warnings, not violations.
			if l.Failed() {
				t.Errorf("skill budget blocks on the formal configuration: %+v", l.Findings)
			}
		case "CFG-CHK-003":
			for _, f := range l.Findings {
				if strings.Contains(f.Message, "binding") {
					t.Errorf("CFG-CHK-003 binding failure: %s", f.Message)
				}
			}
		}
	}
}

func errOf[T any](_ T, err error) error { return err }
