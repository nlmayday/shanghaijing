package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// Pure helpers of shj-bot elite (the P2-A10 dev host recheck).

// eliteView is what the elite recheck knows of an entity in view.
type eliteView struct {
	kind     pb.EntityKind
	template string
	node     uint32
	hpMax    int64
	alive    bool
}

// eliteTarget is the live entity of template born at node in view, the
// lowest entity ID when there are several. Monsters' appearances leave
// realm_node unset (0), which counts as unknown; the caller checks the
// node by the elite's HP max.
func eliteTarget(views map[uint64]eliteView, template string, node uint32) (uint64, bool) {
	best, found := uint64(0), false
	for id, v := range views {
		if v.alive && v.template == template && (v.node == node || v.node == 0) && (!found || id < best) {
			best, found = id, true
		}
	}
	return best, found
}

// panelDiff compares the dev host's effective stats with the sim panel:
// how many wanted stats are equal, and one line per differing or missing
// stat, sorted. Stats the sim panel does not have are not compared.
func panelDiff(got []*pb.StatEntry, want map[attr.StatID]attr.StatValue) (int, []string) {
	have := make(map[attr.StatID]int64, len(got))
	for _, s := range got {
		have[attr.StatID(s.GetStatId())] = s.GetValue()
	}
	same, diff := 0, []string{}
	for id, w := range want {
		v, ok := have[id]
		switch {
		case !ok:
			diff = append(diff, fmt.Sprintf("%s missing (sim %d)", id, w.Effective))
		case v == w.Effective:
			same++
		default:
			diff = append(diff, string(id)+" dev "+strconv.FormatInt(v, 10)+" sim "+strconv.FormatInt(w.Effective, 10))
		}
	}
	slices.Sort(diff)
	return same, diff
}

// viewSummary lists the monsters in view by entity ID (template@node,
// dead or alive, position in metres) and counts the players, for the
// progress log while the recheck waits for the elite.
func viewSummary(views map[uint64]eliteView, ents map[uint64]geom.Pt) string {
	ids := make([]uint64, 0, len(views))
	players := 0
	for id, v := range views {
		switch v.kind {
		case pb.EntityKind_ENTITY_KIND_MONSTER:
			ids = append(ids, id)
		case pb.EntityKind_ENTITY_KIND_PLAYER:
			players++
		}
	}
	slices.Sort(ids)
	rows := make([]string, 0, len(ids))
	for _, id := range ids {
		v, p := views[id], ents[id]
		state := ""
		if !v.alive {
			state = " dead"
		}
		rows = append(rows, fmt.Sprintf("%d %s@%d%s (%.1f,%.1f)", id, v.template, v.node, state, float64(p.X)/1000, float64(p.Y)/1000))
	}
	return fmt.Sprintf("monsters [%s], players %d", strings.Join(rows, "; "), players)
}

// gmOverrides is the ruler as GM SetAttributes overrides, one per stat,
// sorted. The GM HTTP interface takes only panel stats (attr.AllStats), so
// an average-attack source, which contributes its value to ATK_MIN and
// ATK_MAX alike (attr.StatAtkAverage), goes onto both.
func gmOverrides(ruler []attr.Source) []*pb.StatEntry {
	sum := map[attr.StatID]int64{}
	for _, s := range ruler {
		if s.Stat == attr.StatAtkAverage {
			sum[attr.StatAtkMin] += s.Raw
			sum[attr.StatAtkMax] += s.Raw
			continue
		}
		sum[s.Stat] += s.Raw
	}
	out := make([]*pb.StatEntry, 0, len(sum))
	for id, v := range sum {
		out = append(out, &pb.StatEntry{StatId: string(id), Value: v})
	}
	slices.SortFunc(out, func(a, b *pb.StatEntry) int { return strings.Compare(a.GetStatId(), b.GetStatId()) })
	return out
}

// barSlots is the SkillLoadoutSet body that puts bar into the first slots
// in order and empties the rest (equipped gives the slot count).
func barSlots(equipped, bar []string) ([]string, error) {
	if len(bar) > len(equipped) {
		return nil, fmt.Errorf("技能栏 %d 个技能，主动槽只有 %d 个", len(bar), len(equipped))
	}
	out := make([]string, len(equipped))
	copy(out, bar)
	return out, nil
}
