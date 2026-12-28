package check

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// ExtraQuestAggro (ISS-371, 总指挥 2026-12-28; follow-up to ISS-343/364):
// every quest objective point lies outside the aggro reach of the spawn
// groups that are dangerous at the quest's acceptance node N. A monster is
// dangerous when its rank is above the normal ranks (not NORMAL or
// NORMAL_*), at any node, or when it is a normal monster the group spawns
// at least map_rules.quest_point_normal_node_gap nodes above N (spawn_node,
// else the template's node_lo, as bind.SpawnNodesOf; ISS-371 ruling ①).
// The objective's own targets (kill monsters, observed monsters, its
// personal unit) are exempt, and so is a point and spawn group pair the
// objective lists in aggro_exemptions with a reason (ruling ②: per point,
// never a whole arena); an exemption that covers no failing pair fails.
//
// Objective points: INTERACT markers, the markers of the ordered interaction
// group serving a MECHANIC objective, VISIT and accept-trigger landmarks
// (their discover circle), personal-unit trigger circles. Observations have
// no fixed position. Distance: to a point spawn's circle edge, or to a
// patrol route's polyline, minus the objective's circle radius; it must be
// greater than aggro_m plus WORLD-MAP-RULES-V1/map_rules.quest_point_aggro_gap_m.
const ExtraQuestAggro = "CFG-X-QUEST-AGGRO"

// QuestAggroGapParam is the margin over aggro_m and QuestAggroNodeGapParam
// how many nodes above N a normal monster has to spawn to count
// (WORLD-MAP-RULES-V1; ISS-371 ruling ①, 总指挥 2026-12-28).
const (
	QuestAggroGapParam     = "map_rules.quest_point_aggro_gap_m"
	QuestAggroNodeGapParam = "map_rules.quest_point_normal_node_gap"
)

const (
	questAggroParamSet = "WORLD-MAP-RULES-V1"
	acceptTriggerLabel = "accept_trigger_landmark_id"
	normalRank         = "NORMAL"
)

func questAggroBatch() []Check {
	return []Check{
		{ID: ExtraQuestAggro, Title: "任务目标点不在精英及以上怪物、出生节点高于任务接取节点的怪物的仇恨范围内（仇恨距离加 map_rules.quest_point_aggro_gap_m；目标自己的击杀、观察对象除外；ISS-371，总指挥 2026-12-28）",
			Level: LevelBlocking, Domains: []string{"quest", "world", "monster"}, Run: checkQuestAggro, Requires: requireMaps, Extra: true},
	}
}

// AggroPair is one quest point against one dangerous spawn point or patrol
// route, in millimetres. Slack = DistanceMM - LimitMM; the pair passes when
// it is positive.
type AggroPair struct {
	Quest, QuestFile, Objective, Marker string
	Node                                int64
	Group, Spawn, Monster, Rank         string
	MonsterNode                         int64
	AggroMM, GapMM, DistanceMM, LimitMM int64
	Pass                                bool
	// Exempt: the objective's aggro_exemptions names this point and group.
	Exempt bool
}

// Slack is the room left over the limit.
func (p AggroPair) Slack() int64 { return p.DistanceMM - p.LimitMM }

func (p AggroPair) String() string {
	return fmt.Sprintf("quest %s (N=%d) objective %s marker %s: spawn group %s %s (monster %s rank %s node %d) at %s m, limit > %s m (aggro_m %s + %s %s), slack %s m",
		p.Quest, p.Node, p.Objective, p.Marker, p.Group, p.Spawn, p.Monster, p.Rank, p.MonsterNode,
		aggroMetres(p.DistanceMM), aggroMetres(p.LimitMM), aggroMetres(p.AggroMM), QuestAggroGapParam, aggroMetres(p.GapMM), aggroMetres(p.Slack()))
}

// PendingKey is the pair's quest_aggro_pending entry.
func (p AggroPair) PendingKey() string { return p.Quest + "/" + p.Objective + "/" + p.Group }

func aggroMetres(mm int64) string { return fmt.Sprintf("%.1f", float64(mm)/1000) }

