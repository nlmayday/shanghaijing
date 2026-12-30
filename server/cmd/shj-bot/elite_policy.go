package main

import (
	"fmt"
	"slices"
	"strconv"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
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
// lowest entity ID when there are several.
func eliteTarget(views map[uint64]eliteView, template string, node uint32) (uint64, bool) {
	best, found := uint64(0), false
	for id, v := range views {
		if v.alive && v.template == template && v.node == node && (!found || id < best) {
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
