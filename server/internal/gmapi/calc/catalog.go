package calc

import (
	"sort"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
)

// catalogTable is one object kind listed from a configuration table
// (gm_calc_types.proto: 字段到表的对照).
type catalogTable struct {
	kind, table, parentField string
}

var catalogTables = []catalogTable{
	{"class", "class/classes", ""},
	{"manual", "skill/manuals", "class_id"},
	{"skill", "skill/skills", "manual_id"},
	{"realm", "realm/realms", ""},
	{"quality", "item/qualities", ""},
	{"slot", "item/slots", ""},
	{"template", "item/equipment_templates", "slot_id"},
	{"set", "set/sets", ""},
	{"unique", "set/unique_items", ""},
	{"affix", "affix/affixes", ""},
	{"aptitude_band", "affix/aptitude_bands", ""},
	{"quality_pool", "loot/quality_pools", ""},
	{"species", "soul/soul_species", ""},
	{"grotto", "pk/risk_collateral_rules", ""},
	{"red_name_tier", "pk/sin_rules", ""},
	{"material", "prod/refine_material", ""},
}

var scenes = []combat.SceneType{combat.ScenePVE, combat.ScenePVP, combat.SceneVeinWar, combat.SceneDuel, combat.SceneCave}

func (s *Server) getCatalog(c *call, _ *pb.GetCatalogRequest) (proto.Message, error) {
	env := c.base
	resp := &pb.GetCatalogResponse{}
	add := func(kind, id, nameKey, parent string) {
		resp.Entries = append(resp.Entries, &pb.CatalogEntry{Kind: kind, Id: id, NameKey: nameKey, ParentId: parent})
	}
	for _, sc := range scenes {
		add("scene_type", string(sc), "", "")
	}
	for _, st := range attr.AllStats() {
		add("stat", string(st), "", "")
	}
	if env.Bundle.Combat.OK() {
		seen := map[string]bool{}
		for _, st := range env.Bundle.Combat.Params.Control.Statuses {
			if st.DRGroup != "" && !seen[st.DRGroup] {
				seen[st.DRGroup] = true
				add("dr_group", st.DRGroup, "", "")
			}
		}
	}
	snap := env.Snapshot
	if snap == nil {
		return resp, nil
	}
	for _, ct := range catalogTables {
		for _, r := range snap.ActiveRows(ct.table) {
			id, _ := r["id"].(string)
			nameKey, _ := r["display_name_key"].(string)
			parent, _ := r[ct.parentField].(string)
			add(ct.kind, id, nameKey, parent)
		}
	}
	// monster_rank 是掉落层级（loot 参数集的 Tiers，SimulateLoot 按它取行），不是怪物模板的
	// 细分层级（NORMAL_MELEE 等）。
	if env.Bundle.Err(bind.Loot) == nil {
		for _, tp := range env.Bundle.Loot.Params.Tiers {
			add("monster_rank", string(tp.Tier), "", "")
		}
	}
	for _, id := range snap.ParamSetIDs() {
		ps, _ := snap.ParamSet(id)
		if ps.Status == "deprecated" {
			continue
		}
		keys := make([]string, 0, len(ps.Params))
		for k := range ps.Params {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			add("param", "param:"+id+"/"+k, "", id)
		}
	}
	return resp, nil
}
