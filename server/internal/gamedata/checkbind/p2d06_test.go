package checkbind

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/econ/arb"
)

// P2-D06, CFG-CHK-007 shop and buyback part: the forge binding hands the
// arbitrage graph the edges of NPC shops (spirit stone -> bought material, at
// the shop's unit price) and of the 24-hour buyback (spirit stone -> the piece
// sold, at econ.BuybackPrice of its sale proceeds). With them the formal
// configuration still has no positive-gain cycle.
func TestP2D06ShopAndBuybackEdges(t *testing.T) {
	snap, _ := formal(t)
	b, err := Binders().Forge(snap)
	if err != nil {
		t.Fatalf("forge binding: %v", err)
	}
	if len(b.Extra) == 0 {
		t.Fatal("forge binding has no shop or buyback edge source")
	}
	g, err := arb.Build(b.Params, b.Vendor, b.Extra...)
	if err != nil {
		t.Fatal(err)
	}
	procs := map[string]int{}
	for _, e := range g.Edges {
		procs[e.Process]++
		if e.Process == ProcShop && (e.From.Kind != arb.KindStone || e.To.Kind != arb.KindMaterial || !e.To.Bound) {
			t.Errorf("shop edge %s: want stone -> bound material", e)
		}
	}
	// 青石砂 in 青丘驿, 玄水铁 in 泽畔寨 (24§3.2).
	if procs[ProcShop] != 2 {
		t.Errorf("%d shop edges, want 2 (青石砂, 玄水铁)", procs[ProcShop])
	}
	if procs[ProcBuyback] == 0 || procs[ProcBuyback] != procs[arb.ProcSell] {
		t.Errorf("%d buyback edges for %d sell edges: every sold piece can be bought back", procs[ProcBuyback], procs[arb.ProcSell])
	}
	if cycle, found := arb.FindPositiveCycle(g); found {
		t.Fatalf("positive cycle: %s", arb.FormatCycle(cycle))
	}
}

// A buyback cheaper than the sale is a positive cycle (sell, buy back,
// sell again): the graph search finds it, so the edge source is what the
// check relies on.
func TestP2D06CheapBuybackIsACycle(t *testing.T) {
	snap, _ := formal(t)
	b, err := Binders().Forge(snap)
	if err != nil {
		t.Fatal(err)
	}
	cheap := buybackEdges{price: func(p int64) int64 { return max(1, p/2) }}
	g, err := arb.Build(b.Params, b.Vendor, cheap)
	if err != nil {
		t.Fatal(err)
	}
	if _, found := arb.FindPositiveCycle(g); !found {
		t.Fatal("a buyback below the sale proceeds must be a positive cycle")
	}
}
