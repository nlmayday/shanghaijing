package pk

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

type pkFile struct {
	Params struct {
		FormulaVersion  string `json:"formula_version"`
		AttackPoints    int64  `json:"attack_points"`
		AttackWindowMS  int64  `json:"attack_window_ms"`
		KillPoints      int64  `json:"kill_points"`
		RealmGapStepBPS int64  `json:"realm_gap_step_bps"`
		RealmGapCapBPS  int64  `json:"realm_gap_cap_bps"`
		Tiers           []struct {
			Min         int64  `json:"min"`
			Status      string `json:"status"`
			PenaltyBPS  int64  `json:"penalty_bps"`
			CapUnits    int64  `json:"cap_units"`
			SoulDropBPS int64  `json:"soul_drop_bps"`
		} `json:"tiers"`
		Decay struct {
			IntervalMS int64 `json:"interval_ms"`
			QuietMS    int64 `json:"quiet_ms"`
			Amount     int64 `json:"amount"`
			DailyCap   int64 `json:"daily_cap"`
			HuntAmount int64 `json:"hunt_amount"`
			HuntDaily  int   `json:"hunt_daily"`
		} `json:"decay"`
		Realms []struct {
			Realm    string `json:"realm"`
			Order    int    `json:"order"`
			Radicand int64  `json:"radicand"`
		} `json:"realms"`
		Scenes []struct {
			Scene       string `json:"scene"`
			Sin         bool   `json:"sin"`
			RedNameRisk bool   `json:"red_name_risk"`
			CaveRisk    bool   `json:"cave_risk"`
		} `json:"scenes"`
		Caves []struct {
			Cave     string `json:"cave"`
			Tier     string `json:"tier"`
			Realm    string `json:"realm"`
			MinGrade string `json:"min_grade"`
			DropBPS  int64  `json:"drop_bps"`
		} `json:"caves"`
		WildCategory string `json:"wild_category"`
		BuildSlot    string `json:"build_slot"`
		NatalSlot    string `json:"natal_slot"`
	} `json:"params"`
	Collateral  []int64          `json:"collateral"`
	ValuerBases map[string]int64 `json:"valuer_bases"`
}

func load(t testing.TB) (Params, pkFile) {
	t.Helper()
	b, err := os.ReadFile("testdata/pk.json")
	if err != nil {
		t.Fatal(err)
	}
	var f pkFile
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	j := f.Params
	p := Params{
		FormulaVersion: j.FormulaVersion, AttackPoints: j.AttackPoints, AttackWindow: num.Millis(j.AttackWindowMS),
		KillPoints: j.KillPoints, RealmGapStep: num.BPS(j.RealmGapStepBPS), RealmGapCap: num.BPS(j.RealmGapCapBPS),
		Decay: DecayRule{Interval: num.Millis(j.Decay.IntervalMS), Quiet: num.Millis(j.Decay.QuietMS), Amount: j.Decay.Amount,
			DailyCap: j.Decay.DailyCap, HuntAmount: j.Decay.HuntAmount, HuntDaily: j.Decay.HuntDaily},
		WildCategory: j.WildCategory, BuildSlot: j.BuildSlot, NatalSlot: j.NatalSlot,
	}
	for _, x := range j.Tiers {
		p.Tiers = append(p.Tiers, SinTier{Min: x.Min, Status: x.Status, Penalty: num.BPS(x.PenaltyBPS), CapUnits: x.CapUnits, SoulDrop: num.BPS(x.SoulDropBPS)})
	}
	for _, r := range j.Realms {
		p.Realms = append(p.Realms, RealmRule{Realm: build.RealmID(r.Realm), Order: r.Order, Radicand: num.RealmRadicand(r.Radicand)})
	}
	for _, s := range j.Scenes {
		p.Scenes = append(p.Scenes, SceneRule{Scene: Scene(s.Scene), Sin: s.Sin, RedNameRisk: s.RedNameRisk, CaveRisk: s.CaveRisk})
	}
	for _, c := range j.Caves {
		p.Caves = append(p.Caves, CaveRule{Cave: CaveID(c.Cave), Tier: c.Tier, Realm: build.RealmID(c.Realm), MinGrade: build.Grade(c.MinGrade), Drop: num.BPS(c.DropBPS)})
	}
	if err := p.Validate(); err != nil {
		t.Fatalf("params invalid: %v", err)
	}
	return p, f
}

