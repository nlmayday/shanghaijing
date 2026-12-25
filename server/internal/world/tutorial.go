package world

import (
	"context"
	"log/slog"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// The tutorial outside the loop (P2-B15): the B line starts, reads and
// moves the character's tutorial in the database; the loop only receives
// the state (scene.TutorialLoaded) and the answers (scene.TutorialAnswered)
// and never waits for them. Same pattern as the quest log (quest.go).

// joinTutorial reads character c's tutorial before it enters the world
// (starting the forced one for a new character). A failed read does not
// refuse the join: the player then plays without a tutorial and the full
// HUD (ISS-191), and the next change reads again.
func (s *Service) joinTutorial(ctx context.Context, req port.JoinRequest, a *scene.Arrival) {
	if s.deps.Tutorials == nil {
		return
	}
	st, err := s.deps.Tutorials.EnterTutorial(ctx, req.Character, req.Profile.Account)
	if err != nil {
		s.deps.Log.Warn(ctx, "tutorial not loaded", slog.Int64("character_id", int64(req.Character)),
			slog.String("error", err.Error()))
		return
	}
	st.Grant = nil // the client asks for its asset views after entering
	a.Loadout.Tutorial, a.Loadout.TutorialLoaded = st, true
}

// tutorialWiring is a scene's tutorial wiring (nil without Deps.Tutorials).
func (s *Service) tutorialWiring(in *instance) *scene.TutorialConfig {
	if s.deps.Tutorials == nil {
		return nil
	}
	return &scene.TutorialConfig{
		Record:  func(c port.CharacterID, f port.TutorialFact) { go s.recordTutorial(c, f) },
		Reload:  func(c port.CharacterID) { go s.reloadTutorial(c) },
		Command: func(q scene.TutorialRequest) { go s.tutorialRequest(in, q) },
	}
}

// presentAccount is the account of present character c and its loop.
func (s *Service) presentAccount(c port.CharacterID) (port.AccountID, *instance, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pr := s.present[c]
	if pr == nil || pr.in == nil {
		return 0, nil, false
	}
	return pr.account, pr.in, true
}

// recordTutorial reports fact f of c to the B line and hands a changed
// state to c's loop. A failed record is logged: the fact happens again
// (the next kill, entering the circle again after a reload).
func (s *Service) recordTutorial(c port.CharacterID, f port.TutorialFact) {
	a, _, ok := s.presentAccount(c)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), s.gearWait())
	defer cancel()
	st, changed, err := s.deps.Tutorials.RecordTutorial(ctx, c, a, f)
	if err != nil {
		s.deps.Log.Warn(ctx, "tutorial fact not recorded", slog.Int64("character_id", int64(c)),
			slog.String("kind", f.Kind), slog.String("ref", f.Ref), slog.String("error", err.Error()))
		return
	}
	if changed {
		s.applyTutorial(ctx, c, st)
	}
}

// reloadTutorial reads c's tutorial again (after a committed skip).
func (s *Service) reloadTutorial(c port.CharacterID) {
	a, _, ok := s.presentAccount(c)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), s.gearWait())
	defer cancel()
	st, err := s.deps.Tutorials.EnterTutorial(ctx, c, a)
	if err != nil {
		s.deps.Log.Warn(ctx, "tutorial not reloaded", slog.Int64("character_id", int64(c)), slog.String("error", err.Error()))
		return
	}
	s.applyTutorial(ctx, c, st)
}

// applyTutorial hands st to the loop c is on now.
func (s *Service) applyTutorial(ctx context.Context, c port.CharacterID, st port.TutorialState) {
	_, in, ok := s.presentAccount(c)
	if !ok {
		return
	}
	if err := in.z.Exec(func(t zone.Tick) { in.sc.TutorialLoaded(t, c, st) }); err != nil {
		s.deps.Log.Warn(ctx, "tutorial not queued", slog.Int64("character_id", int64(c)), slog.String("error", err.Error()))
	}
	s.placeTutorialDrop(ctx, in, st.Drop)
}

// placeTutorialDrop puts the tutorial weapon's drop (ISS-331) on the loop
// of its map instance when that is not cur (whose TutorialLoaded already
// places it); a loop that holds it already leaves it as it is.
func (s *Service) placeTutorialDrop(ctx context.Context, cur *instance, d *lootplan.GroundDropRecord) {
	if d == nil || port.MapInstanceID(d.MapInstance) == cur.id {
		return
	}
	in, ok := s.instanceByID(port.MapInstanceID(d.MapInstance))
	if !ok {
		return // not running: its start loads the drop (LiveDrops)
	}
	rec := []lootplan.GroundDropRecord{*d}
	if err := in.z.Exec(func(t zone.Tick) { in.sc.RestoreDrops(t, rec) }); err != nil {
		s.deps.Log.Warn(ctx, "tutorial drop not queued", slog.Int64("drop_id", d.DropID), slog.String("error", err.Error()))
	}
}

// tutorialRequest answers a skip item, replay or help request through the
// B line and hands the answer (and an accepted command's new state) back
// to in's loop. A dependency failure answers UNAVAILABLE; the request ID
// makes a retry safe.
func (s *Service) tutorialRequest(in *instance, q scene.TutorialRequest) {
	a, _, ok := s.presentAccount(q.Character)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), s.gearWait())
	defer cancel()
	var (
		receipt *pb.TutorialCommandReceipt
		help    *pb.TutorialHelpList
		st      port.TutorialState
		err     error
	)
	if q.Kind == pb.TutorialCommandKind_TUTORIAL_COMMAND_KIND_UNSPECIFIED {
		help, err = s.deps.Tutorials.TutorialHelp(ctx, q.Character, a)
	} else {
		receipt, st, err = s.deps.Tutorials.TutorialCommand(ctx, q.Character, a, q.RequestID, q.Kind, q.FlowID)
	}
	code := pb.ErrorCode_ERROR_CODE_UNSPECIFIED
	if err != nil {
		code = pb.ErrorCode_ERROR_CODE_UNAVAILABLE
		s.deps.Log.Warn(ctx, "tutorial request failed", slog.Int64("character_id", int64(q.Character)),
			slog.String("request_id", q.RequestID), slog.String("error", err.Error()))
	}
	if err := in.z.Exec(func(t zone.Tick) {
		if receipt.GetAccepted() {
			in.sc.TutorialLoaded(t, q.Character, st)
		}
		in.sc.TutorialAnswered(t, q, receipt, help, code)
	}); err != nil {
		s.deps.Log.Warn(ctx, "tutorial answer not queued", slog.Int64("character_id", int64(q.Character)),
			slog.String("error", err.Error()))
	}
}
