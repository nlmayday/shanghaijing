package sim

import (
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

func formalBundle(t *testing.T) bind.Bundle {
	t.Helper()
	return bind.Bind(formalSnapshot(t))
}

var (
	formalOnce sync.Once
	formalSnap *gamedata.Snapshot
	formalErr  error
)

// formalSnapshot loads the formal data/config once per test binary.
func formalSnapshot(t *testing.T) *gamedata.Snapshot {
	t.Helper()
	formalOnce.Do(func() {
		data := filepath.Join("..", "..", "..", "data")
		reg, err := schema.Load(filepath.Join(data, "schema"))
		if err != nil {
			formalErr = err
			return
		}
		formalSnap, formalErr = (&gamedata.Loader{Schemas: reg, Clock: clock.NewFake(time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC))}).Load(filepath.Join(data, "config"))
	})
	if formalErr != nil {
		t.Fatal(formalErr)
	}
	return formalSnap
}

func cell(t *testing.T, s Section, row, col string) string {
	t.Helper()
	ci := -1
	for i, c := range s.Columns {
		if c == col {
			ci = i
		}
	}
	for _, r := range s.Rows {
		if r[0] == row && ci >= 0 {
			return r[ci]
		}
	}
	t.Fatalf("section %q has no cell %s/%s", s.Title, row, col)
	return ""
}

// shj-sim cost (P0-D13): the node 20 full-set +0→+12 row is BG-08
// (1147 / 13764 / 55056), the node 20 weapon craft is 26 / 780 and its bao
// salvage 7, all from the B line's expectation files.
func TestCostReport(t *testing.T) {
	r, err := Cost(formalBundle(t))
	if err != nil {
		t.Fatal(err)
	}
	enh, craft, slots := r.Sections[0], r.Sections[1], r.Sections[2]
	if cell(t, enh, "20", "materials") != "1147" || cell(t, enh, "20", "stone_base") != "13764" || cell(t, enh, "20", "stone") != "55056" {
		t.Errorf("BG-08 row %v", enh.Rows[19])
	}
	// 22 §4.2: node 1 full set crafted once = 21 materials, 630 stone base.
	if cell(t, craft, "1", "craft_materials") != "21" || cell(t, craft, "1", "craft_stone_base") != "630" || cell(t, slots, "weapon", "craft_materials") != "26" {
		t.Errorf("craft node 1 %v, node 20 weapon %v", craft.Rows[0], slots.Rows[0])
	}
	if cell(t, slots, "weapon", "craft_stone_base") != "780" || cell(t, slots, "weapon", "salvage_bao") != "7" || cell(t, slots, "weapon", "reforge_materials") != "11" {
		t.Errorf("node 20 weapon %v", slots.Rows[0])
	}
	if len(enh.Rows) != 20 || len(r.Sections) < 4 {
		t.Errorf("%d enhance rows, %d sections", len(enh.Rows), len(r.Sections))
	}
}
