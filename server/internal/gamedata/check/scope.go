package check

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Scope is the stage scope list (P1-D06): the maps, monsters, skills and
// resources a stage has switched on. Count-type checks and the resource check
// run on these objects; what lies outside is reported as "尚无数据", never
// as passed.
type Scope struct {
	Stage   string     `json:"stage"`
	Classes []string   `json:"classes"`
	Maps    []ScopeMap `json:"maps"`
	// RangeMaps are the test range fields (map_type TEST_RANGE, P1-D15
	// follow-up): pinned like Maps, never world/maps rows.
	RangeMaps []ScopeMap `json:"range_maps"`
	Monsters  []string   `json:"monsters"`
	Skills    []string   `json:"skills"`
	Resources []string   `json:"resources"`
	// Quests are the quests the stage has entered (P2-D07). When listed,
	// CFG-CHK-008 counts them instead of the 30/35 totals, which are
	// reported as 尚无数据.
	Quests []string `json:"quests"`
	// ObjectiveTypes are the quest objective event types the stage has built
	// (P2-D08, CFG-X-OBJECTIVE-TYPE); a quest in scope using another type is
	// rejected. domain/quest's implemented list must agree (its test reads
	// this file).
	ObjectiveTypes []string `json:"objective_types"`
	// EquipmentTemplates, ItemTemplates are the equipment and item (material,
	// consumable) templates the stage has switched on (P2-D13); with them
	// CFG-CHK-011 checks their icons. NPCs are in scope when they stand on a
	// map of the list. An empty list leaves the table uncovered (尚无数据).
	EquipmentTemplates []string `json:"equipment_templates"`
	ItemTemplates      []string `json:"item_templates"`
	// StageTargets are the counts the stage plan names (keys maps, monsters,
	// class_skills, monster_skills, service_npcs, main_quests). A difference to what the list
	// holds is reported as a warning, never bent (P2-D08).
	StageTargets map[string]int64 `json:"stage_targets"`
	// PlannedServiceNPCs and PlannedMonsters are the stage plan's rosters
	// (ISS-398⑤, 总指挥 2026-12-30). A listed object that the data does not
	// really hold on a planned map warns; extra objects are only noted.
	PlannedServiceNPCs []string `json:"planned_service_npcs"`
	PlannedMonsters    []string `json:"planned_monsters"`
	// PlannedNPCServices is what each roster NPC offers by 02_requirements/24
	// §4 (ISS-398⑥, 总指挥 2026-12-30): the service types it must offer, and
	// the 24§4 services that have no service type yet (pending).
	PlannedNPCServices map[string]PlannedServices `json:"planned_npc_services"`
	// ClosedServiceTypes are the service types this stage has not built: every
	// service of such a type is open: false (P2-D06; 24§1).
	ClosedServiceTypes []string `json:"closed_service_types"`
}

// PlannedServices is one roster NPC's 24§4 service list.
type PlannedServices struct {
	Types   []string `json:"types"`
	Pending []string `json:"pending"`
}

// ScopeMap is one enabled map with the navmesh version and the content hash
// of its bake product, pinned together.
type ScopeMap struct {
	ID              string `json:"id"`
	NavmeshVersion  int64  `json:"navmesh_version"`
	BakeContentHash string `json:"bake_content_hash"`
	// Preview marks a map that runs on the dev host ahead of its stage
	// (总指挥 2026-12-30, ISS-398③): bake and resource checks cover it, but it
	// and its NPCs are not counted against stage_targets.
	Preview bool `json:"preview"`
}

// ScopeFile is the stage scope list under data/schema.
const ScopeFile = "_common/stage_scope.yaml"

// LoadScope reads the stage scope list; a missing file is no scope (nil).
func LoadScope(schemaDir string) (*Scope, error) {
	return LoadScopeFile(filepath.Join(schemaDir, ScopeFile))
}

