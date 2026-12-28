package port

import (
	"context"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Tutorial completion kinds the world reports (P2-B15; the tutorial
// domain's step completions; a kill is TutorialKill with SkillHit set when
// the character landed a skill other than its basic attack on the
// monster).
const (
	TutorialEnterRadius = "ENTER_RADIUS"
	TutorialKill        = "LEGAL_KILL"
	TutorialSkillKill   = "SKILL_HIT_AND_KILL"
	TutorialEquip       = "EQUIP_SUCCESS"
	TutorialDialogue    = "SUBMIT_DIALOGUE"
	TutorialPanel       = "PANEL_ACTION"
	// TutorialHeavyWindup is a trigger fact, not a completion: the character
	// became the target of a monster's heavy cast with a warning (ISS-223,
	// 总指挥 2026-12-28); reported only while TutorialWatch.Triggers holds it.
	TutorialHeavyWindup = "HEAVY_WINDUP_TARGETED"
)

// Panel actions of PANEL_ACTION steps the world sees.
const (
	TutorialActionCompare = "ITEM_COMPARE"
	TutorialActionLock    = "ITEM_LOCK"
	// TutorialActionHeavyDodge is the elite-warning step's action: a dodged
	// heavy hit (P2-S07e, ISS-329; tutorial_steps tut_elite_warning_dodge).
	TutorialActionHeavyDodge = "HEAVY_HIT_DODGED"
)

// TutorialState is a character's active tutorial as the world shows and
// judges it (P2-B15). Version rises with every committed change: a map
// loop applies a state only when it is newer than the one it holds.
type TutorialState struct {
	Version int64
	// Update is SelfState.tutorial and the TutorialStepUpdate to send; nil
	// when no tutorial is active (and none just ended).
	Update *pb.TutorialStepUpdate
	Watch  TutorialWatch
	// Grant is the result of a tutorial delivery the read made (nil for
	// none): the world refreshes the player's asset views.
	Grant *pb.AssetCommandResult
	// Drop is the character's tutorial weapon on the ground (ISS-331), nil
	// for none: the world puts it on the loop of its map instance (a drop
	// already there is left as it is).
	Drop *lootplan.GroundDropRecord
}

// TutorialWatch is the active step's completion condition with its
// targets; Completion is "" when no step is active.
type TutorialWatch struct {
	Step       string
	Completion string
	Targets    []string
	MapID      string
	Markers    []string
	RadiusMM   int64
	NPC        string
	Action     string
	// Triggers are the trigger facts the character's tutorial still starts
	// on (TutorialHeavyWindup), with or without an active step.
	Triggers []string
}

// TutorialFact is a committed world fact a step may complete on.
type TutorialFact struct {
	Kind     string
	Ref      string
	SkillHit bool
	// At is where the character stood (ISS-331: a delivery the fact
	// triggers drops the tutorial weapon there).
	At TutorialSpot
}

// TutorialSpot is a position on a map instance, in millimetres.
type TutorialSpot struct {
	MapID       string
	MapInstance string
	XMM, YMM    int32
}

// Tutorials is the B line's tutorial progress as the world uses it
// (declared here; the adapter over domain/tutorial is wired in
// cmd/shj-gameserver). The world calls it outside every map loop; any
// error is a dependency failure.
type Tutorials interface {
	// EnterTutorial starts what is due and returns the active tutorial.
	EnterTutorial(ctx context.Context, c CharacterID, a AccountID) (TutorialState, error)
	// RecordTutorial completes the active step when f matches it; changed
	// reports whether it did.
	RecordTutorial(ctx context.Context, c CharacterID, a AccountID, f TutorialFact) (TutorialState, bool, error)
	// TutorialCommand applies an item skip or a replay (request ID the
	// idempotency key).
	TutorialCommand(ctx context.Context, c CharacterID, a AccountID, requestID string, kind pb.TutorialCommandKind,
		flowID string) (*pb.TutorialCommandReceipt, TutorialState, error)
	// TutorialHelp lists every tutorial with its state.
	TutorialHelp(ctx context.Context, c CharacterID, a AccountID) (*pb.TutorialHelpList, error)
}
