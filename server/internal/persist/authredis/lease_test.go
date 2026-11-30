package authredis_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/persist/authredis"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

const leaseTTL = 15 * time.Second

func leaseStore(t *testing.T) (*persisttest.Fixture, *authredis.Store) {
	t.Helper()
	f := persisttest.New(t)
	return f, authredis.New(f.Redis, f.Prefix, bind.AuthRate{})
}

// Of several connections acquiring one character's lease at once exactly
// one gets it; the account key names the character; the TTL is set.
func TestLeaseOneHolderAtATime(t *testing.T) {
	t.Parallel()
	f, s := leaseStore(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	won := make([]bool, 8)
	for i := range won {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := s.AcquireLease(ctx, 701, 7, "n1:c"+string(rune('a'+i))+":2", leaseTTL)
			if err != nil {
				t.Errorf("acquire: %v", err)
			}
			won[i] = ok
		}()
	}
	wg.Wait()
	n := 0
	for _, w := range won {
		if w {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d holders, want 1", n)
	}
	if v, held, err := s.CharacterLease(ctx, 701); err != nil || !held || v == "" {
		t.Errorf("lease %q %v %v", v, held, err)
	}
	if v, _ := f.Redis.Get(ctx, f.Key("lease", "acct", "7")).Result(); v != "701" {
		t.Errorf("account lease %q", v)
	}
	if ttl, _ := f.Redis.PTTL(ctx, f.Key("lease", "char", "701")).Result(); ttl <= 0 || ttl > leaseTTL {
		t.Errorf("lease pttl %v", ttl)
	}
}

// Renew and release act only for the holder; a renewal finding the lease
// gone (Redis lost it) takes it back under the same holder.
func TestLeaseRenewReleaseOnlyByHolder(t *testing.T) {
	t.Parallel()
	f, s := leaseStore(t)
	ctx := context.Background()
	if ok, err := s.AcquireLease(ctx, 701, 7, "n1:c1:2", time.Second); !ok || err != nil {
		t.Fatalf("acquire %v %v", ok, err)
	}
	if held, err := s.RenewLease(ctx, 701, 7, "n1:c2:2", leaseTTL); held || err != nil {
		t.Errorf("foreign renew held=%v err=%v", held, err)
	}
	if held, err := s.RenewLease(ctx, 701, 7, "n1:c1:2", leaseTTL); !held || err != nil {
		t.Errorf("own renew held=%v err=%v", held, err)
	}
	if ttl, _ := f.Redis.PTTL(ctx, f.Key("lease", "char", "701")).Result(); ttl <= time.Second {
		t.Errorf("renew did not extend: %v", ttl)
	}
	if err := s.ReleaseLease(ctx, 701, 7, "n1:c2:2"); err != nil {
		t.Fatal(err)
	}
	if _, held, _ := s.CharacterLease(ctx, 701); !held {
		t.Error("foreign release deleted the lease")
	}
	if err := s.ReleaseLease(ctx, 701, 7, "n1:c1:2"); err != nil {
		t.Fatal(err)
	}
	if _, held, _ := s.CharacterLease(ctx, 701); held {
		t.Error("own release left the lease")
	}
	if n, _ := f.Redis.Exists(ctx, f.Key("lease", "acct", "7")).Result(); n != 0 {
		t.Error("account lease left after release")
	}
	// Lost with Redis: the holder's next renewal takes it back.
	if held, err := s.RenewLease(ctx, 701, 7, "n1:c1:2", leaseTTL); !held || err != nil {
		t.Errorf("renew after loss held=%v err=%v", held, err)
	}
	if v, _, _ := s.CharacterLease(ctx, 701); v != "n1:c1:2" {
		t.Errorf("retaken lease %q", v)
	}
}
