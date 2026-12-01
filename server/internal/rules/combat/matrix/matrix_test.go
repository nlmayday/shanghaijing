package matrix

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

type matrixFile struct {
	Anchors []struct {
		Node    int   `json:"node"`
		Attack  int64 `json:"attack"`
		HP      int64 `json:"hp"`
		Defense int64 `json:"defense"`
		K       int64 `json:"k"`
	} `json:"anchors"`
	MonsterTiers []struct {
		Tier       string  `json:"tier"`
		HPFP       int64   `json:"hp_fp"`
		DefFP      int64   `json:"def_fp"`
		AtkFP      int64   `json:"atk_fp"`
		IntervalMS int64   `json:"interval_ms"`
		UtilBPS    int64   `json:"util_bps"`
		Players    int64   `json:"players"`
		WantDPSFP  int64   `json:"want_dps_fp"`
		WantTTKS   float64 `json:"want_ttk_s"`
	} `json:"monster_tiers"`
	MonsterSpreadBPS int64 `json:"monster_spread_bps"`
	TableTolBPS      int64 `json:"table_tolerance_bps"`
	StaticPlayer     struct {
		KOverAFP   int64 `json:"k_over_a_fp"`
		HitsPerSFP int64 `json:"hits_per_second_fp"`
		CritExpFP  int64 `json:"crit_expectation_fp"`
	} `json:"static_player"`
	Manuals []struct {
		Manual   string `json:"manual"`
		Class    string `json:"class"`
		Role     string `json:"role"`
		LongDuel bool   `json:"long_duel"`
	} `json:"manuals"`
	Cells struct {
		Bands        []string `json:"bands"`
		Scenes       []string `json:"scenes"`
		GroupTargets int      `json:"group_targets"`
		PVELimitMS   int64    `json:"pve_limit_ms"`
		PVPLimitMS   int64    `json:"pvp_limit_ms"`
	} `json:"cells"`
	Duels struct {
		Bands      []string `json:"bands"`
		Ends       []string `json:"ends"`
		LimitMS    int64    `json:"limit_ms"`
		FarStartMM int64    `json:"far_start_mm"`
	} `json:"duels"`
	Judge struct {
		Short jsonLine `json:"short"`
		Long  jsonLine `json:"long"`
	} `json:"judge"`
	PVPExample struct {
		AnchorAttack  int64 `json:"anchor_attack"`
		AnchorHP      int64 `json:"anchor_hp"`
		AnchorDefense int64 `json:"anchor_defense"`
		K             int64 `json:"k"`
		AttackFP      int64 `json:"attack_fp"`
		HPFP          int64 `json:"hp_fp"`
		DefenseFP     int64 `json:"defense_fp"`
		PenBPS        int64 `json:"pen_bps"`
		CritExpFP     int64 `json:"crit_expectation_fp"`
		SceneFP       int64 `json:"scene_fp"`
		CoefPerSFP    int64 `json:"coef_per_second_fp"`
		MitigationFP  int64 `json:"mitigation_fp"`
		Shields       []struct {
			HPBPS int64 `json:"hp_bps"`
			CDMS  int64 `json:"cd_ms"`
		} `json:"shields"`
		WantS float64 `json:"want_s"`
	} `json:"pvp_example"`
	G3G1 struct {
		DPS struct {
			Rotation, Attack, DefenseMult, Crit [2]float64
			Want                                float64
		} `json:"dps"`
		EHP struct {
			HP, Defense [2]float64
			DOverK      float64 `json:"d_over_k"`
			Want        float64
		} `json:"ehp"`
	} `json:"g3_g1"`
}

type jsonLine struct {
	ObserveMinMS int64 `json:"observe_min_ms"`
	ObserveMaxMS int64 `json:"observe_max_ms"`
	BlockMinMS   int64 `json:"block_min_ms"`
	BlockMaxMS   int64 `json:"block_max_ms"`
}

func (j jsonLine) line() DurationLine {
	return DurationLine{ObserveMin: num.Millis(j.ObserveMinMS), ObserveMax: num.Millis(j.ObserveMaxMS), BlockMin: num.Millis(j.BlockMinMS), BlockMax: num.Millis(j.BlockMaxMS)}
}

