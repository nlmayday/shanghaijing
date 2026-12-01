package matrix

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline/timelinetest"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

const timelineData = "../timeline/testdata"

// manualNames maps the matrix testdata manual IDs to the formal manuals of
// the timeline testdata (formal_manuals.json, generated from data/config:
// 02_requirements/23 §5 standard bars, 04 §5.3–§8.3 mechanics).
var manualNames = map[build.ManualID]build.ManualID{
	"SHA": "qmj_sha", "QING": "qmj_qing", "JIN": "zyw_jin", "XUE": "zyw_xue",
	"DU": "bcd_du", "HUI": "bcd_hui", "QI": "wly_qi", "FENG": "wly_feng",
}

// mechKit is a SourceKit over the formal manuals of the timeline testdata:
// every manual's standard bar, basic attack and sect mechanics, on the
// 04 §3.1 G1 mid body
// (attack 0.955, HP 1.174, defense 1.13 of the standard anchor; crit, MP and
// MP regen of the anchor). No equipment, sets or souls.
type mechKit struct {
	anchor  timelinetest.Anchor
	ratio   [3]num.RatioFP // attack, HP, defense over the anchor
	manuals map[build.ManualID]timelinetest.Manual
}

func (k mechKit) anchors() attr.NodeAnchors {
	return attr.NodeAnchors{Node: 5, Attack: (k.anchor.AtkMin + k.anchor.AtkMax) / 2, HP: k.anchor.HP, Defense: k.anchor.Def, K: k.anchor.K}
}

func (k mechKit) Anchors(build.Node) (attr.NodeAnchors, error) { return k.anchors(), nil }

func (k mechKit) Naked(build.Node, build.ClassID) ([]attr.Source, error) {
	a := k.anchors()
	fixed := func(id string, s attr.StatID, v int64) attr.Source {
		return attr.Source{ID: attr.SourceID(id), Stat: s, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: v}
	}
	scale := func(v int64, r num.RatioFP) int64 { out, _ := r.Apply(v, num.HalfUp); return out }
	return []attr.Source{
		fixed("g1.atk", attr.StatAtkAverage, scale(a.Attack, k.ratio[0])),
		fixed("g1.hp", attr.StatHPMax, scale(a.HP, k.ratio[1])),
		fixed("g1.def", attr.StatDef, scale(a.Defense, k.ratio[2])),
		fixed("g1.crit", attr.StatCritChance, k.anchor.CritBPS),
		fixed("g1.critm", attr.StatCritMult, k.anchor.CritMultBPS),
		fixed("g1.mp", attr.StatMPMax, k.anchor.MP),
		fixed("g1.mpr", attr.StatMPRegen, k.anchor.MPRegenBPS),
		fixed("g1.move", attr.StatMoveSpeed, k.anchor.MoveSpeed),
	}, nil
}

func (k mechKit) Equipment(build.EquipmentInstance) ([]attr.Source, error) { return nil, nil }
func (k mechKit) Sets([]build.EquipmentInstance) ([]attr.Source, []combat.Trigger, error) {
	return nil, nil, nil
}
func (k mechKit) Soul(build.SoulInstance, attr.NodeAnchors) (SoulParts, error) {
	return SoulParts{}, fmt.Errorf("%w: no souls in the mechanics kit", ErrInvalid)
}

func (k mechKit) Skill(id build.SkillID) (skill.Contract, error) {
	for _, m := range k.manuals {
		if c, ok := m.Skill(id); ok {
			return c, nil
		}
	}
	return skill.Contract{}, fmt.Errorf("%w: unknown skill %s", ErrInvalid, id)
}

func (k mechKit) Basic(class build.ClassID) (skill.Contract, error) {
	for _, m := range k.manuals {
		if strings.EqualFold(string(m.Class), string(class)) {
			return m.Basic, nil
		}
	}
	return skill.Contract{}, fmt.Errorf("%w: no basic attack for %s", ErrInvalid, class)
}

func (k mechKit) Mechanics(manual build.ManualID) (timeline.Mechanics, error) {
	m, ok := k.manuals[manualNames[manual]]
	if !ok {
		return timeline.Mechanics{}, fmt.Errorf("%w: manual %s", ErrInvalid, manual)
	}
	return m.Mechanics, nil
}

type duelRig struct {
	p   Params
	tp  timeline.Params
	kit mechKit
}

func newDuelRig(t testing.TB) duelRig {
	t.Helper()
	p, f := load(t)
	tp, anchor := timelinetest.Kernel(t, timelineData)
	tp.Attr = p.Attr
	x := f.PVPExample
	return duelRig{p: p, tp: tp, kit: mechKit{anchor: anchor, manuals: timelinetest.Manuals(t, timelineData),
		ratio: [3]num.RatioFP{num.RatioFP(x.AttackFP), num.RatioFP(x.HPFP), num.RatioFP(x.DefenseFP)}}}
}

// side assembles one manual's G1 mid standard build through Assemble.
func (d duelRig) side(t testing.TB, m build.ManualID, id string, side int) timeline.Combatant {
	t.Helper()
	mi := d.p.manual(m)
	var bar []build.SkillID
	for _, c := range d.kit.manuals[manualNames[m]].Bar {
		bar = append(bar, c.SkillID)
	}
	c, err := Assemble(d.p, build.Loadout{Node: 5, Class: mi.Class, Manual: m, SkillBar: bar}, d.kit, id, side)
	if err != nil {
		t.Fatalf("assemble %s: %v", m, err)
	}
	return c
}

