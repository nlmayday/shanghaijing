package scene

import (
	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// The quest log on the map loop (P2-B13). Quest progress commits outside
// the loop (the quest commands, the kill settlement, the pickup, the
// world's own event records); once one this loop knows of committed for a
// character whose objectives wait for it, the loop asks the world to read
// the log (QuestConfig.Reload, outside the loop) and the answer comes back
// through QuestsLoaded. Only a newer log is applied; the player gets one
// QuestTrackerUpdate with the quests that changed and those gone. The
// loop never computes progress itself.

// QuestConfig wires the quest log of a scene.
type QuestConfig struct {
	// Reload receives the character whose log needs reading, on the loop
	// (it must not block); nil reads nothing.
	Reload func(port.CharacterID)
	// Interact receives the interactions that passed the loop's checks
	// (interact.go, P2-S07e), on the loop (it must not block): the world
	// records the fact outside the loop and answers with Interacted. nil
	// answers NOT_IMPLEMENTED.
	Interact func(InteractRequest)
	// Record receives a world fact a character's objectives wait for that
	// no command carries (the heavy-hit dodge, P2-S07e), on the loop (it
	// must not block); nil records nothing.
	Record func(QuestFact)
}

// QuestFact is a world fact for the quest objectives handed out of the
// loop: kind and reference (port.Quest*), the map, the tick time and the
// root of the cast or event it came from; the world builds the root event
// ID from them outside the loop.
type QuestFact struct {
	Character port.CharacterID
	Kind      string
	Ref       string
	Map       string
	At        num.Millis
	Root      uint64
	// RootID, when set, is the root event ID itself: a fact whose root is
	// fixed by what it is (an escort checkpoint, P2-A18), not by when.
	RootID string
}

// questFact hands fact f of e out when e's objectives wait for it.
func (s *Scene) questFact(e *entity.Entity, f QuestFact) {
	if s.cfg.Quests == nil || s.cfg.Quests.Record == nil || !e.Skills.QuestsLoaded ||
		!e.Skills.Quests.Watching(f.Kind, f.Ref) {
		return
	}
	f.Character = e.Character
	s.cfg.Quests.Record(f)
}

// questOps are the asset commands whose commit changes the log.
var questOps = map[pb.AssetOperation]bool{
	pb.AssetOperation_ASSET_OPERATION_QUEST_ACCEPT:    true,
	pb.AssetOperation_ASSET_OPERATION_QUEST_ABANDON:   true,
	pb.AssetOperation_ASSET_OPERATION_QUEST_SUBMIT:    true,
	pb.AssetOperation_ASSET_OPERATION_DIALOGUE_CHOOSE: true,
	pb.AssetOperation_ASSET_OPERATION_QUEST_PIN_SET:   true, // P2-B13c: the HUD follows a pin change at once
}

// questReload asks for c's log.
func (s *Scene) questReload(c port.CharacterID) {
	if s.cfg.Quests != nil && s.cfg.Quests.Reload != nil {
		s.cfg.Quests.Reload(c)
	}
}

// questCommitted asks for the log after a committed quest command and
// reports whether ac was one.
func (s *Scene) questCommitted(c port.CharacterID, ac *pb.AssetCommand) bool {
	if !questOps[ac.GetOperation()] {
		return false
	}
	s.questReload(c)
	return true
}

// rewardCultivationCommitted asks for c's progress when a committed
// result carries a cultivation line (a quest reward, the tutorial reward
// or its skip; domain/reward posts them all with source QUEST), so the
// player is told (CultivationChanged) as after a kill: the delta is what
// reached them, capped when a cap cut the grant (0 when it cut it all).
func (s *Scene) rewardCultivationCommitted(c port.CharacterID, res *pb.AssetCommandResult) {
	if amount, capped, ok := grantedCultivation(res); ok && (amount > 0 || capped) {
		s.growthReload(c, GrowthCause{Cultivation: amount, Capped: capped, RootEventID: res.GetRootEventId(),
			SourceClass: pb.SourceClass_SOURCE_CLASS_QUEST})
	}
}

// deliveredViews are the views an automatic quest submit can change: the
// bag (items), the wallet and the stash (a full bag sends items there).
var deliveredViews = []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS,
	pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS, pb.AssetViewKind_ASSET_VIEW_KIND_PENDING_CLAIMS}

