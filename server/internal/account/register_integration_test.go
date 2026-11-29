package account_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

// Against the real database: concurrent registrations of one name produce
// exactly one account, and the row holds only the Argon2id string.
func TestRegisterConcurrentSameNameOnDatabase(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	ctx := context.Background()
	var logs bytes.Buffer
	logger := log.New(&logs, slog.LevelDebug)
	rn, err := account.NewDevPassthrough(ctx, account.EnvTest, logger)
	if err != nil {
		t.Fatal(err)
	}
	clk := clock.NewFake(time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC))
	ids, err := id.NewSnowflake(clk, 1, id.DefaultEpoch)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := account.NewService(account.Config{
		Env:      account.EnvTest,
		Argon2:   account.Argon2Params{MemoryKiB: 64, Time: 1, Threads: 1, SaltBytes: 16, KeyBytes: 32},
		Policy:   account.CredentialPolicy{NameMinChars: 4, NameMaxChars: 20, PasswordMinChars: 8, PasswordMaxChars: 64},
		RealName: rn,
	}, account.Deps{Accounts: accountdb.New(f.Pool), IDs: ids, Clock: clk, Log: logger})
	if err != nil {
		t.Fatal(err)
	}
	const pw = "Zq7-hunter-Pw"
	const n = 4
	codes := make([]pb.ErrorCode, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.Register(ctx, account.RegisterInput{AccountName: "racer", Password: pw})
			if err != nil {
				codes[i] = account.CodeOf(err)
			}
		}()
	}
	wg.Wait()
	ok := 0
	for _, c := range codes {
		switch c {
		case pb.ErrorCode_ERROR_CODE_UNSPECIFIED:
			ok++
		case pb.ErrorCode_ERROR_CODE_ACCOUNT_NAME_TAKEN:
		default:
			t.Errorf("unexpected code %s", c)
		}
	}
	if ok != 1 {
		t.Fatalf("%d registrations succeeded", ok)
	}
	var stored string
	var accounts int
	if err := f.Pool.QueryRow(ctx, "SELECT secret_hash FROM account_credentials WHERE identifier = 'racer'").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if err := f.Pool.QueryRow(ctx, "SELECT count(*) FROM accounts").Scan(&accounts); err != nil || accounts != 1 {
		t.Errorf("accounts %d (%v)", accounts, err)
	}
	if !strings.HasPrefix(stored, "$argon2id$") || strings.Contains(stored, pw) {
		t.Errorf("stored %q", stored)
	}
	if strings.Contains(logs.String(), pw) {
		t.Error("password in logs")
	}
}
