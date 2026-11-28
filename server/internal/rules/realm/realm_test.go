package realm

import (
	"errors"
	"math"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

func TestParamsValidate(t *testing.T) {
	p := loadParams(t)
	if err := p.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

// Anchors must equal the design table cell by cell (02_requirements/06 §3),
// e.g. node 20 = 1615, 32290, 807, 1345.
func TestAnchorsMatchDesignTable(t *testing.T) {
	p := loadParams(t)
	for _, r := range readRows(t, "realm_nodes.txt") {
		node := build.Node(atoi(t, r[0]))
		a, err := Anchors(p, node)
		if err != nil {
			t.Fatalf("Anchors(%d): %v", node, err)
		}
		want := attr.NodeAnchors{Node: node, Realm: build.RealmID(r[1]),
			Attack: atoi(t, r[4]), HP: atoi(t, r[5]), Defense: atoi(t, r[6]), K: atoi(t, r[7])}
		if a != want {
			t.Errorf("Anchors(%d) = %+v, want %+v", node, a, want)
		}
	}
	a, _ := Anchors(p, 20)
	if a.Attack != 1615 || a.HP != 32290 || a.Defense != 807 || a.K != 1345 {
		t.Errorf("node 20 anchors = %+v", a)
	}
	if _, err := Anchors(p, 21); err == nil {
		t.Error("node 21 should be rejected")
	}
	if _, err := Anchors(p, 0); err == nil {
		t.Error("node 0 should be rejected")
	}
}

// Each column equals round(first × 2^(i/4)); the float check here is an
// independent second computation of the generation rule.
func TestAnchorsFollowGenerationRule(t *testing.T) {
	p := loadParams(t)
	first := p.Nodes[0]
	for i, n := range p.Nodes {
		f := math.Pow(2, float64(i)/4)
		for _, c := range []struct {
			name      string
			base, got int64
		}{{"attack", first.Attack, n.Attack}, {"hp", first.HP, n.HP}, {"defense", first.Defense, n.Defense}, {"k", first.K, n.K}} {
			want := int64(math.Floor(float64(c.base)*f + 0.5))
			if c.got != want {
				t.Errorf("node %d %s = %d, generation rule gives %d", n.Node, c.name, c.got, want)
			}
		}
	}
}

func TestValidateRejectsBrokenTables(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(p *Params)
	}{
		{"cell off generation rule", func(p *Params) { p.Nodes[19].Attack = 1616 }},
		{"not strictly increasing", func(p *Params) { p.Nodes[1].K = p.Nodes[0].K }},
		{"realm with five nodes", func(p *Params) { p.Nodes[4].Realm = "lianqi" }},
		{"node gap", func(p *Params) { p.Nodes[3].Node = 5 }},
		{"unknown realm", func(p *Params) { p.Nodes[0].Realm = "nope" }},
		{"radicand off first attack", func(p *Params) { p.Realms[1].Radicand = 4 }},
		{"duplicate class", func(p *Params) { p.Classes[1].Class = p.Classes[0].Class }},
		{"bad rounding", func(p *Params) { p.BareRounding = 0 }},
		{"share over 100%", func(p *Params) { p.BareShare.HP = 10001 }},
		{"zero nodes per realm", func(p *Params) { p.NodesPerRealm = 0 }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := cloneParams(loadParams(t))
			c.mutate(&p)
			if err := p.Validate(); err == nil {
				t.Fatal("Validate accepted a broken table")
			}
		})
	}
}

func cloneParams(p Params) Params {
	p.Nodes = append([]NodeRow(nil), p.Nodes...)
	p.Realms = append([]RealmRow(nil), p.Realms...)
	p.Classes = append([]ClassBase(nil), p.Classes...)
	return p
}

func TestColumnsStrictlyIncreaseAndFourNodesPerRealm(t *testing.T) {
	p := loadParams(t)
	count := map[build.RealmID]int{}
	var prev attr.NodeAnchors
	for node := build.Node(1); node <= 20; node++ {
		a, err := Anchors(p, node)
		if err != nil {
			t.Fatal(err)
		}
		if node > 1 && (a.Attack <= prev.Attack || a.HP <= prev.HP || a.Defense <= prev.Defense || a.K <= prev.K) {
			t.Errorf("node %d not strictly above node %d", node, node-1)
		}
		prev = a
		r, err := RealmOf(p, node)
		if err != nil {
			t.Fatal(err)
		}
		count[r]++
	}
	if len(count) != 5 {
		t.Fatalf("realms = %v", count)
	}
	for r, c := range count {
		if c != 4 {
			t.Errorf("realm %s has %d nodes", r, c)
		}
	}
}

func TestRealmMultiplierByMajorRealmOnly(t *testing.T) {
	p := loadParams(t)
	want := map[build.RealmID]num.RealmRadicand{"lianqi": 1, "zhuji": 2, "jindan": 4, "yuanying": 8, "huashen": 16}
	for node := build.Node(1); node <= 20; node++ {
		r, _ := RealmOf(p, node)
		m, err := RealmMultiplier(p, r)
		if err != nil {
			t.Fatal(err)
		}
		if m != want[r] {
			t.Errorf("node %d realm %s multiplier %d, want %d", node, r, m, want[r])
		}
		m2, err := NodeMultiplier(p, node)
		if err != nil || m2 != m {
			t.Errorf("NodeMultiplier(%d) = %d, %v; want %d", node, m2, err, m)
		}
	}
	if _, err := RealmMultiplier(p, "nope"); err == nil {
		t.Error("unknown realm should fail")
	}
}