// LoadScopeFile reads a stage scope list from a path; a missing file is no
// scope (nil).
func LoadScopeFile(p string) (*Scope, error) {
	if _, err := os.Stat(p); os.IsNotExist(err) {
		return nil, nil
	}
	var s Scope
	if err := readJSONish(p, &s); err != nil {
		return nil, err
	}
	if s.Stage == "" {
		return nil, fmt.Errorf("%s: stage is empty", p)
	}
	return &s, nil
}

// ScopeTextCatalog is the CFG-CHK-011 catalog of a stage: its resource list,
// and no localization key list (the client text table is not exported yet).
func ScopeTextCatalog(s *Scope) *TextCatalog {
	tc := &TextCatalog{Resources: map[string]bool{}}
	for _, r := range s.Resources {
		tc.Resources[r] = true
	}
	return tc
}

func (s *Scope) hasMap(id string) bool {
	return slices.ContainsFunc(s.Maps, func(m ScopeMap) bool { return m.ID == id })
}

// covers reports whether the stage scope list speaks about a table's rows at
// all, and whether the row is in scope.
func (s *Scope) covers(table string, d map[string]any) (covered, in bool) {
	switch table {
	case "skill/skills":
		return true, slices.Contains(s.Skills, str(d, "id"))
	case "monster/monster_templates":
		return true, slices.Contains(s.Monsters, str(d, "id"))
	case "world/maps":
		return true, s.hasMap(str(d, "map_id"))
	case "world/spawn_groups":
		return true, s.hasMap(str(d, "map_id"))
	case "quest/quests":
		return len(s.Quests) > 0, slices.Contains(s.Quests, str(d, "quest_id"))
	case "item/equipment_templates":
		return len(s.EquipmentTemplates) > 0, slices.Contains(s.EquipmentTemplates, str(d, "id"))
	case "item/item_templates":
		return len(s.ItemTemplates) > 0, slices.Contains(s.ItemTemplates, str(d, "id"))
	case "npc/npcs":
		return len(s.Maps) > 0, s.hasMap(str(d, "map_id"))
	}
	return false, false
}

func requireScope(c *Context) string {
	if c.Scope == nil {
		return "未加载阶段范围清单（data/schema/" + ScopeFile + "）"
	}
	return ""
}

var resourceIDPattern = regexp.MustCompile(`^(CHR|SKL|EQP|SOL|MON|ENV|VFX|UI|CIN)_[A-Z0-9]+_[A-Z0-9]+_[A-Z]+_V[0-9]{3}$`)
var hashPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// checkStageScope is CFG-X-STAGE-SCOPE: every object the list names exists in
// its table, no ID repeats, skill owners and spawn pools stay inside the list,
// resource IDs and map pins are well formed.
func checkStageScope(c *Context) []Finding {
	s := c.Scope
	var out []Finding
	out = append(out, c.scopeIDs("class/classes", "classes", s.Classes, "id")...)
	out = append(out, c.scopeIDs("skill/skills", "skills", s.Skills, "id")...)
	out = append(out, c.scopeIDs("monster/monster_templates", "monsters", s.Monsters, "id")...)
	out = append(out, c.scopeIDs("item/equipment_templates", "equipment_templates", s.EquipmentTemplates, "id")...)
	out = append(out, c.scopeIDs("item/item_templates", "item_templates", s.ItemTemplates, "id")...)
	out = append(out, c.scopeIDs("quest/quests", "quests", s.Quests, "quest_id")...)
	mapIDs := make([]string, len(s.Maps))
	for i, m := range s.Maps {
		mapIDs[i] = m.ID
		if !hashPattern.MatchString(m.BakeContentHash) {
			out = append(out, failTable(ExtraStageScope, "stage_scope", "maps[%s].bake_content_hash %q is not a 64-digit lowercase hex SHA-256", m.ID, m.BakeContentHash))
		}
	}
	for _, m := range s.RangeMaps {
		if !hashPattern.MatchString(m.BakeContentHash) {
			out = append(out, failTable(ExtraStageScope, "stage_scope", "range_maps[%s].bake_content_hash %q is not a 64-digit lowercase hex SHA-256", m.ID, m.BakeContentHash))
		}
		if s.hasMap(m.ID) {
			out = append(out, failTable(ExtraStageScope, "stage_scope", "range_maps[%s] is also in maps: a test range is no open-world map", m.ID))
		}
	}
	out = append(out, c.scopeIDs("world/maps", "maps", mapIDs, "map_id")...)
	out = append(out, c.scopeOwners()...)
	seen := map[string]bool{}
	for _, r := range s.Resources {
		switch {
		case !resourceIDPattern.MatchString(r):
			out = append(out, failTable(ExtraStageScope, "stage_scope", "resources: %s is not a resource ID", r))
		case seen[r]:
			out = append(out, failTable(ExtraStageScope, "stage_scope", "resources: duplicate %s", r))
		}
		seen[r] = true
	}
	return append(out, c.stageTargetDiffs()...)
}

