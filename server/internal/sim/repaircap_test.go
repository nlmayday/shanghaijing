package sim

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
)

func repairInput(t *testing.T) RepairCapInput {
	t.Helper()
	snap := formalSnapshot(t)
	in, err := NewRepairCapInput(bind.Bind(snap), snap)
	if err != nil {
		t.Fatal(err)
	}
	return in
}

// P0-G08 待核项“野生凡品魂的维修上限”: the wild fan soul at the huang cave
// is over the cap in every realm, 5.6 × in lianqi (fragments are not scaled
// by r, so the ratio falls in later realms; 24 §5); bound ling (xuan) and bao (di) souls stay
// within it in every realm.
func TestRepairCapRatios(t *testing.T) {
	in := repairInput(t)
	rows, err := RepairCapRows(in, 1)
	if err != nil {
		t.Fatal(err)
	}
	var fan, bound int
	for _, r := range rows {
		if r.Grade == "fan" && r.RiskTier == "HUANG" {
			fan++
			if !r.Over || (r.Realm == "lianqi" && r.RatioBPS != 56000) {
				t.Errorf("wild fan huang %s: ratio %d bps over %v, want over (lianqi 5.6)", r.Realm, r.RatioBPS, r.Over)
			}
		}
		if r.Bound {
			bound++
			if r.Over {
				t.Errorf("bound %s at %s in %s over the cap: %+v", r.Grade, r.RiskTier, r.Realm, r)
			}
		}
	}
	// DEC-2026-088: the charged cost is capped, so no row is over the cap
	// after capping; the wild fan soul at huang in lianqi pays 25 (no
	// fragment: one fragment's value 40 is above the cap).
	for _, r := range rows {
		if r.CappedOver || r.CappedCost > r.UnitCap || r.CappedCost > r.Cost {
			t.Errorf("%s %s %s after the cap: %+v", r.Grade, r.RiskTier, r.Realm, r)
		}
		if r.Grade == "fan" && r.RiskTier == "HUANG" && r.Realm == "lianqi" && (r.CappedCost != 25 || r.CappedFragments != 0) {
			t.Errorf("wild fan huang lianqi capped %+v", r)
		}
		if r.Bound && r.CappedCost != r.Cost {
			t.Errorf("bound row discounted: %+v", r)
		}
	}
	if fan != 5 || bound != 10 {
		t.Errorf("fan rows %d bound rows %d, want 5 and 10", fan, bound)
	}
	// A market price at 6 × the system minimum brings the wild fan soul
	// under the cap; 5 × does not.
	for mult, over := range map[int64]bool{5: true, 6: false} {
		rows, err := RepairCapRows(in, mult)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			if r.Grade == "fan" && r.RiskTier == "HUANG" && r.Realm == "lianqi" && r.Over != over {
				t.Errorf("market ×%d: wild fan over %v, want %v", mult, r.Over, over)
			}
		}
	}
}

func TestRepairCapReport(t *testing.T) {
	rep, err := RepairCap(repairInput(t))
	if err != nil {
		t.Fatal(err)
	}
	sec := sectionByTitle(t, rep, "维修上限比值（系统最低估值）")
	if got := cell(t, sec, "fan HUANG lianqi", "ratio"); got != "5.6" {
		t.Errorf("fan HUANG lianqi ratio %q", got)
	}
	if got := cell(t, sec, "fan HUANG lianqi", "capped_cost"); got != "25" {
		t.Errorf("fan HUANG lianqi capped cost %q", got)
	}
	for _, r := range sec.Rows {
		if cell(t, sec, r[0], "capped_over") != "false" {
			t.Errorf("row %s over the cap after capping", r[0])
		}
	}
	review := strings.Join(rep.Review, "\n")
	if !strings.Contains(review, "封顶后无格子超限") || strings.Contains(review, "须改维修参数") {
		t.Errorf("review %v", rep.Review)
	}
}
