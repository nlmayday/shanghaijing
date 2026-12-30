package main

import (
	"errors"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
)

// lootStand is an NPC the hunt-and-loot script walks to: its npc_id, its
// stand position on the map and how close the bot walks (inside the
// service distance).
type lootStand struct {
	npc     string
	pos     geom.Pt
	reachMm int64
}

// lootData is the configuration the hunt-and-loot script and the asset
// suites read (P2-D11): the camp (an NPC of the map with both warehouse
// and buyback services: sale and storage), the cheapest shop of the map,
// the lowest equipment quality (凡品, item/qualities order 1) and the
// spirit stone wallet key. Prices and offers themselves come from the
// server's shop view.
type lootData struct {
	camp, shop  lootStand
	shopID      string
	lowQuality  string
	stoneWallet string
}

type lootService struct {
	typ      string
	distance int64
}

func bindLootData(rows func(string) []gamedata.Row, m *mapdata.Map) (*lootData, error) {
	d := &lootData{}
	services := map[string]lootService{}
	for _, r := range rows("npc/shops") {
		if open, ok := r.Data["open"].(bool); ok && !open {
			continue
		}
		dist, _ := toInt(r.Data["distance"])
		services[str(r.Data["service_id"])] = lootService{typ: str(r.Data["type"]), distance: dist * mmPerM}
	}
	cheapest := map[string]int64{}
	for _, r := range rows("npc/offers") {
		p, _ := toInt(r.Data["base_price"])
		if c, ok := cheapest[str(r.Data["shop_id"])]; !ok || p < c {
			cheapest[str(r.Data["shop_id"])] = p
		}
	}
	markers := map[string]geom.Pt{}
	for _, mk := range m.Markers() {
		markers[mk.ID] = mk.Center
	}
	bestPrice := int64(-1)
	for _, r := range rows("npc/npcs") {
		pos, ok := markers[str(r.Data["stand_marker_id"])]
		if str(r.Data["map_id"]) != m.ID() || !ok {
			continue
		}
		npc, byType := str(r.Data["npc_id"]), map[string]lootService{}
		for _, id := range strs(r.Data["service_ids"]) {
			if sv, ok := services[id]; ok {
				byType[sv.typ] = sv
				if p, priced := cheapest[id]; sv.typ == "SHOP" && priced && (bestPrice < 0 || p < bestPrice) {
					bestPrice, d.shopID, d.shop = p, id, lootStand{npc: npc, pos: pos, reachMm: reach(sv.distance)}
				}
			}
		}
		wh, hasWH := byType["WAREHOUSE"]
		bb, hasBB := byType["BUYBACK"]
		if hasWH && hasBB && d.camp.npc == "" {
			d.camp = lootStand{npc: npc, pos: pos, reachMm: reach(min(wh.distance, bb.distance))}
		}
	}
	bindLootQuality(d, rows)
	if d.camp.npc == "" || d.lowQuality == "" {
		return nil, errors.New("本图没有仓库加回购的 NPC，或配置里没有品阶")
	}
	return d, nil
}

func reach(distance int64) int64 { return max(distance-talkMarginMm, talkMarginMm) }

func bindLootQuality(d *lootData, rows func(string) []gamedata.Row) {
	low := int64(-1)
	for _, r := range rows("item/qualities") {
		if o, ok := toInt(r.Data["order"]); ok && (low < 0 || o < low) {
			low, d.lowQuality = o, str(r.Data["quality_id"])
		}
	}
	for _, r := range rows("eco/currencies") {
		if str(r.Data["currency_id"]) == spiritStone {
			d.stoneWallet = str(r.Data["id"])
		}
	}
}

// lootlessTemplates are the monster templates that only spawn in
// tutorial_only or dev_only spawn groups (world/spawn_groups): they give
// no equipment, so the loot script does not hunt them.
func lootlessTemplates(rows func(string) []gamedata.Row) map[string]bool {
	normal, special := map[string]bool{}, map[string]bool{}
	for _, r := range rows("world/spawn_groups") {
		tags := strs(r.Data["tags"])
		avoid := slices.Contains(tags, "dev_only") || slices.Contains(tags, "tutorial_only")
		for _, t := range strs(r.Data["monster_pool"]) {
			if avoid {
				special[t] = true
			} else {
				normal[t] = true
			}
		}
	}
	for t := range normal {
		delete(special, t)
	}
	return special
}