func load(t testing.TB) (Params, matrixFile) {
	t.Helper()
	b, err := os.ReadFile("testdata/matrix.json")
	if err != nil {
		t.Fatal(err)
	}
	var f matrixFile
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	p := Params{
		MonsterSpread:  num.BPS(f.MonsterSpreadBPS),
		TableTolerance: num.BPS(f.TableTolBPS),
		Static:         StaticPlayer{KOverA: num.RatioFP(f.StaticPlayer.KOverAFP), HitsPerSecond: num.RatioFP(f.StaticPlayer.HitsPerSFP), CritExpectation: num.RatioFP(f.StaticPlayer.CritExpFP)},
		Cells:          CellSpec{GroupTargets: f.Cells.GroupTargets, PVELimit: num.Millis(f.Cells.PVELimitMS), PVPLimit: num.Millis(f.Cells.PVPLimitMS)},
		Duels:          DuelSpec{Limit: num.Millis(f.Duels.LimitMS), FarStart: num.Millimetres(f.Duels.FarStartMM)},
		Short:          f.Judge.Short.line(), Long: f.Judge.Long.line(),
		Attr: attr.Params{FormulaVersion: "attr-test", CapVersion: "caps-test", AttackSpread: 1000},
	}
	for _, m := range f.MonsterTiers {
		p.Monsters = append(p.Monsters, MonsterTier{Tier: m.Tier, HP: num.RatioFP(m.HPFP), DEF: num.RatioFP(m.DefFP), Attack: num.RatioFP(m.AtkFP),
			Interval: num.Millis(m.IntervalMS), Utilization: num.BPS(m.UtilBPS), Players: m.Players})
	}
	for _, m := range f.Manuals {
		p.Manuals = append(p.Manuals, ManualInfo{Manual: build.ManualID(m.Manual), Class: build.ClassID(m.Class), Role: m.Role, LongDuel: m.LongDuel})
	}
	for _, b := range f.Cells.Bands {
		p.Cells.Bands = append(p.Cells.Bands, build.Band(b))
	}
	for _, s := range f.Cells.Scenes {
		p.Cells.Scenes = append(p.Cells.Scenes, combat.SceneType(s))
	}
	for _, b := range f.Duels.Bands {
		p.Duels.Bands = append(p.Duels.Bands, build.Band(b))
	}
	for _, e := range f.Duels.Ends {
		p.Duels.Ends = append(p.Duels.Ends, BandEnd(e))
	}
	if err := p.Validate(); err != nil {
		t.Fatalf("params invalid: %v", err)
	}
	return p, f
}

func anchorsOf(t testing.TB, f matrixFile, node int) attr.NodeAnchors {
	t.Helper()
	for _, a := range f.Anchors {
		if a.Node == node {
			return attr.NodeAnchors{Node: build.Node(a.Node), Attack: a.Attack, HP: a.HP, Defense: a.Defense, K: a.K}
		}
	}
	t.Fatalf("no anchors for node %d", node)
	return attr.NodeAnchors{}
}

// 10 §2: the eight tiers' HP, DEF and attack from the node attack anchor,
// HP and DEF rounded to nearest (node 1 normal melee HP 192); single attacks
// spread 80%–120% around the average.
func TestMonsterPanel(t *testing.T) {
	p, f := load(t)
	m, err := MonsterPanel(p, "NORMAL_MELEE", anchorsOf(t, f, 1))
	if err != nil {
		t.Fatal(err)
	}
	if m.HP != 192 || m.DEF != 15 || m.AttackMin != 22 || m.AttackMax != 32 || m.Interval != 1600 {
		t.Fatalf("node 1 melee %+v", m)
	}
	r, _ := MonsterPanel(p, "RAID_BOSS", anchorsOf(t, f, 17))
	if r.HP != 576000 || r.DEF != 576 || r.AttackMin != 922 || r.AttackMax != 1382 {
		t.Fatalf("node 17 raid boss %+v", r)
	}
	c, err := MonsterCombatant(p, "ELITE", anchorsOf(t, f, 17), "elite", 1)
	if err != nil {
		t.Fatal(err)
	}
	if hp := c.Panel.Stats[attr.StatHPMax].Effective; hp != 19200 || c.BasicAttack.Cooldown != 1800 || c.Side != 1 {
		t.Fatalf("elite combatant HP %d, interval %d", hp, c.BasicAttack.Cooldown)
	}
	if _, err := MonsterPanel(p, "NOPE", anchorsOf(t, f, 1)); err == nil {
		t.Fatal("unknown tier accepted")
	}
}

