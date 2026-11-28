package item

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Seven sets: members and thresholds; class sets exclude ring and pendant.
func TestSetMembersAndThresholds(t *testing.T) {
	p := loadParams(t)
	if len(p.Sets) != 7 {
		t.Fatalf("%d sets", len(p.Sets))
	}
	for _, s := range p.Sets {
		if len(s.Slots) != s.PieceCount {
			t.Errorf("%s: %d slots for %d pieces", s.Set, len(s.Slots), s.PieceCount)
		}
		last := s.Thresholds[len(s.Thresholds)-1].Pieces
		if last != s.PieceCount {
			t.Errorf("%s top threshold %d", s.Set, last)
		}
		if s.Class != "" && (slices.Contains(s.Slots, "ring") || slices.Contains(s.Slots, "pendant")) {
			t.Errorf("class set %s contains ring or pendant", s.Set)
		}
	}
	qm, _ := p.set("set_qm")
	if got := []int{qm.Thresholds[0].Pieces, qm.Thresholds[1].Pieces, qm.Thresholds[2].Pieces}; !slices.Equal(got, []int{2, 4, 6}) {
		t.Errorf("class thresholds %v", got)
	}
	tr, _ := p.set("set_tr")
	if got := []int{tr.Thresholds[0].Pieces, tr.Thresholds[1].Pieces, tr.Thresholds[2].Pieces}; !slices.Equal(got, []int{2, 3, 4}) {
		t.Errorf("generic thresholds %v", got)
	}
}

// Set members reserve a fixed share of the natural budget; a unique cannot
// also be a set member.
func TestSetReserveAndUniqueExclusive(t *testing.T) {
	p := loadParams(t)
	inst := makeInstance(t, p, 20, "robe", "bao", 9000)
	inst.TemplateID = "eq-hs-robe"
	inst.SetID = "set_qm"
	rc, err := Recheck(p, inst)
	if err != nil {
		t.Fatal(err)
	}
	if !rc.Exact.Reserved.Equal(rc.Exact.Natural.MulFrac(2000, 10000)) || !rc.Exact.Reserved.Equal(NewEPU(1296, 10)) {
		t.Errorf("reserve %v of %v", rc.Exact.Reserved, rc.Exact.Natural)
	}
	inst.UniqueID = "uni_robe_still"
	if err := CheckInstanceRules(p, inst); err == nil {
		t.Error("set and unique on one piece accepted")
	}
	if _, err := SetEffects(p, []build.EquipmentInstance{inst}); err == nil {
		t.Error("SetEffects accepted a set-and-unique piece")
	}
	q := cloneParams(p)
	q.Uniques = append(q.Uniques, UniqueRow{Unique: "set_qm", Slot: "robe", Reserve: 2000})
	if err := q.Validate(); err == nil {
		t.Error("unique ID equal to a set ID accepted")
	}
}

var setLevels = map[build.Node]int{20: 100, 12: 60, 16: 80}

func setPiece(slot build.SlotID, set build.SetID, node build.Node) build.EquipmentInstance {
	realm := map[build.Node]string{20: "hs", 12: "jd", 16: "yy"}[node]
	tmpl := map[build.SlotID]string{"weapon": "wpn-qm", "robe": "robe", "crown": "head", "bracer": "wrist",
		"boots": "boots", "necklace": "neck", "ring": "ring", "pendant": "jade"}[slot]
	return build.EquipmentInstance{TemplateID: build.TemplateID("eq-" + realm + "-" + tmpl), ItemLevel: setLevels[node],
		Node: node, Slot: slot, Grade: "bao", Aptitude: 10000, BaseShare: 7000, SetID: set}
}

func activeThreshold(t *testing.T, p Params, eq []build.EquipmentInstance, set build.SetID) (int, int) {
	t.Helper()
	res, err := SetEffects(p, eq)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range res.Active {
		if a.SetID == set {
			return a.Pieces, a.Threshold
		}
	}
	return 0, 0
}

var classSlots = []build.SlotID{"weapon", "crown", "robe", "bracer", "boots", "necklace"}

