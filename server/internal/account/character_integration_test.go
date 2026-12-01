package account_test

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// On the real database (play-test report): one account with different
// request ids gets a new character in each slot until the slots are full,
// then CHARACTER_SLOTS_FULL; repeating any earlier request id returns that
// request's character unchanged.
func TestCreateCharacterFillsSlotsOnDatabase(t *testing.T) {
	t.Parallel()
	s := newStack(t, nil)
	ctx := context.Background()
	if err := s.register(t, "slotter", "r-slotter", "198.51.100.1"); err != nil {
		t.Fatal(err)
	}
	p := s.principal(t, s.loginOK(t, "slotter").Session.Token)
	names := []string{"甲一", "乙二", "丙三", "丁四"}
	ids := make(map[int64]string, len(names))
	for i, n := range names {
		c, err := s.svc.CreateCharacter(ctx, p, account.CreateCharacterInput{RequestID: fmt.Sprint("slot-", i), Name: n, ClassID: "qmj", PresetID: "default"})
		if err != nil || c.Slot != i || c.DisplayName != n {
			t.Fatalf("create %d (%s): slot %d name %q err %v", i, n, c.Slot, c.DisplayName, err)
		}
		if prev, dup := ids[c.ID]; dup {
			t.Fatalf("create %d (%s) returned the character of %s", i, n, prev)
		}
		ids[c.ID] = n
	}
	_, err := s.svc.CreateCharacter(ctx, p, account.CreateCharacterInput{RequestID: "slot-full", Name: "戊五", ClassID: "qmj", PresetID: "default"})
	if account.CodeOf(err) != pb.ErrorCode_ERROR_CODE_CHARACTER_SLOTS_FULL {
		t.Errorf("fifth: %v, want CHARACTER_SLOTS_FULL", err)
	}
	again, err := s.svc.CreateCharacter(ctx, p, account.CreateCharacterInput{RequestID: "slot-1", Name: "乙二", ClassID: "qmj", PresetID: "default"})
	if err != nil || ids[again.ID] != "乙二" {
		t.Errorf("retry slot-1: %+v %v", again, err)
	}
	var count int
	if err := s.f.Pool.QueryRow(ctx, "SELECT count(*) FROM characters WHERE account_id = $1", p.AccountID).Scan(&count); err != nil || count != len(names) {
		t.Errorf("characters %d (%v), want %d", count, err, len(names))
	}
}

// On the real database (DEC-2026-144②): reusing a request id with a
// different name, class or preset is REQUEST_ID_REUSED and creates
// nothing; the identical repeat returns the first character.
func TestCreateCharacterRequestIDReusedOnDatabase(t *testing.T) {
	t.Parallel()
	s := newStack(t, nil)
	ctx := context.Background()
	if err := s.register(t, "reuser", "r-reuser", "198.51.100.1"); err != nil {
		t.Fatal(err)
	}
	p := s.principal(t, s.loginOK(t, "reuser").Session.Token)
	in := account.CreateCharacterInput{RequestID: "reuse-1", Name: "寒露", ClassID: "qmj", PresetID: "default"}
	first, err := s.svc.CreateCharacter(ctx, p, in)
	if err != nil {
		t.Fatal(err)
	}
	for what, c := range map[string]account.CreateCharacterInput{
		"name":   {RequestID: "reuse-1", Name: "霜降", ClassID: "qmj", PresetID: "default"},
		"class":  {RequestID: "reuse-1", Name: "寒露", ClassID: "zyw", PresetID: "default"},
		"preset": {RequestID: "reuse-1", Name: "寒露", ClassID: "qmj", PresetID: "other"},
	} {
		if _, err := s.svc.CreateCharacter(ctx, p, c); account.CodeOf(err) != pb.ErrorCode_ERROR_CODE_REQUEST_ID_REUSED {
			t.Errorf("%s changed: %v, want REQUEST_ID_REUSED", what, err)
		}
	}
	again, err := s.svc.CreateCharacter(ctx, p, in)
	if err != nil || again.ID != first.ID {
		t.Errorf("identical repeat: %+v %v (first %d)", again, err, first.ID)
	}
	var count int
	if err := s.f.Pool.QueryRow(ctx, "SELECT count(*) FROM characters WHERE account_id = $1", p.AccountID).Scan(&count); err != nil || count != 1 {
		t.Errorf("characters %d (%v), want 1", count, err)
	}
}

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