// 10 §2.1: the static inverse table, row by row.
func TestMonsterStaticTable(t *testing.T) {
	p, f := load(t)
	for _, m := range f.MonsterTiers {
		e, err := MonsterStatic(p, m.Tier)
		if err != nil {
			t.Fatal(err)
		}
		if math.Abs(e.EffectiveDPS-float64(m.WantDPSFP)/10000) > 0.0005 {
			t.Errorf("%s: effective DPS %.4fA, want %.4fA", m.Tier, e.EffectiveDPS, float64(m.WantDPSFP)/10000)
		}
		tol := 0.05
		if m.WantTTKS > 100 {
			tol = 0.5
		}
		if math.Abs(e.TTKSeconds-m.WantTTKS) > tol {
			t.Errorf("%s: TTK %.2f s, want %.1f", m.Tier, e.TTKSeconds, m.WantTTKS)
		}
	}
}

// fakeKit returns the documented shares of 06 §4 and 23 §6 for a sword G1
// ruler: bare 50%×1.10 / 60%×1.00 / 50%×1.00 plus equipment 50% / 40% / 50%
// × 1.06.
type fakeKit struct {
	anchors attr.NodeAnchors
}

func (k fakeKit) Anchors(build.Node) (attr.NodeAnchors, error) { return k.anchors, nil }
func (k fakeKit) Naked(build.Node, build.ClassID) ([]attr.Source, error) {
	a := k.anchors
	return []attr.Source{
		{ID: "bare.atk", Stat: attr.StatAtkAverage, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: a.Attack * 55 / 100},
		{ID: "bare.hp", Stat: attr.StatHPMax, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: a.HP * 60 / 100},
		{ID: "bare.def", Stat: attr.StatDef, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: a.Defense * 50 / 100},
	}, nil
}
func (k fakeKit) Equipment(inst build.EquipmentInstance) ([]attr.Source, error) {
	a := k.anchors
	if inst.Slot != "weapon" {
		return nil, nil
	}
	return []attr.Source{
		{ID: "eq.atk", Stat: attr.StatAtkAverage, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: a.Attack * 53 / 100},
		{ID: "eq.hp", Stat: attr.StatHPMax, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: a.HP * 424 / 1000},
		{ID: "eq.def", Stat: attr.StatDef, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: a.Defense * 53 / 100},
	}, nil
}
func (k fakeKit) Sets([]build.EquipmentInstance) ([]attr.Source, []combat.Trigger, error) {
	return nil, []combat.Trigger{{ID: "set4", On: combat.TriggerOnHit, EffectID: "e"}}, nil
}
func (k fakeKit) Soul(inst build.SoulInstance, _ attr.NodeAnchors) (SoulParts, error) {
	parts := SoulParts{Sources: []attr.Source{{ID: attr.SourceID("soul." + string(inst.SpeciesID)), Stat: attr.StatCritChance, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: 100}},
		Ability: skill.Contract{SkillID: inst.ActiveSkillID, Route: skill.RouteSoul, Cooldown: 14000, ChargeCount: 1}}
	if inst.MutationID != "" {
		parts.Triggers = []combat.Trigger{{ID: "soul.mutation." + string(inst.MutationID), On: combat.TriggerOnHit, EffectID: "m"}}
	}
	return parts, nil
}
func (k fakeKit) Skill(id build.SkillID) (skill.Contract, error) {
	return skill.Contract{SkillID: id, Route: skill.RouteCore, Cooldown: 5000, ChargeCount: 1}, nil
}
func (k fakeKit) Mechanics(build.ManualID) (timeline.Mechanics, error) {
	return timeline.Mechanics{}, nil
}
func (k fakeKit) Basic(c build.ClassID) (skill.Contract, error) {
	return skill.Contract{SkillID: build.SkillID(c + "-A0"), Route: skill.RouteBasic, Cooldown: 800, Coefficient: num.RatioOne, ChargeCount: 1}, nil
}