// Counting: realms merge, each slot counts once; the class 6-piece effect
// needs six huashen pieces, a jindan or yuanying piece caps it at 4.
func TestSetCounting(t *testing.T) {
	p := loadParams(t)
	tr := []build.EquipmentInstance{setPiece("boots", "set_tr", 20), setPiece("necklace", "set_tr", 12),
		setPiece("ring", "set_tr", 16), setPiece("pendant", "set_tr", 12), setPiece("ring", "set_tr", 20)}
	if pieces, th := activeThreshold(t, p, tr, "set_tr"); pieces != 4 || th != 4 {
		t.Errorf("merged generic set: %d pieces, threshold %d", pieces, th)
	}
	var qm []build.EquipmentInstance
	for _, s := range classSlots {
		qm = append(qm, setPiece(s, "set_qm", 20))
	}
	if pieces, th := activeThreshold(t, p, qm, "set_qm"); pieces != 6 || th != 6 {
		t.Errorf("six huashen pieces: %d, threshold %d", pieces, th)
	}
	mixed := slices.Clone(qm)
	mixed[2] = setPiece("robe", "set_qm", 12)
	if pieces, th := activeThreshold(t, p, mixed, "set_qm"); pieces != 6 || th != 4 {
		t.Errorf("with a jindan piece: %d, threshold %d", pieces, th)
	}
	mixed[2] = setPiece("robe", "set_qm", 16)
	if _, th := activeThreshold(t, p, mixed, "set_qm"); th != 4 {
		t.Errorf("with a yuanying piece: threshold %d", th)
	}
}

// BG-04: swapping one of six set pieces for a unique drops the 6-piece
// effect and recomputes the 4-piece effect.
func TestSixPieceWithUniqueBG04(t *testing.T) {
	p := loadParams(t)
	var eq []build.EquipmentInstance
	for _, s := range classSlots {
		eq = append(eq, setPiece(s, "set_qm", 20))
	}
	full, _ := SetEffects(p, eq)
	eq[0] = setPiece("weapon", "", 20)
	eq[0].UniqueID = "uni_sword_void"
	res, err := SetEffects(p, eq)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Active) != 1 || res.Active[0].Pieces != 5 || res.Active[0].Threshold != 4 {
		t.Fatalf("active %+v", res.Active)
	}
	has := func(r SetEffectResult, id string) bool {
		for _, tr := range r.Triggers {
			if tr.EffectID == id {
				return true
			}
		}
		for _, s := range r.Sources {
			if strings.Contains(string(s.ID), "."+id+".") {
				return true
			}
		}
		return false
	}
	for _, s := range full.Sources {
		if strings.Contains(string(s.ID), ".qm2.") && s.Stat != attr.StatAtkAverage {
			t.Errorf("qm2 attack bonus on %s, want ATK_AVG", s.Stat)
		}
	}
	if !has(res, "qm2") || !has(res, "u_sword_void") {
		t.Errorf("effects %+v", res)
	}
	if len(full.Active) != 1 || full.Active[0].Threshold != 6 {
		t.Errorf("full set %+v", full.Active)
	}
}

// Pricing: the seven sets' cumulative prices and the eight uniques match
// 02_requirements/07 §9.3 (to its one-decimal rounding), and the check passes.
func TestEffectPricing(t *testing.T) {
	p := loadParams(t)
	want := map[build.SetID][]float64{
		"set_qm": {110, 157.7, 198.3}, "set_zy": {100, 175, 212.5}, "set_bc": {50, 73.4, 96.3},
		// 万灵风契: 2-piece move speed priced linearly on the T5 affix (28.125),
		// the design table writes the T4 cost 27 (ISS-075).
		"set_wl": {116.125, 151.8, 189.3},
		"set_tr": {20, 53.3, 73.3}, "set_gd": {50, 75, 95}, "set_rm": {12.5, 50, 87.5},
	}
	for _, s := range p.Sets {
		cum := NewEPU(0, 1)
		for i, th := range s.Thresholds {
			v, err := PriceEffect(p, th.Effect)
			if err != nil {
				t.Fatal(err)
			}
			cum = cum.Add(v)
			if math.Abs(cum.Float64()-want[s.Set][i]) > 0.15 {
				t.Errorf("%s@%d cumulative %v, design %v", s.Set, th.Pieces, cum, want[s.Set][i])
			}
		}
	}
	uwant := map[build.UniqueID]float64{"uni_sword_soul": 92.4, "uni_sword_void": 40.6, "uni_robe_still": 75,
		"uni_wrist_thunder": 57.9, "uni_neck_spirit": 17.1, "uni_ring_thunder": 66, "uni_jade_heart": 75, "uni_jade_dragon": 40}
	for id, w := range uwant {
		u, _ := p.unique(id)
		v, err := PriceEffect(p, u.Effect)
		if err != nil {
			t.Fatal(err)
		}
		if math.Abs(v.Float64()-w) > 0.15 {
			t.Errorf("%s price %v, design %v", id, v, w)
		}
	}
	viol, err := CheckEffectPricing(p)
	if err != nil || len(viol) != 0 {
		t.Errorf("violations %+v, %v", viol, err)
	}
}

