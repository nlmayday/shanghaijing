package checkbind

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ/arb"
)

// Edge processes of the later systems CFG-CHK-007 adds (P2-D06).
const (
	ProcShop    = "SHOP"
	ProcBuyback = "BUYBACK"
)

// refineMaterialTable maps a refine material (item template ID) to its realm
// (02_requirements/22§1).
const refineMaterialTable = "prod/refine_material"

// shopEdges are the NPC shops' material offers: spirit stone turns into the
// bought material at the shop's unit price (econ.ShopUnitPrice; 24§2, §3.2).
// Offers of goods that are no graph node (potions, talismans) are judged by
// the row rules of CFG-CHK-007 instead.
type shopEdges struct {
	shops  bind.Shops
	realms map[string]build.RealmID // material template -> realm
}

func newShopEdges(s *gamedata.Snapshot) (shopEdges, error) {
	shops, err := bind.BindShops(s)
	if err != nil {
		return shopEdges{}, fmt.Errorf("shop edges: %w", err)
	}
	realms := map[string]build.RealmID{}
	for _, r := range s.ActiveRows(refineMaterialTable) {
		id, _ := r["material_id"].(string)
		realm, _ := r["realm"].(string)
		realms[id] = build.RealmID(realm)
	}
	return shopEdges{shops: shops, realms: realms}, nil
}

func (e shopEdges) Edges(g *arb.Graph) ([]arb.Edge, error) {
	var out []arb.Edge
	for _, id := range e.shops.OfferIDs() {
		o, _ := e.shops.Offer(id)
		realm, ok := e.realms[o.TemplateID]
		if !ok {
			continue
		}
		price, err := econ.ShopUnitPrice(o.BaseCost, o.Radicand)
		if err != nil {
			return nil, fmt.Errorf("shop edges: offer %s: %w", id, err)
		}
		if price <= 0 {
			return nil, fmt.Errorf("shop edges: offer %s: unit price %d", id, price)
		}
		to := arb.Node{Kind: arb.KindMaterial, Realm: realm, Bound: o.Bound}
		out = append(out, arb.Edge{From: arb.Node{Kind: arb.KindStone}, To: to, Num: 1, Den: price, Process: ProcShop})
	}
	return out, nil
}

// buybackEdges let every piece sold to an NPC be bought back within the
// buyback window at its buyback price (24§8.2; econ.BuybackPrice of the sale
// proceeds, the SELL edge's rate).
type buybackEdges struct {
	price func(proceeds int64) int64
}

func (e buybackEdges) Edges(g *arb.Graph) ([]arb.Edge, error) {
	var out []arb.Edge
	for _, s := range g.Edges {
		if s.Process != arb.ProcSell || s.Den != 1 {
			continue
		}
		p := e.price(s.Num)
		if p <= 0 {
			return nil, fmt.Errorf("buyback edges: %s bought back for %d", s.From, p)
		}
		out = append(out, arb.Edge{From: s.To, To: s.From, Num: 1, Den: p, Process: ProcBuyback})
	}
	return out, nil
}
