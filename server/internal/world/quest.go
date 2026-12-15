package world

import (
	"context"
	"log/slog"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Quests outside the loop (P2-B13): the B line reads the quest log and
// counts the world's own events from the database; the loop only ever
// receives the log (scene.QuestsLoaded), never waits for it. Same pattern
// as the growth (growth.go).

// quests is the quest book in use.
func (s *Service) quests() port.Quests {
	if s.deps.Quests == nil {
		return port.NoQuests{}
	}
	return s.deps.Quests
}

// joinQuests reads character c's quest log before it enters the world: a
// join without it would show no quests and the NPCs none to give, so a
// failed read refuses the join (UNAVAILABLE).
func (s *Service) joinQuests(ctx context.Context, c port.CharacterID, a *scene.Arrival) error {
	l, err := s.quests().QuestLog(ctx, c)
	if err != nil {
		return port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "load quests of %d: %v", c, err)
	}
	a.Loadout.Quests, a.Loadout.QuestsLoaded = l, true
	return nil
}

// reloadQuests reads character c's log on its own goroutine and hands it
// to the loop c is on now. A failed read or a character in no map changes
// nothing; the next change or join reads again.
func (s *Service) reloadQuests(c port.CharacterID) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), s.gearWait())
		defer cancel()
		s.loadQuests(ctx, c)
	}()
}

func (s *Service) loadQuests(ctx context.Context, c port.CharacterID) {
	l, err := s.quests().QuestLog(ctx, c)
	if err != nil {
		s.deps.Log.Warn(ctx, "quests not reloaded", slog.Int64("character_id", int64(c)), slog.String("error", err.Error()))
		return
	}
	s.mu.Lock()
	pr := s.present[c]
	s.mu.Unlock()
	if pr == nil || pr.in == nil {
		return
	}
	in := pr.in
	if err := in.z.Exec(func(t zone.Tick) { in.sc.QuestsLoaded(t, c, l, nil) }); err != nil {
		s.deps.Log.Warn(ctx, "quests not queued", slog.Int64("character_id", int64(c)), slog.String("error", err.Error()))
	}
}

// recordQuest counts a world event for the quest objectives outside the
// loop (called off the loop) and reads the log again when it moved one.
// A failed record is logged: the event's root makes the next record of
// the same fact count once.
func (s *Service) recordQuest(ctx context.Context, ev port.QuestEvent) {
	changed, err := s.quests().RecordQuestEvent(ctx, ev)
	if err != nil {
		s.deps.Log.Warn(ctx, "quest event not recorded", slog.Int64("character_id", int64(ev.Character)),
			slog.String("kind", ev.Kind), slog.String("ref", ev.Ref), slog.String("error", err.Error()))
		return
	}
	if changed {
		s.loadQuests(ctx, ev.Character)
	}
}
