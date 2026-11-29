package sim

import (
	"slices"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"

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

// DEC-2026-112② (24 §5, R-B): a wild fan soul costs no fragment and
// ceil(24 × r_soul) spirit stone per unit, so all 20 fan rows (every cave
// tier) are within the cap before capping (P1-D20); every other grade keeps
// its P0 price. The 5 ling rows at the huang cave stay over the cap
// (registered as an ISSUE for P2); bound ling (xuan) and bao (di) souls stay
// within it in every realm.
func TestRepairCapRatios(t *testing.T) {
	in := repairInput(t)
	rows, err := RepairCapRows(in, 1)
	if err != nil {
		t.Fatal(err)
	}
	realms := []build.RealmID{"lianqi", "zhuji", "jindan", "yuanying", "huashen"}
	price := map[build.Grade][]int64{
		"fan":  {24, 34, 48, 68, 96},
		"ling": {140, 182, 240, 323, 440},
		"bao":  {180, 222, 280, 363, 480},
		"xian": {220, 262, 320, 403, 520},
		"shen": {260, 302, 360, 443, 560},
	}
	var fan, bound, over int
	for _, r := range rows {
		i := slices.Index(realms, r.Realm)
		if i < 0 || r.Cost != price[r.Grade][i] {
			t.Errorf("%s %s %s: list price %d, want %v", r.Grade, r.RiskTier, r.Realm, r.Cost, price[r.Grade])
		}
		if r.Grade == "fan" {
			fan++
			if r.Over {
				t.Errorf("wild fan %s %s over the cap before capping: ratio %d bps", r.RiskTier, r.Realm, r.RatioBPS)
			}
		}
		if r.Over {
			over++
			if r.Grade != "ling" || r.RiskTier != "HUANG" {
				t.Errorf("%s %s %s over the cap, want only ling at huang", r.Grade, r.RiskTier, r.Realm)
			}
		}
		if r.Bound {
			bound++
			if r.Over {
				t.Errorf("bound %s at %s in %s over the cap: %+v", r.Grade, r.RiskTier, r.Realm, r)
			}
		}
	}
	if fan != 20 || bound != 10 || over != 5 {
		t.Errorf("fan rows %d bound rows %d over rows %d, want 20, 10 and 5", fan, bound, over)
	}
	// DEC-2026-088: the charged cost is capped, so no row is over the cap
	// after capping; the wild fan soul at huang in lianqi pays its list
	// price 24 (no fragment).
	for _, r := range rows {
		if r.CappedOver || r.CappedCost > r.UnitCap || r.CappedCost > r.Cost {
			t.Errorf("%s %s %s after the cap: %+v", r.Grade, r.RiskTier, r.Realm, r)
		}
		if r.Grade == "fan" && r.RiskTier == "HUANG" && r.Realm == "lianqi" && (r.CappedCost != 24 || r.CappedFragments != 0) {
			t.Errorf("wild fan huang lianqi capped %+v", r)
		}
		if r.Bound && r.CappedCost != r.Cost {
			t.Errorf("bound row discounted: %+v", r)
		}
	}
	// A market price at 2 × the system minimum brings every row under the cap.
	rows, err = RepairCapRows(in, 2)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Over {
			t.Errorf("market ×2: %s %s %s over the cap", r.Grade, r.RiskTier, r.Realm)
		}
	}
}

func TestRepairCapReport(t *testing.T) {
	rep, err := RepairCap(repairInput(t))
	if err != nil {
		t.Fatal(err)
	}
	sec := sectionByTitle(t, rep, "维修上限比值（系统最低估值）")
	if got := cell(t, sec, "fan HUANG lianqi", "ratio"); got != "0.96" {
		t.Errorf("fan HUANG lianqi ratio %q", got)
	}
	if got := cell(t, sec, "fan HUANG lianqi", "capped_cost"); got != "24" {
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