func changes(t *testing.T, cs []SinChange, err error) []SinChange {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return cs
}

// 12 §4.2: the first illegal effective attack costs 5; the same victim
// within 120 s is not charged again; another victim is.
func TestAttackSinWindow(t *testing.T) {
	p, _ := load(t)
	var st SinState
	cs, st, err := Attack(p, st, AttackEvent{Victim: "v1", At: 0, Scene: "FIELD"})
	if c := changes(t, cs, err); len(c) != 1 || c[0].Delta != 5 || c[0].Before != 0 || c[0].After != 5 || c[0].Reason != ReasonAttack {
		t.Fatalf("first attack %+v", c)
	}
	cs, st, err = Attack(p, st, AttackEvent{Victim: "v1", At: 119_999, Scene: "FIELD"})
	if len(changes(t, cs, err)) != 0 {
		t.Fatal("charged twice within the window")
	}
	cs, st, err = Attack(p, st, AttackEvent{Victim: "v2", At: 119_999, Scene: "FIELD"})
	if len(changes(t, cs, err)) != 1 {
		t.Fatal("other victim not charged")
	}
	cs, st, err = Attack(p, st, AttackEvent{Victim: "v1", At: 120_000, Scene: "FIELD"})
	if len(changes(t, cs, err)) != 1 || st.Value != 15 {
		t.Fatalf("after the window: value %d", st.Value)
	}
}

// 12 §4.2: an illegal kill costs 100 plus 25% per major realm the attacker
// is above the victim, at most +100%; the attack sin comes first.
func TestKillSin(t *testing.T) {
	p, _ := load(t)
	for gap, want := range map[int]int64{-1: 100, 0: 100, 1: 125, 2: 150, 3: 175, 4: 200} {
		var st SinState
		cs, st, err := Kill(p, st, KillEvent{Victim: "v", At: 0, Scene: "FIELD", AttackerRealmOrder: 1 + max(gap, 0), VictimRealmOrder: 1 + max(-gap, 0)})
		c := changes(t, cs, err)
		if len(c) != 2 || c[0].Reason != ReasonAttack || c[1].Reason != ReasonKill || c[1].Delta != want || st.Value != 5+want {
			t.Errorf("gap %d: %+v, want attack then kill %d", gap, c, want)
		}
	}
	// gap 4 capped: a 5-realm gap is impossible, so test the cap with a fake order.
	var st SinState
	cs, _, err := Kill(p, st, KillEvent{Victim: "v", Scene: "FIELD", AttackerRealmOrder: 9, VictimRealmOrder: 1})
	if c := changes(t, cs, err); c[1].Delta != 200 {
		t.Fatalf("cap: %d", c[1].Delta)
	}
	// Attack already charged within the window: only the kill sin.
	_, st, _ = Attack(p, st, AttackEvent{Victim: "v", At: 0, Scene: "FIELD"})
	cs, _, err = Kill(p, st, KillEvent{Victim: "v", At: 1000, Scene: "FIELD", AttackerRealmOrder: 1, VictimRealmOrder: 1})
	if c := changes(t, cs, err); len(c) != 1 || c[0].Reason != ReasonKill {
		t.Fatalf("kill after a charged attack: %+v", c)
	}
}

// 12 §2, §4.2: self defence, cave contests and formal battlefields carry no
// sin; after mutual combat a kill adds no kill sin but attack sin stays.
func TestNoSinCases(t *testing.T) {
	p, _ := load(t)
	for _, ev := range []KillEvent{
		{Victim: "v", Scene: "FIELD", Lawful: true},
		{Victim: "v", Scene: "CAVE"},
		{Victim: "v", Scene: "BATTLEFIELD"},
		{Victim: "v", Scene: "DUEL"},
	} {
		cs, st, err := Kill(p, SinState{}, ev)
		if len(changes(t, cs, err)) != 0 || st.Value != 0 {
			t.Errorf("%+v produced sin %+v", ev, cs)
		}
	}
	cs, st, err := Kill(p, SinState{}, KillEvent{Victim: "v", Scene: "FIELD", Mutual: true, AttackerRealmOrder: 3, VictimRealmOrder: 1})
	if c := changes(t, cs, err); len(c) != 1 || c[0].Reason != ReasonAttack || st.Value != 5 {
		t.Fatalf("mutual combat kill: %+v", c)
	}
	if _, _, err := Kill(p, SinState{}, KillEvent{Victim: "v", Scene: "NOWHERE"}); err == nil {
		t.Fatal("unknown scene accepted")
	}
}

