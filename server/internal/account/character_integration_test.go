package account_test

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// On the real database: concurrent retries of one request create one
// character and all see it; concurrent different requests for one name
// leave exactly one owner.
func TestCreateCharacterConcurrentOnDatabase(t *testing.T) {
	t.Parallel()
	s := newStack(t, nil)
	ctx := context.Background()
	for _, n := range []string{"alice", "bobby", "carol"} {
		if err := s.register(t, n, "r-"+n, "198.51.100.1"); err != nil {
			t.Fatal(err)
		}
	}
	alice := s.principal(t, s.loginOK(t, "alice").Session.Token)
	const n = 4
	ids := make([]int64, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, err := s.svc.CreateCharacter(ctx, alice, account.CreateCharacterInput{RequestID: "same-req", Name: "青云", ClassID: "qmj", PresetID: "default"})
			ids[i], errs[i] = c.ID, err
		}()
	}
	wg.Wait()
	for i := range n {
		if errs[i] != nil || ids[i] != ids[0] {
			t.Errorf("retry %d: id %d err %v (first %d)", i, ids[i], errs[i], ids[0])
		}
	}
	others := []account.Principal{
		s.principal(t, s.loginOK(t, "bobby").Session.Token),
		s.principal(t, s.loginOK(t, "carol").Session.Token),
	}
	codes := make([]pb.ErrorCode, len(others))
	for i, p := range others {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.svc.CreateCharacter(ctx, p, account.CreateCharacterInput{RequestID: fmt.Sprint("r", i), Name: "白鹤", ClassID: "qmj", PresetID: "default"})
			codes[i] = account.CodeOf(err)
			if err == nil {
				codes[i] = pb.ErrorCode_ERROR_CODE_UNSPECIFIED
			}
		}()
	}
	wg.Wait()
	won := 0
	for _, c := range codes {
		switch c {
		case pb.ErrorCode_ERROR_CODE_UNSPECIFIED:
			won++
		case pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_TAKEN:
		default:
			t.Errorf("unexpected %s", c)
		}
	}
	var count int
	if err := s.f.Pool.QueryRow(ctx, "SELECT count(*) FROM characters").Scan(&count); err != nil || won != 1 || count != 2 {
		t.Errorf("won %d, characters %d (%v)", won, count, err)
	}
}
