package account_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Against the real database: concurrent registrations of one name produce
// exactly one account, and the row holds only the Argon2id string.
func TestRegisterConcurrentSameNameOnDatabase(t *testing.T) {
	t.Parallel()
	s := newStack(t, nil)
	ctx := context.Background()
	const n = 4
	codes := make([]pb.ErrorCode, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.svc.Register(ctx, account.RegisterInput{AgreementVersion: agreementVersion, AccountName: "racer", Password: pw,
				DeviceID: fmt.Sprintf("d%d", i), RemoteIP: "198.51.100.1"})
			if err != nil {
				codes[i] = account.CodeOf(err)
			}
		}()
	}
	wg.Wait()
	okCount := 0
	for _, c := range codes {
		switch c {
		case pb.ErrorCode_ERROR_CODE_UNSPECIFIED:
			okCount++
		case pb.ErrorCode_ERROR_CODE_ACCOUNT_NAME_TAKEN:
		default:
			t.Errorf("unexpected code %s", c)
		}
	}
	if okCount != 1 {
		t.Fatalf("%d registrations succeeded", okCount)
	}
	var stored string
	var accounts int
	if err := s.f.Pool.QueryRow(ctx, "SELECT secret_hash FROM account_credentials WHERE identifier = 'racer'").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if err := s.f.Pool.QueryRow(ctx, "SELECT count(*) FROM accounts").Scan(&accounts); err != nil || accounts != 1 {
		t.Errorf("accounts %d (%v)", accounts, err)
	}
	if !strings.HasPrefix(stored, "$argon2id$") || strings.Contains(stored, pw) {
		t.Errorf("stored %q", stored)
	}
	if strings.Contains(s.logs.String(), pw) {
		t.Error("password in logs")
	}
}