// RewardDelivered tells player c of a quest submit committed outside this
// loop (domain/reward's Deliverer: quests without a submit NPC, delivered
// on completion): the cultivation is pushed as after a gate-committed
// submit (CultivationChanged under the result's root event), the asset
// views it changed are reloaded and the quest log is reread. Call it on
// the loop; a character not here changes nothing.
func (s *Scene) RewardDelivered(c port.CharacterID, res *pb.AssetCommandResult) {
	if _, ok := s.ents.ByCharacter(c); !ok {
		return
	}
	s.rewardCultivationCommitted(c, res)
	s.RefreshAssets(c, deliveredViews, res.GetViews().GetWalletEntries()...)
	s.questReload(c)
}

// grantedCultivation is the cultivation a committed result's grants carry
// (port.CultivationGrantKey lines) and whether a cap cut any of it; ok is
// false without a line.
func grantedCultivation(res *pb.AssetCommandResult) (amount int64, capped, ok bool) {
	for _, g := range res.GetGrants() {
		if g.GetNameKey() == port.CultivationGrantKey {
			amount, capped, ok = amount+g.GetAmount(), capped || g.GetCapped(), true
		}
	}
	return amount, capped, ok
}

// questWatchers asks for the log of each character here whose objectives
// wait for (kind, ref).
func (s *Scene) questWatchers(chars []int64, kind, ref string) {
	if s.cfg.Quests == nil {
		return
	}
	for _, c := range chars {
		e, ok := s.ents.ByCharacter(port.CharacterID(c))
		if ok && e.Skills.QuestsLoaded && e.Skills.Quests.Watching(kind, ref) {
			s.questReload(e.Character)
		}
	}
}

// questsAfterKill asks for the logs a committed kill may have moved.
func (s *Scene) questsAfterKill(p lootplan.Plan) {
	s.questWatchers(p.Attribution.Eligible, port.QuestKill, p.Source.MonsterTemplateID)
}

// questsAfterPickup asks for c's log when a committed pickup granted an
// item a collect objective waits for.
func (s *Scene) questsAfterPickup(c port.CharacterID, res *pb.AssetCommandResult) {
	if res.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		return
	}
	for _, g := range res.GetGrants() {
		s.questWatchers([]int64{int64(c)}, port.QuestCollect, g.GetRefId())
	}
}

// QuestsLoaded applies a character's quest log read from the database
// when it is newer than the one the loop holds and tells the player what
// changed. A failed read or a character no longer here change nothing.
func (s *Scene) QuestsLoaded(t zone.Tick, c port.CharacterID, l port.QuestLog, err error) {
	s.begin(t)
	e, ok := s.ents.ByCharacter(c)
	if !ok || err != nil || s.cfg.Quests == nil {
		return
	}
	held := e.Skills.Quests
	if e.Skills.QuestsLoaded && l.Version <= held.Version {
		return
	}
	e.Skills.Quests, e.Skills.QuestsLoaded = l, true
	s.visitsArmed(t, e, held, l)
	if up := trackerDiff(held.Tracks, l.Tracks); up != nil {
		s.Emit(t, wsync.Event{Subject: e.ID, Private: true,
			Msg: &pb.WorldEvent{Event: &pb.WorldEvent_QuestTrackerUpdate{QuestTrackerUpdate: up}}})
		s.emitMapView(t, e) // P2-S07h: the quest marks moved
	}
}

// trackerDiff is the update from old to now: the tracks new or changed,
// the quest IDs gone; nil when nothing changed.
func trackerDiff(old, now []*pb.QuestTrack) *pb.QuestTrackerUpdate {
	before := make(map[string]*pb.QuestTrack, len(old))
	for _, t := range old {
		before[t.GetQuestId()] = t
	}
	up := &pb.QuestTrackerUpdate{}
	for _, t := range now {
		if prev, had := before[t.GetQuestId()]; !had || !proto.Equal(prev, t) {
			up.Upserts = append(up.Upserts, t)
		}
		delete(before, t.GetQuestId())
	}
	for _, t := range old {
		if _, gone := before[t.GetQuestId()]; gone {
			up.RemovedQuestIds = append(up.RemovedQuestIds, t.GetQuestId())
		}
	}
	if len(up.Upserts) == 0 && len(up.RemovedQuestIds) == 0 {
		return nil
	}
	return up
}

// npcQuests are the quests NPC npcID offers player e now (from its log).
func npcQuests(e *entity.Entity, npcID string) []*pb.NpcQuestEntry {
	var out []*pb.NpcQuestEntry
	for _, o := range e.Skills.Quests.Offers {
		if o.NPC == npcID {
			out = append(out, o.Entry)
		}
	}
	return out
}
