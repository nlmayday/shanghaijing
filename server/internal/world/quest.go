package world

import (
	"context"
	"fmt"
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

// ReloadQuests reads character c's quest log now and hands it to the loop
// c is on (a GM quest jump commits outside the world, so no questCommitted
// hook fires; C16 step 13). It reports whether c was in a map; the read
// runs on the caller's goroutine, never on a loop.
func (s *Service) ReloadQuests(ctx context.Context, c port.CharacterID) bool {
	s.mu.Lock()
	pr := s.present[c]
	s.mu.Unlock()
	if pr == nil || pr.in == nil {
		return false
	}
	s.loadQuests(ctx, c)
	return true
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
		s.noticeLost(ctx, "quests not queued", err, slog.Int64("character_id", int64(c)))
	}
}

// interact records an accepted interaction (P2-S07e) as an INTERACT fact
// and answers it on the loop: accepted once committed (also when the
// point was already counted: the root is per character and point, so a
// repeat counts nothing), UNAVAILABLE when the record failed (the client
// may retry).
func (s *Service) interact(in *instance, q scene.InteractRequest) {
	ctx, cancel := context.WithTimeout(context.Background(), s.gearWait())
	defer cancel()
	ev := interactEvent(q)
	code := pb.ErrorCode_ERROR_CODE_UNSPECIFIED
	if err := s.recordQuestErr(ctx, ev); err != nil {
		code = pb.ErrorCode_ERROR_CODE_UNAVAILABLE
	}
	if err := in.z.Exec(func(t zone.Tick) { in.sc.Interacted(t, q, code) }); err != nil {
		s.noticeLost(ctx, "interact receipt not queued", err, slog.Int64("character_id", int64(q.Character)))
	}
}

// interactEvent is the quest event of an accepted interaction: an INTERACT
// fact rooted per character, map and point; the last step of an ordered
// group (P2-A19) is the group's MECHANIC fact rooted per character, map
// and group, so a replay or retry counts once.
func interactEvent(q scene.InteractRequest) port.QuestEvent {
	if q.Group != "" {
		return port.QuestEvent{Character: q.Character, Kind: port.QuestMechanic, Ref: q.Mechanic, MapID: q.Map,
			RootEventID: fmt.Sprintf("igroup:%d:%s:%s", q.Character, q.Map, q.Group)}
	}
	return port.QuestEvent{Character: q.Character, Kind: port.QuestInteract, Ref: q.Marker, MapID: q.Map,
		RootEventID: fmt.Sprintf("interact:%d:%s:%s", q.Character, q.Map, q.Marker)}
}

// factEvent is the quest event of a loop fact: its root names the kind,
// map, tick time, cast root and character (P2-S07e).
// A fact with its own root (an escort checkpoint, P2-A18) keeps it.
func factEvent(f scene.QuestFact) port.QuestEvent {
	root := f.RootID
	if root == "" {
		root = fmt.Sprintf("%s:%s:%d:%d:%d", f.Kind, f.Map, int64(f.At), f.Root, f.Character)
	}
	return port.QuestEvent{Character: f.Character, Kind: f.Kind, Ref: f.Ref, MapID: f.Map, RootEventID: root}
}

// recordFact records a loop fact (the heavy-hit dodge) for the quest
// objectives, outside the loop.
func (s *Service) recordFact(f scene.QuestFact) {
	ctx, cancel := context.WithTimeout(context.Background(), s.gearWait())
	defer cancel()
	s.recordQuest(ctx, factEvent(f))
}

// recordQuest counts a world event for the quest objectives outside the
// loop (called off the loop) and reads the log again when it moved one.
// A failed record is logged: the event's root makes the next record of
// the same fact count once.
func (s *Service) recordQuest(ctx context.Context, ev port.QuestEvent) {
	_ = s.recordQuestErr(ctx, ev)
}

// recordQuestErr is recordQuest returning the failure (already logged).
func (s *Service) recordQuestErr(ctx context.Context, ev port.QuestEvent) error {
	changed, err := s.quests().RecordQuestEvent(ctx, ev)
	if err != nil {
		s.deps.Log.Warn(ctx, "quest event not recorded", slog.Int64("character_id", int64(ev.Character)),
			slog.String("kind", ev.Kind), slog.String("ref", ev.Ref), slog.String("error", err.Error()))
		return err
	}
	if changed {
		s.loadQuests(ctx, ev.Character)
	}
	return nil
}
