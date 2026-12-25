package main

import (
	"strings"
	"testing"
)

// P2-D10 fixture tests (07_qa/02 §6; 02_requirements/10 §13.2): the
// fixtures are real settlement plans of the game server's planner, turned
// into the records the database mode reads, then changed by hand.

// A clean region boss fixture is judged consistent: no cell outside its
// simultaneous interval, no exact check broken.
func TestCleanFixtureConsistent(t *testing.T) {
	env := repoEnv(t)
	s := stratumOf(t, env, "REGION_BOSS")
	r := Judge(env, tallyOf(bossRecords(t, env)))
	if r.Verdict != VerdictConsistent || r.Inconsistent != 0 || len(r.Errors) != 0 {
		t.Fatalf("clean fixture: %s, %d inconsistent, errors %v", r.Verdict, r.Inconsistent, r.Errors)
	}
	if c := cellOf(t, r, s.Monster, "equip.grade.xian"); c.Verdict != CellConsistent {
		t.Fatalf("xian cell %+v", c)
	}
}

// One cell's probability skewed by hand (every fourth 宝 becomes 仙, about
// 5% → 26%) is judged 不一致, and so is the report.
func TestSkewedCellInconsistent(t *testing.T) {
	env := repoEnv(t)
	s := stratumOf(t, env, "REGION_BOSS")
	ds := bossRecords(t, env)
	k := 0
	for i := range ds {
		for j := range ds[i].Rolls {
			if e := ds[i].Rolls[j].Equipment; e != nil && e.Grade == "bao" {
				if k%4 == 0 {
					ds[i].Rolls[j].Equipment = &Equip{Grade: "xian", Slot: e.Slot, Aptitude: e.Aptitude}
				}
				k++
			}
		}
	}
	r := Judge(env, tallyOf(ds))
	if c := cellOf(t, r, s.Monster, "equip.grade.xian"); c.Verdict != CellInconsistent {
		t.Fatalf("skewed xian cell %+v", c)
	}
	if r.Verdict != VerdictInconsistent {
		t.Fatalf("report verdict %s", r.Verdict)
	}
}

// A cell whose expected hits fall short of the tail rule (07_qa/02 §6:
// expected hits ≥ 1000) is 样本不足, never passed, and a report with no
// judged cell is not 与基线一致.
func TestUnderSampledCellNotPassed(t *testing.T) {
	env := repoEnv(t)
	s := stratumOf(t, env, "NORMAL")
	r := Judge(env, tallyOf(records(t, env, s, 300)))
	c := cellOf(t, r, s.Monster, "equip.success")
	if c.Verdict != CellInsufficient {
		t.Fatalf("300 normal deaths: equip.success %+v", c)
	}
	for _, x := range r.Cells {
		if x.Verdict == CellInsufficient && x.Passed() {
			t.Fatalf("insufficient cell counted as passed: %+v", x)
		}
	}
	if r.Verdict == VerdictConsistent {
		t.Fatalf("under-sampled report says %s", r.Verdict)
	}
	if r.Insufficient == 0 {
		t.Fatal("no insufficient cell counted")
	}
}

// Two settlements of one death event are an error of the report.
func TestTwoSettlementsOneDeathIsError(t *testing.T) {
	env := repoEnv(t)
	ds := bossRecords(t, env)
	ds = append(ds, ds[17])
	r := Judge(env, tallyOf(ds))
	if len(r.Errors) != 1 || !strings.Contains(r.Errors[0], ds[17].Event) {
		t.Fatalf("errors %v", r.Errors)
	}
	if r.Verdict != VerdictDataError {
		t.Fatalf("verdict %s", r.Verdict)
	}
}

// Only source class NATURAL counts: settlements of test and quest sources
// (here all of them hugely skewed) are excluded and counted apart, and the
// cells equal those of the natural settlements alone.
func TestOnlyNaturalCounts(t *testing.T) {
	env := repoEnv(t)
	natural := bossRecords(t, env)
	want := Judge(env, tallyOf(natural))
	mixed := append([]Death(nil), natural...)
	for i, class := range []string{"TEST", "QUEST", "GM"} {
		for j := range 3000 {
			d := natural[j]
			d.Event = d.Event + "-" + class
			d.Classes = []string{class}
			if i == 1 {
				d.Classes = []string{"NATURAL", class} // one quest-sourced instance taints the settlement
			}
			d.Rolls = skewAll(d.Rolls)
			mixed = append(mixed, d)
		}
	}
	got := Judge(env, tallyOf(mixed))
	if got.Excluded["TEST"] != 3000 || got.Excluded["NATURAL+QUEST"] != 3000 || got.Excluded["GM"] != 3000 {
		t.Fatalf("excluded %v", got.Excluded)
	}
	if got.Verdict != want.Verdict || len(got.Cells) != len(want.Cells) {
		t.Fatalf("verdict %s/%s, %d/%d cells", got.Verdict, want.Verdict, len(got.Cells), len(want.Cells))
	}
	for i := range got.Cells {
		if got.Cells[i].N != want.Cells[i].N || got.Cells[i].Hits != want.Cells[i].Hits {
			t.Fatalf("cell %s %s changed: %+v vs %+v", got.Cells[i].Monster, got.Cells[i].Metric, got.Cells[i], want.Cells[i])
		}
	}
}

func skewAll(rs []Roll) []Roll {
	out := make([]Roll, len(rs))
	for i, r := range rs {
		r.Hit = true
		if r.Equipment != nil {
			r.Equipment = &Equip{Grade: "shen", Slot: r.Equipment.Slot, Aptitude: r.Equipment.Aptitude}
		}
		out[i] = r
	}
	return out
}

// A drop given to a participant who did not qualify breaks the exact
// recipient check (10 §7: only the qualified share).
func TestIneligibleRecipientInconsistent(t *testing.T) {
	env := repoEnv(t)
	s := stratumOf(t, env, "REGION_BOSS")
	ds := bossRecords(t, env)[:2_000]
	for j := range ds[5].Rolls {
		if ds[5].Rolls[j].Recipient != 0 {
			ds[5].Rolls[j].Recipient = LastHitter
			break
		}
	}
	r := Judge(env, tallyOf(ds))
	if c := cellOf(t, r, s.Monster, "recipient.ineligible"); c.Verdict != CellInconsistent || c.Hits != 1 {
		t.Fatalf("ineligible cell %+v", c)
	}
}
