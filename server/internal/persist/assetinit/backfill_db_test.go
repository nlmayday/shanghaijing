package assetinit_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/persist/assetinit"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
)

var t0 = time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)

var spec = assetinit.Spec{
	Containers: []assetinit.Container{{Kind: "BAG", Capacity: 60}, {Kind: "QUEST_BAG", Capacity: 40},
		{Kind: "EQUIPPED", Capacity: 8}, {Kind: "CHAR_WAREHOUSE", Capacity: 120}, {Kind: "ACCOUNT_WAREHOUSE", Capacity: 40}},
	Currencies: []string{"spirit_stone"},
}

// P2-B05：P1 已有的角色首次进入时补建容器与钱包，只补一次；并发补建也只有一套；
// 同账号第二个角色补建时账号仓库不重复。
func TestBackfillCreatesOnce(t *testing.T) {
	f := persisttest.New(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := f.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%q: %v", sql, err)
		}
	}
	exec(`INSERT INTO accounts (account_id, created_at, updated_at) VALUES (1, $1, $1)`, t0)
	for i, c := range []int64{11, 12} {
		exec(`INSERT INTO characters (character_id, account_id, slot, class_id, display_name, appearance,
			create_request_id, created_at, updated_at) VALUES ($1, 1, $2, 'qmj', $3, '{}', $3, $4, $4)`, c, i, "c"+string(rune('a'+i)), t0)
	}
	b := assetinit.NewBackfill(f.Pool, id.NewSequence(9000), clock.NewFake(t0), spec)
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := b.EnsureAssets(ctx, 11, 1); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if err := b.EnsureAssets(ctx, 12, 1); err != nil {
		t.Fatal(err)
	}
	count := func(sql string, args ...any) int {
		t.Helper()
		var n int
		if err := f.Pool.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, c := range []int64{11, 12} {
		if n := count(`SELECT count(*) FROM containers WHERE owner_character_id = $1`, c); n != 4 {
			t.Errorf("character %d: %d containers, want 4", c, n)
		}
		if n := count(`SELECT count(*) FROM wallets WHERE owner_character_id = $1`, c); n != 1 {
			t.Errorf("character %d: %d wallets, want 1", c, n)
		}
	}
	if n := count(`SELECT count(*) FROM containers WHERE owner_account_id = 1`); n != 1 {
		t.Errorf("%d account warehouses, want 1", n)
	}
}
