package check

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
)

// P2-S02 cross-table rules. The schemas carry the per-row shape; these checks
// carry what needs several rows or tables.
const (
	// ExtraUnlockIDs: realm_nodes.unlock_ids come from the closed vocabulary
	// in check_targets.unlock_ids or name a skill.
	ExtraUnlockIDs = "CFG-X-UNLOCK-IDS"
	// ExtraDialogue: a continuous conversation runs at most the target
	// number of screens (14§13) and never loops.
	ExtraDialogue = "CFG-X-DIALOGUE"
	// ExtraTutorial: tutorial steps agree with their flow.
	ExtraTutorial = "CFG-X-TUTORIAL"
	// ExtraSettings: setting defaults lie inside their value domain.
	ExtraSettings = "CFG-X-SETTINGS"
	// ExtraHazard: a slow zone's effect applies a SLOW-category status.
	ExtraHazard = "CFG-X-HAZARD"
	// ExtraPortal: arrival points of portals and teleport routes exist in
	// the destination map source; a region exit's arrival point lies outside
	// every exit trigger circle of the destination map (ISS-273⑤).
	ExtraPortal = "CFG-X-PORTAL"

	// dialogueMaxScreens is the check_targets count naming the screen limit.
	dialogueMaxScreens = "dialogue_max_screens"
)

func p2s02Batch() []Check {
	return []Check{
		{ID: ExtraUnlockIDs, Title: "境界节点解锁项取自解锁清单（技能槽、功法试修、终式、容量）或技能 ID，同一项只在一个节点解锁（P2-S02）",
			Level: LevelBlocking, Domains: []string{"realm"}, Run: checkUnlockIDs, Extra: true},
		{ID: ExtraDialogue, Title: "对白连续不超过 4 屏且无环（14§13，P2-S02）",
			Level: LevelBlocking, Domains: []string{"quest"}, Run: checkDialogues, Extra: true},
		{ID: ExtraTutorial, Title: "教学步骤的模式等于所属流程、同一流程步骤序号为 1..n、每条流程至少一步（P2-S02）",
			Level: LevelBlocking, Domains: []string{"quest"}, Run: checkTutorial, Extra: true},
		{ID: ExtraSettings, Title: "设置默认值落在值域内：整数在区间内、枚举在 enum_values 内（P2-S02）",
			Level: LevelBlocking, Domains: []string{"ux"}, Run: checkSettings, Extra: true},
		{ID: ExtraHazard, Title: "地形效果区的效果施加 SLOW 类别状态（P2-S02）",
			Level: LevelBlocking, Domains: []string{"world", "skill"}, Run: checkHazards, Extra: true},
		{ID: ExtraPortal, Title: "区域出口与传送路线的落点是目的地图源文件里的出生点（P2-S02）；区域出口的落点在目的地图所有出口的触发圈外（ISS-273⑤）",
			Level: LevelBlocking, Run: checkPortals, Requires: requireMaps, Extra: true},
	}
}

func checkUnlockIDs(c *Context) []Finding {
	var out []Finding
	skills := map[string]bool{}
	for _, s := range c.rows("skill/skills") {
		skills[rowID(s)] = true
	}
	haveSkills := c.loaded("skill/skills")
	seen := map[string]string{}
	for _, n := range c.rows("realm/realm_nodes") {
		in := map[string]bool{}
		for _, id := range strs(list(n.Data, "unlock_ids")) {
			switch {
			case in[id]:
				out = append(out, fail(ExtraUnlockIDs, n, "/unlock_ids", "unlock id %s is listed twice", id))
				continue
			case !slices.Contains(c.Targets.UnlockIDs, id) && haveSkills && !skills[id]:
				out = append(out, fail(ExtraUnlockIDs, n, "/unlock_ids", "unlock id %s is neither in check_targets.unlock_ids nor a skill", id))
			}
			in[id] = true
			if prev, dup := seen[id]; dup {
				out = append(out, fail(ExtraUnlockIDs, n, "/unlock_ids", "unlock id %s is already unlocked at node %s", id, prev))
				continue
			}
			seen[id] = rowID(n)
		}
	}
	return out
}

