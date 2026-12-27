package main

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/nlmayday/shanghaijing/server/internal/asset/loot"
	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// bindQuests binds the quest rules of the configuration (P2-B13): an
// objective type this phase does not implement refuses the start. The
// objectives' navigation targets are resolved once here from the maps run
// by the process (P2-S07f), and so are the quests' hand-in NPC stands
// (P2-S07f 补).
func bindQuests(p *prepared) (quest.Rules, error) {
	r, err := quest.BindRules(p.snap)
	if err != nil {
		return quest.Rules{}, fmt.Errorf("quest: %w", err)
	}
	loc := newObjectiveLocator(p.snap, p.landings)
	return r.WithTargets(loc.locate).WithSubmitStands(loc.npcStand), nil
}

// registerQuest adds QUEST_ACCEPT, QUEST_ABANDON and DIALOGUE_CHOOSE;
// accept freezes the reward bundle's snapshot from rewards (P2-B14).
func registerQuest(reg *tx.Registry, rules quest.Rules, rewards quest.RewardSnapshots) error {
	return quest.Register(reg, quest.Deps{Rules: rules, Rewards: rewards})
}

// questBook is quest.Book as the adapter uses it.
type questBook interface {
	Log(ctx context.Context, character int64) (quest.Log, error)
	Record(ctx context.Context, ev quest.Event) (bool, error)
}

// questDeliverer is reward.Deliverer as the port uses it.
type questDeliverer interface {
	DeliverCharacter(ctx context.Context, character int64) error
}

// questPort is the world's port.Quests over quest.Book. Before the log is
// read, deliver (when set) submits completed quests without a submit NPC:
// the fallback of the completion trigger (P2-B14).
type questPort struct {
	book    questBook
	deliver questDeliverer
	log     *slog.Logger
}

var _ port.Quests = questPort{}

// QuestLog implements port.Quests.
func (q questPort) QuestLog(ctx context.Context, c port.CharacterID) (port.QuestLog, error) {
	if q.deliver != nil {
		if err := q.deliver.DeliverCharacter(ctx, int64(c)); err != nil {
			q.log.Warn("quest: delivery before the log failed", "character_id", int64(c), "error", err)
		}
	}
	l, err := q.book.Log(ctx, int64(c))
	if err != nil {
		return port.QuestLog{}, fmt.Errorf("quests of %d: %w", c, err)
	}
	out := port.QuestLog{Version: l.Version, Tracks: l.Tracks}
	for _, w := range l.Watches {
		out.Watches = append(out.Watches, port.QuestWatch{Kind: string(w.Kind), Ref: w.Ref, Progress: w.Progress})
	}
	for _, w := range l.Triggers {
		out.Triggers = append(out.Triggers, port.QuestWatch{Kind: string(w.Kind), Ref: w.Ref})
	}
	for _, o := range l.Offers {
		out.Offers = append(out.Offers, port.QuestOffer{NPC: o.NPC, Entry: o.Entry})
	}
	return out, nil
}

// RecordQuestEvent implements port.Quests.
func (q questPort) RecordQuestEvent(ctx context.Context, ev port.QuestEvent) (bool, error) {
	return q.book.Record(ctx, quest.Event{Character: int64(ev.Character), Kind: quest.Kind(ev.Kind), Ref: ev.Ref,
		MapID: ev.MapID, Amount: ev.Amount, RootEventID: ev.RootEventID})
}

// questKillHook is loot.KillHook over the quest domain: the kill
// objectives count inside the settlement transaction under the death's
// root event.
type questKillHook struct{}

var _ loot.KillHook = questKillHook{}

// OnKill implements loot.KillHook.
func (questKillHook) OnKill(ctx context.Context, q tx.Querier, s loot.Settled) ([]telemetry.Event, error) {
	death, err := lootplan.ParseDeathEventID(s.DeathEvent)
	if err != nil {
		return nil, fmt.Errorf("quest: kill hook: %w", err)
	}
	a, err := quest.KillProgress(ctx, q, quest.Kill{RootEventID: death.RootEvent(), MonsterID: s.MonsterID,
		MapID: s.MapID, Eligible: s.Eligible, Rewardless: s.Rewardless, At: s.At})
	return a.Events, err
}

// questPickupHook is loot.PickupHook over the quest domain: the collect
// objectives count inside the pickup transaction under its root event.
type questPickupHook struct{}

var _ loot.PickupHook = questPickupHook{}

// Emits implements loot.PickupHook.
func (questPickupHook) Emits() []string { return []string{quest.EventProgressed, quest.EventCompleted} }

// OnPickup implements loot.PickupHook.
func (questPickupHook) OnPickup(ctx context.Context, q tx.Querier, p loot.Picked) ([]telemetry.Event, error) {
	a, err := quest.Apply(ctx, q, quest.Event{Character: p.Character, Kind: quest.KindCollect, Ref: p.TemplateID,
		Amount: p.Amount, RootEventID: p.RootEventID, RequestID: p.RequestID, At: p.At})
	return a.Events, err
}
