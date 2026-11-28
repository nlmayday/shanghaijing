package sim

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

func fragmentInput(t *testing.T) FragmentInput {
	t.Helper()
	snap := formalSnapshot(t)
	in, err := NewFragmentInput(lootBundle(t), snap)
	if err != nil {
		t.Fatal(err)
	}
	return in
}

// DEC-2026-088 补充: the model's player-behaviour assumptions come from the
// SIM-FRAGMENT-V1 parameter set, and the worn affinity-tracked souls from
// the configured build slot count (08 §4: 2).
func TestFragmentParamsFromConfig(t *testing.T) {
	in := fragmentInput(t)
	p := in.Params
	if want := map[string]float64{"HUANG": 0.1, "XUAN": 0.2, "DI": 0.3, "TIAN": 0.5}; !reflect.DeepEqual(p.DeathRate, want) {
		t.Errorf("death rates %v", p.DeathRate)
	}
	if want := []float64{0.5, 1, 1.5}; !reflect.DeepEqual(p.Sensitivity, want) {
		t.Errorf("sensitivity %v", p.Sensitivity)
	}
	if want := map[build.Grade]float64{"fan": 0.9, "ling": 0.9, "bao": 0.7, "xian": 0.3, "shen": 0}; !reflect.DeepEqual(p.SalvageShare, want) {
		t.Errorf("salvage shares %v", p.SalvageShare)
	}
	if p.FieldShare != 0.7 || p.CaveShare != 0.3 {
		t.Errorf("combo shares %v %v", p.FieldShare, p.CaveShare)
	}
	want := []RealmCave{{"zhuji", "HUANG"}, {"jindan", "XUAN"}, {"yuanying", "DI"}, {"huashen", "TIAN"}}
	if !reflect.DeepEqual(p.Combos, want) {
		t.Errorf("combos %v", p.Combos)
	}
	if in.EquippedSouls != 2 {
		t.Errorf("worn souls %d, want the configured build slots 2", in.EquippedSouls)
	}
}

// slotOverride serves a snapshot with SOUL-SLOTS-V1 build_slots replaced.
type slotOverride struct {
	bind.Source
	slots int64
}

func (s slotOverride) ParamSet(id string) (gamedata.ParamSet, bool) {
	ps, ok := s.Source.ParamSet(id)
	if !ok || id != soulSlotsSet {
		return ps, ok
	}
	params := map[string]gamedata.Param{}
	for k, v := range ps.Params {
		params[k] = v
	}
	params["build_slots"] = gamedata.Param{Type: "_count", Value: s.slots}
	ps.Params = params
	return ps, true
}

func TestFragmentBuildSlotsNotHardCoded(t *testing.T) {
	in, err := NewFragmentInput(lootBundle(t), slotOverride{Source: formalSnapshot(t), slots: 3})
	if err != nil {
		t.Fatal(err)
	}
	if in.EquippedSouls != 3 {
		t.Errorf("worn souls %d with build_slots 3", in.EquippedSouls)
	}
}