func checkDialogues(c *Context) []Finding {
	rows := map[string]gamedata.Row{}
	next := map[string][]string{}
	incoming := map[string]bool{}
	for _, r := range c.rows("quest/dialogue_refs") {
		id := rowID(r)
		rows[id] = r
		if n := str(r.Data, "next_dialogue_id"); n != "" {
			next[id] = append(next[id], n)
		}
		for _, ch := range list(r.Data, "choices") {
			if m, ok := ch.(map[string]any); ok {
				if n := str(m, "next_dialogue_id"); n != "" {
					next[id] = append(next[id], n)
				}
			}
		}
		for _, n := range next[id] {
			incoming[n] = true
		}
	}
	limit, _ := c.Targets.Count(dialogueMaxScreens)
	var out []Finding
	depth := map[string]int{}
	state := map[string]int{} // 0 unseen, 1 on the path, 2 done
	var visit func(id string) (int, bool)
	visit = func(id string) (int, bool) {
		if state[id] == 2 {
			return depth[id], true
		}
		if state[id] == 1 {
			return 0, false
		}
		state[id] = 1
		longest := 0
		for _, n := range next[id] {
			if _, known := rows[n]; !known {
				continue // CFG-CHK-001 reports the dangling reference
			}
			d, ok := visit(n)
			if !ok {
				state[id] = 2
				return 0, false
			}
			longest = max(longest, d)
		}
		state[id] = 2
		depth[id] = longest + 1
		return depth[id], true
	}
	ids := sortedKeys(rows)
	for _, id := range ids {
		if state[id] != 0 {
			continue
		}
		if _, ok := visit(id); !ok {
			out = append(out, fail(ExtraDialogue, rows[id], "/next_dialogue_id", "dialogue %s is part of a cycle", id))
		}
	}
	for _, id := range ids {
		if !incoming[id] && limit > 0 && int64(depth[id]) > limit {
			out = append(out, fail(ExtraDialogue, rows[id], "/next_dialogue_id", "conversation starting at %s runs %d screens, limit %d", id, depth[id], limit))
		}
	}
	return out
}

func checkTutorial(c *Context) []Finding {
	var out []Finding
	flows := map[string]gamedata.Row{}
	for _, f := range c.rows("quest/tutorial_flows") {
		flows[rowID(f)] = f
	}
	orders := map[string][]int64{}
	byOrder := map[string]string{}
	for _, s := range c.rows("quest/tutorial_steps") {
		fid := str(s.Data, "flow_id")
		if f, ok := flows[fid]; ok && str(f.Data, "mode") != str(s.Data, "mode") {
			out = append(out, fail(ExtraTutorial, s, "/mode", "step mode %s differs from flow %s mode %s", str(s.Data, "mode"), fid, str(f.Data, "mode")))
		}
		o, ok := intv(s.Data, "order")
		if !ok {
			continue
		}
		key := fmt.Sprintf("%s#%d", fid, o)
		if prev, dup := byOrder[key]; dup {
			out = append(out, fail(ExtraTutorial, s, "/order", "flow %s order %d is already used by %s", fid, o, prev))
		} else {
			byOrder[key] = rowID(s)
		}
		orders[fid] = append(orders[fid], o)
	}
	if c.loaded("quest/tutorial_steps") {
		for _, id := range sortedKeys(flows) {
			os := orders[id]
			if len(os) == 0 {
				out = append(out, fail(ExtraTutorial, flows[id], "", "flow %s has no steps", id))
				continue
			}
			sort.Slice(os, func(i, j int) bool { return os[i] < os[j] })
			if !contiguous(os) {
				out = append(out, fail(ExtraTutorial, flows[id], "", "orders of flow %s are %v, want 1..%d", id, os, len(os)))
			}
		}
	}
	return out
}

// contiguous reports whether sorted values are 1..n, ignoring repeats that
// are reported on their own.
func contiguous(sorted []int64) bool {
	var want int64 = 1
	for i, v := range sorted {
		if i > 0 && v == sorted[i-1] {
			continue
		}
		if v != want {
			return false
		}
		want++
	}
	return true
}

func checkSettings(c *Context) []Finding {
	var out []Finding
	names := map[string]string{}
	for _, r := range c.rows("ux/settings") {
		name := str(r.Data, "setting_name")
		if prev, dup := names[name]; dup && name != "" {
			out = append(out, fail(ExtraSettings, r, "/setting_name", "setting_name %s is already used by %s", name, prev))
		} else {
			names[name] = rowID(r)
		}
		switch str(r.Data, "value_type") {
		case "INT":
			lo, ok1 := intv(r.Data, "range_lo")
			hi, ok2 := intv(r.Data, "range_hi")
			def, ok3 := intv(r.Data, "default")
			switch {
			case ok1 && ok2 && lo > hi:
				out = append(out, fail(ExtraSettings, r, "/range_lo", "range_lo %d is above range_hi %d", lo, hi))
			case ok1 && ok2 && ok3 && (def < lo || def > hi):
				out = append(out, fail(ExtraSettings, r, "/default", "default %d is outside the range [%d, %d]", def, lo, hi))
			}
		case "ENUM":
			vals := strs(list(r.Data, "enum_values"))
			if dup := firstDuplicate(vals); dup != "" {
				out = append(out, fail(ExtraSettings, r, "/enum_values", "enum_values has duplicate %q", dup))
			}
			if def := str(r.Data, "default"); !slices.Contains(vals, def) {
				out = append(out, fail(ExtraSettings, r, "/default", "default %q is not in enum_values %v", def, vals))
			}
		}
		if f, ok := neverOffFinding(r); ok {
			out = append(out, f)
		}
	}
	return out
}

