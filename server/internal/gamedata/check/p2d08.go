package check

import (
	"slices"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
)

// P2-D08 check increments (06_data/04§14, §16; 02_requirements/14§16 checks
// 1, 2, 4, 7).
const (
	// ExtraPortalPair: every region exit leads to a map that has an exit back.
	ExtraPortalPair = "CFG-X-PORTAL-PAIR"
	// ExtraObjectiveType: a quest the stage has entered uses only objective
	// types the stage has built (stage scope list objective_types).
	ExtraObjectiveType = "CFG-X-OBJECTIVE-TYPE"
	// ExtraMainRedLine: main quest rewards never yield 神品 equipment or
	// 仙/神 beast souls (14§16 check 7).
	ExtraMainRedLine = "CFG-X-MAIN-REDLINE"
	// ExtraSourceQuality: shop and quest sources never produce equipment above
	// check_targets.source_max_quality.
	ExtraSourceQuality = "CFG-X-SOURCE-QUALITY"
)

func p2d08Batch() []Check {
	return []Check{
		{ID: ExtraPortalPair, Title: "区域出口成对：出口 A→B 时 B 图有回到 A 的出口（P2-D08；烘焙层的两端坐标检查属 P2-D06）",
			Level: LevelBlocking, Domains: []string{"world"}, Run: checkPortalPairs, Extra: true},
		{ID: ExtraObjectiveType, Title: "任务目标类型：范围内任务只用本阶段已实现的目标类型（阶段范围清单 objective_types）",
			Level: LevelBlocking, Domains: []string{"quest"}, Run: checkObjectiveTypes, Requires: requireObjectiveTypes, Extra: true},
		{ID: ExtraMainRedLine, Title: "主线奖励不生成神品装备或仙神兽魂（14§16 自动验证 7）",
			Level: LevelBlocking, Domains: []string{"quest"}, Run: checkMainRedLine, Extra: true},
		{ID: ExtraEventSource, Title: "事件登记：产生或消耗资产、货币、修为的事件必须带必填的来源分类字段（P2-D13，06_data/03 §5–§7）",
			Level: LevelBlocking, Run: checkEventSource, Requires: requireEvents, Extra: true},
		{ID: ExtraSourceQuality, Title: "资格表达式：商店与任务来源不产出高于 source_max_quality（宝品）的装备；商店不卖装备",
			Level: LevelBlocking, Domains: []string{"quest", "npc"}, Run: checkSourceQuality, Extra: true},
	}
}

func checkPortalPairs(c *Context) []Finding {
	portals := c.rows("world/portals")
	var out []Finding
	for _, p := range portals {
		from, to := str(p.Data, "map_id"), str(p.Data, "destination_map_id")
		if !slices.ContainsFunc(portals, func(q gamedata.Row) bool {
			return str(q.Data, "map_id") == to && str(q.Data, "destination_map_id") == from
		}) {
			out = append(out, fail(ExtraPortalPair, p, "/destination_map_id",
				"portal %s leads %s → %s but map %s has no exit to %s", rowID(p), from, to, to, from))
		}
	}
	return out
}

func requireObjectiveTypes(c *Context) string {
	if why := requireScope(c); why != "" {
		return why
	}
	if len(c.Scope.ObjectiveTypes) == 0 {
		return "阶段范围清单没有写 objective_types"
	}
	return ""
}

func checkObjectiveTypes(c *Context) []Finding {
	byID := map[string]gamedata.Row{}
	for _, o := range c.rows(objectivesTable) {
		byID[rowID(o)] = o
	}
	var out []Finding
	for _, q := range c.rows("quest/quests") {
		if len(c.Scope.Quests) > 0 && !slices.Contains(c.Scope.Quests, rowID(q)) {
			continue
		}
		for _, id := range strs(list(q.Data, "objective_ids")) {
			o, ok := byID[id]
			if !ok {
				continue // CFG-CHK-001 reports the dangling reference
			}
			if ty := str(o.Data, "event_type"); !slices.Contains(c.Scope.ObjectiveTypes, ty) {
				out = append(out, fail(ExtraObjectiveType, o, "/event_type",
					"objective %s of quest %s has event_type %s which this stage has not built (built: %s)",
					id, rowID(q), ty, strings.Join(c.Scope.ObjectiveTypes, ", ")))
			}
		}
	}
	return out
}