// The combination verdict: 70% field + 30% of the realm's cave, per
// effective hour; repair scales with the death-rate multiplier.
func TestFragmentCombos(t *testing.T) {
	in := fragmentInput(t)
	combos, err := FragmentCombos(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(combos) != len(in.Params.Combos)*len(in.Params.Sensitivity) {
		t.Fatalf("%d combos", len(combos))
	}
	byKey := map[string]FragmentCombo{}
	for _, c := range combos {
		byKey[string(c.Realm)+f64(c.Scale)] = c
		if !near(c.Supply, 0.7*c.Field.Supply+0.3*c.Cave.Supply) || !near(c.Demand, 0.7*c.Field.Demand+0.3*c.Cave.Demand) {
			t.Errorf("%s ×%v: supply %v demand %v from %+v %+v", c.Realm, c.Scale, c.Supply, c.Demand, c.Field, c.Cave)
		}
		if c.Field.Repair != 0 {
			t.Errorf("%s: field repair %v (no affinity loss in the field)", c.Realm, c.Field.Repair)
		}
		if !near(c.Cave.DeathsPerHour, in.Params.DeathRate[c.CaveTier]*c.Scale) {
			t.Errorf("%s ×%v: deaths %v", c.Realm, c.Scale, c.Cave.DeathsPerHour)
		}
		if (c.Net >= 0) != c.Balanced() {
			t.Errorf("%s ×%v: net %v balanced %v", c.Realm, c.Scale, c.Net, c.Balanced())
		}
	}
	for _, rc := range in.Params.Combos {
		lo, hi := byKey[string(rc.Realm)+f64(0.5)], byKey[string(rc.Realm)+f64(1.5)]
		if !near(hi.Repair, 3*lo.Repair) {
			t.Errorf("%s: repair ×1.5 %v is not 3 × repair ×0.5 %v", rc.Realm, hi.Repair, lo.Repair)
		}
	}
}

// The cut column: for a short combination, the largest per-unit xian and
// shen repair fragment count that balances it (one more does not); a
// balanced combination needs no cut.
func TestFragmentRepairCut(t *testing.T) {
	in := fragmentInput(t)
	combos, err := FragmentCombos(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range combos {
		if c.Balanced() {
			if c.CutTo != -1 {
				t.Errorf("%s ×%v balanced but cut %d", c.Realm, c.Scale, c.CutTo)
			}
			continue
		}
		if !c.CutOK {
			at0 := netWithTopRepair(t, in, c, 0)
			if at0 >= 0 {
				t.Errorf("%s ×%v: no cut found but net at 0 is %v", c.Realm, c.Scale, at0)
			}
			continue
		}
		if netWithTopRepair(t, in, c, c.CutTo) < 0 || netWithTopRepair(t, in, c, c.CutTo+1) >= 0 {
			t.Errorf("%s ×%v: cut %d is not the largest balancing count", c.Realm, c.Scale, c.CutTo)
		}
	}
}

func netWithTopRepair(t *testing.T, in FragmentInput, c FragmentCombo, k int64) float64 {
	t.Helper()
	cut, err := withTopRepairFragments(in, k)
	if err != nil {
		t.Fatal(err)
	}
	cc, err := comboAt(cut, RealmCave{c.Realm, c.CaveTier}, c.Scale)
	if err != nil {
		t.Fatal(err)
	}
	return cc.Net
}

func near(a, b float64) bool { return math.Abs(a-b) <= 1e-9*math.Max(1, math.Abs(b)) }

// With no deaths the only demand left is washing; without soul drops
// supply is 0.
func TestFragmentModelEdges(t *testing.T) {
	in := fragmentInput(t)
	in.Realm, in.DeathScale = "jindan", 0
	rows, err := FragmentFlows(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Repair != 0 || r.Demand != r.Wash {
			t.Errorf("%s with no deaths: repair %v wash %v demand %v", r.Scene, r.Repair, r.Wash, r.Demand)
		}
		if r.Wash <= 0 && r.TopDropsPerHour > 0 {
			t.Errorf("%s: top souls drop but wash demand %v", r.Scene, r.Wash)
		}
	}
	in = fragmentInput(t)
	in.Realm, in.DeathScale, in.SoulDropScale = "jindan", 1, 0
	rows, err = FragmentFlows(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Supply != 0 {
			t.Errorf("%s with no soul drops: supply %v", r.Scene, r.Supply)
		}
	}
}

func TestFragmentReport(t *testing.T) {
	in := fragmentInput(t)
	secs, err := fragmentSections(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(secs) != 2 || len(secs[0].Rows) != 12 {
		t.Fatalf("sections %+v", secs)
	}
	for _, col := range []string{"realm", "cave", "death_scale", "supply", "demand", "net", "verdict", "xian_shen_repair_fragments_to_balance"} {
		if !containsCol(secs[0].Columns, col) {
			t.Errorf("combo table lacks %s: %v", col, secs[0].Columns)
		}
	}
	if !strings.Contains(FragmentNote(in), "玩家行为假设") || !strings.Contains(FragmentNote(in), "SIM-FRAGMENT-V1") {
		t.Errorf("note %q", FragmentNote(in))
	}
}

func containsCol(cols []string, c string) bool {
	for _, x := range cols {
		if x == c {
			return true
		}
	}
	return false
}