func (d duelRig) run(t testing.TB, a, b timeline.Combatant, seed uint64) timeline.Result {
	t.Helper()
	return d.runIn(t, a, b, seed, nil)
}

// runIn is run in a positional scenario (nil: the near start).
func (d duelRig) runIn(t testing.TB, a, b timeline.Combatant, seed uint64, s *timeline.Space) timeline.Result {
	t.Helper()
	sc := timeline.Scenario{Kind: "duel", Scene: combat.ScenePVP, TimeLimit: d.p.Duels.Limit, Seed: seed, TargetCount: 1, RuleVersion: "r1", ConfigHash: "cfg", Space: s}
	r, err := timeline.Run(d.tp, sc, []timeline.Combatant{a, b})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	return r
}

func notes(r timeline.Result, source, status string) []string {
	var out []string
	for _, e := range r.Events {
		if e.Kind == timeline.EventResource && e.Source == source && strings.HasPrefix(e.Note, status+":") {
			out = append(out, string(e.Skill)+" "+e.Note)
		}
	}
	return out
}

// Assemble carries each manual's sect mechanics (P0-A14) into the matrix
// combatant: in the mirror duels the event logs show 破绽, 剑气, 反击, 毒蚀
// (stacking to 3 and cleared by 蚀骨引), 兽印 and 协同; 御风 carries its
// distance band.
func TestDuelsCarrySectMechanics(t *testing.T) {
	d := newDuelRig(t)
	cases := []struct {
		manual   build.ManualID
		status   string
		mustHave []string
	}{
		{"SHA", "flaw", []string{"flaw:+1=1", "qmj_a1 flaw:-1=0"}},
		{"QING", "sword_qi", []string{"sword_qi:+1=3", "qmj_a3 sword_qi:-3=0"}},
		{"XUE", "counter", []string{"counter:+1=1"}},
		{"DU", "poison_dot", []string{"poison_dot:+1=1", "poison_dot:+1=3", "bcd_d1 poison_dot:-3=0"}},
		{"QI", "mark", []string{"mark:+1=1"}},
		{"QI", "synergy", []string{"synergy:+1=3", "wly_a0 synergy:-3=0"}},
	}
	for _, c := range cases {
		t.Run(string(c.manual)+"/"+c.status, func(t *testing.T) {
			r := d.run(t, d.side(t, c.manual, "a", 0), d.side(t, c.manual, "b", 1), 1)
			got := notes(r, "a", c.status)
			for _, want := range c.mustHave {
				if !slices.ContainsFunc(got, func(n string) bool { return strings.HasSuffix(n, want) || n == want }) {
					t.Errorf("%s mirror: no %q in %v", c.manual, want, got)
				}
			}
		})
	}
	if f := d.side(t, "FENG", "a", 0); len(f.Mechanics.Distance) == 0 {
		t.Error("御风 assembled without its distance band")
	}
}

// BKit serves the manual's mechanics row and refuses a manual without one.
func TestBKitMechanics(t *testing.T) {
	m := timeline.Mechanics{Resources: []timeline.ResourceDef{{Status: "flaw"}}}
	k := BKit{Manuals: map[build.ManualID]timeline.Mechanics{"SHA": m, "JIN": {}}}
	if got, err := k.Mechanics("SHA"); err != nil || len(got.Resources) != 1 {
		t.Fatalf("SHA mechanics %+v %v", got, err)
	}
	if _, err := k.Mechanics("JIN"); err != nil {
		t.Fatalf("empty row refused: %v", err)
	}
	if _, err := k.Mechanics("NOPE"); err == nil {
		t.Fatal("manual without mechanics accepted")
	}
}

func durationP50(t testing.TB, d duelRig, a, b build.ManualID, strip bool, seeds int) (num.Millis, int) {
	t.Helper()
	var ds []num.Millis
	timeouts := 0
	for s := 1; s <= seeds; s++ {
		x, y := d.side(t, a, "a", 0), d.side(t, b, "b", 1)
		if strip {
			x.Mechanics, y.Mechanics = timeline.Mechanics{}, timeline.Mechanics{}
		}
		r := d.run(t, x, y, uint64(s))
		if r.EndReason == timeline.EndTimeout {
			timeouts++
		}
		ds = append(ds, r.Duration)
	}
	slices.Sort(ds)
	return percentile(ds, 0.5), timeouts
}

// Report only: P50 duel durations of key cells with and without the sect
// mechanics (G1 mid body of 04 §3.1, no shields, souls or sets in the
// testdata bars, so the values are not the §3.1 table values).
func TestDuelDurationsWithMechanicsReport(t *testing.T) {
	if testing.Short() {
		t.Skip("report")
	}
	d := newDuelRig(t)
	pairs := [][2]build.ManualID{{"JIN", "JIN"}, {"DU", "DU"}, {"DU", "SHA"}, {"SHA", "DU"}, {"DU", "JIN"}, {"SHA", "SHA"}, {"QING", "QING"}, {"XUE", "XUE"}, {"QI", "QI"}, {"FENG", "FENG"}}
	for _, pr := range pairs {
		before, tb := durationP50(t, d, pr[0], pr[1], true, 100)
		after, ta := durationP50(t, d, pr[0], pr[1], false, 100)
		t.Logf("%s vs %s: P50 %.1f s → %.1f s (timeouts %d → %d of 100)", pr[0], pr[1], float64(before)/1000, float64(after)/1000, tb, ta)
	}
}