func checkQuestAggro(c *Context) []Finding {
	pairs, err := QuestAggroPairs(c)
	if err != nil {
		return []Finding{{Check: ExtraQuestAggro, File: questAggroParamSet, Message: err.Error(), Blocking: true}}
	}
	pending := map[string]bool{}
	for _, k := range c.Targets.QuestAggroPending {
		pending[k] = false
	}
	used := map[string]bool{}
	var out []Finding
	for _, p := range pairs {
		if p.Pass {
			continue
		}
		if p.Exempt {
			used[exemptionKey(p.Objective, p.Marker, p.Group)] = true
			continue
		}
		f := Finding{Check: ExtraQuestAggro, File: p.QuestFile, Row: p.Quest, Path: "/objective_ids", Message: p.String(), Blocking: true}
		if _, ok := pending[p.PendingKey()]; ok {
			pending[p.PendingKey()] = true
			f.Blocking, f.Message = false, "pending ruling (quest_aggro_pending, ISS-371): "+f.Message
		}
		out = append(out, f)
	}
	out = append(out, checkExemptions(c, used)...)
	return append(out, stalePending(pending)...)
}

// checkExemptions: every aggro_exemptions entry has a reason and covers a
// failing pair of its objective.
func checkExemptions(c *Context, used map[string]bool) []Finding {
	var out []Finding
	for _, o := range c.rows("quest/objectives") {
		for i, e := range list(o.Data, "aggro_exemptions") {
			m, _ := e.(map[string]any)
			marker, group := str(m, "marker_id"), str(m, "spawn_group_id")
			at := fmt.Sprintf("/aggro_exemptions/%d", i)
			if strings.TrimSpace(str(m, "reason")) == "" {
				out = append(out, Finding{Check: ExtraQuestAggro, File: o.File, Row: rowID(o), Path: at + "/reason", Blocking: true,
					Message: fmt.Sprintf("objective %s aggro_exemptions %s/%s has no reason", rowID(o), marker, group)})
			}
			if !used[exemptionKey(rowID(o), marker, group)] {
				out = append(out, Finding{Check: ExtraQuestAggro, File: o.File, Row: rowID(o), Path: at, Blocking: true,
					Message: fmt.Sprintf("objective %s exemption of marker %s from spawn group %s covers nothing: the pair is clear, remove it",
						rowID(o), marker, group)})
			}
		}
	}
	return out
}

func exemptionKey(objective, marker, group string) string {
	return objective + "/" + marker + "/" + group
}

