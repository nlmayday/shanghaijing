package check

// CFG-CHK-007, shop and buyback part (P2-D06; 02_requirements/24§7, §7.2,
// §8.2; 06_data/04§9.3 价格/回购/升级组合无正收益闭环). A shop's price must
// stay above what its goods sell back to an NPC for and above their buyback
// price (the sale proceeds, econ.BuybackPrice). Goods bought bound sell back
// for 0 and never enter the buyback list (24§7); a shop may not sell unbound
// goods an NPC buys, since stack goods have no NPC price to compare with
// (24§7.2). The graph part (shop and buyback edges through arb.EdgeSource)
// runs with the forge binding (gamedata/checkbind).

const bindingOnPurchase = "CHARACTER_ON_PURCHASE"

func shopArbitrage(c *Context) []Finding {
	sellable := map[string]bool{}
	for _, r := range c.rows("item/item_templates") {
		v, _ := r.Data["sellable_to_npc"].(bool)
		sellable[rowID(r)] = v
	}
	var out []Finding
	for _, o := range c.rows("npc/offers") {
		bound := str(o.Data, "binding") == bindingOnPurchase
		if p, _ := intv(o.Data, "base_price"); p <= 0 {
			out = append(out, fail(chk007, o, "/base_price", "offer %s: base price %d: the shop price must stay above the 0 its goods sell back for", rowID(o), p))
		}
		if buyback, _ := o.Data["buyback_eligible"].(bool); bound && buyback {
			out = append(out, fail(chk007, o, "/buyback_eligible", "offer %s: goods bought bound sell back for 0 and never enter the buyback list (24§7, §8.2)", rowID(o)))
		}
		if item := str(o.Data, "item_id"); !bound && sellable[item] {
			out = append(out, fail(chk007, o, "/binding", "offer %s sells unbound %s, which is sellable_to_npc: there is no NPC sell price to keep the shop price above (24§7.2)", rowID(o), item))
		}
	}
	return out
}