// 23 §6: assembling a sword G1 ruler gives attack, HP and defense of 1.08,
// 1.02 and 1.03 times the anchors; skill bar, active souls, set triggers and
// soul mutation triggers are carried into the combatant.
func TestAssembleSwordG1Ruler(t *testing.T) {
	p, f := load(t)
	a := anchorsOf(t, f, 17)
	lo := build.Loadout{Node: 17, Class: "QMJ", Manual: "SHA", SkillBar: []build.SkillID{"QMJ-A1", "QMJ-A2", "QMJ-S1"},
		Equipment: []build.EquipmentInstance{{Slot: "weapon"}, {Slot: "robe"}},
		Souls: []build.SoulInstance{
			{SpeciesID: "qiongqi", ActiveSkillID: "soul-qiongqi", EquippedSlot: "NATAL", ActiveEnabled: true},
			{SpeciesID: "kuiniu", ActiveSkillID: "soul-kuiniu", EquippedSlot: "BUILD", ActiveEnabled: true, MutationID: "thunder"},
			{SpeciesID: "yinglong", ActiveSkillID: "soul-yinglong", EquippedSlot: "BUILD"},
		}}
	c, err := Assemble(p, lo, fakeKit{anchors: a}, "sword", 0)
	if err != nil {
		t.Fatal(err)
	}
	val := func(s attr.StatID) float64 { return float64(c.Panel.Stats[s].Effective) }
	atk := (val(attr.StatAtkMin) + val(attr.StatAtkMax)) / 2 / float64(a.Attack)
	hp, def := val(attr.StatHPMax)/float64(a.HP), val(attr.StatDef)/float64(a.Defense)
	if math.Abs(atk-1.08) > 0.005 || math.Abs(hp-1.02) > 0.005 || math.Abs(def-1.03) > 0.005 {
		t.Fatalf("ratios %.4f %.4f %.4f, want 1.08 1.02 1.03", atk, hp, def)
	}
	if len(c.SkillBar) != 3 || len(c.SoulAbilities) != 2 || len(c.Triggers) != 2 || c.BasicAttack.SkillID != "QMJ-A0" || c.Snapshot == nil {
		t.Fatalf("combatant %+v", c)
	}
	if got := c.Panel.Stats[attr.StatCritChance].Effective; got != 300 { // three soul passives
		t.Fatalf("soul passives %d", got)
	}
}

// 04 §3.1: the static PVP estimator reproduces G1 mid 金刚 mirror, 50.2 s.
func TestPVPEstimatorExample(t *testing.T) {
	p, f := load(t)
	x := f.PVPExample
	in := DuelEstimate{
		AnchorAttack: x.AnchorAttack, AnchorHP: x.AnchorHP, AnchorDefense: x.AnchorDefense, K: x.K,
		Attack: num.RatioFP(x.AttackFP), HP: num.RatioFP(x.HPFP), Defense: num.RatioFP(x.DefenseFP), Pen: num.BPS(x.PenBPS),
		CritExpectation: num.RatioFP(x.CritExpFP), Scene: num.RatioFP(x.SceneFP), CoefPerSecond: num.RatioFP(x.CoefPerSFP), Mitigation: num.RatioFP(x.MitigationFP),
	}
	for _, s := range x.Shields {
		in.Shields = append(in.Shields, PeriodicShield{HPShare: num.BPS(s.HPBPS), Cooldown: num.Millis(s.CDMS)})
	}
	got, err := EstimateDuel(p, in)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(got.Seconds-x.WantS) > 0.05 {
		t.Fatalf("TTK %.2f s, want %.1f", got.Seconds, x.WantS)
	}
	diffs := CompareTable([]TableCell{{Name: "G1中 金刚镜像", Want: x.WantS, Input: in}}, p)
	if len(diffs.Over) != 0 || len(diffs.Checked) != 1 {
		t.Fatalf("difference list %+v", diffs)
	}
	off := CompareTable([]TableCell{{Name: "shifted", Want: 40, Input: in}}, p)
	if len(off.Over) != 1 {
		t.Fatal("a cell more than 1% off is not listed")
	}
}

