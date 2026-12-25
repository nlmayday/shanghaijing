package quest

import (
	"context"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/questdb"
)

// The quest bar (14 §3 表下: HUD 置顶追踪上限, 玩家可手动置顶; ISS-325①,
// ISS-326). Only quest types with an accept cap take a place on it (world
// events take none). The bar's order is:
//
//  1. the player's manual pins (QUEST_PIN_SET), in the player's order;
//  2. the configured priority types (hud_pin_priority_type_ids: tutorial,
//     then main), each in acceptance order;
//  3. the rest in acceptance order.
//
// track_order is the 1-based place in that order and the first HUDPinMax
// places are tracked. The main quest always keeps a place: when manual
// pins fill every tracked place, the main quest takes the last manual
// pin's place; that quest stays pinned, untracked, until the main quest
// ends.

// placement is one live instance's place on the quest bar; order 0 is no
// place (a type that takes none).
type placement struct {
	order   int
	tracked bool
	pinned  bool
}

// arrange places the live instances (in acceptance order) on the quest
// bar. pins are the stored manual pins; those no longer live (completed,
// abandoned) or not on the bar are skipped.
func (r Rules) arrange(live []questdb.Instance, pins []int64) map[int64]placement {
	byID := map[int64]questdb.Instance{}
	for _, in := range live {
		if _, onBar := r.AcceptCap(in.QuestType); onBar {
			byID[in.ID] = in
		}
	}
	var manual []questdb.Instance
	for _, id := range pins {
		if in, ok := byID[id]; ok && !slices.ContainsFunc(manual, func(m questdb.Instance) bool { return m.ID == id }) {
			manual = append(manual, in)
		}
	}
	rest := r.autoOrder(live, byID, manual)
	seq := append(slices.Clone(manual), rest...)
	hud := r.HUDPinMax()
	if mainAt := slices.IndexFunc(rest, isMain); len(manual) >= hud && mainAt >= 0 {
		// ISS-326: the main quest takes the last manual pin's HUD place.
		main := rest[mainAt]
		seq = slices.Concat(manual[:hud-1], []questdb.Instance{main}, manual[hud-1:],
			slices.Delete(slices.Clone(rest), mainAt, mainAt+1))
	}
	out := make(map[int64]placement, len(seq))
	for i, in := range seq {
		out[in.ID] = placement{order: i + 1, tracked: i < hud,
			pinned: slices.ContainsFunc(manual, func(m questdb.Instance) bool { return m.ID == in.ID })}
	}
	return out
}

// autoOrder is the automatic part of the bar: the bar instances that are
// not pinned, priority types first (ISS-325①), each group in acceptance
// order.
func (r Rules) autoOrder(live []questdb.Instance, onBar map[int64]questdb.Instance,
	manual []questdb.Instance) []questdb.Instance {
	var rest []questdb.Instance
	for _, in := range live {
		_, bar := onBar[in.ID]
		if bar && !slices.ContainsFunc(manual, func(m questdb.Instance) bool { return m.ID == in.ID }) {
			rest = append(rest, in)
		}
	}
	rank := func(in questdb.Instance) int {
		if i := slices.Index(r.limits.priority, in.QuestType); i >= 0 {
			return i
		}
		return len(r.limits.priority)
	}
	slices.SortStableFunc(rest, func(a, b questdb.Instance) int { return rank(a) - rank(b) })
	return rest
}

func isMain(in questdb.Instance) bool { return in.QuestType == QuestTypeMain }

// barOrder lists the live instances in quest bar order (the log's track
// order); those without a place follow in acceptance order.
func barOrder(live []questdb.Instance, bar map[int64]placement) []questdb.Instance {
	out := slices.Clone(live)
	key := func(in questdb.Instance) int {
		if o := bar[in.ID].order; o > 0 {
			return o
		}
		return len(live) + 1
	}
	slices.SortStableFunc(out, func(a, b questdb.Instance) int { return key(a) - key(b) })
	return out
}

// pinSet is QUEST_PIN_SET: it replaces the character's manual pin order.
// Every entry must be one of the character's live quests on the quest
// bar, at most HUDPinMax of them, none twice; otherwise QUEST_PIN_INVALID
// and the order is unchanged. Only the instance IDs are stored.
func (h handlers) pinSet(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	b := w.Cmd.Body.GetQuestPinSet()
	if b == nil {
		return tx.FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), nil
	}
	if len(b.GetQuestIds()) > h.d.Rules.HUDPinMax() {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_QUEST_PIN_INVALID), nil
	}
	live, err := questdb.Live(ctx, w.Tx, w.Cmd.Actor, false)
	if err != nil {
		return tx.Outcome{}, err
	}
	ids := make([]int64, 0, len(b.GetQuestIds()))
	for _, qid := range b.GetQuestIds() {
		at := slices.IndexFunc(live, func(in questdb.Instance) bool { return in.QuestID == qid })
		if at < 0 {
			return tx.Reject(pb.ErrorCode_ERROR_CODE_QUEST_PIN_INVALID), nil
		}
		in := live[at]
		if _, onBar := h.d.Rules.AcceptCap(in.QuestType); !onBar || slices.Contains(ids, in.ID) {
			return tx.Reject(pb.ErrorCode_ERROR_CODE_QUEST_PIN_INVALID), nil
		}
		ids = append(ids, in.ID)
	}
	if err := questdb.SetPins(ctx, w.Tx, w.Cmd.Actor, ids, w.Now); err != nil {
		return tx.Outcome{}, err
	}
	return tx.Success(nil), nil
}