// 12 §5: tier boundaries 99/100, 299/300, 799/800.
func TestTierBoundaries(t *testing.T) {
	p, _ := load(t)
	for v, want := range map[int64]string{0: "NORMAL", 99: "NORMAL", 100: "LIGHT", 299: "LIGHT", 300: "MID", 799: "MID", 800: "HEAVY", 5000: "HEAVY"} {
		if got := TierOf(p, v).Status; got != want {
			t.Errorf("sin %d: %s, want %s", v, got, want)
		}
	}
}

// 12 §5: medium red names lose 10% of spirit stones up to 500r, heavy 20%
// up to 1000r, with r of the character's current major realm; light none.
func TestConfiscation(t *testing.T) {
	p, _ := load(t)
	cases := []struct {
		sin, balance int64
		realm        build.RealmID
		want         int64
	}{
		{150, 100000, "lianqi", 0},
		{300, 1000, "lianqi", 100},
		{300, 100000, "lianqi", 500},
		{300, 100000, "zhuji", 707}, // floor(500√2)
		{800, 3000, "jindan", 600},
		{800, 100000, "jindan", 2000},
		{800, 100000, "huashen", 4000},
		{800, 7, "lianqi", 1}, // floor(7 × 20%)
	}
	for _, c := range cases {
		got, err := Confiscation(p, c.sin, c.balance, c.realm)
		if err != nil || got != c.want {
			t.Errorf("sin %d balance %d %s: %d (%v), want %d", c.sin, c.balance, c.realm, got, err, c.want)
		}
	}
	if _, err := Confiscation(p, 800, 10, "nowhere"); err == nil {
		t.Error("unknown realm accepted")
	}
}

func decayIn(at int64, day int64) DecayInput {
	return DecayInput{At: num.Millis(at), Day: day, Online: true}
}

// 12 §6: sin decays by 1 per interval when every condition holds, at most
// 200 per business day; any failing condition stops it; hunt tasks give 20
// more, at most five per business day.
func TestDecay(t *testing.T) {
	p, _ := load(t)
	st := SinState{Value: 1000}
	c, st, err := DecayTick(p, st, decayIn(600_000, 1))
	if err != nil || c.Delta != -1 || st.Value != 999 {
		t.Fatalf("decay tick %+v %v", c, err)
	}
	for _, mut := range []func(*DecayInput){
		func(d *DecayInput) { d.Online = false },
		func(d *DecayInput) { d.SafeZone = true },
		func(d *DecayInput) { d.InCave = true },
		func(d *DecayInput) { d.Gray = true },
	} {
		in := decayIn(600_000, 1)
		mut(&in)
		if c, _, _ := DecayTick(p, st, in); c.Delta != 0 {
			t.Errorf("decayed with a failing condition: %+v", in)
		}
	}
	recent := st
	recent.LastIllegalAt, recent.HasIllegal = 400_000, true
	if c, _, _ := DecayTick(p, recent, decayIn(600_000, 1)); c.Delta != 0 {
		t.Error("decayed within 5 minutes of illegal damage")
	}
	if c, _, _ := DecayTick(p, recent, decayIn(700_000, 1)); c.Delta != -1 {
		t.Error("no decay 5 minutes after illegal damage")
	}
	for range 300 {
		_, st, _ = DecayTick(p, st, decayIn(600_000, 1))
	}
	if st.Value != 800 || st.DecayedToday != 200 {
		t.Fatalf("daily cap: value %d decayed %d", st.Value, st.DecayedToday)
	}
	if _, st2, _ := DecayTick(p, st, decayIn(600_000, 2)); st2.Value != 799 {
		t.Fatal("cap did not reset on the next business day")
	}
	h := SinState{Value: 500}
	for i := range 7 {
		c, next, err := HuntReduction(p, h, 3)
		if err != nil {
			t.Fatal(err)
		}
		if (i < 5 && c.Delta != -20) || (i >= 5 && c.Delta != 0) {
			t.Fatalf("hunt %d: %+v", i, c)
		}
		h = next
	}
	if h.Value != 400 {
		t.Fatalf("after hunts %d", h.Value)
	}
	if c, _, _ := DecayTick(p, SinState{}, decayIn(600_000, 1)); c.Delta != 0 {
		t.Fatal("sin went below zero")
	}
}