// bundlesOf yields the reward bundle rows of the quests passing keep, once each.
func (c *Context) bundlesOf(keep func(gamedata.Row) bool) []gamedata.Row {
	byID := map[string]gamedata.Row{}
	for _, b := range c.rows("quest/reward_bundles") {
		byID[rowID(b)] = b
	}
	var out []gamedata.Row
	seen := map[string]bool{}
	for _, q := range c.rows("quest/quests") {
		id := str(q.Data, "reward_bundle_id")
		if b, ok := byID[id]; ok && !seen[id] && keep(q) {
			seen[id] = true
			out = append(out, b)
		}
	}
	return out
}

// grantQualities lists the generated equipment qualities of a bundle.
func grantQualities(b gamedata.Row) []string {
	var out []string
	for _, g := range list(b.Data, "equipment_grants") {
		if m, ok := g.(map[string]any); ok {
			if q := str(obj(m, "tutorial_gen"), "quality_id"); q != "" {
				out = append(out, q)
			}
		}
	}
	return out
}

func checkMainRedLine(c *Context) []Finding {
	if len(c.Targets.Qualities) == 0 {
		return nil
	}
	top := c.Targets.Qualities[len(c.Targets.Qualities)-1]
	var out []Finding
	isMain := func(q gamedata.Row) bool { return str(q.Data, "type") == c.Targets.QuestTypes.Main }
	for _, b := range c.bundlesOf(isMain) {
		for _, q := range grantQualities(b) {
			if q == top {
				out = append(out, fail(ExtraMainRedLine, b, "/equipment_grants",
					"main quest bundle %s generates %s equipment", rowID(b), q))
			}
		}
		for _, e := range list(b.Data, "entitlements") {
			m, _ := e.(map[string]any)
			kind, ref := str(m, "entitlement_kind"), str(m, "entitlement_ref")
			if kind != "NATAL_SOUL" && kind != "SOUL_FRAGMENT" {
				continue
			}
			for _, tok := range strings.Split(ref, "_") {
				if slices.Contains(c.Targets.TopQualities, strings.ToLower(tok)) {
					out = append(out, fail(ExtraMainRedLine, b, "/entitlements",
						"main quest bundle %s grants soul entitlement %s of top quality %s", rowID(b), ref, strings.ToLower(tok)))
				}
			}
		}
	}
	return out
}

func checkSourceQuality(c *Context) []Finding {
	var out []Finding
	limit := c.Targets.SourceMaxQuality
	rank := func(q string) int { return slices.Index(c.Targets.Qualities, q) }
	if limit != "" && rank(limit) >= 0 {
		for _, b := range c.bundlesOf(func(gamedata.Row) bool { return true }) {
			for _, q := range grantQualities(b) {
				if rank(q) < 0 || rank(q) > rank(limit) {
					out = append(out, fail(ExtraSourceQuality, b, "/equipment_grants",
						"quest bundle %s generates %s equipment, above the source cap %s", rowID(b), q, limit))
				}
			}
		}
	}
	equip := map[string]bool{}
	for _, e := range c.rows("item/equipment_templates") {
		equip[rowID(e)] = true
	}
	for _, o := range c.rows("npc/offers") {
		if it := str(o.Data, "item_id"); equip[it] {
			out = append(out, fail(ExtraSourceQuality, o, "/item_id",
				"offer %s sells equipment %s: a shop source has no quality to prove at or below %s", rowID(o), it, limit))
		}
	}
	return out
}