// Counter-example: restoring 万灵风契's 2-piece move speed to 3% fails.
func TestPricingCounterExample(t *testing.T) {
	p := loadParams(t)
	q := cloneParams(p)
	q.Effects = slices.Clone(p.Effects)
	for i, e := range q.Effects {
		if e.Effect == "wl2" {
			comps := slices.Clone(e.Components)
			comps[1].Amount = NewEPU(300, 1)
			q.Effects[i].Components = comps
		}
	}
	viol, err := CheckEffectPricing(q)
	if err != nil {
		t.Fatal(err)
	}
	if len(viol) == 0 || viol[0].Subject != "set_wl@2" {
		t.Fatalf("violations %+v", viol)
	}
	if v := viol[0].Price.Float64(); math.Abs(v-144.25) > 0.01 {
		t.Errorf("price %f, design 144.25", v)
	}
}

// One special passive per piece; low-HP reduction never sits next to a
// life-saving unique, neither generated nor hand-built.
func TestSpecialPassiveAndSaveGroup(t *testing.T) {
	p := loadParams(t)
	inst := makeInstance(t, p, 20, "ring", "shen", 10000)
	inst.Affixes = []build.Affix{{AffixID: "spc_chain", Tier: 1}, {AffixID: "spc_kill_heal", Tier: 1}}
	if err := CheckInstanceRules(p, inst); err == nil {
		t.Error("two special passives accepted")
	}
	inst.Affixes = inst.Affixes[:1]
	if err := CheckInstanceRules(p, inst); err != nil {
		t.Errorf("one special passive refused: %v", err)
	}
	jade := makeInstance(t, p, 20, "pendant", "shen", 10000, affixSpec{"aff_low_hp_reduce", 3})
	jade.UniqueID = "uni_jade_heart"
	if err := CheckInstanceRules(p, jade); err == nil {
		t.Error("low-HP reduction on a life-saving unique accepted")
	}
	jade.UniqueID = "uni_jade_dragon"
	if err := CheckInstanceRules(p, jade); err != nil {
		t.Errorf("low-HP reduction on a non-saving unique refused: %v", err)
	}
	for ev := uint64(1); ev <= 3000; ev++ {
		req := request(ev, "pendant", "shen")
		req.UniqueID = "uni_jade_heart"
		r, err := Generate(p, req, contract.PlatformStreams{})
		if err != nil {
			t.Fatal(err)
		}
		if err := CheckInstanceRules(p, r.Instance); err != nil {
			t.Fatalf("event %d: %v", ev, err)
		}
		for _, st := range r.Steps {
			if st.Result == "aff_low_hp_reduce" {
				t.Fatalf("event %d drew low-HP reduction for a life-saving unique", ev)
			}
		}
	}
}

// Self shields from sets and uniques carry the PVP scaling flag into the
// combat triggers (02_requirements/07 §9; 05 §6.5).
func TestPVPSelfShieldFlag(t *testing.T) {
	p := loadParams(t)
	var eq []build.EquipmentInstance
	for _, s := range []build.SlotID{"weapon", "crown", "robe", "bracer"} {
		eq = append(eq, setPiece(s, "set_zy", 20))
	}
	jade := setPiece("pendant", "", 20)
	jade.UniqueID = "uni_jade_heart"
	eq = append(eq, jade)
	res, err := SetEffects(p, eq)
	if err != nil {
		t.Fatal(err)
	}
	flags := map[string]bool{}
	for _, tr := range res.Triggers {
		flags[tr.EffectID] = tr.PVPSelfScale
		if tr.MinInterval != num.Millis(60000) {
			t.Errorf("%s ICD %d", tr.EffectID, tr.MinInterval)
		}
	}
	if !flags["zy4"] || !flags["u_jade_heart"] || len(flags) != 2 {
		t.Errorf("triggers %+v", res.Triggers)
	}
	var hp int64
	for _, s := range res.Sources {
		if s.Stat == attr.StatHPMax && s.Kind == attr.KindRatio {
			hp += s.Raw
		}
	}
	if hp != 800 {
		t.Errorf("2-piece HP ratio %d", hp)
	}
}
