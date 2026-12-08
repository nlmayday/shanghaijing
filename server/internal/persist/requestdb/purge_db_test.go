package requestdb_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

// P2-B04（ISS-245，DEC-2026-168①）：清理任务按 retain_until 分批删除两张结果表的过期行，
// 未过期的行与其他表不动；Cleaner 对真库跑一遍删干净.
func TestPurgeExpiredResultsInBatches(t *testing.T) {
	t.Parallel()
	v := newEnv(t, persisttest.Timeout)
	ctx := context.Background()
	save := func(scope tx.Scope, actor int64, req string, retain time.Time) {
		t.Helper()
		must(t, v.store.SaveFinal(ctx, tx.Record{Key: tx.Key{Scope: scope, Actor: actor, RequestID: req},
			Operation: "ITEM_MOVE", RequestHash: "h", Status: tx.StatusRejected, ErrorCode: "BAG_FULL", Result: []byte{},
			ConfigHash: cfgHash, AcceptedAt: t0.Add(-48 * time.Hour), CommittedAt: t0.Add(-48 * time.Hour), RetainUntil: retain}))
	}
	for i := range 5 {
		save(tx.ScopeCharacter, charA, fmt.Sprintf("old-%d", i), t0.Add(-time.Duration(i+1)*time.Minute))
	}
	save(tx.ScopeCharacter, charA, "fresh", t0.Add(time.Minute))
	save(tx.ScopeAccount, acctA, "old-acct", t0.Add(-time.Minute))
	save(tx.ScopeAccount, acctA, "fresh-acct", t0.Add(time.Minute))

	n, err := v.store.PurgeExpired(ctx, tx.ScopeCharacter, t0, 2)
	if err != nil || n != 2 {
		t.Fatalf("first batch: %d (%v), want 2", n, err)
	}
	if left := v.count(t, `SELECT count(*) FROM asset_requests`); left != 4 {
		t.Errorf("after one batch %d rows, want 4", left)
	}
	c, err := tx.NewCleaner(v.store, clock.NewFake(t0), 2, time.Minute, nil)
	must(t, err)
	n, err = c.RunOnce(ctx)
	if err != nil || n != 4 {
		t.Fatalf("clean-up deleted %d (%v), want 4", n, err)
	}
	if v.results(t, "fresh") != 1 || v.count(t, `SELECT count(*) FROM asset_requests`) != 1 ||
		v.count(t, `SELECT count(*) FROM account_asset_requests WHERE request_id = 'fresh-acct'`) != 1 ||
		v.count(t, `SELECT count(*) FROM account_asset_requests`) != 1 {
		t.Errorf("unexpired rows touched or expired rows left")
	}
}
