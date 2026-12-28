package main

import (
	"context"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/reward"
	"github.com/nlmayday/shanghaijing/server/internal/domain/tutorial"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// bindTutorial binds the tutorial flows, steps and parameters of the
// configuration (P2-B15).
func bindTutorial(p *prepared) (tutorial.Rules, error) {
	r, err := tutorial.BindRules(p.snap)
	if err != nil {
		return tutorial.Rules{}, fmt.Errorf("tutorial: %w", err)
	}
	return r, nil
}

// registerTutorial adds TUTORIAL_SKIP and TUTORIAL_GRANT; they grant
// through the reward settlement d builds. The granter is returned for the
// pickup's overflow (ISS-331).
func registerTutorial(reg *tx.Registry, p *prepared, d reward.Deps) (*reward.Granter, error) {
	rules, err := bindTutorial(p)
	if err != nil {
		return nil, err
	}
	granter, err := reward.NewGranter(d)
	if err != nil {
		return nil, err
	}
	return granter, tutorial.Register(reg, tutorial.AssetDeps{Rules: func() tutorial.Rules { return rules }, Grants: granter})
}

// tutorialService is tutorial.Service as the port uses it.
type tutorialService interface {
	Enter(ctx context.Context, character, account int64) (tutorial.State, error)
	Record(ctx context.Context, character, account int64, f tutorial.Fact) (tutorial.State, bool, error)
	Command(ctx context.Context, character, account int64, requestID string, kind pb.TutorialCommandKind,
		flowID string) (*pb.TutorialCommandReceipt, tutorial.State, error)
	Help(ctx context.Context, character, account int64) (*pb.TutorialHelpList, error)
}

// tutorialPort is the world's port.Tutorials over tutorial.Service.
type tutorialPort struct{ svc tutorialService }

var _ port.Tutorials = tutorialPort{}

func portState(st tutorial.State) port.TutorialState {
	w := st.Watch
	return port.TutorialState{Version: st.Version, Update: st.Update, Grant: st.Grant, Drop: st.Drop,
		Watch: port.TutorialWatch{Step: w.Step, Completion: w.Completion, Targets: w.Targets, MapID: w.MapID,
			Markers: w.Markers, RadiusMM: w.RadiusMM, NPC: w.NPC, Action: w.Action, Triggers: w.Triggers}}
}

// EnterTutorial implements port.Tutorials.
func (t tutorialPort) EnterTutorial(ctx context.Context, c port.CharacterID, a port.AccountID) (port.TutorialState, error) {
	st, err := t.svc.Enter(ctx, int64(c), int64(a))
	return portState(st), err
}

// RecordTutorial implements port.Tutorials.
func (t tutorialPort) RecordTutorial(ctx context.Context, c port.CharacterID, a port.AccountID,
	f port.TutorialFact) (port.TutorialState, bool, error) {
	st, changed, err := t.svc.Record(ctx, int64(c), int64(a), tutorial.Fact{Kind: f.Kind, Ref: f.Ref, SkillHit: f.SkillHit,
		At: tutorial.Spot{MapID: f.At.MapID, MapInstance: f.At.MapInstance, XMM: f.At.XMM, YMM: f.At.YMM}})
	return portState(st), changed, err
}

// TutorialCommand implements port.Tutorials.
func (t tutorialPort) TutorialCommand(ctx context.Context, c port.CharacterID, a port.AccountID, requestID string,
	kind pb.TutorialCommandKind, flowID string) (*pb.TutorialCommandReceipt, port.TutorialState, error) {
	r, st, err := t.svc.Command(ctx, int64(c), int64(a), requestID, kind, flowID)
	return r, portState(st), err
}

// TutorialHelp implements port.Tutorials.
func (t tutorialPort) TutorialHelp(ctx context.Context, c port.CharacterID, a port.AccountID) (*pb.TutorialHelpList, error) {
	return t.svc.Help(ctx, int64(c), int64(a))
}