func sourceSum(srcs []attr.Source, stat attr.StatID) (int64, int) {
	var sum int64
	n := 0
	for _, s := range srcs {
		if s.Stat == stat {
			sum += s.Raw
			n++
		}
	}
	return sum, n
}

// 02_requirements/06 §4.2: node 5 青冥剑宗 bare = 66 / 1440 / 30; with the
// standard equipment share the total is about 126 / 2400 / 60.
func TestNakedSourcesNode5Sword(t *testing.T) {
	p := loadParams(t)
	srcs, err := NakedSources(p, 5, "sword")
	if err != nil {
		t.Fatal(err)
	}
	atk, nAtk := sourceSum(srcs, attr.StatAtkAverage)
	_, nMin := sourceSum(srcs, attr.StatAtkMin)
	_, nMax := sourceSum(srcs, attr.StatAtkMax)
	hp, _ := sourceSum(srcs, attr.StatHPMax)
	def, _ := sourceSum(srcs, attr.StatDef)
	if atk != 66 || nAtk != 1 || nMin != 0 || nMax != 0 || hp != 1440 || def != 30 {
		t.Fatalf("bare = atk %d (%d avg, %d min, %d max sources) hp %d def %d, want one average 66, 1440, 30", atk, nAtk, nMin, nMax, hp, def)
	}
	atkMin := atk
	eq, err := StandardEquipmentShare(p, 5)
	if err != nil {
		t.Fatal(err)
	}
	if eq.Attack != 60 || eq.HP != 960 || eq.Defense != 30 {
		t.Fatalf("equipment share = %+v, want 60 960 30", eq)
	}
	if atkMin+eq.Attack != 126 || hp+eq.HP != 2400 || def+eq.Defense != 60 {
		t.Errorf("total = %d %d %d", atkMin+eq.Attack, hp+eq.HP, def+eq.Defense)
	}
	for _, s := range srcs {
		if s.Kind != attr.KindFixed || s.Layer != attr.LayerPermanent || s.ID == "" || s.Group == "" {
			t.Errorf("source %+v must be a permanent fixed source with ID and group", s)
		}
	}
}

// The class coefficient multiplies only the bare part; the equipment share
// is the same for every class.
func TestClassCoefficientOnlyOnBarePart(t *testing.T) {
	p := loadParams(t)
	for node := build.Node(1); node <= 20; node++ {
		a, _ := Anchors(p, node)
		eq, err := StandardEquipmentShare(p, node)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range p.Classes {
			srcs, err := NakedSources(p, node, c.Class)
			if err != nil {
				t.Fatal(err)
			}
			atk, _ := sourceSum(srcs, attr.StatAtkAverage)
			wantAtk, _ := num.MulDiv(a.Attack*int64(p.BareShare.Attack), int64(c.AttackRatio), num.BPSScale*num.RatioScale, p.BareRounding)
			if atk != wantAtk {
				t.Errorf("node %d %s bare atk %d, want %d", node, c.Class, atk, wantAtk)
			}
			hp, _ := sourceSum(srcs, attr.StatHPMax)
			wantHP, _ := num.MulDiv(a.HP*int64(p.BareShare.HP), int64(c.HPRatio), num.BPSScale*num.RatioScale, p.BareRounding)
			if hp != wantHP {
				t.Errorf("node %d %s bare hp %d, want %d", node, c.Class, hp, wantHP)
			}
		}
		// Equipment share does not depend on class: bare share at ratio 1.0
		// plus the equipment share rebuilds the anchor.
		bareAtk, _ := p.BareShare.Attack.Apply(a.Attack, p.BareRounding)
		bareHP, _ := p.BareShare.HP.Apply(a.HP, p.BareRounding)
		bareDef, _ := p.BareShare.Defense.Apply(a.Defense, p.BareRounding)
		if bareAtk+eq.Attack != a.Attack || bareHP+eq.HP != a.HP || bareDef+eq.Defense != a.Defense {
			t.Errorf("node %d: neutral bare + equipment != anchor", node)
		}
	}
	if _, err := NakedSources(p, 5, "nope"); err == nil {
		t.Error("unknown class should fail")
	}
	if _, err := NakedSources(p, 99, "sword"); err == nil {
		t.Error("unknown node should fail")
	}
}

// 02_requirements/06 §4.1 base MP and move-speed coefficient, one case each.
func TestBaseMPAndMoveSpeed(t *testing.T) {
	p := loadParams(t)
	cases := []struct {
		class build.ClassID
		mp    int64
		move  int64
	}{
		{"sword", 90, 4500},
		{"guard", 80, 4275},
		{"herb", 125, 4500},
		{"beast", 110, 4725},
	}
	for _, c := range cases {
		for _, node := range []build.Node{1, 20} {
			srcs, err := NakedSources(p, node, c.class)
			if err != nil {
				t.Fatal(err)
			}
			mp, n := sourceSum(srcs, attr.StatMPMax)
			if mp != c.mp || n != 1 {
				t.Errorf("%s node %d MP = %d (%d sources), want %d", c.class, node, mp, n, c.mp)
			}
			mv, n := sourceSum(srcs, attr.StatMoveSpeed)
			if mv != c.move || n != 1 {
				t.Errorf("%s node %d move = %d (%d sources), want %d", c.class, node, mv, n, c.move)
			}
		}
	}
}

func TestInvalidParamsFailCalls(t *testing.T) {
	var p Params
	if _, err := Anchors(p, 1); err == nil || errors.Is(err, nil) {
		t.Error("empty params should fail")
	}
}