// stageTargetDiffs compares the stage plan's counts with what the list
// really holds: non-blocking, both numbers named.
func (c *Context) stageTargetDiffs() []Finding {
	s := c.Scope
	main := int64(0)
	for _, r := range c.rows("quest/quests") {
		if slices.Contains(s.Quests, rowID(r)) && str(r.Data, "type") == c.Targets.QuestTypes.Main {
			main++
		}
	}
	classSkills, monsterSkills := c.scopeSkillOwners()
	actual := map[string]int64{
		"maps": c.countedMaps(), "monsters": int64(len(c.spawnedMonsters())),
		"class_skills": classSkills, "monster_skills": monsterSkills,
		"service_npcs": int64(len(c.countedServiceNPCIDs())), "main_quests": main,
	}
	var out []Finding
	for _, k := range sortedKeys(s.StageTargets) {
		want, have := s.StageTargets[k], actual[k]
		if want == have {
			continue
		}
		f := failTable(ExtraStageScope, "stage_scope", "stage_targets.%s: the stage plan names %d, the data holds %d", k, want, have)
		f.Blocking = false
		out = append(out, f)
	}
	out = append(out, c.rosterMissing("planned_service_npcs", s.PlannedServiceNPCs, c.countedServiceNPCIDs())...)
	out = append(out, c.rosterServices()...)
	return append(out, c.rosterMissing("planned_monsters", s.PlannedMonsters, c.spawnedMonsters())...)
}

// rosterMissing warns once per listed ID the data does not hold (ISS-398⑤).
func (c *Context) rosterMissing(list string, planned, actual []string) []Finding {
	var out []Finding
	for _, id := range planned {
		if slices.Contains(actual, id) {
			continue
		}
		note := ""
		if list == "planned_service_npcs" {
			note = c.pendingNote(id)
		}
		f := failTable(ExtraStageScope, "stage_scope", "%s: %s is in the stage plan but the data does not hold it on a planned map%s", list, id, note)
		f.Blocking = false
		out = append(out, f)
	}
	return out
}

// rosterExtras is the notes hook of CFG-X-STAGE-SCOPE: objects the data holds
// that the plan roster does not name (information, not a warning).
func rosterExtras(c *Context) []string {
	var out []string
	for _, e := range []struct {
		list    string
		planned []string
		actual  []string
	}{
		{"planned_service_npcs", c.Scope.PlannedServiceNPCs, c.countedServiceNPCIDs()},
		{"planned_monsters", c.Scope.PlannedMonsters, c.spawnedMonsters()},
	} {
		if len(e.planned) == 0 {
			continue
		}
		var extra []string
		for _, id := range e.actual {
			if !slices.Contains(e.planned, id) {
				extra = append(extra, id)
			}
		}
		if len(extra) > 0 {
			out = append(out, fmt.Sprintf("%s：数据里多出名单外 %d 个（信息，不告警）：%s", e.list, len(extra), strings.Join(extra, "、")))
		}
	}
	return append(out, c.pendingNotes()...)
}

// countedMaps counts the list's maps that belong to the stage plan; preview
// maps are left out (ISS-398③).
func (c *Context) countedMaps() int64 {
	var n int64
	for _, m := range c.Scope.Maps {
		if !m.Preview {
			n++
		}
	}
	return n
}

