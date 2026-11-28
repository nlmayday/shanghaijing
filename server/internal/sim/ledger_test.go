package sim

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

var occupancyFile = filepath.Join("..", "rules", "econ", "testdata", "quest_occupancy.txt")

func ledgerInput(t *testing.T) LedgerInput {
	t.Helper()
	snap := formalSnapshot(t)
	b := bind.Bind(snap)
	if err := b.Err(bind.Econ); err != nil {
		t.Fatal(err)
	}
	notes, err := bind.BudgetNotes(snap)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(occupancyFile)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	occ, err := ParseQuestOccupancy(f)
	if err != nil {
		t.Fatal(err)
	}
	return LedgerInput{Params: b.Econ.Params, Notes: notes, Occupancy: occ}
}

func findLine(lines []LedgerLine, id, res string) (LedgerLine, bool) {
	for _, l := range lines {
		if l.Account == id && l.Resource == res {
			return l, true
		}
	}
	return LedgerLine{}, false
}

// DEC-2026-085, 087: the equipment component is a line without a cap and
// BUD-COMP is outside the natural budget.
func TestLedgerEquipmentAndComp(t *testing.T) {
	in := ledgerInput(t)
	lines, _, err := LedgerLines(in, "huashen")
	if err != nil {
		t.Fatal(err)
	}
	eq, ok := findLine(lines, EquipmentID, ResEquipment)
	if !ok || !eq.Uncapped || eq.Unit != UnitPiece || eq.UsedMicro != 3*Micro {
		t.Errorf("equipment line %+v (%v), want uncapped 3 pieces per hour (0.5 per 10-minute R_i)", eq, ok)
	}
	comp, ok := findLine(lines, "BUD-COMP", ResStone)
	if !ok || !comp.OutsideNatural || !comp.Uncapped {
		t.Errorf("BUD-COMP line %+v (%v), want outside the natural budget, uncapped", comp, ok)
	}
	if a, ok := findLine(lines, "BUD-ACHIEVE", ResMaterial); !ok || a.CapMicro != 0 || a.Uncapped {
		t.Errorf("BUD-ACHIEVE material %+v (%v), want a 0 cap", a, ok)
	}
}

// P0-D13: the five realms' quest totals equal the B13 expectation file
// (00 §3.4 actual occupancy) and no account is over its cap (P0-G07).
func TestLedgerReportMatchesB13(t *testing.T) {
	in := ledgerInput(t)
	rep, err := Ledger(in)
	if err != nil {
		t.Fatal(err)
	}
	totals := sectionByTitle(t, rep, "任务预算实际占用合计")
	src, err := os.ReadFile(occupancyFile)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, line := range strings.Split(string(src), "\n") {
		f := strings.Fields(line)
		if len(f) != 5 || f[0] != "total" {
			continue
		}
		n++
		for i, col := range []struct {
			name  string
			scale float64
		}{{"stone_r", 100}, {"cult_s", 10000}, {"material", 100}} {
			got, err := strconv.ParseFloat(cell(t, totals, f[1], col.name), 64)
			if err != nil {
				t.Fatal(err)
			}
			want, _ := strconv.ParseFloat(f[2+i], 64)
			if math.Abs(got*col.scale-want) > 1+1e-9 {
				t.Errorf("%s %s = %v, B13 %v/%v", f[1], col.name, got, want, col.scale)
			}
		}
		if cell(t, totals, f[1], "over") != "0" {
			t.Errorf("%s has accounts over the cap", f[1])
		}
	}
	if n != 5 {
		t.Fatalf("%d total rows", n)
	}
	if len(rep.Review) != 0 {
		t.Errorf("review %v, want none", rep.Review)
	}
	for _, r := range []build.RealmID{"lianqi", "huashen"} {
		sectionByTitle(t, rep, "账户明细 "+string(r))
	}
}

func sectionByTitle(t *testing.T, r Report, title string) Section {
	t.Helper()
	for _, s := range r.Sections {
		if s.Title == title {
			return s
		}
	}
	t.Fatalf("no section %q", title)
	return Section{}
}
