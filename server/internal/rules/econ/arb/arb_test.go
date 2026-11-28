package arb

import (
	"strings"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/forge/forgetest"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// The graph covers five realms, twenty nodes, eight slots, five grades and
// both binding states, with every production edge kind.
func TestGraphShape(t *testing.T) {
	g, err := Build(forgetest.Load(t, "../.."), unitVendor)
	if err != nil {
		t.Fatal(err)
	}
	eq, mats := 0, 0
	for _, n := range g.Nodes {
		switch n.Kind {
		case KindEquipment:
			eq++
		case KindMaterial:
			mats++
		}
	}
	if eq != 20*8*5*2 || mats != 5*2 {
		t.Errorf("%d equipment nodes, %d material nodes", eq, mats)
	}
	kinds := map[string]bool{}
	for _, e := range g.Edges {
		kinds[e.Process] = true
		if e.Num <= 0 || e.Den <= 0 {
			t.Fatalf("edge %s has rate %d/%d", e, e.Num, e.Den)
		}
	}
	for _, k := range []string{ProcCraft, ProcSalvage, ProcUpgrade, ProcEnhance, ProcInherit, ProcReforge, ProcSell} {
		if !kinds[k] {
			t.Errorf("no %s edge", k)
		}
	}
}

// No positive cycle exists without outside input (ECO-B01 production part),
// and the full search stays well under 60 s.
func TestNoPositiveCycle(t *testing.T) {
	start := time.Now()
	g, err := Build(forgetest.Load(t, "../.."), unitVendor)
	if err != nil {
		t.Fatal(err)
	}
	if c, found := FindPositiveCycle(g); found {
		t.Fatalf("positive cycle: %s", FormatCycle(c))
	}
	if d := time.Since(start); d > 60*time.Second {
		t.Errorf("search took %v", d)
	}
}

// unitVendor sells every piece for 1 spirit stone; the econ package tests
// the graph with the real vendor price.
func unitVendor(num.BPS, num.RatioFP, build.RealmID) (int64, error) { return 1, nil }

// profitable adds a material → equipment edge, as a later shop might.
type profitable struct{}

func (profitable) Edges(g *Graph) ([]Edge, error) {
	from := Node{Kind: KindMaterial, Realm: "huashen"}
	to := Node{Kind: KindEquipment, Node: 20, Slot: "weapon", Grade: "fan"}
	return []Edge{{From: from, To: to, Num: 1, Den: 1, Process: "TEST_SHOP"}}, nil
}

// A profitable edge added through the extension interface is found and the
// cycle is printed.
func TestFindsInjectedCycle(t *testing.T) {
	g, err := Build(forgetest.Load(t, "../.."), unitVendor, profitable{})
	if err != nil {
		t.Fatal(err)
	}
	c, found := FindPositiveCycle(g)
	if !found {
		t.Fatal("injected profitable edge not found")
	}
	s := FormatCycle(c)
	if !strings.Contains(s, "TEST_SHOP") || !strings.Contains(s, ProcSalvage) {
		t.Errorf("cycle %s", s)
	}
	t.Log(s)
	var bad build.Grade
	if _, err := Build(forgetest.Load(t, "../.."), unitVendor, badSource{bad}); err == nil {
		t.Error("edge to an unknown node accepted")
	}
}

type badSource struct{ g build.Grade }

func (b badSource) Edges(*Graph) ([]Edge, error) {
	return []Edge{{From: Node{Kind: KindStone}, To: Node{Kind: KindEquipment, Node: 99, Grade: b.g}, Num: 1, Den: 1, Process: "X"}}, nil
}
