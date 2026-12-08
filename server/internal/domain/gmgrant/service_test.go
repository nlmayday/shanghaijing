package gmgrant

import (
	"context"
	"errors"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

type fakeExec struct {
	cmds []tx.Command
	res  *pb.AssetCommandResult
}

func (f *fakeExec) Execute(_ context.Context, c tx.Command) tx.Reply {
	f.cmds = append(f.cmds, c)
	r := proto.Clone(f.res).(*pb.AssetCommandResult)
	r.RequestId = c.RequestID
	return tx.Reply{Result: r}
}

type fakeAccounts map[int64]int64

func (f fakeAccounts) AccountOf(_ context.Context, c int64) (int64, error) { return f[c], nil }

type svcFx struct {
	exec      *fakeExec
	ensured   []int64
	refreshed []int64
	decorated int
	inMap     bool
	svc       *Service
}

func newSvcFx(t *testing.T, res *pb.AssetCommandResult) *svcFx {
	t.Helper()
	f := &svcFx{exec: &fakeExec{res: res}, inMap: true}
	s, err := NewService(ServiceDeps{Exec: f.exec, Accounts: fakeAccounts{11: 1}, Clock: clock.NewFake(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)),
		Ensure:   func(_ context.Context, c, _ int64) error { f.ensured = append(f.ensured, c); return nil },
		Refresh:  func(c int64) (bool, error) { f.refreshed = append(f.refreshed, c); return f.inMap, nil },
		Decorate: func(*pb.AssetViewSync) { f.decorated++ }})
	if err != nil {
		t.Fatal(err)
	}
	f.svc = s
	return f
}

func grantReq() *pb.GrantTestItemsRequest {
	return &pb.GrantTestItemsRequest{CharacterId: "11", RequestId: "g1",
		Stacks: []*pb.GrantStackSpec{{TemplateId: "mat_a", Amount: 3}}}
}

var success = &pb.AssetCommandResult{Operation: pb.AssetOperation_ASSET_OPERATION_GM_GRANT,
	Result: pb.AssetResult_ASSET_RESULT_SUCCESS, Views: &pb.AssetViewSync{}}

// A grant becomes one server-built GM_GRANT command of the character, after
// the container back-fill; on success the view is decorated and the online
// character gets a refresh (B04 passive credit).
func TestServiceGrantRunsServerCommandAndRefreshes(t *testing.T) {
	f := newSvcFx(t, success)
	resp, err := f.svc.Grant(context.Background(), grantReq())
	if err != nil {
		t.Fatal(err)
	}
	if len(f.exec.cmds) != 1 {
		t.Fatalf("%d commands", len(f.exec.cmds))
	}
	c := f.exec.cmds[0]
	if c.Operation != pb.AssetOperation_ASSET_OPERATION_GM_GRANT || c.Scope != tx.ScopeCharacter || c.Actor != 11 ||
		c.Account != 1 || c.RequestID != "g1" || c.Body != nil || !proto.Equal(c.Payload, grantReq()) || c.RequestHash == "" {
		t.Errorf("command %+v", c)
	}
	if len(f.ensured) != 1 || len(f.refreshed) != 1 || f.refreshed[0] != 11 || f.decorated != 1 {
		t.Errorf("ensured %v refreshed %v decorated %d", f.ensured, f.refreshed, f.decorated)
	}
	if !resp.GetViewRefreshed() || resp.GetResult().GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Errorf("response %v", resp)
	}
	f.inMap = false
	if resp, _ := f.svc.Grant(context.Background(), grantReq()); resp.GetViewRefreshed() {
		t.Error("offline character reported refreshed")
	}
}

// A refused or failed result is an *Error with the result's code; nothing
// is refreshed.
func TestServiceGrantRefusalCarriesCode(t *testing.T) {
	f := newSvcFx(t, &pb.AssetCommandResult{Result: pb.AssetResult_ASSET_RESULT_REJECTED,
		ErrorCode: pb.ErrorCode_ERROR_CODE_GM_NOT_TEST_ACCOUNT})
	_, err := f.svc.Grant(context.Background(), grantReq())
	var ge *Error
	if !errors.As(err, &ge) || ge.Code != pb.ErrorCode_ERROR_CODE_GM_NOT_TEST_ACCOUNT || len(f.refreshed) != 0 {
		t.Errorf("err %v, refreshed %v", err, f.refreshed)
	}
}

// An unknown character or a malformed character ID runs no command.
func TestServiceGrantUnknownCharacter(t *testing.T) {
	for id, want := range map[string]pb.ErrorCode{"99": pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND,
		"abc": pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "-3": pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT} {
		f := newSvcFx(t, success)
		req := grantReq()
		req.CharacterId = id
		_, err := f.svc.Grant(context.Background(), req)
		var ge *Error
		if !errors.As(err, &ge) || ge.Code != want || len(f.exec.cmds) != 0 {
			t.Errorf("%s: err %v, %d commands", id, err, len(f.exec.cmds))
		}
	}
}