// countedServiceNPCIDs lists the NPCs standing on a counted map that offer at
// least one service (ISS-398③).
func (c *Context) countedServiceNPCIDs() []string {
	var out []string
	for _, r := range c.rows("npc/npcs") {
		id := str(r.Data, "map_id")
		counted := slices.ContainsFunc(c.Scope.Maps, func(m ScopeMap) bool { return m.ID == id && !m.Preview })
		if svcs, _ := r.Data["service_ids"].([]any); counted && len(svcs) > 0 {
			out = append(out, rowID(r))
		}
	}
	return out
}

// spawnedMonsters lists the in-scope monsters that really spawn on a counted
// map: through a spawn group pool or a quest personal unit (ISS-398⑤).
func (c *Context) spawnedMonsters() []string {
	counted := func(mapID string) bool {
		return slices.ContainsFunc(c.Scope.Maps, func(m ScopeMap) bool { return m.ID == mapID && !m.Preview })
	}
	var out []string
	add := func(id string) {
		if slices.Contains(c.Scope.Monsters, id) && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	for _, r := range c.rows("world/spawn_groups") {
		if counted(str(r.Data, "map_id")) {
			for _, m := range strs(list(r.Data, "monster_pool")) {
				add(m)
			}
		}
	}
	for _, r := range c.rows("quest/personal_units") {
		if counted(str(r.Data, "map_id")) {
			add(str(r.Data, "monster_id"))
		}
	}
	return out
}

// scopeSkillOwners counts the in-scope skills by owner: a class skill names
// class_owner, a monster skill monster_owner (总指挥 2026-12-30: the plan
// counts the two apart).
func (c *Context) scopeSkillOwners() (class, monster int64) {
	for _, r := range c.rows("skill/skills") {
		if !slices.Contains(c.Scope.Skills, rowID(r)) {
			continue
		}
		switch {
		case str(r.Data, "class_owner") != "":
			class++
		case str(r.Data, "monster_owner") != "":
			monster++
		}
	}
	return class, monster
}

// scopeIDs checks one list against its table: unique, and present when the
// table has data.
func (c *Context) scopeIDs(table, list string, ids []string, key string) []Finding {
	var out []Finding
	have := map[string]bool{}
	for _, r := range c.Snap.TableRows(table) {
		have[str(r.Data, key)] = true
	}
	seen := map[string]bool{}
	for _, id := range ids {
		switch {
		case seen[id]:
			out = append(out, failTable(ExtraStageScope, table, "stage scope %s: duplicate %s", list, id))
		case c.loaded(table) && !have[id]:
			out = append(out, failTable(ExtraStageScope, table, "stage scope %s: %s not found in %s", list, id, table))
		}
		seen[id] = true
	}
	return out
}

// scopeOwners keeps in-scope skills and spawn pools inside the list.
func (c *Context) scopeOwners() []Finding {
	s := c.Scope
	var out []Finding
	for _, r := range c.rows("skill/skills") {
		if !slices.Contains(s.Skills, rowID(r)) {
			continue
		}
		if o := str(r.Data, "class_owner"); o != "" && !slices.Contains(s.Classes, o) {
			out = append(out, fail(ExtraStageScope, r, "/class_owner", "skill %s: class_owner %s is not in the stage scope classes", rowID(r), o))
		}
		if o := str(r.Data, "monster_owner"); o != "" && !slices.Contains(s.Monsters, o) {
			out = append(out, fail(ExtraStageScope, r, "/monster_owner", "skill %s: monster_owner %s is not in the stage scope monsters", rowID(r), o))
		}
	}
	for _, r := range c.rows("world/spawn_groups") {
		if !s.hasMap(str(r.Data, "map_id")) || isDevOnly(r.Data) {
			// A dev_only pool (the dev training spot's) is not stage content.
			continue
		}
		for _, m := range strs(list(r.Data, "monster_pool")) {
			if !slices.Contains(s.Monsters, m) {
				out = append(out, fail(ExtraStageScope, r, "/monster_pool", "spawn group %s on in-scope map %s names monster %s which is not in the stage scope", rowID(r), str(r.Data, "map_id"), m))
			}
		}
	}
	return out
}

// countNoData builds the "尚无数据" lines of a count-type check.
func (c *Context) countNoData(table, label string, inScope func(map[string]any) bool) string {
	total, in := 0, 0
	for _, r := range c.rows(table) {
		total++
		if inScope(r.Data) {
			in++
		}
	}
	if total == in {
		return ""
	}
	return fmt.Sprintf("%s：范围内 %d/%d，其余 %d 个尚无本阶段运行时数据（%s）", label, in, total, total-in, table)
}

func lines(ss ...string) []string {
	var out []string
	for _, s := range ss {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func (c *Context) inList(l []string) func(map[string]any) bool {
	return func(d map[string]any) bool { return slices.Contains(l, str(d, "id")) }
}

// noDataCounts is the 尚无数据 note of CFG-CHK-002.
func noDataCounts(c *Context) []string {
	return lines(
		c.countNoData("class/classes", "门派", c.inList(c.Scope.Classes)),
		c.countNoData("skill/skills", "技能", c.inList(c.Scope.Skills)),
	)
}

// noDataMonsters is the 尚无数据 note of CFG-CHK-005.
func noDataMonsters(c *Context) []string {
	return lines(c.countNoData("monster/monster_templates", "怪物", c.inList(c.Scope.Monsters)))
}

// noDataWorld is the 尚无数据 note of CFG-CHK-009: regions and maps the stage
// has not entered.
func noDataWorld(c *Context) []string {
	have := map[string]bool{}
	for _, m := range c.rows("world/maps") {
		if c.Scope.hasMap(str(m.Data, "map_id")) {
			have[str(m.Data, "region_id")] = true
		}
	}
	var out []string
	for _, r := range c.rows("world/regions") {
		if !have[rowID(r)] {
			out = append(out, fmt.Sprintf("区域 %s：没有范围内的地图，点位与重叠检查尚无数据", rowID(r)))
		}
	}
	for _, m := range c.rows("world/maps") {
		if !c.Scope.hasMap(str(m.Data, "map_id")) {
			out = append(out, fmt.Sprintf("地图 %s：不在范围清单内，点位与重叠检查尚无数据", str(m.Data, "map_id")))
		}
	}
	return out
}

// noDataText is the 尚无数据 note of CFG-CHK-011: tables the list does not
// cover are not checked.
func noDataText(c *Context) []string {
	var domains []string
	tables := 0
	for _, name := range c.Snap.Tables() {
		if covered, _ := c.Scope.covers(name, nil); !covered && len(c.Snap.TableRows(name)) > 0 {
			tables++
			if d := domainOf(name); !slices.Contains(domains, d) {
				domains = append(domains, d)
			}
		}
	}
	if tables == 0 {
		return nil
	}
	return []string{fmt.Sprintf("%d 张表（配置域 %s）不在范围清单内，资源引用尚无数据；文案键等客户端文案表导出后再检查", tables, strings.Join(domains, "、"))}
}

// scopedNoDataRefs moves CFG-CHK-001's "target domain has no data" warnings
// out of the findings and into the 尚无数据 lines (they are not failures).
func scopedNoDataRefs(f Finding) bool { return strings.Contains(f.Message, "which has no data yet") }

// noDataQuests is the 尚无数据 note of CFG-CHK-008: with a quest scope the
// main and side totals of check_targets are not reached yet.
func noDataQuests(c *Context) []string {
	if len(c.Scope.Quests) == 0 {
		return nil
	}
	var out []string
	for _, name := range []string{"main_quests", "side_quests"} {
		if want, ok := c.Targets.Count(name); ok {
			out = append(out, fmt.Sprintf("%s：本阶段范围内 %d 条任务，目标 %d，其余尚无数据（quest/quests）", name, len(c.Scope.Quests), want))
		}
	}
	return out
}
