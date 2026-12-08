package tx

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

const opGrant = pb.AssetOperation_ASSET_OPERATION_GM_GRANT

// registerGrant adds a server-only handler that records the payload it saw.
func registerGrant(t *testing.T, f *fx, seen *proto.Message) {
	t.Helper()
	h := Handler{Operation: opGrant, Scope: ScopeCharacter, ServerOnly: true, Events: []string{"asset.instance.created"},
		Locks: func(c Command) ([]LockKey, error) { return []LockKey{{ResCharacter, c.Actor}}, nil },
		Run: func(_ context.Context, w *Work) (Outcome, error) {
			*seen = w.Cmd.Payload
			w.Tx.(*memTx).stage("granted", 1)
			return Success(nil), nil
		}}
	if err := f.reg.Register(h); err != nil {
		t.Fatal(err)
	}
}

// P2-S06: a server-built command carries its payload to the handler, its
// request hash is the payload's, a resend replays and other content under the
// same request_id is REQUEST_ID_REUSED.
func TestServerCommandRunsWithPayloadAndIsIdempotent(t *testing.T) {
	f := newFx(t)
	var seen proto.Message
	registerGrant(t, f, &seen)
	payload := &pb.GrantTestItemsRequest{CharacterId: "11", RequestId: "g1",
		Stacks: []*pb.GrantStackSpec{{TemplateId: "mat_a", Amount: 5}}}
	cmd, err := NewServerCommand(ScopeCharacter, charA, acctA, opGrant, "g1", payload, t0)
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Body != nil || cmd.RequestHash == "" || cmd.Operation != opGrant || cmd.Actor != charA || cmd.Account != acctA {
		t.Fatalf("command %+v", cmd)
	}
	rep := f.e.Execute(context.Background(), cmd)
	if rep.Result.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS || !proto.Equal(seen, payload) {
		t.Fatalf("result %v, payload seen %v", rep.Result, seen)
	}
	again, _ := NewServerCommand(ScopeCharacter, charA, acctA, opGrant, "g1", proto.Clone(payload), t0)
	if r := f.e.Execute(context.Background(), again); !r.Replayed || f.s.value("granted") != 1 {
		t.Errorf("resend: replayed %v, granted %d", r.Replayed, f.s.value("granted"))
	}
	other := proto.Clone(payload).(*pb.GrantTestItemsRequest)
	other.Stacks[0].Amount = 6
	changed, _ := NewServerCommand(ScopeCharacter, charA, acctA, opGrant, "g1", other, t0)
	if r := f.e.Execute(context.Background(), changed); r.Result.GetErrorCode() != pb.ErrorCode_ERROR_CODE_REQUEST_ID_REUSED {
		t.Errorf("other content: %v", r.Result)
	}
}

// A client cannot submit a server-only operation: FAILED_FINAL
// INVALID_ARGUMENT, the handler never runs.
func TestClientCannotSubmitServerOnlyOperation(t *testing.T) {
	f := newFx(t)
	var seen proto.Message
	registerGrant(t, f, &seen)
	cmd, err := FromProto(ScopeCharacter, charA, acctA, &pb.AssetCommand{RequestId: "c1", Operation: opGrant}, t0, 1)
	if err != nil {
		t.Fatal(err)
	}
	rep := f.e.Execute(context.Background(), cmd)
	if rep.Result.GetResult() != pb.AssetResult_ASSET_RESULT_FAILED_FINAL ||
		rep.Result.GetErrorCode() != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT || f.s.value("granted") != 0 || seen != nil {
		t.Errorf("client grant: %v, granted %d", rep.Result, f.s.value("granted"))
	}
}

// NewServerCommand refuses a command without payload or key.
func TestNewServerCommandValidates(t *testing.T) {
	if _, err := NewServerCommand(ScopeCharacter, charA, acctA, opGrant, "g1", nil, t0); err == nil {
		t.Error("nil payload accepted")
	}
	if _, err := NewServerCommand(ScopeCharacter, charA, acctA, opGrant, "", &pb.GrantTestItemsRequest{}, t0); err == nil {
		t.Error("empty request_id accepted")
	}
	if _, err := NewServerCommand(ScopeCharacter, 0, acctA, opGrant, "g1", &pb.GrantTestItemsRequest{}, t0); err == nil {
		t.Error("no actor accepted")
	}
}
