package commitpool

import (
	"context"
	"errors"
	"sync"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

type fakeEnsurer struct {
	mu    sync.Mutex
	calls []int64
	err   error
}

func (e *fakeEnsurer) EnsureAssets(_ context.Context, c, acct int64) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls = append(e.calls, c)
	return e.err
}

// P2-B05：P1 已有角色首次进入（第一次读视图或第一条资产命令）时补建初始资产，
// 同一进程里每个角色只补一次；补建失败时视图失败、命令按可重试失败，下次再补。
func TestEnsureAssetsOncePerCharacter(t *testing.T) {
	r := newRig(t, baseCfg(), fakeAccounts{})
	ens := &fakeEnsurer{}
	r.p.d.Ensurer = ens
	view := func(p *Pool) func(func(Reply)) error {
		return func(done func(Reply)) error {
			return p.LoadView(Request{Character: char, View: &pb.AssetViewRequest{}}, done)
		}
	}
	r.await(t, view(r.p))
	r.await(t, func(done func(Reply)) error { return r.p.Submit(cmdReq("r1", opMove), done) })
	r.await(t, view(r.p))
	if len(ens.calls) != 1 || ens.calls[0] != char {
		t.Fatalf("ensure calls %v, want one for %d", ens.calls, char)
	}

	r2 := newRig(t, baseCfg(), fakeAccounts{})
	bad := &fakeEnsurer{err: errors.New("db down")}
	r2.p.d.Ensurer = bad
	rep := r2.await(t, view(r2.p))
	if rep.Err == nil {
		t.Error("view after a failed back-fill must fail")
	}
	rep = r2.await(t, func(done func(Reply)) error { return r2.p.Submit(cmdReq("r2", opMove), done) })
	if rep.Result.GetResult() != pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE || len(r2.exec.cmds) != 0 {
		t.Errorf("command after a failed back-fill: %v, executed %d", rep.Result, len(r2.exec.cmds))
	}
	if len(bad.calls) != 2 {
		t.Errorf("failed back-fill retried %d times, want 2", len(bad.calls))
	}
}
