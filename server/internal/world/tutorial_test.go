package world

import (
	"context"
	"errors"
	"sync"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// 新手引导（P2-B15）世界侧：进世界前在循环外开始并读一次教学，读不到照常进入（ISS-191：完整 HUD）；
// 帮助、跳过、重看请求在循环外交给 B 线，回执以原 request_id 投回；受理的命令带回的新状态应用到循环。

type fakeTutorials struct {
	mu       sync.Mutex
	st       port.TutorialState
	err      error
	accounts []port.AccountID
	commands []string
}

func (f *fakeTutorials) EnterTutorial(_ context.Context, _ port.CharacterID, a port.AccountID) (port.TutorialState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.accounts = append(f.accounts, a)
	return f.st, f.err
}

func (f *fakeTutorials) RecordTutorial(context.Context, port.CharacterID, port.AccountID, port.TutorialFact) (port.TutorialState, bool, error) {
	return port.TutorialState{}, false, nil
}

func (f *fakeTutorials) TutorialCommand(_ context.Context, _ port.CharacterID, _ port.AccountID, req string,
	kind pb.TutorialCommandKind, flow string) (*pb.TutorialCommandReceipt, port.TutorialState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.commands = append(f.commands, req)
	return &pb.TutorialCommandReceipt{FlowId: flow, Kind: kind, Accepted: true}, port.TutorialState{Version: 9,
		Update: &pb.TutorialStepUpdate{FlowId: flow, Step: &pb.TutorialStep{FlowId: flow, StepId: "replayed"}}}, nil
}

func (f *fakeTutorials) TutorialHelp(context.Context, port.CharacterID, port.AccountID) (*pb.TutorialHelpList, error) {
	return &pb.TutorialHelpList{Entries: []*pb.TutorialHelpEntry{{FlowId: "tut_forced"}}}, nil
}

func forcedMove() port.TutorialState {
	return port.TutorialState{Version: 1, Update: &pb.TutorialStepUpdate{FlowId: "tut_forced",
		Step: &pb.TutorialStep{FlowId: "tut_forced", StepId: "tut_forced_move", Index: 1, Total: 5}},
		Watch: port.TutorialWatch{Step: "tut_forced_move", Completion: port.TutorialEnterRadius}}
}

func TestTutorialReadOnJoin(t *testing.T) {
	f := &fakeTutorials{st: forcedMove()}
	r := travelHarnessDeps(t, nil, func(d *Deps) { d.Tutorials = f })
	e, ok := r.playerOn(cityMap, 9)
	if !ok || !e.Skills.TutorialLoaded || e.Skills.Tutorial.Update.GetStep().GetStepId() != "tut_forced_move" {
		t.Fatalf("joined with tutorial %+v", e.Skills.Tutorial)
	}
	if len(f.accounts) != 1 || f.accounts[0] != 7 {
		t.Fatalf("entered with accounts %v", f.accounts)
	}
}

func TestTutorialJoinsWithoutState(t *testing.T) {
	f := &fakeTutorials{err: errors.New("db down")}
	r := travelHarnessDeps(t, nil, func(d *Deps) { d.Tutorials = f })
	if e, ok := r.playerOn(cityMap, 9); !ok || e.Skills.TutorialLoaded {
		t.Fatalf("joined %v, tutorial loaded %v", ok, e.Skills.TutorialLoaded)
	}
}

func TestTutorialRequestsAnswered(t *testing.T) {
	f := &fakeTutorials{st: forcedMove()}
	r := travelHarnessDeps(t, nil, func(d *Deps) { d.Tutorials = f })
	r.send(&pb.Envelope{RequestId: "h1", Payload: &pb.Envelope_TutorialHelpRequest{TutorialHelpRequest: &pb.TutorialHelpRequest{}}})
	r.send(&pb.Envelope{RequestId: "r1", Payload: &pb.Envelope_TutorialReplay{TutorialReplay: &pb.TutorialReplay{FlowId: "tut_forced"}}})
	var help, receipt bool
	for range 80 {
		r.settle(1)
		for _, env := range r.dl.take("c-9") {
			help = help || (env.GetRequestId() == "h1" && len(env.GetTutorialHelpList().GetEntries()) == 1)
			receipt = receipt || (env.GetRequestId() == "r1" && env.GetTutorialCommandReceipt().GetAccepted())
		}
		if e, _ := r.playerOn(cityMap, 9); help && receipt && e.Skills.Tutorial.Version == 9 {
			break
		}
	}
	e, _ := r.playerOn(cityMap, 9)
	if !help || !receipt || e.Skills.Tutorial.Update.GetStep().GetStepId() != "replayed" {
		t.Fatalf("help %v receipt %v state %+v", help, receipt, e.Skills.Tutorial)
	}
}