// 12 §2, §5; 08 §16: soul drop rates of the four cave grades and of heavy red
// names; cave risk and red-name risk never stack.
func TestRiskSelection(t *testing.T) {
	p, _ := load(t)
	for cave, want := range map[CaveID]num.BPS{"CAVE-QINGQIU-MOON": 500, "CAVE-XUANSHE": 1000, "CAVE-KUILEI": 1500, "CAVE-YUNXU": 2500} {
		r, err := SelectRisk(p, RiskInput{Scene: "CAVE", Cave: cave, Sin: 900})
		if err != nil || r.Kind != RiskCave || r.SoulDrop != want || r.Penalty != 0 {
			t.Errorf("%s: %+v %v", cave, r, err)
		}
	}
	heavy, _ := SelectRisk(p, RiskInput{Scene: "FIELD", Sin: 900})
	if heavy.Kind != RiskRedName || heavy.SoulDrop != 1000 || heavy.Penalty != 2000 {
		t.Fatalf("heavy red name %+v", heavy)
	}
	mid, _ := SelectRisk(p, RiskInput{Scene: "FIELD", Sin: 300})
	if mid.SoulDrop != 0 || mid.Penalty != 1000 {
		t.Fatalf("medium red name %+v", mid)
	}
	for _, s := range []Scene{"SAFE", "RAID_INSTANCE", "BATTLEFIELD", "TOURNAMENT", "DUEL"} {
		if r, _ := SelectRisk(p, RiskInput{Scene: s, Sin: 900}); r.Kind != RiskNone {
			t.Errorf("%s: %+v", s, r)
		}
	}
	if _, err := SelectRisk(p, RiskInput{Scene: "CAVE", Cave: "NOPE"}); err == nil {
		t.Fatal("unknown cave accepted")
	}
}

// RISK-B11 (formula part): the drop pool holds only the equipped, unbound,
// wild soul enabled as second active; enumerating every legal slot
// arrangement gives 0 or 1 candidate.
func TestQualifiedCandidatesEnumeration(t *testing.T) {
	p, _ := load(t)
	categories := []string{"NATAL", "WILD", "GUILD", "RANGER", "FUSED"}
	type soulOpt struct {
		cat    string
		bound  bool
		active bool
	}
	var opts []soulOpt
	for _, c := range categories {
		for _, b := range []bool{false, true} {
			for _, a := range []bool{false, true} {
				opts = append(opts, soulOpt{c, b, a})
			}
		}
	}
	// Two build slots (or empty) plus a bag soul; the natal slot always holds the natal soul.
	empty := soulOpt{cat: ""}
	all := append([]soulOpt{empty}, opts...)
	seen := map[int]int{}
	for _, a := range all {
		for _, b := range all {
			if a.active && b.active { // only one build soul may be enabled (08 §4)
				continue
			}
			for _, bag := range opts {
				souls := []SoulSlot{{Instance: build.SoulInstance{EquippedSlot: p.NatalSlot, ActiveEnabled: true, Binding: true}, Category: "NATAL"}}
				for _, o := range []soulOpt{a, b} {
					if o.cat == "" {
						continue
					}
					souls = append(souls, SoulSlot{Instance: build.SoulInstance{EquippedSlot: p.BuildSlot, ActiveEnabled: o.active, Binding: o.bound}, Category: o.cat})
				}
				souls = append(souls, SoulSlot{Instance: build.SoulInstance{ActiveEnabled: bag.active, Binding: bag.bound}, Category: bag.cat})
				got, err := QualifiedDropCandidates(p, souls)
				if err != nil {
					t.Fatal(err)
				}
				seen[len(got)]++
				want := 0
				for _, o := range []soulOpt{a, b} {
					if o.cat == "WILD" && !o.bound && o.active {
						want = 1
					}
				}
				if len(got) != want {
					t.Fatalf("souls %+v: %d candidates, want %d", souls, len(got), want)
				}
			}
		}
	}
	if len(seen) != 2 || seen[0] == 0 || seen[1] == 0 {
		t.Fatalf("candidate counts %v", seen)
	}
	two := []SoulSlot{
		{Instance: build.SoulInstance{EquippedSlot: p.BuildSlot, ActiveEnabled: true}, Category: "WILD"},
		{Instance: build.SoulInstance{EquippedSlot: p.BuildSlot, ActiveEnabled: true}, Category: "WILD"},
	}
	if _, err := QualifiedDropCandidates(p, two); err == nil {
		t.Fatal("two enabled build souls accepted")
	}
}