// stalePending reports pending entries that no longer fail: the list only
// shrinks.
func stalePending(pending map[string]bool) []Finding {
	var out []Finding
	for k, hit := range pending {
		if !hit {
			out = append(out, Finding{Check: ExtraQuestAggro, File: TargetsFile, Path: "/quest_aggro_pending", Blocking: true,
				Message: fmt.Sprintf("pending entry %s no longer fails: remove it", k)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Message < out[j].Message })
	return out
}

// QuestAggroPairs evaluates every quest point against every dangerous spawn
// on its map, closest (smallest slack) first.
func QuestAggroPairs(c *Context) ([]AggroPair, error) {
	rules, err := questAggroRules(c)
	if err != nil {
		return nil, err
	}
	ix := newAggroIndex(c, rules)
	var out []AggroPair
	for _, qp := range ix.questPoints() {
		for _, g := range ix.groups[qp.mapID] {
			out = append(out, ix.evaluate(qp, g)...)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Slack() < out[j].Slack() })
	return out, nil
}

// aggroRules are the two WORLD-MAP-RULES-V1 parameters of the check.
type aggroRules struct {
	gapMM, nodeGap int64
}

func questAggroRules(c *Context) (aggroRules, error) {
	ps, ok := c.Snap.ParamSet(questAggroParamSet)
	if !ok {
		return aggroRules{}, fmt.Errorf("parameter set %s missing or rejected by its schema: it holds %s and %s",
			questAggroParamSet, QuestAggroGapParam, QuestAggroNodeGapParam)
	}
	p, ok := ps.Params[QuestAggroGapParam]
	if !ok {
		return aggroRules{}, fmt.Errorf("%s: parameter %s missing", questAggroParamSet, QuestAggroGapParam)
	}
	mm, ok := mapsrc.MM(p.Value)
	if !ok || mm < 0 {
		return aggroRules{}, fmt.Errorf("%s: parameter %s is not a metre value", questAggroParamSet, QuestAggroGapParam)
	}
	n, ok := ps.Params[QuestAggroNodeGapParam]
	if !ok {
		return aggroRules{}, fmt.Errorf("%s: parameter %s missing", questAggroParamSet, QuestAggroNodeGapParam)
	}
	gap, ok := n.Value.(int64)
	if !ok || gap < 1 {
		return aggroRules{}, fmt.Errorf("%s: parameter %s is not a positive integer", questAggroParamSet, QuestAggroNodeGapParam)
	}
	return aggroRules{gapMM: mm, nodeGap: gap}, nil
}

type aggroMonster struct {
	rank            string
	aggroMM, nodeLo int64
}

type aggroGroup struct {
	id     string
	pool   []string
	node   int64 // 0: the template's node_lo
	points []string
	route  string
}

// questPoint is one objective position: a circle the player reaches.
type questPoint struct {
	quest, file, objective, marker, mapID string
	node                                  int64
	circle                                mapsrc.Circle
	exempt                                map[string]bool // target monsters
}

type aggroIndex struct {
	c          *Context
	rules      aggroRules
	monsters   map[string]aggroMonster
	groups     map[string][]aggroGroup // by map
	objectives map[string]gamedata.Row
	landmarks  map[string]gamedata.Row
	interact   map[string][]gamedata.Row // ordered groups by mechanic_event_id
	units      []gamedata.Row
	observed   map[string][]string // monster_ids by mechanic_event_id
	exemptions map[string]bool     // aggro_exemptions by exemptionKey
}

func newAggroIndex(c *Context, rules aggroRules) *aggroIndex {
	ix := &aggroIndex{c: c, rules: rules, monsters: map[string]aggroMonster{}, groups: map[string][]aggroGroup{},
		objectives: byRowID(c.rows("quest/objectives")), landmarks: byRowID(c.rows("world/landmarks")),
		interact: map[string][]gamedata.Row{}, units: c.rows(personalUnitsTable), observed: map[string][]string{},
		exemptions: map[string]bool{}}
	for _, o := range c.rows("quest/objectives") {
		for _, e := range list(o.Data, "aggro_exemptions") {
			m, _ := e.(map[string]any)
			ix.exemptions[exemptionKey(rowID(o), str(m, "marker_id"), str(m, "spawn_group_id"))] = true
		}
	}
	for _, r := range c.rows("monster/monster_templates") {
		lo, _ := intv(r.Data, "node_lo")
		aggro, _ := mapsrc.MM(r.Data["aggro_m"])
		ix.monsters[rowID(r)] = aggroMonster{rank: str(r.Data, "rank"), aggroMM: aggro, nodeLo: lo}
	}
	for _, r := range c.rows("world/spawn_groups") {
		m := str(r.Data, "map_id")
		if m == "" {
			continue
		}
		node, _ := intv(r.Data, "spawn_node")
		ix.groups[m] = append(ix.groups[m], aggroGroup{id: rowID(r), pool: strs(list(r.Data, "monster_pool")), node: node,
			points: strs(list(r.Data, "points")), route: str(r.Data, "patrol_route_id")})
	}
	for _, r := range c.rows("quest/interact_groups") {
		mech := str(r.Data, "mechanic_event_id")
		ix.interact[mech] = append(ix.interact[mech], r)
	}
	for _, r := range c.rows(observationsTable) {
		mech := str(r.Data, "mechanic_event_id")
		ix.observed[mech] = append(ix.observed[mech], strs(list(r.Data, "monster_ids"))...)
	}
	return ix
}

func byRowID(rows []gamedata.Row) map[string]gamedata.Row {
	out := make(map[string]gamedata.Row, len(rows))
	for _, r := range rows {
		out[rowID(r)] = r
	}
	return out
}

// isNormalRank: NORMAL and the NORMAL_* sub-ranks (NORMAL_MELEE …), as the
// TTK report reads them (sim ttkNormalPrefix).
func isNormalRank(rank string) bool {
	return rank == normalRank || strings.HasPrefix(rank, normalRank+"_")
}

func (ix *aggroIndex) questPoints() []questPoint {
	nodes := questNodes(ix.c)
	var out []questPoint
	for _, q := range ix.c.rows("quest/quests") {
		base := questPoint{quest: rowID(q), file: q.File, node: nodes[rowID(q)]}
		if lm := str(q.Data, "accept_trigger_landmark_id"); lm != "" {
			out = append(out, ix.landmarkPoint(base, acceptTriggerLabel, lm, nil)...)
		}
		for _, oid := range strs(list(q.Data, "objective_ids")) {
			if o, ok := ix.objectives[oid]; ok {
				out = append(out, ix.objectivePoints(base, o)...)
			}
		}
	}
	return out
}

func (ix *aggroIndex) objectivePoints(base questPoint, o gamedata.Row) []questPoint {
	id := rowID(o)
	targets := strs(list(o.Data, "monster_ids"))
	switch str(o.Data, "event_type") {
	case "INTERACT":
		return ix.markerPoint(base, id, str(o.Data, "map_id"), str(o.Data, "interact_marker_id"), 0, targets)
	case "VISIT":
		return ix.landmarkPoint(base, id, str(o.Data, "landmark_id"), targets)
	case "MECHANIC":
		return ix.mechanicPoints(base, id, str(o.Data, "mechanic_event_id"))
	case "KILL":
		return ix.unitPoints(base, id, "KILL", func(ref string) bool { return contains(targets, ref) }, targets)
	}
	return nil
}

func (ix *aggroIndex) mechanicPoints(base questPoint, id, mech string) []questPoint {
	targets := ix.observed[mech]
	var out []questPoint
	for _, g := range ix.interact[mech] {
		for _, mk := range strs(list(g.Data, "marker_ids")) {
			out = append(out, ix.markerPoint(base, id, str(g.Data, "map_id"), mk, 0, targets)...)
		}
	}
	return append(out, ix.unitPoints(base, id, "MECHANIC", func(ref string) bool { return ref == mech }, targets)...)
}

// unitPoints are the trigger circles of the personal units serving an
// objective; the unit's own monster is a target too.
func (ix *aggroIndex) unitPoints(base questPoint, id, eventType string, serves func(string) bool, targets []string) []questPoint {
	var out []questPoint
	for _, u := range ix.units {
		if str(u.Data, "objective_event_type") != eventType || !serves(str(u.Data, "objective_ref")) {
			continue
		}
		r, _ := mapsrc.MM(u.Data["trigger_radius_m"])
		own := append([]string{str(u.Data, "monster_id")}, targets...)
		out = append(out, ix.markerPoint(base, id, str(u.Data, "map_id"), str(u.Data, "trigger_marker_id"), r, own)...)
	}
	return out
}

func (ix *aggroIndex) landmarkPoint(base questPoint, id, landmark string, targets []string) []questPoint {
	lm, ok := ix.landmarks[landmark]
	if !ok {
		return nil
	}
	r, _ := mapsrc.MM(lm.Data["discover_radius_m"])
	return ix.markerPoint(base, id, str(lm.Data, "map_id"), str(lm.Data, "marker_id"), r, targets)
}

// markerPoint resolves a marker to its centre with the objective's circle
// radius; unresolved markers are CFG-X-MAP-REFS findings, not this check's.
func (ix *aggroIndex) markerPoint(base questPoint, id, mapID, marker string, radius int64, targets []string) []questPoint {
	m, ok := ix.c.Maps.Map(mapID)
	if !ok {
		return nil
	}
	ci, ok := m.Circle(marker)
	if !ok {
		return nil
	}
	qp := base
	qp.objective, qp.marker, qp.mapID = id, marker, mapID
	qp.circle = mapsrc.Circle{X: ci.X, Y: ci.Y, R: radius}
	qp.exempt = map[string]bool{}
	for _, t := range targets {
		qp.exempt[t] = true
	}
	return []questPoint{qp}
}

func contains(l []string, s string) bool {
	for _, e := range l {
		if e == s {
			return true
		}
	}
	return false
}

// danger returns the pool's dangerous monster with the largest aggro_m for
// the point, or false when none is dangerous.
func (ix *aggroIndex) danger(qp questPoint, g aggroGroup) (string, aggroMonster, int64, bool) {
	var best string
	var bm aggroMonster
	var bn int64
	for _, id := range g.pool {
		m, ok := ix.monsters[id]
		if !ok || qp.exempt[id] {
			continue
		}
		node := g.node
		if node == 0 {
			node = m.nodeLo
		}
		if (isNormalRank(m.rank) && node < qp.node+ix.rules.nodeGap) || (best != "" && m.aggroMM <= bm.aggroMM) {
			continue
		}
		best, bm, bn = id, m, node
	}
	return best, bm, bn, best != ""
}

func (ix *aggroIndex) evaluate(qp questPoint, g aggroGroup) []AggroPair {
	gap := ix.rules.gapMM
	mon, m, node, ok := ix.danger(qp, g)
	if !ok {
		return nil
	}
	mp, _ := ix.c.Maps.Map(qp.mapID)
	base := AggroPair{Quest: qp.quest, QuestFile: qp.file, Objective: qp.objective, Marker: qp.marker, Node: qp.node,
		Group: g.id, Monster: mon, Rank: m.rank, MonsterNode: node, AggroMM: m.aggroMM, GapMM: gap, LimitMM: m.aggroMM + gap,
		Exempt: ix.exemptions[exemptionKey(qp.objective, qp.marker, g.id)]}
	at := geom.Pt{X: qp.circle.X, Y: qp.circle.Y}
	var out []AggroPair
	for _, sp := range g.points {
		sc, ok := mp.Circle(sp)
		if !ok {
			continue
		}
		p := base
		p.Spawn = "point " + sp
		reach := sc.R + qp.circle.R + p.LimitMM
		p.Pass = geom.Dist2(at, geom.Pt{X: sc.X, Y: sc.Y}) > reach*reach
		p.DistanceMM = int64(math.Round(math.Sqrt(float64(geom.Dist2(at, geom.Pt{X: sc.X, Y: sc.Y}))))) - sc.R - qp.circle.R
		out = append(out, p)
	}
	if pts, ok := mp.Route(g.route); ok && g.route != "" {
		p := base
		p.Spawn = "patrol route " + g.route
		p.Pass = !geom.NearPolyline(at, pts, qp.circle.R+p.LimitMM)
		p.DistanceMM = polylineDistMM(at, pts) - qp.circle.R
		out = append(out, p)
	}
	return out
}

// polylineDistMM is the distance from p to the polyline, rounded to the
// millimetre (for the report; the decision is NearPolyline's).
func polylineDistMM(p geom.Pt, pts []geom.Pt) int64 {
	best := math.Inf(1)
	for i := range pts {
		a, b := pts[i], pts[min(i+1, len(pts)-1)]
		best = math.Min(best, segDist(p, a, b))
	}
	return int64(math.Round(best))
}

func segDist(p, a, b geom.Pt) float64 {
	vx, vy := float64(b.X-a.X), float64(b.Y-a.Y)
	wx, wy := float64(p.X-a.X), float64(p.Y-a.Y)
	l := vx*vx + vy*vy
	t := 0.0
	if l > 0 {
		t = math.Max(0, math.Min(1, (wx*vx+wy*vy)/l))
	}
	return math.Hypot(wx-t*vx, wy-t*vy)
}

// questNodes is each quest's acceptance node N: its required_node, raised to
// the highest N among its prerequisites (a character accepting it has
// completed them, so it stands at least there). A quest without either
// takes the lowest realm node (realm/realm_nodes; 1, the schema minimum,
// when the table is not loaded).
func questNodes(c *Context) map[string]int64 {
	rows := byRowID(c.rows("quest/quests"))
	floor := lowestRealmNode(c)
	out := map[string]int64{}
	var visit func(id string, seen map[string]bool) int64
	visit = func(id string, seen map[string]bool) int64 {
		if n, ok := out[id]; ok {
			return n
		}
		r, ok := rows[id]
		if !ok || seen[id] {
			return floor
		}
		seen[id] = true
		n, ok := intv(r.Data, "required_node")
		if !ok {
			n = floor
		}
		for _, p := range strs(list(r.Data, "prerequisites")) {
			n = max(n, visit(p, seen))
		}
		out[id] = n
		return n
	}
	for id := range rows {
		visit(id, map[string]bool{})
	}
	return out
}

func lowestRealmNode(c *Context) int64 {
	var lo int64
	for _, r := range c.rows("realm/realm_nodes") {
		if n, ok := intv(r.Data, "node_id"); ok && (lo == 0 || n < lo) {
			lo = n
		}
	}
	if lo == 0 {
		return 1
	}
	return lo
}
