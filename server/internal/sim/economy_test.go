package sim

import (
	"reflect"
	"strings"
	"testing"
)

func econInput(t *testing.T) EconomyInput {
	t.Helper()
	in, err := NewEconomyInput(formalBundle(t), formalSnapshot(t))
	if err != nil {
		t.Fatal(err)
	}
	in.Seed = 3
	return in
}

// The base scenario is read from its scenario file; unknown fields fail.
func TestEconomyScenarioLoads(t *testing.T) {
	sc, err := LoadEconomyScenario("baseline")
	if err != nil {
		t.Fatal(err)
	}
	if sc.ID != "baseline" || sc.Days != 365 || sc.Players <= 0 || sc.DailyMilliHours <= 0 {
		t.Errorf("baseline %+v", sc)
	}
	if _, err := ParseEconomyScenario([]byte("id: x\ndays: 1\nplayers: 1\ndaily_milli_hours: 1000\nbogus: 1\n")); err == nil {
		t.Error("unknown scenario field accepted")
	}
	if _, err := LoadEconomyScenario("nope"); err == nil {
		t.Error("missing scenario accepted")
	}
}

// 365 days of the base scenario: every day the stone stock changes by mint
// minus consumption minus tax, every asset stock by drops plus process
// output minus process input, salvage and destruction, and no balance or
// stock goes negative (11 §11.1, §11.3 第 6 条; P0-D14 测试先行 5).
func TestEconomyBaselineLedgerCloses(t *testing.T) {
	in := econInput(t)
	days, err := EconomyRun(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 365 {
		t.Fatalf("%d days, want 365", len(days))
	}
	var mint, consume, tax, trades, salvage, craftIn int64
	for _, d := range days {
		s := d.Stone
		if s.Close-s.Open != s.Mint-s.Consume-s.Tax || !s.Closed {
			t.Fatalf("day %d stone does not close: %+v", d.Day, s)
		}
		for _, a := range []AssetLedger{d.Equipment, d.Material} {
			if a.Close-a.Open != a.Drops+a.CraftOut-a.CraftIn-a.Salvage-a.Destroy || !a.Closed {
				t.Fatalf("day %d %s does not close: %+v", d.Day, a.Kind, a)
			}
		}
		if d.MinBalance < 0 || d.MinStock < 0 {
			t.Fatalf("day %d negative balance %d or stock %d", d.Day, d.MinBalance, d.MinStock)
		}
		mint, consume, tax, trades = mint+s.Mint, consume+s.Consume, tax+s.Tax, trades+d.Trades
		salvage, craftIn = salvage+d.Equipment.Salvage, craftIn+d.Material.CraftIn
	}
	if mint == 0 || consume == 0 || tax == 0 || trades == 0 || salvage == 0 || craftIn == 0 {
		t.Errorf("a flow never moved: mint %d consume %d tax %d trades %d salvage %d enhance input %d", mint, consume, tax, trades, salvage, craftIn)
	}
	again, err := EconomyRun(in)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(days, again) {
		t.Error("two runs with the same seed differ")
	}
}

func TestEconomyReport(t *testing.T) {
	rep, err := Economy(econInput(t))
	if err != nil {
		t.Fatal(err)
	}
	md := rep.Markdown()
	for _, want := range []string{"账本方程", "灵石账本", "资产账本", "回收率", "365"} {
		if !strings.Contains(md, want) {
			t.Errorf("report misses %q", want)
		}
	}
}
