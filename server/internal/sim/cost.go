package sim

import (
	"fmt"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/forge"
)

func i64(v int64) string { return strconv.FormatInt(v, 10) }

// Cost is shj-sim cost (P0-D13): enhancement, craft, reforge, salvage and
// inheritance costs by node, slot and level from rules/forge.
func Cost(b bind.Bundle) (Report, error) {
	if err := b.Err(bind.Forge); err != nil {
		return Report{}, err
	}
	p := b.Forge.Params
	r := Report{Command: "cost"}
	top := len(p.Levels)
	enh := Section{Title: fmt.Sprintf("整套强化 +0→+%d（逐节点，八部位）", top), Columns: []string{"node", "materials", "stone_base", "stone"}}
	craft := Section{Title: "整套打造与重铸（逐节点，八部位各一次）",
		Columns: []string{"node", "craft_materials", "craft_stone_base", "craft_stone", "reforge_materials", "reforge_stone_base", "reforge_stone"}}
	for _, n := range p.Nodes {
		c, err := forge.SetEnhanceCost(p, n.Node, 0, top)
		if err != nil {
			return r, err
		}
		enh.Rows = append(enh.Rows, []string{i64(int64(n.Node)), i64(c.Materials), i64(c.StoneBase), i64(c.Stone)})
		var cr, rf forge.LevelCost
		for _, s := range p.Slots {
			cc, err := forge.CraftCost(p, n.Node, s.Slot)
			if err != nil {
				return r, err
			}
			rc, err := forge.ReforgeCost(p, n.Node, s.Slot)
			if err != nil {
				return r, err
			}
			cr = forge.LevelCost{Materials: cr.Materials + cc.Materials, StoneBase: cr.StoneBase + cc.StoneBase, Stone: cr.Stone + cc.Stone}
			rf = forge.LevelCost{Materials: rf.Materials + rc.Materials, StoneBase: rf.StoneBase + rc.StoneBase, Stone: rf.Stone + rc.Stone}
		}
		craft.Rows = append(craft.Rows, []string{i64(int64(n.Node)), i64(cr.Materials), i64(cr.StoneBase), i64(cr.Stone), i64(rf.Materials), i64(rf.StoneBase), i64(rf.Stone)})
	}
	last := p.Nodes[len(p.Nodes)-1].Node
	slots, err := slotCosts(p, last)
	if err != nil {
		return r, err
	}
	inherit, err := inheritCosts(p, last)
	if err != nil {
		return r, err
	}
	r.Sections = []Section{enh, craft, slots, inherit}
	return r, nil
}

func slotCosts(p forge.Params, node build.Node) (Section, error) {
	s := Section{Title: fmt.Sprintf("节点 %d 逐部位：打造、重铸与分解产出", node),
		Columns: []string{"slot", "craft_materials", "craft_stone_base", "reforge_materials", "reforge_stone_base"}}
	for _, g := range p.Craft.Grades {
		s.Columns = append(s.Columns, "salvage_"+string(g.Grade))
	}
	for _, sl := range p.Slots {
		cc, err := forge.CraftCost(p, node, sl.Slot)
		if err != nil {
			return s, err
		}
		rc, err := forge.ReforgeCost(p, node, sl.Slot)
		if err != nil {
			return s, err
		}
		row := []string{string(sl.Slot), i64(cc.Materials), i64(cc.StoneBase), i64(rc.Materials), i64(rc.StoneBase)}
		for _, g := range p.Craft.Grades {
			y, err := forge.SalvageYield(p, node, sl.Slot, g.Grade)
			if err != nil {
				return s, err
			}
			row = append(row, i64(y))
		}
		s.Rows = append(s.Rows, row)
	}
	return s, nil
}

func inheritCosts(p forge.Params, node build.Node) (Section, error) {
	s := Section{Title: fmt.Sprintf("继承：跨境界保留比例与节点 %d 逐部位操作成本", node), Columns: []string{"item", "value"}}
	first := p.Realms[0].Realm
	for _, r := range p.Realms {
		ret, err := forge.Retention(p, first, r.Realm)
		if err != nil {
			return s, err
		}
		s.Rows = append(s.Rows, []string{fmt.Sprintf("retention_bps %s→%s", first, r.Realm), i64(int64(ret))})
	}
	for _, sl := range p.Slots {
		c, err := forge.InheritCost(p, node, sl.Slot)
		if err != nil {
			return s, err
		}
		s.Rows = append(s.Rows, []string{"op " + string(sl.Slot), fmt.Sprintf("%d 材料 / 灵石基数 %d / 灵石 %d", c.Materials, c.StoneBase, c.Stone)})
	}
	return s, nil
}
