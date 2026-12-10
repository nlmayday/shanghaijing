package gateway

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// fakeTestAccounts answers IsTestAccount (eligibility.TestAccounts) from a
// set; err, when set, is every answer's error.
type fakeTestAccounts struct {
	mu    sync.Mutex
	test  map[int64]bool
	err   error
	asked []int64
}

func (f *fakeTestAccounts) IsTestAccount(_ context.Context, accountID int64) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, accountID)
	if f.err != nil {
		return false, f.err
	}
	return f.test[accountID], nil
}

func (f *fakeTestAccounts) set(accountID int64, test bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.test == nil {
		f.test = map[int64]bool{}
	}
	f.test[accountID] = test
}

// P2-B17（DEC-2026-151①）：进入世界时经 IsTestAccount 读账号级测试标记，填进 port.Profile.IsTest；
// 测试账号为真，正式账号为假。
func TestEnterWorldCarriesIsTest(t *testing.T) {
	for _, test := range []bool{true, false} {
		f := newFixture(t)
		f.tests.set(7, test)
		c, _ := f.handshaken(t, "good")
		c.sendEnvelope(enterEnv(2))
		if e := c.readEnvelope(); e.GetWorldSnapshot() == nil {
			t.Fatalf("enter world answered %v", e)
		}
		j := f.sessions.joinCalls()
		if len(j) != 1 || j[0].Profile.Account != 7 || j[0].Profile.IsTest != test {
			t.Fatalf("join %+v, want IsTest %v", j, test)
		}
	}
}

// 账号不存在（account.ErrNotFound）不能当作“非测试”放行：按角色不存在的口径拒绝进入
// （CHARACTER_NOT_FOUND）、不进世界、放掉租约；读库失败是 UNAVAILABLE。
func TestEnterWorldRefusedWithoutTestMark(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code pb.ErrorCode
	}{
		{account.ErrNotFound, pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND},
		{errors.New("db down"), pb.ErrorCode_ERROR_CODE_UNAVAILABLE},
	} {
		f := newFixture(t)
		f.tests.err = tc.err
		c, _ := f.handshaken(t, "good")
		f.calls.reset()
		c.sendEnvelope(enterEnv(2))
		if e := c.readEnvelope(); e.GetError().GetCode() != tc.code {
			t.Fatalf("%v: reply %v, want %v", tc.err, e, tc.code)
		}
		if j := f.sessions.joinCalls(); len(j) != 0 {
			t.Fatalf("%v: joined %+v", tc.err, j)
		}
		if calls := strings.Join(f.calls.list(), ","); !strings.HasSuffix(calls, "release") {
			t.Errorf("%v: calls %s, want the lease released", tc.err, calls)
		}
	}
}
