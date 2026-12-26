package realm

import (
	"errors"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// Minor nodes advance by themselves; the part above a node's requirement
// carries into the next node (the P0 growth simulation spends it at the
// next node, ISS-011); one credit may cross several nodes.
func TestCreditAdvancesMinorNodesWithCarry(t *testing.T) {
	p := loadParams(t)
	got, err := Credit(p, Progress{Node: 1, Cultivation: 900}, 200)
	if err != nil {
		t.Fatal(err)
	}
	if got.Progress != (Progress{Node: 2, Cultivation: 100}) || !slices.Equal(got.Reached, []build.Node{2}) {
		t.Fatalf("Credit 900+200 at node 1 = %+v, want node 2 with 100 and reached [2]", got)
	}
	got, err = Credit(p, Progress{Node: 1}, 1000+1500+5)
	if err != nil {
		t.Fatal(err)
	}
	if got.Progress != (Progress{Node: 3, Cultivation: 5}) || !slices.Equal(got.Reached, []build.Node{2, 3}) {
		t.Fatalf("Credit 2505 at node 1 = %+v, want node 3 with 5, reached [2 3]", got)
	}
	got, err = Credit(p, Progress{Node: 2, Cultivation: 10}, 20)
	if err != nil {
		t.Fatal(err)
	}
	if got.Progress != (Progress{Node: 2, Cultivation: 30}) || len(got.Reached) != 0 {
		t.Fatalf("Credit below the requirement = %+v", got)
	}
}

// A major-realm boundary (炼气圆满, node 4) never advances by itself: the
// cultivation stops at the node's requirement and waits for the
// breakthrough; the part above it is not kept.
func TestCreditStopsAtPerfection(t *testing.T) {
	p := loadParams(t)
	got, err := Credit(p, Progress{Node: 3, Cultivation: 1990}, 10+3500+700)
	if err != nil {
		t.Fatal(err)
	}
	if got.Progress != (Progress{Node: 4, Cultivation: 3500}) || !slices.Equal(got.Reached, []build.Node{4}) {
		t.Fatalf("Credit into node 4 = %+v, want node 4 capped at 3500", got)
	}
	if !Ready(p, got.Progress) {
		t.Error("node 4 at 3500 is not ready to break through")
	}
	again, err := Credit(p, got.Progress, 50)
	if err != nil {
		t.Fatal(err)
	}
	if again.Progress != got.Progress || len(again.Reached) != 0 {
		t.Fatalf("Credit at perfection = %+v, want unchanged", again)
	}
	if Ready(p, Progress{Node: 4, Cultivation: 3499}) || Ready(p, Progress{Node: 3, Cultivation: 2000}) {
		t.Error("Ready true below perfection or on a minor node")
	}
}

func TestBreakthrough(t *testing.T) {
	p := loadParams(t)
	got, err := Breakthrough(p, Progress{Node: 4, Cultivation: 3500})
	if err != nil {
		t.Fatal(err)
	}
	if got.Progress != (Progress{Node: 5}) || !slices.Equal(got.Reached, []build.Node{5}) {
		t.Fatalf("Breakthrough = %+v, want node 5 with 0", got)
	}
	if _, err := Breakthrough(p, Progress{Node: 4, Cultivation: 3499}); !errors.Is(err, ErrNotPerfect) {
		t.Errorf("Breakthrough below the requirement: %v, want ErrNotPerfect", err)
	}
	if _, err := Breakthrough(p, Progress{Node: 3, Cultivation: 2000}); !errors.Is(err, ErrNotBoundary) {
		t.Errorf("Breakthrough on a minor node: %v, want ErrNotBoundary", err)
	}
	if _, err := Breakthrough(p, Progress{Node: 20}); !errors.Is(err, ErrNotBoundary) {
		t.Errorf("Breakthrough on the last node: %v, want ErrNotBoundary", err)
	}
}

func TestBoundary(t *testing.T) {
	p := loadParams(t)
	var got []build.Node
	for n := build.Node(1); n <= 20; n++ {
		if Boundary(p, n) {
			got = append(got, n)
		}
	}
	if !slices.Equal(got, []build.Node{4, 8, 12, 16}) {
		t.Fatalf("boundaries = %v, want [4 8 12 16]", got)
	}
}

// A lowered threshold settles the stored cultivation again; a raised one
// never takes a reached node back.
func TestSettleAfterThresholdChange(t *testing.T) {
	p := loadParams(t)
	lowered := withRequired(p, 2, 500)
	got, err := Settle(lowered, Progress{Node: 2, Cultivation: 800})
	if err != nil {
		t.Fatal(err)
	}
	if got.Progress != (Progress{Node: 3, Cultivation: 300}) || !slices.Equal(got.Reached, []build.Node{3}) {
		t.Fatalf("Settle with a lowered threshold = %+v, want node 3 with 300", got)
	}
	raised := withRequired(p, 1, 5000)
	got, err = Settle(raised, Progress{Node: 2, Cultivation: 100})
	if err != nil {
		t.Fatal(err)
	}
	if got.Progress != (Progress{Node: 2, Cultivation: 100}) || len(got.Reached) != 0 {
		t.Fatalf("Settle with a raised threshold = %+v, want node 2 unchanged", got)
	}
	perfect := withRequired(p, 4, 3000)
	got, err = Settle(perfect, Progress{Node: 4, Cultivation: 3500})
	if err != nil {
		t.Fatal(err)
	}
	if got.Progress != (Progress{Node: 4, Cultivation: 3000}) {
		t.Fatalf("Settle at perfection with a lowered threshold = %+v, want capped at 3000", got)
	}
}

func TestCreditRefusesBadInput(t *testing.T) {
	p := loadParams(t)
	if _, err := Credit(p, Progress{Node: 1}, -1); !errors.Is(err, ErrBadInput) {
		t.Errorf("negative amount: %v", err)
	}
	if _, err := Credit(p, Progress{Node: 99}, 1); !errors.Is(err, ErrUnknown) {
		t.Errorf("unknown node: %v", err)
	}
	if _, err := Credit(p, Progress{Node: 1, Cultivation: -5}, 1); !errors.Is(err, ErrBadInput) {
		t.Errorf("negative stored cultivation: %v", err)
	}
}

// P2-B09c (总指挥 2026-12-15): a boundary or the last node caps the
// cultivation; Capped is the part cut off, so a credit's amount reached
// the character as amount − Capped. Minor nodes and a breakthrough cut
// nothing.
func TestSettleReportsCapped(t *testing.T) {
	p := loadParams(t)
	last := build.Node(len(p.Nodes))
	beforeLast, err := Required(p, last-1)
	if err != nil || beforeLast <= 0 {
		t.Fatalf("requirement of node %d: %d %v", last-1, beforeLast, err)
	}
	cases := []struct {
		name   string
		from   Progress
		amount int64
		want   Progress
		capped int64
	}{
		{"inside a minor node", Progress{Node: 1, Cultivation: 10}, 20, Progress{Node: 1, Cultivation: 30}, 0},
		{"across minor nodes", Progress{Node: 1}, 1000 + 1500 + 5, Progress{Node: 3, Cultivation: 5}, 0},
		{"exactly to perfection", Progress{Node: 3, Cultivation: 1990}, 10 + 3500, Progress{Node: 4, Cultivation: 3500}, 0},
		{"over perfection", Progress{Node: 3, Cultivation: 1990}, 10 + 3500 + 700, Progress{Node: 4, Cultivation: 3500}, 700},
		{"at perfection", Progress{Node: 4, Cultivation: 3500}, 50, Progress{Node: 4, Cultivation: 3500}, 50},
		{"at the last node", Progress{Node: last}, 999, Progress{Node: last}, 999},
		{"into the last node", Progress{Node: last - 1}, beforeLast + 30, Progress{Node: last}, 30},
	}
	for _, c := range cases {
		got, err := Credit(p, c.from, c.amount)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got.Progress != c.want || got.Capped != c.capped {
			t.Errorf("%s: Credit = %+v capped %d, want %+v capped %d", c.name, got.Progress, got.Capped, c.want, c.capped)
		}
	}
	bt, err := Breakthrough(p, Progress{Node: 4, Cultivation: 3500})
	if err != nil || bt.Capped != 0 {
		t.Fatalf("Breakthrough capped %d (%v), want 0", bt.Capped, err)
	}
}

// P2-B09c: Held is the ledger's side of the reconciliation: the minor
// nodes passed count their requirement, a boundary's was spent by the
// breakthrough, plus the cultivation inside the node.
func TestHeld(t *testing.T) {
	p := loadParams(t)
	cases := []struct {
		pr   Progress
		want int64
	}{
		{Progress{Node: 1, Cultivation: 30}, 30},
		{Progress{Node: 3, Cultivation: 5}, 1000 + 1500 + 5},
		{Progress{Node: 4, Cultivation: 3500}, 1000 + 1500 + 2000 + 3500},
		{Progress{Node: 5}, 1000 + 1500 + 2000},
		{Progress{Node: 6, Cultivation: 7}, 1000 + 1500 + 2000 + 8000 + 7},
	}
	for _, c := range cases {
		if got, err := Held(p, c.pr); err != nil || got != c.want {
			t.Errorf("Held(%+v) = %d (%v), want %d", c.pr, got, err, c.want)
		}
	}
	if _, err := Held(p, Progress{Node: build.Node(len(p.Nodes) + 1)}); err == nil {
		t.Error("Held of an unknown node accepted")
	}
}

// P2-C12b: Next is the node after node (CultivationState.next_node):
// node + 1 inside a realm and across a realm boundary, 0 on the last node.
func TestNext(t *testing.T) {
	p := loadParams(t)
	last := build.Node(len(p.Nodes))
	for _, c := range []struct {
		name string
		node build.Node
		want build.Node
	}{
		{"middle of a realm", 2, 3},
		{"realm boundary", 4, 5},
		{"before the last", last - 1, last},
		{"last node", last, 0},
	} {
		got, err := Next(p, c.node)
		if err != nil || got != c.want {
			t.Errorf("%s: Next(%d) = %d, %v; want %d", c.name, c.node, got, err, c.want)
		}
	}
	if _, err := Next(p, last+1); !errors.Is(err, ErrUnknown) {
		t.Errorf("Next past the table: %v, want ErrUnknown", err)
	}
}

func withRequired(p Params, node build.Node, req int64) Params {
	p.Nodes = slices.Clone(p.Nodes)
	p.Nodes[node-1].CultivationRequired = req
	return p
}