// SettingOffValue is the ENUM value that turns a setting off; a never_off
// setting may not offer it (P2-B16; 15§12.1).
const SettingOffValue = "off"

// neverOffFinding checks a never_off setting has no "off" value: a BOOL
// defaults true, an INT range starts above 0, an ENUM lacks "off"
// (15§12.1: 危险预警、敌我关系、风险等级和撤离状态不能完全关闭).
func neverOffFinding(r gamedata.Row) (Finding, bool) {
	if on, _ := r.Data["never_off"].(bool); !on {
		return Finding{}, false
	}
	switch str(r.Data, "value_type") {
	case "BOOL":
		if def, _ := r.Data["default"].(bool); !def {
			return fail(ExtraSettings, r, "/default", "never_off setting defaults to off"), true
		}
	case "INT":
		if lo, ok := intv(r.Data, "range_lo"); ok && lo <= 0 {
			return fail(ExtraSettings, r, "/range_lo", "never_off setting allows %d (off)", lo), true
		}
	case "ENUM":
		if slices.Contains(strs(list(r.Data, "enum_values")), SettingOffValue) {
			return fail(ExtraSettings, r, "/enum_values", "never_off setting offers %q", SettingOffValue), true
		}
	}
	return Finding{}, false
}

func firstDuplicate(vals []string) string {
	seen := map[string]bool{}
	for _, v := range vals {
		if seen[v] {
			return v
		}
		seen[v] = true
	}
	return ""
}

func checkHazards(c *Context) []Finding {
	var out []Finding
	effects := map[string]gamedata.Row{}
	for _, e := range c.rows("skill/effects") {
		effects[rowID(e)] = e
	}
	statuses := map[string]gamedata.Row{}
	for _, s := range c.rows("skill/status") {
		statuses[rowID(s)] = s
	}
	configured := map[string]bool{}
	for _, h := range c.rows("world/hazard_zones") {
		configured[rowID(h)] = true
	}
	if c.Maps != nil {
		for _, id := range c.Maps.IDs() {
			m, _ := c.Maps.Map(id)
			for _, z := range m.SlowZoneHazards() {
				if !configured[z.Key] {
					out = append(out, Finding{Check: ExtraHazard, File: m.File, Row: z.ID, Path: z.Path, Blocking: true,
						Message: fmt.Sprintf("map %s slow zone %s names hazard %s, not in world/hazard_zones", id, z.ID, z.Key)})
				}
			}
		}
	}
	for _, h := range c.rows("world/hazard_zones") {
		eid := str(h.Data, "apply_effect_id")
		e, ok := effects[eid]
		if !ok {
			continue // CFG-CHK-001 reports the dangling reference
		}
		sid := str(e.Data, "status_id")
		if sid == "" {
			out = append(out, fail(ExtraHazard, h, "/apply_effect_id", "effect %s has no status_id, a slow zone needs a SLOW status", eid))
			continue
		}
		if s, ok := statuses[sid]; ok && str(s.Data, "category") != "SLOW" {
			out = append(out, fail(ExtraHazard, h, "/apply_effect_id", "effect %s applies status %s of category %s, want SLOW", eid, sid, str(s.Data, "category")))
		}
	}
	return out
}

func checkPortals(c *Context) []Finding {
	var out []Finding
	for _, p := range c.rows("world/portals") {
		out = append(out, c.arrival(p, str(p.Data, "destination_map_id"), str(p.Data, "arrival_point_id"), "/arrival_point_id", "arrival_point_id")...)
	}
	for _, r := range c.rows("npc/transport") {
		out = append(out, c.arrival(r, str(r.Data, "destination"), str(r.Data, "spawn_id"), "/spawn_id", "spawn_id")...)
	}
	return append(out, checkPortalLandings(c)...)
}

// arrival checks that point is a spawn point of the destination map source.
func (c *Context) arrival(r gamedata.Row, mapID, point, path, field string) []Finding {
	if strings.HasPrefix(mapID, mapsrc.TestPrefix) {
		return []Finding{fail(ExtraPortal, r, path, "map %s is a test sample (%s prefix); configuration may not use it", mapID, mapsrc.TestPrefix)}
	}
	m, ok := c.Maps.Map(mapID)
	if !ok {
		return []Finding{fail(ExtraPortal, r, path, "map %s has no source file data/maps/%s/%s", mapID, mapID, mapsrc.SourceFile)}
	}
	kind, ok := m.Kind(point)
	switch {
	case !ok:
		return []Finding{fail(ExtraPortal, r, path, "%s %s not found in %s", field, point, m.File)}
	case kind != "spawn_points":
		return []Finding{fail(ExtraPortal, r, path, "map object %s is %s, %s wants spawn_points", point, kind, field)}
	}
	return nil
}
