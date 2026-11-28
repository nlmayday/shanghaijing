package sim

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/rules/forge"
)

// CrossValues is shj-sim crossvalues (P0-D13; P0-G09): the configuration
// side of the three-way cross-check (tools/crosscheck), every value computed
// through the formula library from the bound data/config. The keys match
// tools/crosscheck/collect_design.py and collect_expect.py.
func CrossValues(b bind.Bundle) (Report, error) {
	r := Report{Command: "crossvalues"}
	for _, p := range []bind.Package{bind.Realm, bind.Forge, bind.Item, bind.Econ} {
		if err := b.Err(p); err != nil {
			return r, err
		}
	}
	v := map[string]string{}
	for _, n := range b.Realm.Params.Nodes {
		pre := fmt.Sprintf("growth.node.%d.", n.Node)
		v[pre+"attack"], v[pre+"hp"], v[pre+"defense"], v[pre+"k"] = i64(n.Attack), i64(n.HP), i64(n.Defense), i64(n.K)
	}
	if err := forgeValues(b.Forge.Params, v); err != nil {
		return r, err
	}
	for _, q := range b.Item.Params.Qualities {
		v["quality."+string(q.Grade)+".q_fp"] = i64(int64(q.Multiplier))
	}
	if err := shareValues(b.Econ.Params, b.Forge.Params, v); err != nil {
		return r, err
	}
	keys := make([]string, 0, len(v))
	for k := range v {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	s := Section{Title: "配置生成值", Columns: []string{"key", "value"}}
	for _, k := range keys {
		s.Rows = append(s.Rows, []string{k, v[k]})
	}
	r.Sections = []Section{s}
	return r, nil
}

func forgeValues(p forge.Params, v map[string]string) error {
	top := len(p.Levels)
	for _, n := range p.Nodes {
		e, err := forge.SetEnhanceCost(p, n.Node, 0, top)
		if err != nil {
			return err
		}
		v[fmt.Sprintf("enhance.node.%d.materials", n.Node)] = i64(e.Materials)
		v[fmt.Sprintf("enhance.node.%d.stone_base", n.Node)] = i64(e.StoneBase)
		var cr, rf forge.LevelCost
		for _, s := range p.Slots {
			c, err := forge.CraftCost(p, n.Node, s.Slot)
			if err != nil {
				return err
			}
			f, err := forge.ReforgeCost(p, n.Node, s.Slot)
			if err != nil {
				return err
			}
			cr.Materials, cr.StoneBase = cr.Materials+c.Materials, cr.StoneBase+c.StoneBase
			rf.Materials, rf.StoneBase = rf.Materials+f.Materials, rf.StoneBase+f.StoneBase
		}
		v[fmt.Sprintf("craft.node.%d.materials", n.Node)] = i64(cr.Materials)
		v[fmt.Sprintf("craft.node.%d.stone_base", n.Node)] = i64(cr.StoneBase)
		v[fmt.Sprintf("reforge.node.%d.materials", n.Node)] = i64(rf.Materials)
		v[fmt.Sprintf("reforge.node.%d.stone_base", n.Node)] = i64(rf.StoneBase)
	}
	return nil
}

// shareValues are the 22 §2.1.1 audit rows' enhancement share of the P50
// cycle (econ.EnhanceShare), in percent rounded half up to one decimal like
// the design table.
func shareValues(ep econ.Params, fp forge.Params, v map[string]string) error {
	for _, a := range ep.Cycle.Audits {
		s, err := econ.EnhanceShare(ep, fp, a.Band, a.Node)
		if err != nil {
			return fmt.Errorf("sim: share %s node %d: %w", a.Band, a.Node, err)
		}
		v[fmt.Sprintf("cycle.share.%s.node%d", strings.ToUpper(string(a.Band)), a.Node)] = oneDecimal(s.P50Share * 100)
	}
	return nil
}

func oneDecimal(x float64) string {
	return strconv.FormatFloat(math.Floor(x*10+0.5+1e-9)/10, 'f', 1, 64)
}
