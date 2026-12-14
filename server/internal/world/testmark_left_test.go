package world

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// ISS-285（总指挥 2026-12-10）：测试标记以账号或角色为准，审计写入时按 character_id 经 IsTestAccount
// 查，不依赖角色是否还在世界里。角色离开世界后才发出的退还审计（asset.refund.failed UNRESOLVED）
// 照样带测试标记；正式账号不带；查不到时记错误日志，按未标记发出。

// fakeTestMarks answers TestCharacter from a fixed table.
type fakeTestMarks struct {
	mu    sync.Mutex
	test  map[port.CharacterID]bool
	err   error
	calls []port.CharacterID
}

func (f *fakeTestMarks) TestCharacter(_ context.Context, c port.CharacterID) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, c)
	if f.err != nil {
		return false, f.err
	}
	return f.test[c], nil
}

// leftRefundRig is refundRig with marks wired and character 9 gone from
// the world before its refund stays unresolved.
func leftRefundRig(t *testing.T, marks *fakeTestMarks) (*travelRig, *lockedBuf) {
	t.Helper()
	f := &fakeRefunds{answer: func(int) (*pb.AssetCommandResult, error) { return refundRetryable, nil }}
	buf := &lockedBuf{}
	r := travelHarnessDeps(t, nil, func(d *Deps) {
		d.Log = log.New(buf, slog.LevelDebug)
		d.Refunds = f
		d.TestMarks = marks
	})
	r.s.pause = (&pauses{}).wait
	r.toMarsh()
	if _, err := r.leave(9, "c-9", port.LeaveLogout); err != nil {
		t.Fatal(err)
	}
	r.sceneRefund()
	return r, buf
}

func TestRefundAuditAfterLeavingKeepsTheTestMark(t *testing.T) {
	for _, test := range []bool{true, false} {
		marks := &fakeTestMarks{test: map[port.CharacterID]bool{9: test}}
		r, _ := leftRefundRig(t, marks)
		evs := r.ev.named("asset.refund.failed")
		if len(evs) != 1 || evs[0].TestMarked != test {
			t.Fatalf("test account %v: audit %+v", test, evs)
		}
		if len(marks.calls) == 0 || marks.calls[0] != 9 {
			t.Fatalf("test mark not looked up by character: %v", marks.calls)
		}
	}
}

func TestRefundAuditWithUnreadableTestMarkIsLogged(t *testing.T) {
	marks := &fakeTestMarks{err: errors.New("db down")}
	r, buf := leftRefundRig(t, marks)
	if evs := r.ev.named("asset.refund.failed"); len(evs) != 1 || evs[0].TestMarked {
		t.Fatalf("audit %+v, want one unmarked", evs)
	}
	if !strings.Contains(buf.String(), "test mark not read") || !strings.Contains(buf.String(), `"character_id":9`) {
		t.Fatalf("no log of the unreadable test mark: %s", buf.String())
	}
}