// 23 §6: G3 over G1 — 青冥·杀伐 DPS 1.76 and 镇岳·血煞 EHP 1.81.
func TestG3OverG1(t *testing.T) {
	_, f := load(t)
	d := f.G3G1.DPS
	dps := DPSRatio(RulerTerms{d.Rotation[0], d.Attack[0], d.DefenseMult[0], d.Crit[0]}, RulerTerms{d.Rotation[1], d.Attack[1], d.DefenseMult[1], d.Crit[1]})
	if math.Abs(dps-d.Want) > 0.005 {
		t.Errorf("DPS ratio %.4f, want %.2f", dps, d.Want)
	}
	e := f.G3G1.EHP
	if r := EHPRatio(e.HP[0], e.Defense[0], e.HP[1], e.Defense[1], e.DOverK); math.Abs(r-e.Want) > 0.005 {
		t.Errorf("EHP ratio %.4f, want %.2f", r, e.Want)
	}
}

// 07_qa/02 §4.1: exactly 128 cells, each fully defined.
func TestCells(t *testing.T) {
	p, _ := load(t)
	cells := Cells(p)
	if len(cells) != 128 {
		t.Fatalf("%d cells", len(cells))
	}
	seen := map[string]bool{}
	for _, c := range cells {
		if c.Manual == "" || c.Class == "" || c.Band == "" || c.Scene == "" || c.TargetCount < 1 || c.TimeLimit <= 0 || c.Policy == "" {
			t.Fatalf("incomplete cell %+v", c)
		}
		if seen[c.ID] {
			t.Fatalf("duplicate cell %s", c.ID)
		}
		seen[c.ID] = true
		if (c.Scene == combat.ScenePVE) != (c.TimeLimit == 60_000) {
			t.Fatalf("cell %s time limit %d", c.ID, c.TimeLimit)
		}
	}
}

// DEC-2026-012: long duels whenever either side is a body cultivator or a
// 回春 alchemist; ordered pairs cover every band and band end.
func TestDuelPairsAndClassification(t *testing.T) {
	p, _ := load(t)
	pairs := DuelPairs(p)
	if len(pairs) != 8*8*3*3 {
		t.Fatalf("%d pairs", len(pairs))
	}
	for _, d := range pairs {
		long := p.manual(d.A).LongDuel || p.manual(d.B).LongDuel
		if (d.Class == DuelLong) != long {
			t.Fatalf("pair %+v classified %s", d, d.Class)
		}
	}
	if Classify(p, "SHA", "DU") != DuelShort || Classify(p, "SHA", "HUI") != DuelLong || Classify(p, "JIN", "JIN") != DuelLong {
		t.Fatal("classification wrong")
	}
}

func ms(ss ...float64) []num.Millis {
	var out []num.Millis
	for _, s := range ss {
		out = append(out, num.Millis(s*1000))
	}
	return out
}

// 00 §9 #1: pass, outside the observation line, or at the blocking line.
func TestJudge(t *testing.T) {
	p, _ := load(t)
	cases := []struct {
		class DuelClass
		ts    []num.Millis
		want  Verdict
	}{
		{DuelShort, ms(20, 22, 25, 30), VerdictPass},
		{DuelShort, ms(13, 14, 14, 16), VerdictObserve},
		{DuelShort, ms(30, 35, 40, 46), VerdictBlock},
		{DuelShort, ms(10, 11, 11, 12), VerdictBlock},
		{DuelLong, ms(40, 50, 60, 70), VerdictPass},
		{DuelLong, ms(20, 22, 25, 28), VerdictObserve},
		{DuelLong, ms(80, 95, 100, 125), VerdictBlock},
	}
	for _, c := range cases {
		j, err := Judge(p, c.class, c.ts)
		if err != nil || j.Verdict != c.want {
			t.Errorf("%s %v: %+v (%v), want %s", c.class, c.ts, j, err, c.want)
		}
	}
	if _, err := Judge(p, DuelShort, nil); err == nil {
		t.Fatal("empty distribution accepted")
	}
}