// B-line request (contract change a0b6211): the instance's own
// SourceCategory decides when set; the wrapper Category is the fallback.
func TestQualifiedCandidatesReadInstanceCategory(t *testing.T) {
	p, _ := load(t)
	wild := build.SoulInstance{EquippedSlot: p.BuildSlot, ActiveEnabled: true, SourceCategory: build.SoulCategoryWild}
	if got, err := QualifiedDropCandidates(p, []SoulSlot{{Instance: wild}}); err != nil || len(got) != 1 {
		t.Fatalf("instance category WILD without wrapper: %d candidates (%v)", len(got), err)
	}
	guild := wild
	guild.SourceCategory = build.SoulCategoryGuild
	if got, _ := QualifiedDropCandidates(p, []SoulSlot{{Instance: guild, Category: "WILD"}}); len(got) != 0 {
		t.Fatal("wrapper category overrode the instance's GUILD category")
	}
	legacy := wild
	legacy.SourceCategory = ""
	if got, _ := QualifiedDropCandidates(p, []SoulSlot{{Instance: legacy, Category: "WILD"}}); len(got) != 1 {
		t.Fatal("empty instance category did not fall back to the wrapper")
	}
}

// valuer mimics econ's system minimum valuation: ceil(base × r_soul).
type valuer struct {
	bases map[string]int64
	p     Params
}

func (v valuer) MinQualifyingSoulValuation(g build.Grade, realm build.RealmID) (int64, error) {
	r, err := v.p.realm(realm)
	if err != nil {
		return 0, err
	}
	return r.Radicand.Scale(v.bases[string(g)], num.Ceil)
}

// 12 §8: one collateral share for each of the eight caves, from the injected
// valuation of the cave's minimum qualifying wild soul.
func TestQuoteCollateral(t *testing.T) {
	p, f := load(t)
	v := valuer{bases: f.ValuerBases, p: p}
	for i, c := range p.Caves {
		q, err := QuoteCollateral(p, c.Cave, v)
		if err != nil {
			t.Fatal(err)
		}
		if q.Amount != f.Collateral[i] || q.Grade != c.MinGrade || q.Realm != c.Realm || q.FormulaVersion != p.FormulaVersion {
			t.Errorf("%s: %+v, want %d", c.Cave, q, f.Collateral[i])
		}
	}
	if _, err := QuoteCollateral(p, "NOPE", v); err == nil {
		t.Fatal("unknown cave accepted")
	}
	if _, err := QuoteCollateral(p, p.Caves[0].Cave, fixedValuer{v: 0}); err == nil {
		t.Fatal("zero valuation accepted (no_valuation_action=DENY)")
	}
}

// RISK-B09 (formula part): a collateral death is judged once (one draw);
// 100,000 fixed-seed deaths forfeit at the cave's soul-drop rate within the
// 99% interval.
func TestCollateralForfeitRate(t *testing.T) {
	p, _ := load(t)
	for _, c := range []CaveID{"CAVE-QINGQIU-MOON", "CAVE-YUNXU"} {
		rule, _ := p.cave(c)
		const n = 100_000
		hits := 0
		for i := range n {
			s := rng.NewLoot(uint64(i), 0)
			ok, err := CollateralForfeit(p, c, s)
			if err != nil {
				t.Fatal(err)
			}
			if s.Audit().Draws != 1 {
				t.Fatalf("%d draws for one collateral death", s.Audit().Draws)
			}
			if ok {
				hits++
			}
		}
		pr := rule.Drop.Float64()
		mean := n * pr
		sd := num.MulF(mean, 1-pr)
		if d := float64(hits) - mean; d*d > 2.576*2.576*sd {
			t.Errorf("%s: %d forfeits of %d, expected %.0f", c, hits, n, mean)
		}
	}
}

// P0-A12 completion: pk imports no econ implementation.
func TestNoEconImport(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	fset := token.NewFileSet()
	for _, name := range files {
		f, err := parser.ParseFile(fset, name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range f.Imports {
			path, _ := strconv.Unquote(imp.Path.Value)
			if strings.HasSuffix(path, "/rules/econ") {
				t.Errorf("%s imports %s", name, path)
			}
		}
	}
}
