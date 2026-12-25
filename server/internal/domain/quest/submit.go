package quest

import pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"

// Stand is where a quest is handed in (P2-S07f 补, 前端 P2-C17): the
// submit NPC (quests.submit_npc_id) and its stand on a map, X, Y in
// millimetres.
type Stand struct {
	NPC   string
	MapID string
	X, Y  int64
}

// PlaceNPC places an NPC: the map and position of its stand; ok false when
// it stands on no loaded map. Implemented over the map data by the
// process; the quest domain does not read maps.
type PlaceNPC func(npc string) (mapID string, x, y int64, ok bool)

// WithSubmitStands returns r with each quest's hand-in stand resolved once
// by place (at bind, never per request). A quest without a submit NPC, or
// whose NPC place does not find, gets none.
func (r Rules) WithSubmitStands(place PlaceNPC) Rules {
	out := make(map[string]Stand, len(r.order))
	for _, id := range r.order {
		npc := r.quests[id].SubmitNPC
		if npc == "" {
			continue
		}
		if m, x, y, ok := place(npc); ok && m != "" {
			out[id] = Stand{NPC: npc, MapID: m, X: x, Y: y}
		}
	}
	r.submits = out
	return r
}

// SubmitStand is the quest's hand-in stand; ok false when it has none.
func (r Rules) SubmitStand(questID string) (Stand, bool) {
	s, ok := r.submits[questID]
	return s, ok
}

// fillSubmit sets the track's hand-in NPC and stand; it leaves all three
// empty when the quest has no stand.
func (r Rules) fillSubmit(tr *pb.QuestTrack) {
	s, ok := r.submits[tr.GetQuestId()]
	if !ok {
		return
	}
	tr.SubmitNpcId, tr.SubmitMapId = s.NPC, s.MapID
	tr.SubmitPosition = &pb.Vec2{XMm: int32(s.X), YMm: int32(s.Y)}
}
